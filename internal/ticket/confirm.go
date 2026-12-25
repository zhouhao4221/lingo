package ticket

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zhouhao4221/lingo/internal/auth"
	"github.com/zhouhao4221/lingo/internal/notify"
)

// 提交人确认（待办 #1314）：工单上线后由提交人确认完成。确认状态独立于工单主状态，确认前后主状态都是 deployed（或没有
// 上线信号的项目中的 released）。

// ConfirmStatus 是提交人确认状态。
type ConfirmStatus string

const (
	ConfirmNone     ConfirmStatus = ""               // 不需要确认：尚未上线，或历史工单
	ConfirmPending  ConfirmStatus = "pending"        // 待提交人确认
	ConfirmDone     ConfirmStatus = "confirmed"      // 提交人已确认
	ConfirmAutoDone ConfirmStatus = "auto_confirmed" // 到期未确认，自动确认
	ConfirmReturned ConfirmStatus = "returned"       // 提交人反馈仍有问题，工单已回到处理中
)

// Completed 报告是否已确认完成（含自动确认）。
func (c ConfirmStatus) Completed() bool { return c == ConfirmDone || c == ConfirmAutoDone }

// ConfirmViaAuto 是自动确认的方式（Ticket.ConfirmVia）；提交人操作时为调用入口 api | mcp | go。
const ConfirmViaAuto = "auto"

// 确认事件的 Event.Action。
const (
	ActionConfirm = "confirm" // ticket.confirmed：提交人确认
	ActionAuto    = "auto"    // ticket.confirmed：到期自动确认
	ActionRemind  = "remind"  // ticket.confirm_required：到期前的提醒（首次为空）
)

// confirmable 报告工单处于可确认的主状态。
func (s Status) confirmable() bool { return s == StatusReleased || s == StatusDeployed }

// ConfirmPolicy 是提交人确认的规则，工单与版本领域共用。
type ConfirmPolicy struct {
	// AutoAfter 是进入待确认后自动确认的时长；≤0 不自动确认，也不提醒。
	AutoAfter time.Duration
	// HasDeploySignal 报告项目是否有上线信号；没有时正式版本发布（released）即进入待确认。为空视为有。
	HasDeploySignal func(projectKey string) bool
}

// remindLead 是到期前多久提醒：1 天，自动确认时长不足 2 天时取其一半。
func (c ConfirmPolicy) remindLead() time.Duration { return min(24*time.Hour, c.AutoAfter/2) }

// Due 返回待确认工单的自动确认时间；不在待确认或不自动确认时为 nil。
func (c ConfirmPolicy) Due(t *Ticket) *time.Time {
	if c.AutoAfter <= 0 || t.ConfirmStatus != ConfirmPending || t.ConfirmSince == nil {
		return nil
	}
	due := t.ConfirmSince.Add(c.AutoAfter)
	return &due
}

// Begin 在工单（内存中）刚变为 released / deployed 时按规则进入待确认，返回是否进入。调用方随后保存工单，并在上线事件之后
// 调用 Announce。已在待确认或已确认的不重复发起；豁免的（历史工单）不发起；退回后再次上线的重新发起。
func (c ConfirmPolicy) Begin(t *Ticket, now time.Time) bool {
	switch {
	case t.ConfirmExempt, t.ConfirmStatus == ConfirmPending, t.ConfirmStatus.Completed():
		return false
	case t.Status == StatusDeployed:
	case t.Status == StatusReleased && c.HasDeploySignal != nil && !c.HasDeploySignal(t.ProjectKey):
	default:
		return false
	}
	t.clearConfirm()
	t.ConfirmStatus, t.ConfirmSince = ConfirmPending, &now
	return true
}

// Announce 为刚进入待确认的工单留痕并发出 ticket.confirm_required（只给本工单提交人，不转给被合并工单的提交人）。
func (c ConfirmPolicy) Announce(ctx context.Context, tx Tx, t *Ticket, url string) error {
	if err := tx.AddHistory(ctx, History{TicketID: t.ID, Source: "system", Kind: string(notify.TicketConfirmRequired),
		Payload: map[string]any{"status": string(t.Status)}}); err != nil {
		return err
	}
	body := liveText(t) + "，请确认问题是否已解决"
	if c.AutoAfter > 0 {
		body += "；" + daysText(c.AutoAfter) + "内未确认将自动完成"
	}
	e := EventFor(t, notify.TicketConfirmRequired, "", "", body)
	e.URL = url
	return tx.Emit(ctx, e)
}

func liveText(t *Ticket) string {
	if t.Status == StatusDeployed {
		return "已上线"
	}
	return "已发布"
}

// daysText 把时长写成“7 天”；不足一天写小时。
func daysText(d time.Duration) string {
	if d < 24*time.Hour {
		return strconv.Itoa(max(1, int(d.Hours()))) + " 小时"
	}
	return strconv.Itoa(int(d.Hours()/24)) + " 天"
}

// clearConfirm 清空确认记录（不含豁免标记）。
func (t *Ticket) clearConfirm() {
	t.ConfirmStatus, t.ConfirmSince, t.ConfirmRemindedAt, t.ConfirmAt, t.ConfirmVia = ConfirmNone, nil, nil, nil, ""
}

// lockOwn 锁定工单并校验调用者是其提交人、工单不是被合并的。
func (s *Service) lockOwn(ctx context.Context, tx Tx, p auth.Principal, id int64) (*Ticket, error) {
	t, err := tx.LockByID(ctx, id)
	if err != nil {
		return nil, err
	}
	switch {
	case !Visible(p, t):
		return nil, ErrNotFound
	case p.ID == "" || t.UserID != p.ID:
		return nil, fmt.Errorf("%w: only the submitter can confirm ticket %d", ErrForbidden, id)
	case t.Status == StatusMerged:
		return nil, fmt.Errorf("%w: ticket %d was merged into %d, whose submitter confirms", ErrConflict, id, t.MergedInto)
	}
	return t, nil
}

func (t *Ticket) requirePending() error {
	if t.ConfirmStatus != ConfirmPending || !t.Status.confirmable() {
		return fmt.Errorf("%w: ticket %d is not waiting for confirmation (status %s)", ErrConflict, t.ID, t.Status)
	}
	return nil
}

// Confirm 由提交人确认工单已完成：主状态不变，确认状态改为 confirmed，发出 ticket.confirmed。已确认（含自动确认）的
// 重复调用返回当前工单，不重复留痕与通知；不在待确认的返回 ErrConflict。
func (s *Service) Confirm(ctx context.Context, p auth.Principal, id int64) (*Ticket, error) {
	var t *Ticket
	err := s.o.Store.InTx(ctx, func(tx Tx) error {
		var err error
		if t, err = s.lockOwn(ctx, tx, p, id); err != nil {
			return err
		}
		if t.ConfirmStatus.Completed() {
			return nil
		}
		if err := t.requirePending(); err != nil {
			return err
		}
		return s.complete(ctx, tx, t, ConfirmDone, sourceOf(ctx), p.ID)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// complete 把待确认的工单记为完成；actor 为空表示自动确认。
func (s *Service) complete(ctx context.Context, tx Tx, t *Ticket, to ConfirmStatus, via, actor string) error {
	now := s.o.Now()
	t.ConfirmStatus, t.ConfirmAt, t.ConfirmVia = to, &now, via
	if err := tx.Update(ctx, t); err != nil {
		return err
	}
	source, action, body := via, ActionConfirm, "提交人已确认完成"
	if to == ConfirmAutoDone {
		source, action, body = "system", ActionAuto, daysText(s.o.Confirm.AutoAfter)+"未确认，已自动完成"
	}
	if err := tx.AddHistory(ctx, History{TicketID: t.ID, ActorID: actor, Source: source, Kind: string(notify.TicketConfirmed),
		Payload: map[string]any{"status": string(t.Status), "confirm_status": string(to), "via": via}}); err != nil {
		return err
	}
	e := s.event(t, notify.TicketConfirmed, "", actor, body)
	e.Action = action
	return tx.Emit(ctx, e)
}

// Return 由提交人反馈上线后仍有问题：工单回到 in_progress（清除修复记录，等待下一次修复），原因作为提交人的补充保存并同步
// 到 Issue，并入队重开主 Issue。Issue 重开是异步的，此前工单带 IssueReopening 标记，期间 Issue 仍为关闭的快照（对账、
// 迟到的 Webhook）不会把工单改回 closed。
//
// 事件：ticket.status（deployed / released → in_progress，正文不含原因，会转给被合并工单的提交人）与 ticket.comment（原因）。
func (s *Service) Return(ctx context.Context, p auth.Principal, id int64, reason string) (*Ticket, error) {
	if reason = strings.TrimSpace(reason); reason == "" {
		return nil, fmt.Errorf("%w: reason is required", ErrInvalid)
	}
	var t *Ticket
	err := s.o.Store.InTx(ctx, func(tx Tx) error {
		var err error
		if t, err = s.lockOwn(ctx, tx, p, id); err != nil {
			return err
		}
		if err := t.requirePending(); err != nil {
			return err
		}
		now, prev, since := s.o.Now(), t.Status, t.ConfirmSince
		reopenTicket(t)
		t.ConfirmStatus, t.ConfirmSince, t.ConfirmAt, t.ConfirmVia = ConfirmReturned, since, &now, sourceOf(ctx)
		t.IssueReopening = t.IssueNumber != 0
		t.FixedTag = ""
		if err := tx.Update(ctx, t); err != nil {
			return err
		}
		if err := tx.AddHistory(ctx, History{TicketID: t.ID, ActorID: p.ID, Source: sourceOf(ctx), Kind: "ticket.returned",
			Payload: map[string]any{"status": string(t.Status), "prev_status": string(prev), "note": reason}}); err != nil {
			return err
		}
		if err := tx.Emit(ctx, s.event(t, notify.TicketStatus, prev, p.ID, "提交人反馈仍有问题，已退回处理")); err != nil {
			return err
		}
		if t.IssueReopening {
			// 先重开再发原因评论：同一工单的任务按入队顺序执行，评论重试不耽误重开
			if err := tx.Enqueue(ctx, Task{Key: fmt.Sprintf("%s:ticket:%d:%d", OpReopenIssue, t.ID, now.UnixNano()), TicketID: t.ID,
				Op: OpReopenIssue}); err != nil {
				return err
			}
		}
		_, err = s.addComment(ctx, tx, p, id, "上线后仍有问题："+reason, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// IssueReopened 记录退回后主 Issue 已重开（worker 重开后调用）；updatedAt 是重开后 Issue 的更新时间，早于它的关闭快照
// 之后按乱序丢弃。
func (s *Service) IssueReopened(ctx context.Context, id int64, updatedAt time.Time) error {
	return s.o.Store.InTx(ctx, func(tx Tx) error {
		t, err := tx.LockByID(ctx, id)
		if err != nil {
			return err
		}
		if !t.IssueReopening {
			return nil // Webhook 已先一步看到重开
		}
		t.IssueReopening = false
		if updatedAt.After(t.GiteaUpdatedAt) {
			t.GiteaUpdatedAt = updatedAt
		}
		if err := tx.Update(ctx, t); err != nil {
			return err
		}
		return tx.AddHistory(ctx, History{TicketID: t.ID, Source: "system", Kind: "issue.reopened_for_return",
			Payload: map[string]any{"issue": t.IssueNumber, "repo": t.Repo}})
	})
}

// ProcessConfirmations 处理 projects 中到期的待确认工单，最多 limit 条，返回处理条数：到期前提醒一次
// （ticket.confirm_required，Action 为 remind），到期后自动确认（ticket.confirmed，Action 为 auto）。自动确认总在提醒之后
// 至少 remindLead：后台停机错过提醒时先补提醒，不会未提醒就确认。多实例并发时各自领取不同的工单（SKIP LOCKED）。
func (s *Service) ProcessConfirmations(ctx context.Context, projects []string, limit int) (int, error) {
	after, lead := s.o.Confirm.AutoAfter, s.o.Confirm.remindLead()
	if after <= 0 {
		return 0, nil
	}
	n := 0
	err := s.o.Store.InTx(ctx, func(tx Tx) error {
		now := s.o.Now()
		ts, err := tx.LockConfirmDue(ctx, Scope{Projects: projects}, now.Add(lead-after), now.Add(-after), now.Add(-lead),
			limitOf(limit, DefaultLimit))
		if err != nil {
			return err
		}
		for _, t := range ts {
			n++
			if t.ConfirmRemindedAt != nil {
				if err := s.complete(ctx, tx, t, ConfirmAutoDone, ConfirmViaAuto, ""); err != nil {
					return err
				}
				continue
			}
			if err := tx.MarkConfirmReminded(ctx, t.ID, now); err != nil {
				return err
			}
			e := s.event(t, notify.TicketConfirmRequired, "", "", liveText(t)+"，仍待你确认问题是否已解决；"+daysText(lead)+"后将自动完成")
			e.Action = ActionRemind
			if err := tx.Emit(ctx, e); err != nil {
				return err
			}
		}
		return nil
	})
	return n, err
}
