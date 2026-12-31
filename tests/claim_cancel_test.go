package tests

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/zhouhao4221/lingo"
	"github.com/zhouhao4221/lingo/internal/knowledge"
	"github.com/zhouhao4221/lingo/internal/notify"
	"github.com/zhouhao4221/lingo/internal/store"
	"github.com/zhouhao4221/lingo/internal/ticket"
	"github.com/zhouhao4221/lingo/internal/webhook"
)

// 待办 #1822：重载或关停取消 ctx、连接中断时，已在库中提交的领取不能丢结果，条目不能干等租约到期。
// 用例包装数据库连接，在指定语句的应答到达时扣住或丢弃它，顺序由用例控制，不靠负载碰运气。

// tap 拦截第一条包含 mark 的语句。
type tap struct {
	mark []byte
	// onSend 非空时语句不发给数据库：断开连接后调用它，再向驱动返回错误（模拟提交没有到达数据库）
	onSend func()
	// cut 为真时从这条语句起双向静默丢弃，数据库收不到断开（模拟网络分区）；late 非空时改为立即向驱动报错，
	// late 返回后才把语句送达数据库（模拟提交仍在途中）
	cut  bool
	late func()
	drop bool          // 应答到达后断开连接、丢弃应答（数据库已执行完）；为假时扣住应答直到放行或驱动放弃读取
	seen chan struct{} // 应答已到达时关闭
	free chan struct{} // 关闭后放行扣住的应答

	mu   sync.Mutex
	used bool
}

func newTap(mark string) *tap {
	return &tap{mark: []byte(mark), seen: make(chan struct{}), free: make(chan struct{})}
}

func (p *tap) wait(t *testing.T) {
	t.Helper()
	select {
	case <-p.seen:
	case <-time.After(15 * time.Second):
		t.Fatalf("statement %q not seen", p.mark)
	}
}

type tapConn struct {
	net.Conn
	p     *tap
	mu    sync.Mutex
	armed bool
	gone  bool          // 已与数据库失联：驱动关闭连接时数据库不会收到断开
	past  chan struct{} // 驱动因 ctx 取消把读写时限设为过去时关闭
	once  sync.Once
}

func (c *tapConn) Write(b []byte) (int, error) {
	c.p.mu.Lock()
	hit := !c.p.used && bytes.Contains(b, c.p.mark)
	c.p.used = c.p.used || hit
	c.p.mu.Unlock()
	if hit && c.p.onSend != nil {
		_ = c.Close()
		c.p.onSend()
		return 0, io.ErrClosedPipe
	}
	if hit && c.p.late != nil {
		c.setGone()
		msg := bytes.Clone(b)
		go func() {
			c.p.late()
			_, _ = c.Conn.Write(msg)
		}()
		return 0, io.ErrClosedPipe
	}
	if hit && c.p.cut {
		c.setGone()
	}
	if c.isGone() {
		return len(b), nil
	}
	if hit {
		c.mu.Lock()
		c.armed = true
		c.mu.Unlock()
	}
	return c.Conn.Write(b)
}

func (c *tapConn) setGone() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gone = true
}

func (c *tapConn) isGone() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gone
}

func (c *tapConn) Close() error {
	if c.isGone() {
		return nil // 用例结束时由 tapDB 关闭
	}
	return c.Conn.Close()
}

func (c *tapConn) SetDeadline(d time.Time) error {
	if !d.IsZero() && !d.After(time.Now()) {
		c.once.Do(func() { close(c.past) })
	}
	return c.Conn.SetDeadline(d)
}

func (c *tapConn) Read(b []byte) (int, error) {
	if c.isGone() {
		<-c.past
		return 0, os.ErrDeadlineExceeded
	}
	n, err := c.Conn.Read(b)
	c.mu.Lock()
	armed := c.armed
	c.armed = false
	c.mu.Unlock()
	if !armed || err != nil {
		return n, err
	}
	close(c.p.seen)
	if c.p.drop {
		_ = c.Close()
		return 0, io.ErrUnexpectedEOF
	}
	select {
	case <-c.p.free:
		return n, nil
	case <-c.past:
		return 0, os.ErrDeadlineExceeded
	}
}

// tapDB 返回与 db 同一 schema、经 p 拦截的连接池。
func tapDB(t *testing.T, db *sql.DB, p *tap) *sql.DB {
	t.Helper()
	cfg, err := pgx.ParseConfig(os.Getenv("LINGO_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := db.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	cfg.DefaultQueryExecMode = pgx.QueryExecModeExec // 语句文本与执行在同一次发送中，便于按文本识别
	cfg.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		t.Cleanup(func() { _ = c.Close() })
		return &tapConn{Conn: c, p: p, past: make(chan struct{})}, nil
	}
	out := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = out.Close() })
	return out
}

func claimStore(t *testing.T, db *sql.DB) *store.Store {
	t.Helper()
	s, err := store.New(db, store.WithNotify())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type claimKind struct {
	name   string
	mark   string // 领取语句的特征
	seed   func(t *testing.T, db *sql.DB, id int64)
	claim  func(ctx context.Context, s *store.Store) (int, error)
	leased string // 统计仍被占用的条目
}

const testLease = 5 * time.Minute

var claimKinds = []claimKind{
	{"tasks", "c.kind = 'gitea'",
		func(t *testing.T, db *sql.DB, id int64) {
			mustExec(t, db, `INSERT INTO lingo_outbox (kind, key, ticket_id, payload) VALUES ('gitea', 'k', $1, '{"op":"create_issue"}')`, id)
		},
		func(ctx context.Context, s *store.Store) (int, error) {
			ts, err := s.ClaimTasks(ctx, 10, testLease)
			return len(ts), err
		}, "SELECT count(*) FROM lingo_outbox WHERE locked_until IS NOT NULL"},
	{"deliveries", "UPDATE lingo_webhook_deliveries d",
		func(t *testing.T, db *sql.DB, _ int64) {
			if _, err := claimStore(t, db).SaveDelivery(context.Background(), webhook.Record{DeliveryID: "d", EventType: "issues",
				Kind: webhook.IssueLabeled, DedupKey: "d", Repo: "demo/api", IssueNumber: 12, Payload: []byte("{}")}); err != nil {
				t.Fatal(err)
			}
		},
		func(ctx context.Context, s *store.Store) (int, error) {
			ds, err := s.ClaimDeliveries(ctx, 10, testLease)
			return len(ds), err
		}, "SELECT count(*) FROM lingo_webhook_deliveries WHERE locked_until IS NOT NULL"},
	{"notifications", "c.kind = 'notify'",
		func(t *testing.T, db *sql.DB, id int64) {
			emit(t, claimStore(t, db), notify.Event{Kind: notify.TicketStatus, TicketID: id, Status: "in_progress"})
		},
		func(ctx context.Context, s *store.Store) (int, error) {
			ns, err := s.ClaimNotifications(ctx, 10, testLease)
			return len(ns), err
		}, "SELECT count(*) FROM lingo_outbox WHERE locked_until IS NOT NULL"},
	{"embeds", "SET embed_locked_until = now()",
		func(t *testing.T, db *sql.DB, _ int64) {
			mustExec(t, db, "INSERT INTO lingo_knowledge (project_id, question, answer, source) SELECT id, 'q', 'a', 'manual' FROM lingo_projects")
		},
		func(ctx context.Context, s *store.Store) (int, error) {
			k, err := knowledge.New(knowledge.Options{Store: s, Embedder: func() knowledge.Embedder { return oneVec{} }})
			if err != nil {
				return 0, err
			}
			return k.EmbedPending(ctx)
		}, "SELECT count(*) FROM lingo_knowledge WHERE embed_locked_until IS NOT NULL"},
	{"extractions", "UPDATE lingo_knowledge_extractions e SET",
		func(t *testing.T, db *sql.DB, id int64) {
			mustExec(t, db, "UPDATE lingo_tickets SET status = 'closed' WHERE id = $1", id)
		},
		func(ctx context.Context, s *store.Store) (int, error) {
			k, err := knowledge.New(knowledge.Options{Store: s, Extractor: func() knowledge.Extractor { return skipExtract{} },
				Tickets: func(ctx context.Context, id int64) (*ticket.Ticket, []ticket.Comment, error) {
					tk, err := s.Get(ctx, id)
					return tk, nil, err
				}})
			if err != nil {
				return 0, err
			}
			return k.ExtractPending(ctx)
		}, "SELECT count(*) FROM lingo_knowledge_extractions WHERE locked_until IS NOT NULL"},
	{"reextract lease", "INSERT INTO lingo_knowledge_extractions AS e",
		func(*testing.T, *sql.DB, int64) {},
		func(ctx context.Context, s *store.Store) (int, error) {
			var id int64 = 1
			_, ok, err := s.LeaseKnowledgeExtraction(ctx, id, testLease)
			if !ok {
				return 0, err
			}
			return 1, err
		}, "SELECT count(*) FROM lingo_knowledge_extractions WHERE locked_until IS NOT NULL"},
}

type oneVec struct{}

func (oneVec) Name() string { return "m" }
func (oneVec) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = []float32{1}
	}
	return out, nil
}

type skipExtract struct{}

func (skipExtract) ExtractKnowledge(context.Context, knowledge.ExtractInput) (*knowledge.Extracted, error) {
	return &knowledge.Extracted{Skip: true}, nil
}

// eachClaim 为每种领取准备一条待领取的条目。
func eachClaim(t *testing.T, fn func(t *testing.T, k claimKind, db *sql.DB)) {
	for _, k := range claimKinds {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			db := testDB(t, true)
			k.seed(t, db, seedTicket(t, db, "open"))
			fn(t, k, db)
		})
	}
}

// reclaim 断言条目很快可以被重新领取（远早于 5 分钟租约）。
func (k claimKind) reclaim(t *testing.T, db *sql.DB) {
	t.Helper()
	s := claimStore(t, db)
	deadline := time.Now().Add(5 * time.Second)
	for {
		n, err := k.claim(context.Background(), s)
		if err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("claim lost: item still leased (%d)", countRows(t, db, k.leased))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// 领取语句已在库中执行完、应答还在路上时 ctx 被取消（重载、关停）：条目不留租约，马上可以重新领取。
func TestClaimCanceledWhileResultInFlight(t *testing.T) {
	eachClaim(t, func(t *testing.T, k claimKind, db *sql.DB) {
		p := newTap(k.mark)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			<-p.seen
			cancel()
		}()
		start := time.Now()
		if n, err := k.claim(ctx, claimStore(t, tapDB(t, db, p))); err == nil {
			t.Fatalf("claim = %d, want a cancellation error", n)
		}
		p.wait(t)
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("canceled claim took %v", d)
		}
		k.reclaim(t, db)
	})
}

// 提交已在库中生效但应答丢失（连接中断）：按领取到的租约释放，马上可以重新领取。
func TestClaimCommitAnswerLost(t *testing.T) {
	eachClaim(t, func(t *testing.T, k claimKind, db *sql.DB) {
		p := newTap("commit")
		p.drop = true
		if n, err := k.claim(context.Background(), claimStore(t, tapDB(t, db, p))); err == nil {
			t.Fatalf("claim = %d, want a commit error", n)
		}
		p.wait(t)
		if n := countRows(t, db, k.leased); n != 0 {
			t.Errorf("leases left: %d", n)
		}
		k.reclaim(t, db)
	})
}

// 提交期间 ctx 被取消：提交照常完成并返回领取结果，由 worker 立即释放。
func TestClaimCanceledDuringCommit(t *testing.T) {
	db := testDB(t, true)
	k := claimKinds[0]
	k.seed(t, db, seedTicket(t, db, "open"))
	p := newTap("commit")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-p.seen
		cancel()
		time.Sleep(200 * time.Millisecond)
		close(p.free)
	}()
	ts, err := claimStore(t, tapDB(t, db, p)).ClaimTasks(ctx, 10, testLease)
	if err != nil || len(ts) != 1 {
		t.Fatalf("claim = %+v %v", ts, err)
	}
	if err := claimStore(t, db).ReleaseTask(context.Background(), ts[0], "worker shutting down", time.Now()); err != nil {
		t.Fatal(err)
	}
}

// 提交没有应答（数据库或网络卡住）：领取有时限，到时按租约释放；期间取消 ctx 也不会无限等待。
func TestClaimCommitHangIsBounded(t *testing.T) {
	db := testDB(t, true)
	k := claimKinds[0]
	k.seed(t, db, seedTicket(t, db, "open"))
	p := newTap("commit")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-p.seen
		cancel()
	}()
	start := time.Now()
	if ts, err := claimStore(t, tapDB(t, db, p)).ClaimTasks(ctx, 10, testLease); err == nil {
		t.Fatalf("claim = %+v, want a commit error", ts)
	}
	if d := time.Since(start); d > 15*time.Second {
		t.Errorf("claim returned after %v", d)
	}
	k.reclaim(t, db)
}

// 提交没有到达数据库、条目随即被另一实例领取（attempts 与本次相同）：释放本次领取不得影响对方的租约。
func TestClaimUndoKeepsOtherHolder(t *testing.T) {
	db := testDB(t, true)
	k := claimKinds[0]
	k.seed(t, db, seedTicket(t, db, "open"))
	other := claimStore(t, db)
	var held []store.Task
	p := newTap("commit")
	p.onSend = func() {
		waitUntil(t, "other instance claims the task", func() bool {
			var err error
			held, err = other.ClaimTasks(context.Background(), 10, testLease)
			return err == nil && len(held) == 1
		})
	}
	if ts, err := claimStore(t, tapDB(t, db, p)).ClaimTasks(context.Background(), 10, testLease); err == nil {
		t.Fatalf("claim = %+v, want a commit error", ts)
	}
	if len(held) != 1 || held[0].Attempts != 1 {
		t.Fatalf("other holder = %+v", held)
	}
	if n := countRows(t, db, k.leased); n != 1 {
		t.Fatalf("other holder's lease was released")
	}
	if err := other.CompleteTask(context.Background(), held[0]); err != nil {
		t.Fatal(err)
	}
}

// UPDATE 之后、COMMIT 到达之前网络分区，数据库收不到断开：会话由数据库按空闲时限结束并放锁，条目很快可以重新领取。
func TestClaimPartitionedBeforeCommit(t *testing.T) {
	db := testDB(t, true)
	k := claimKinds[0]
	k.seed(t, db, seedTicket(t, db, "open"))
	p := newTap("commit")
	p.cut = true
	start := time.Now()
	ts, err := claimStore(t, tapDB(t, db, p)).ClaimTasks(context.Background(), 10, testLease)
	if err == nil || errors.Is(err, store.ErrClaimStranded) {
		t.Errorf("claim = %+v %v, want a resolved commit error", ts, err)
	}
	if d := time.Since(start); d > 15*time.Second {
		t.Errorf("claim returned after %v", d)
	}
	k.reclaim(t, db)
}

// 释放时原提交仍在途中：先等它结束再释放，否则看不到新的到期时间，提交随后生效会留下租约。
func TestClaimUndoWaitsForInFlightCommit(t *testing.T) {
	db := testDB(t, true)
	k := claimKinds[0]
	k.seed(t, db, seedTicket(t, db, "open"))
	p := newTap("commit")
	p.late = func() { // 等到释放在行锁上排队再让提交到达；不排队（实现有误）时 1 秒后照样到达
		for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			var n int
			if err := db.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()
				AND wait_event_type = 'Lock' AND query LIKE '%lingo_outbox%FOR UPDATE'`).Scan(&n); err == nil && n > 0 {
				return
			}
		}
	}
	if ts, err := claimStore(t, tapDB(t, db, p)).ClaimTasks(context.Background(), 10, testLease); err == nil || errors.Is(err, store.ErrClaimStranded) {
		t.Fatalf("claim = %+v %v, want a resolved commit error", ts, err)
	}
	waitUntil(t, "original commit applied", func() bool {
		return countRows(t, db, "SELECT attempts FROM lingo_outbox") == 1
	})
	k.reclaim(t, db)
}

// 领取语句本身很慢（超过收尾时限 10 秒）：不取消时照常领到；取消时马上返回，且不留租约。
func TestClaimSlowStatement(t *testing.T) {
	lock := func(t *testing.T, db *sql.DB) *sql.Tx {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback() })
		if _, err := tx.Exec("LOCK TABLE lingo_outbox IN ACCESS EXCLUSIVE MODE"); err != nil {
			t.Fatal(err)
		}
		return tx
	}
	t.Run("completes", func(t *testing.T) {
		t.Parallel()
		db := testDB(t, true)
		claimKinds[0].seed(t, db, seedTicket(t, db, "open"))
		tx := lock(t, db)
		go func() {
			time.Sleep(11 * time.Second)
			_ = tx.Rollback()
		}()
		start := time.Now()
		ts, err := claimStore(t, db).ClaimTasks(context.Background(), 10, testLease)
		if err != nil || len(ts) != 1 || time.Since(start) < 10*time.Second {
			t.Fatalf("claim = %+v %v after %v", ts, err, time.Since(start))
		}
	})
	t.Run("canceled", func(t *testing.T) {
		t.Parallel()
		db := testDB(t, true)
		claimKinds[0].seed(t, db, seedTicket(t, db, "open"))
		tx := lock(t, db)
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		start := time.Now()
		if ts, err := claimStore(t, db).ClaimTasks(ctx, 10, testLease); err == nil || time.Since(start) > 5*time.Second {
			t.Fatalf("claim = %+v %v after %v", ts, err, time.Since(start))
		}
		_ = tx.Rollback()
		claimKinds[0].reclaim(t, db)
	})
}

// 已领取、模型调用途中 ctx 被取消：释放租约且不计失败，下次启动马上重做。
func TestKnowledgeClaimReleasedOnShutdown(t *testing.T) {
	t.Run("embeds", func(t *testing.T) {
		db := testDB(t, true)
		claimKinds[3].seed(t, db, seedTicket(t, db, "open"))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		k, _ := knowledge.New(knowledge.Options{Store: claimStore(t, db), Embedder: func() knowledge.Embedder { return cancelModel{cancel: cancel} }})
		if _, err := k.EmbedPending(ctx); err == nil {
			t.Fatal("want a cancellation error")
		}
		claimKinds[3].reclaim(t, db)
	})
	t.Run("extractions", func(t *testing.T) {
		db := testDB(t, true)
		claimKinds[4].seed(t, db, seedTicket(t, db, "open"))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		s := claimStore(t, db)
		k, _ := knowledge.New(knowledge.Options{Store: s, Extractor: func() knowledge.Extractor { return cancelModel{cancel: cancel} },
			Tickets: func(ctx context.Context, id int64) (*ticket.Ticket, []ticket.Comment, error) {
				tk, err := s.Get(ctx, id)
				return tk, nil, err
			}})
		_, _ = k.ExtractPending(ctx)
		if n := countRows(t, db, "SELECT count(*) FROM lingo_knowledge_extractions WHERE status = 'pending' AND attempts = 0"); n != 1 {
			t.Errorf("shutdown counted as a failed extraction")
		}
		claimKinds[4].reclaim(t, db)
	})
}

// cancelModel 在被调用时取消 ctx 并返回取消错误（模拟模型调用途中关停）。
type cancelModel struct{ cancel func() }

func (cancelModel) Name() string { return "m" }
func (m cancelModel) Embed(ctx context.Context, _ []string) ([][]float32, error) {
	m.cancel()
	return nil, ctx.Err()
}
func (m cancelModel) ExtractKnowledge(ctx context.Context, _ knowledge.ExtractInput) (*knowledge.Extracted, error) {
	m.cancel()
	return nil, ctx.Err()
}

// lostResult 包装连接：取锁语句执行成功，但读结果时报 ctx 已取消，连接本身仍完好（不同于 pgx 在读取途中被取消时自行断开）。
type lostResult struct{ driver.Connector }

func (c lostResult) Connect(ctx context.Context) (driver.Conn, error) {
	dc, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return lostResultConn{dc.(*stdlib.Conn)}, nil
}

type lostResultConn struct{ *stdlib.Conn }

func (c lostResultConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	rows, err := c.Conn.QueryContext(ctx, q, args)
	if err != nil {
		return nil, err
	}
	return lostRows{rows}, nil
}

type lostRows struct{ driver.Rows }

func (r lostRows) Next(dest []driver.Value) error {
	if err := r.Rows.Next(dest); err != nil {
		return err
	}
	return context.Canceled
}

// 会话级锁：已取得锁但没读到结果时，锁不得随连接留在连接池里（否则对账、自检一直被跳过）。
func TestTryLockResultLostReleasesLock(t *testing.T) {
	db := testDB(t, true)
	cfg, err := pgx.ParseConfig(os.Getenv("LINGO_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	pool := sql.OpenDB(lostResult{stdlib.GetConnector(*cfg)})
	t.Cleanup(func() { _ = pool.Close() }) // 检查期间连接池保持打开
	key := time.Now().UnixNano()           // 咨询锁不分 schema，避免与同库并行的用例相撞
	if _, ok, err := claimStore(t, pool).TryLock(context.Background(), key); ok || !errors.Is(err, context.Canceled) {
		t.Fatalf("lock = %v %v", ok, err)
	}
	waitUntil(t, "lock released", func() bool {
		release, ok, err := claimStore(t, db).TryLock(context.Background(), key)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			release()
		}
		return ok
	})
}

// B 的端到端：第一个实例领取建 Issue 任务时被重载取消，新实例很快建单。
func TestReloadDuringClaimCreatesIssueSoon(t *testing.T) {
	db := testDB(t, true)
	g := &giteaServer{templates: bugTemplate}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	mut := func(d *sql.DB) func(*lingo.Config) {
		return func(c *lingo.Config) {
			c.DB, c.Gitea = d, lingo.GiteaConfig{BaseURL: srv.URL, Token: "t", WebhookSecret: "s"}
		}
	}
	p := newTap("c.kind = 'gitea'")
	old := newBareLingo(t, db, nil, mut(tapDB(t, db, p)))
	next := newBareLingo(t, db, nil, mut(db)) // 重载后的实例
	tk, err := next.CreateTicket(context.Background(), alice, lingo.TicketInput{Type: lingo.TicketBug, Content: "x"})
	if err != nil {
		t.Fatal(err)
	}
	stop := startLingo(old)
	p.wait(t)
	start := time.Now()
	stop()
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("shutdown took %v", d)
	}
	runLingo(t, next)
	waitTicket(t, next, rita, tk.ID, "open") // 最多等 15 秒
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.created) != 1 {
		t.Errorf("issues created = %d", len(g.created))
	}
}

// slowUser 让 GET /user 等到 ready 关闭才应答；fail 为真时应答 500。
type slowUser struct {
	http.Handler
	asked, ready chan struct{}
	once         sync.Once
	fail         bool
}

func (s *slowUser) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/v1/user" {
		s.once.Do(func() { close(s.asked) })
		select {
		case <-s.ready:
		case <-r.Context().Done():
			return
		}
		if s.fail {
			http.Error(w, "{}", http.StatusInternalServerError)
			return
		}
	}
	s.Handler.ServeHTTP(w, r)
}

func newSlowUserLingo(t *testing.T, fail bool) (*slowUser, *lingo.Lingo, *sql.DB, int64) {
	t.Helper()
	db := testDB(t, true)
	h := &slowUser{Handler: &giteaServer{templates: bugTemplate}, asked: make(chan struct{}), ready: make(chan struct{}), fail: fail}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	l := newBareLingo(t, db, nil, func(c *lingo.Config) {
		c.Gitea = lingo.GiteaConfig{BaseURL: srv.URL, Token: "t", WebhookSecret: "s"}
	})
	tk, err := l.CreateTicket(context.Background(), alice, lingo.TicketInput{Type: lingo.TicketBug, Content: "x"})
	if err != nil {
		t.Fatal(err)
	}
	return h, l, db, tk.ID
}

func waitClaimed(t *testing.T, db *sql.DB) {
	t.Helper()
	waitUntil(t, "task claimed", func() bool {
		return countRows(t, db, "SELECT count(*) FROM lingo_outbox WHERE kind = 'gitea' AND attempts > 0") == 1
	})
}

// A：机器人账号首次获取还没完成时领到建 Issue 任务，账号取到后马上建单，不推迟 30 秒。
func TestCreateIssueWaitsForFirstBotLogin(t *testing.T) {
	h, l, db, id := newSlowUserLingo(t, false)
	<-h.asked
	runLingo(t, l)
	waitClaimed(t, db)
	time.Sleep(300 * time.Millisecond) // 让 worker 走到取账号这一步
	close(h.ready)
	waitTicket(t, l, rita, id, "open") // 最多等 15 秒，短于原来的 30 秒推迟
	if n := countRows(t, db, "SELECT count(*) FROM lingo_outbox WHERE kind = 'gitea' AND status = 'done' AND attempts = 1 AND failures = 0"); n != 1 {
		t.Errorf("task was deferred or retried")
	}
}

// 获取失败：仍按 30 秒推迟（不计失败、不空转）。
func TestCreateIssueDeferredWhenBotLoginFails(t *testing.T) {
	h, l, db, _ := newSlowUserLingo(t, true)
	close(h.ready)
	runLingo(t, l)
	deferred := "SELECT count(*) FROM lingo_outbox WHERE kind = 'gitea' AND status = 'pending' AND locked_until IS NULL AND failures = 0 AND next_attempt_at > now() + interval '20 seconds'"
	waitUntil(t, "task deferred", func() bool { return countRows(t, db, deferred) == 1 })
	time.Sleep(2500 * time.Millisecond)
	if n := countRows(t, db, "SELECT attempts FROM lingo_outbox WHERE kind = 'gitea'"); n != 1 {
		t.Errorf("task claimed %d times while deferred", n)
	}
}

// 等待账号期间关停：马上退出，任务释放且可立即重新领取。
func TestShutdownWhileWaitingForBotLogin(t *testing.T) {
	h, l, db, _ := newSlowUserLingo(t, false)
	defer close(h.ready)
	stop := startLingo(l)
	waitClaimed(t, db)
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	stop()
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("shutdown took %v", d)
	}
	if n := countRows(t, db, "SELECT count(*) FROM lingo_outbox WHERE kind = 'gitea' AND status = 'pending' AND locked_until IS NULL AND failures = 0 AND next_attempt_at <= now()"); n != 1 {
		t.Errorf("task not released on shutdown")
	}
}
