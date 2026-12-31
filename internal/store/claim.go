package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// 领取（取得租约）在显式事务中执行，先读到结果再提交，避免"库里已提交、这边丢了结果"而让条目干等租约到期：
//
//   - 读到结果之前出错或 ctx 被取消（重载、关停）：事务回滚，没有留下租约；领取语句本身多慢都一样。
//   - 提交不随 ctx 取消，时限 claimCommitTimeout：提交成功即返回结果，由调用方处理或释放。
//   - 提交没有得到应答（超时、连接中断）时无法确定是否生效：按本次的租约到期时间释放，时限 claimUndoTimeout。
//     数据库在这段时间内一直不可用时返回 ErrClaimStranded：提交若已生效，条目等租约到期后恢复。
//   - 事务持有行锁期间网络中断、数据库又收不到断开（网络分区、宿主机断电）时，没有租约可到期，其他实例也会因
//     SKIP LOCKED 一直跳过这些条目。所以事务都设 idle_in_transaction_session_timeout = claimIdleTimeout，
//     由数据库自行结束会话、回滚并放锁，不必等 TCP keepalive（默认约 2 小时）。
const (
	claimCommitTimeout = 10 * time.Second
	claimUndoTimeout   = 10 * time.Second
	claimUndoRetry     = 200 * time.Millisecond
	claimIdleTimeout   = 5 * time.Second // 须小于 claimUndoTimeout：释放时能等到失联的领取事务结束
)

// ErrClaimStranded 表示领取的提交结果未知且未能在时限内释放：提交若已生效，条目要等租约到期才能重新领取；
// 若未生效，领取事务由数据库按 claimIdleTimeout 回滚后即可重新领取。
var ErrClaimStranded = errors.New("store: claim outcome unknown and not released, items may wait for the lease to expire")

// claimTable 是带租约的表：主键列与租约到期时间列。
type claimTable struct{ name, id, until string }

var (
	outboxClaims     = claimTable{"lingo_outbox", "id", "locked_until"}
	deliveryClaims   = claimTable{"lingo_webhook_deliveries", "id", "locked_until"}
	embedClaims      = claimTable{"lingo_knowledge", "id", "embed_locked_until"}
	extractionClaims = claimTable{"lingo_knowledge_extractions", "ticket_id", "locked_until"}
)

// claimed 是一次领取的结果。同一次领取的条目租约到期时间相同（取自事务的 now()），until 兼作释放时的令牌。
type claimed[T any] struct {
	items []T
	ids   []int64
	until time.Time
}

// claim 执行领取语句 query 并提交；scan 读取一行，返回条目、主键与租约到期时间。
func claim[T any](ctx context.Context, s *Store, t claimTable, scan func(*sql.Rows) (T, int64, time.Time, error), query string, args ...any) (claimed[T], error) {
	var none claimed[T]
	if err := ctx.Err(); err != nil {
		return none, err
	}
	// 事务的 ctx 在提交前随 ctx 取消，提交时改为只受 claimCommitTimeout 限制
	tctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	detach := context.AfterFunc(ctx, cancel)
	defer detach()
	tx, err := s.db.BeginTx(tctx, nil)
	if err != nil {
		return none, err
	}
	defer tx.Rollback() //nolint:errcheck // 提交后回滚为空操作
	if err := limitIdle(tctx, tx); err != nil {
		return none, err
	}
	c, err := queryClaim(tctx, tx, scan, query, args...)
	if err != nil {
		return none, err
	}
	if len(c.ids) == 0 {
		return none, tx.Commit() // 没有领到：提交是否生效无关紧要，仍随 ctx 取消
	}
	if !detach() {
		return none, ctx.Err() // 已取消：回滚，不留租约
	}
	timer := time.AfterFunc(claimCommitTimeout, cancel)
	defer timer.Stop()
	if err := tx.Commit(); err != nil {
		err = fmt.Errorf("commit: %w", err)
		if uerr := s.undoClaim(ctx, t, c.ids, c.until); uerr != nil {
			err = fmt.Errorf("%w (%w: %v)", err, ErrClaimStranded, uerr)
		}
		return none, err
	}
	return c, nil
}

// limitIdle 限制本事务在两条语句之间的空闲时间，只对本事务生效。
func limitIdle(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, fmt.Sprintf("SET LOCAL idle_in_transaction_session_timeout = %d", claimIdleTimeout.Milliseconds()))
	return err
}

func queryClaim[T any](ctx context.Context, tx *sql.Tx, scan func(*sql.Rows) (T, int64, time.Time, error), query string, args ...any) (claimed[T], error) {
	var c claimed[T]
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		item, id, until, err := scan(rows)
		if err != nil {
			return c, err
		}
		c.items, c.ids, c.until = append(c.items, item), append(c.ids, id), until
	}
	return c, rows.Err()
}

// undoClaim 释放提交结果未知的领取，数据库暂时不可用时在时限内重试；不随 ctx 取消。
func (s *Store) undoClaim(ctx context.Context, t claimTable, ids []int64, until time.Time) error {
	uctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), claimUndoTimeout)
	defer cancel()
	for {
		err := s.releaseClaim(uctx, t, ids, until)
		if err == nil {
			return nil
		}
		select {
		case <-uctx.Done():
			return err
		case <-time.After(claimUndoRetry):
		}
	}
}

// releaseClaim 释放租约到期时间仍为 until 的条目；已被其他实例重新领取（到期时间不同）或已处理完的不动。
// 不能用 attempts 判断：提交其实没有生效时，其他实例重新领取后的 attempts 与本次相同。
func (s *Store) releaseClaim(ctx context.Context, t claimTable, ids []int64, until time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()                        //nolint:errcheck // 提交后回滚为空操作
	if err := limitIdle(ctx, tx); err != nil { // 下面同样跨语句持有行锁
		return err
	}
	list := textArrayInt(ids)
	// 先锁行：领取的提交可能仍在数据库中进行，等它结束后，下一条语句才能看到它的结果
	if _, err := tx.ExecContext(ctx, "SELECT 1 FROM "+t.name+" WHERE "+t.id+" = ANY(($1::text)::bigint[]) ORDER BY "+t.id+" FOR UPDATE", list); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE "+t.name+" SET "+t.until+" = NULL WHERE "+t.id+" = ANY(($1::text)::bigint[]) AND "+t.until+" = $2",
		list, until); err != nil {
		return err
	}
	return tx.Commit()
}
