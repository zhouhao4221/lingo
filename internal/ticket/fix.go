package ticket

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/zhouhao4221/lingo/internal/auth"
	"github.com/zhouhao4221/lingo/internal/notify"
)

// FixRecord 是补记修复的内容（待办 #1314）。
type FixRecord struct {
	Status     Status     // 目标状态：fixed | released | deployed
	Repo       string     // 修复（PR、提交、版本）所在仓库 "owner/name"，须属于工单所在项目；为空沿用已记录的修复仓库或工单仓库
	PR         int64      // 修复 PR 编号，可空
	Commit     string     // 修复提交，可空；有提交时后续发版、上线可自动识别
	Tag        string     // 修复版本，released 必填、deployed 可空；须是灵工已同步的正式版本
	DeployedAt *time.Time // 上线时间，仅 deployed，为空取当前时间
	Basis      string     // 依据，必填，写入审计，不对提交人展示
	// SkipConfirm 为真时不请提交人确认（历史工单），已在待确认的一并取消，已确认完成的记录保留；升级前已关闭、已上线的工单不论取值都不发起。
	SkipConfirm bool
}

var commitRe = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)

// fixRank 是修复进度：0 为已转研发尚未修复或已关闭，-1 为不能补记。
func fixRank(s Status) int {
	switch s {
	case StatusOpen, StatusInProgress, StatusNeedInfo, StatusClosed:
		return 0
	case StatusFixed:
		return 1
	case StatusReleased:
		return 2
	case StatusDeployed:
		return 3
	}
	return -1
}

func (r *FixRecord) validate(now time.Time) error {
	r.Repo, r.Commit, r.Tag, r.Basis = strings.TrimSpace(r.Repo), strings.TrimSpace(r.Commit), strings.TrimSpace(r.Tag), strings.TrimSpace(r.Basis)
	switch {
	case !r.Status.fixed():
		return fmt.Errorf("%w: status %q must be fixed, released or deployed", ErrInvalid, r.Status)
	case r.Basis == "":
		return fmt.Errorf("%w: basis is required", ErrInvalid)
	case r.PR < 0:
		return fmt.Errorf("%w: pr %d", ErrInvalid, r.PR)
	case r.Commit != "" && !commitRe.MatchString(r.Commit):
		return fmt.Errorf("%w: commit %q is not a commit sha", ErrInvalid, r.Commit)
	case r.Status == StatusReleased && r.Tag == "":
		return fmt.Errorf("%w: tag is required for released", ErrInvalid)
	case r.Status == StatusFixed && r.Tag != "":
		return fmt.Errorf("%w: tag requires released or deployed", ErrInvalid)
	case r.DeployedAt != nil && r.Status != StatusDeployed:
		return fmt.Errorf("%w: deployed_at requires deployed", ErrInvalid)
	case r.DeployedAt != nil && r.DeployedAt.After(now.Add(5*time.Minute)):
		return fmt.Errorf("%w: deployed_at is in the future", ErrInvalid)
	}
	return nil
}

// RecordFix 补记修复（reviewer / admin）：PR 没带关闭关键词、跨仓库修复或手动关闭 Issue 时，把已转研发或已关闭（未修复）的
// 工单记为 fixed / released / deployed，只能向前推进。依据写入审计 ticket.fix_recorded；事件沿用现有规则：fixed 发
// ticket.status、released 发 ticket.released、deployed 发 ticket.deployed，之后按规则进入待提交人确认（历史工单与
// SkipConfirm 除外）。只改灵工中的工单，不改动 Gitea。
func (s *Service) RecordFix(ctx context.Context, p auth.Principal, id int64, in FixRecord) (*Ticket, error) {
	if !p.Staff() {
		return nil, fmt.Errorf("%w: recording a fix requires reviewer or admin", ErrForbidden)
	}
	now := s.o.Now()
	if err := in.validate(now); err != nil {
		return nil, err
	}
	var t *Ticket
	err := s.o.Store.InTx(ctx, func(tx Tx) error {
		var err error
		if t, err = tx.LockByID(ctx, id); err != nil {
			return err
		}
		if !p.InProject(t.ProjectKey) {
			return ErrNotFound
		}
		rank := fixRank(t.Status)
		if rank < 0 || rank >= fixRank(in.Status) {
			return fmt.Errorf("%w: ticket %d is %s, cannot be recorded as %s", ErrConflict, id, t.Status, in.Status)
		}
		prev := t.Status
		if err := s.applyFix(ctx, tx, t, in, rank == 0); err != nil {
			return err
		}
		t.Status, t.IssueReopening = in.Status, false
		if in.Status == StatusDeployed {
			t.DeployedAt = in.DeployedAt
			if t.DeployedAt == nil {
				t.DeployedAt = &now
			}
		}
		if in.SkipConfirm {
			t.ConfirmExempt = true
			if !t.ConfirmStatus.Completed() {
				t.clearConfirm() // 没有上线信号的项目在 released 时可能已进入待确认：不再提醒，也不自动确认
			}
		}
		confirm := s.o.Confirm.Begin(t, now)
		if err := tx.Update(ctx, t); err != nil {
			return err
		}
		if err := tx.AddHistory(ctx, History{TicketID: t.ID, ActorID: p.ID, Source: sourceOf(ctx), Kind: "ticket.fix_recorded",
			Payload: map[string]any{"status": string(t.Status), "prev_status": string(prev), "note": in.Basis, "repo": t.FixedRepo,
				"pr": t.FixedPR, "commit": t.FixedCommit, "release": in.Tag, "confirm": confirm, "skip_confirm": in.SkipConfirm}}); err != nil {
			return err
		}
		kind, body := notify.TicketStatus, ""
		switch in.Status {
		case StatusReleased:
			kind, body = notify.TicketReleased, "已在 "+in.Tag+" 发布"
		case StatusDeployed:
			kind, body = notify.TicketDeployed, strings.TrimSpace(in.Tag+" 已上线")
		}
		e := s.event(t, kind, prev, p.ID, body)
		if err := tx.Emit(ctx, e); err != nil {
			return err
		}
		if confirm {
			return s.o.Confirm.Announce(ctx, tx, t, e.URL)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// applyFix 写入修复仓库、PR、提交与版本；fresh 为真（此前没有修复）或换了修复仓库时，旧的修复记录作废。
func (s *Service) applyFix(ctx context.Context, tx Tx, t *Ticket, in FixRecord, fresh bool) error {
	current := t.FixedRepo
	if current == "" {
		current = t.Repo
	}
	name := current
	if in.Repo != "" {
		name = in.Repo
	}
	if in.Repo != "" || in.Tag != "" {
		if in.Repo != "" && !s.o.Declared(t.ProjectKey, in.Repo) {
			return fmt.Errorf("%w: repo %q is not in project %q", ErrInvalid, in.Repo, t.ProjectKey)
		}
		r, err := tx.Repo(ctx, t.ProjectID, name)
		if errors.Is(err, ErrNotFound) {
			return fmt.Errorf("%w: repo %q is not in project %q", ErrInvalid, name, t.ProjectKey)
		}
		if err != nil {
			return err
		}
		name = r.Name
		if fresh || !strings.EqualFold(name, current) {
			t.FixedPR, t.FixedCommit, t.FixedReleaseID, t.FixedTag = 0, "", 0, ""
		}
		if in.Tag != "" {
			rid, prerelease, err := tx.ReleaseByTag(ctx, r.ID, in.Tag)
			if errors.Is(err, ErrNotFound) {
				return fmt.Errorf("%w: release %q of %s is not recorded", ErrInvalid, in.Tag, name)
			}
			if err != nil {
				return err
			}
			if prerelease {
				return fmt.Errorf("%w: release %q of %s is a prerelease", ErrInvalid, in.Tag, name)
			}
			if err := tx.LinkTicket(ctx, rid, t.ID, "manual"); err != nil {
				return err
			}
			t.FixedReleaseID, t.FixedTag = rid, in.Tag
		}
	}
	t.FixedRepo = name
	if in.PR != 0 {
		t.FixedPR = in.PR
	}
	if in.Commit != "" {
		t.FixedCommit = in.Commit
	}
	return nil
}
