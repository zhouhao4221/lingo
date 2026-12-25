package ticket

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zhouhao4221/lingo/internal/auth"
	"github.com/zhouhao4221/lingo/internal/notify"
)

const day = 24 * time.Hour

// confirmService 返回可拨动时钟的 Service；signal 为项目是否有上线信号。
func confirmService(t *testing.T, m *memStore, signal bool) (*Service, *time.Time) {
	t.Helper()
	now := t0
	s, err := NewService(ServiceOptions{Store: m, Now: func() time.Time { return now },
		Confirm: ConfirmPolicy{AutoAfter: 7 * day, HasDeploySignal: func(string) bool { return signal }}})
	if err != nil {
		t.Fatal(err)
	}
	return s, &now
}

func issueTicket(id int64, st Status) Ticket {
	return Ticket{ID: id, ProjectID: 1, ProjectKey: "demo", RepoID: 10, Repo: "demo/api", IssueNumber: 60, UserID: "u1", Type: TypeBug, Status: st}
}

func pendingTicket(id int64, st Status) Ticket {
	tk := issueTicket(id, st)
	since, at := t0, t0
	tk.ConfirmStatus, tk.ConfirmSince = ConfirmPending, &since
	tk.FixedPR, tk.FixedCommit, tk.FixedReleaseID = 7, "abc1234", 3
	if st == StatusDeployed {
		tk.DeployedAt = &at
	}
	return tk
}

func TestConfirmPolicyBegin(t *testing.T) {
	for name, c := range map[string]struct {
		status  Status
		confirm ConfirmStatus
		exempt  bool
		signal  bool
		want    bool
	}{
		"deployed":                          {StatusDeployed, "", false, true, true},
		"deployed without signal":           {StatusDeployed, "", false, false, true},
		"released waits for deploy":         {StatusReleased, "", false, true, false},
		"released without signal":           {StatusReleased, "", false, false, true},
		"fixed":                             {StatusFixed, "", false, false, false},
		"closed":                            {StatusClosed, "", false, false, false},
		"historical":                        {StatusDeployed, "", true, true, false},
		"already pending since released":    {StatusDeployed, ConfirmPending, false, false, false},
		"confirmed at released, now online": {StatusDeployed, ConfirmDone, false, false, false},
		"auto confirmed":                    {StatusDeployed, ConfirmAutoDone, false, false, false},
		"online again after return":         {StatusDeployed, ConfirmReturned, false, true, true},
	} {
		tk := issueTicket(1, c.status)
		tk.ConfirmStatus, tk.ConfirmExempt = c.confirm, c.exempt
		p := ConfirmPolicy{AutoAfter: 7 * day, HasDeploySignal: func(string) bool { return c.signal }}
		if got := p.Begin(&tk, t0); got != c.want || (got && (tk.ConfirmStatus != ConfirmPending || !tk.ConfirmSince.Equal(t0) || tk.ConfirmVia != "")) {
			t.Errorf("%s: begin = %v, ticket %+v", name, got, tk)
		}
	}
}

func TestConfirm(t *testing.T) {
	merged := issueTicket(2, StatusMerged)
	merged.UserID, merged.MergedInto, merged.IssueNumber = "u2", 1, 0
	m := newMem(pendingTicket(1, StatusDeployed), merged, issueTicket(3, StatusInProgress))
	s, _ := confirmService(t, m, true)
	ctx := WithSource(context.Background(), "api")
	for name, c := range map[string]struct {
		p    auth.Principal
		id   int64
		want error
	}{
		"other user":            {bob, 1, ErrNotFound},
		"staff on behalf":       {reviewer, 1, ErrForbidden},
		"merged submitter":      {bob, 2, ErrConflict},
		"not online":            {alice, 3, ErrConflict},
		"missing":               {alice, 99, ErrNotFound},
		"empty id is not owner": {auth.Principal{Role: auth.RoleAdmin}, 1, ErrForbidden},
	} {
		if _, err := s.Confirm(ctx, c.p, c.id); !errors.Is(err, c.want) {
			t.Errorf("%s: confirm = %v", name, err)
		}
		if _, err := s.Return(ctx, c.p, c.id, "x"); !errors.Is(err, c.want) {
			t.Errorf("%s: return = %v", name, err)
		}
	}
	if len(m.events)+len(m.history)+len(m.tasks) != 0 {
		t.Fatalf("rejected calls left traces: %v %v", m.events, m.history)
	}
	for range 2 { // 重复确认幂等
		got, err := s.Confirm(ctx, alice, 1)
		if err != nil || got.Status != StatusDeployed || got.ConfirmStatus != ConfirmDone || got.ConfirmVia != "api" || !got.ConfirmAt.Equal(t0) {
			t.Fatalf("confirm = %+v %v", got, err)
		}
	}
	if len(m.events) != 1 || m.events[0].Kind != notify.TicketConfirmed || m.events[0].Action != ActionConfirm || m.events[0].Status != "deployed" ||
		m.events[0].ActorID != "u1" || len(m.history) != 1 || len(m.tasks) != 0 {
		t.Errorf("events = %+v history = %+v", m.events, m.history)
	}
	if _, err := s.Return(ctx, alice, 1, "x"); !errors.Is(err, ErrConflict) {
		t.Errorf("return after confirm: %v", err)
	}
}

func TestReturn(t *testing.T) {
	m := newMem(pendingTicket(1, StatusDeployed))
	s, now := confirmService(t, m, true)
	*now = t0.Add(day)
	ctx := WithSource(context.Background(), "mcp")
	if _, err := s.Return(ctx, alice, 1, "  "); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty reason: %v", err)
	}
	got, err := s.Return(ctx, alice, 1, "导出仍为空")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusInProgress || got.ConfirmStatus != ConfirmReturned || got.ConfirmVia != "mcp" || !got.ConfirmAt.Equal(*now) ||
		got.FixedPR != 0 || got.FixedCommit != "" || got.FixedReleaseID != 0 || got.DeployedAt != nil || !got.IssueReopening {
		t.Errorf("ticket = %+v", got)
	}
	if got := kinds(m.events); !slices.Equal(got, []string{"ticket.status", "ticket.comment"}) {
		t.Fatalf("events = %v", got)
	}
	// 状态事件会转给被合并工单的提交人：正文不能带原因
	if e := m.events[0]; e.PrevStatus != "deployed" || strings.Contains(e.Body, "导出仍为空") {
		t.Errorf("status event = %+v", e)
	}
	if len(m.notes) != 1 || !strings.Contains(m.notes[0].Body, "导出仍为空") || !m.notes[0].Public || m.notes[0].Source != "user" {
		t.Errorf("reason comment = %+v", m.notes)
	}
	ops := map[string]int{}
	for _, tk := range m.tasks {
		ops[tk.Op]++
	}
	if ops[OpReopenIssue] != 1 || ops[OpCreateComment] != 1 || len(m.tasks) != 2 {
		t.Errorf("tasks = %+v", m.tasks)
	}
}

// 退回后、Issue 重开生效前，对账快照与迟到的关闭事件都不能把工单改回 closed；重开之后的关闭照常处理。
func TestReturnSurvivesClosedIssue(t *testing.T) {
	ctx := context.Background()
	closed := func(change IssueChange, at time.Time) IssueUpdate {
		return IssueUpdate{Change: change, Repo: "demo/api", Number: 60, Current: IssueState{State: "closed", UpdatedAt: at}}
	}
	for _, via := range []string{"webhook", "worker"} {
		m := newMem(pendingTicket(1, StatusDeployed))
		s, _ := confirmService(t, m, true)
		sy := newSync(t, m, t0.Add(time.Hour))
		if _, err := s.Return(ctx, alice, 1, "x"); err != nil {
			t.Fatal(err)
		}
		for i, c := range []IssueChange{IssueSynced, IssueClosed} {
			if err := sy.ApplyIssue(ctx, closed(c, t0.Add(time.Duration(i+1)*time.Minute))); err != nil {
				t.Fatalf("%s %s: %v", via, c, err)
			}
			if tk := m.tickets[1]; tk.Status != StatusInProgress || !tk.IssueReopening || tk.ConfirmStatus != ConfirmReturned {
				t.Fatalf("%s: after %s: %+v", via, c, tk)
			}
		}
		reopened := t0.Add(5 * time.Minute)
		if via == "worker" {
			if err := s.IssueReopened(ctx, 1, reopened); err != nil {
				t.Fatal(err)
			}
		} else if err := sy.ApplyIssue(ctx, IssueUpdate{Change: IssueReopened, Repo: "demo/api", Number: 60,
			Current: IssueState{State: "open", UpdatedAt: reopened}}); err != nil {
			t.Fatal(err)
		}
		// 重开前读到、重开后才处理的旧快照：按乱序丢弃
		if err := sy.ApplyIssue(ctx, closed(IssueSynced, t0.Add(4*time.Minute))); err != nil {
			t.Fatal(err)
		}
		if tk := m.tickets[1]; tk.Status != StatusInProgress || tk.IssueReopening || tk.ConfirmStatus != ConfirmReturned {
			t.Fatalf("%s: after reopen: %+v", via, tk)
		}
		// 研发之后真的关闭了 Issue
		if err := sy.ApplyIssue(ctx, closed(IssueSynced, t0.Add(10*time.Minute))); err != nil {
			t.Fatal(err)
		}
		if tk := m.tickets[1]; tk.Status != StatusClosed {
			t.Errorf("%s: later close ignored: %+v", via, tk)
		}
	}
}

// 退回 → 灵工重开 Issue → 后台补记上线 → 机器人那次重开的 Webhook 才到：不撤销补记；研发手动重开仍回到处理中。
func TestLateBotReopenKeepsRecordedFix(t *testing.T) {
	ctx := context.Background()
	m := newMem(pendingTicket(1, StatusDeployed))
	s, _ := confirmService(t, m, true)
	sy := newSync(t, m, t0.Add(time.Hour))
	if _, err := s.Return(ctx, alice, 1, "x"); err != nil {
		t.Fatal(err)
	}
	if err := s.IssueReopened(ctx, 1, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordFix(ctx, reviewer, 1, FixRecord{Status: StatusDeployed, PR: 9, Basis: "b"}); err != nil {
		t.Fatal(err)
	}
	m.events = nil
	// 原因评论使 Issue 的更新时间晚于重开：不能靠乱序判断丢弃
	reopened := IssueUpdate{Change: IssueReopened, Repo: "demo/api", Number: 60, FromBot: true, Current: IssueState{State: "open", UpdatedAt: t0.Add(2 * time.Minute)}}
	if err := sy.ApplyIssue(ctx, reopened); err != nil {
		t.Fatal(err)
	}
	if tk := m.tickets[1]; tk.Status != StatusDeployed || tk.ConfirmStatus != ConfirmPending || tk.FixedPR != 9 || tk.DeployedAt == nil || len(m.events) != 0 {
		t.Fatalf("after late bot reopen: %+v events %v", tk, kinds(m.events))
	}
	reopened.FromBot, reopened.Current.UpdatedAt = false, t0.Add(3*time.Minute)
	if err := sy.ApplyIssue(ctx, reopened); err != nil {
		t.Fatal(err)
	}
	if tk := m.tickets[1]; tk.Status != StatusInProgress || tk.ConfirmStatus != ConfirmNone || tk.FixedPR != 0 || !slices.Equal(kinds(m.events), []string{"ticket.status"}) {
		t.Errorf("after developer reopen: %+v events %v", tk, kinds(m.events))
	}
}

// 机器人重开的 Webhook 先于任务结果处理：照常解除等待重开的标记。
func TestBotReopenClearsReopening(t *testing.T) {
	ctx := context.Background()
	m := newMem(pendingTicket(1, StatusDeployed))
	s, _ := confirmService(t, m, true)
	if _, err := s.Return(ctx, alice, 1, "x"); err != nil {
		t.Fatal(err)
	}
	if err := newSync(t, m, t0).ApplyIssue(ctx, IssueUpdate{Change: IssueReopened, Repo: "demo/api", Number: 60, FromBot: true,
		Current: IssueState{State: "open", UpdatedAt: t0.Add(time.Minute)}}); err != nil {
		t.Fatal(err)
	}
	if tk := m.tickets[1]; tk.Status != StatusInProgress || tk.IssueReopening || tk.ConfirmStatus != ConfirmReturned {
		t.Errorf("ticket = %+v", tk)
	}
}

// 没有上线信号的项目 released 时已在待确认：补记上线带 SkipConfirm 时取消待确认，之后不提醒、不自动确认；已确认的记录保留。
func TestRecordFixSkipConfirmCancelsPending(t *testing.T) {
	ctx := context.Background()
	for _, from := range []ConfirmStatus{ConfirmPending, ConfirmDone, ConfirmAutoDone} {
		tk := pendingTicket(1, StatusReleased)
		tk.ConfirmStatus = from
		m := newMem(tk)
		s, now := confirmService(t, m, false)
		got, err := s.RecordFix(ctx, reviewer, 1, FixRecord{Status: StatusDeployed, Basis: "b", SkipConfirm: true})
		if err != nil {
			t.Fatal(err)
		}
		want := from
		if from == ConfirmPending {
			want = ConfirmNone
		}
		if got.Status != StatusDeployed || got.ConfirmStatus != want || (got.ConfirmSince == nil) != (want == ConfirmNone) || !got.ConfirmExempt {
			t.Errorf("%s: ticket = %+v", from, got)
		}
		*now = t0.Add(30 * day)
		if n, err := s.ProcessConfirmations(ctx, []string{"demo"}, 0); err != nil || n != 0 || !slices.Equal(kinds(m.events), []string{"ticket.deployed"}) {
			t.Errorf("%s: processed %d %v, events %v", from, n, err, kinds(m.events))
		}
	}
}

func TestReopenInGiteaResetsConfirm(t *testing.T) {
	tk := pendingTicket(1, StatusDeployed)
	tk.ConfirmStatus, tk.ConfirmExempt = ConfirmDone, true
	m := newMem(tk)
	if err := newSync(t, m, t0).ApplyIssue(context.Background(), IssueUpdate{Change: IssueReopened, Repo: "demo/api", Number: 60,
		Current: IssueState{State: "open", UpdatedAt: t0}}); err != nil {
		t.Fatal(err)
	}
	if got := m.tickets[1]; got.Status != StatusInProgress || got.ConfirmStatus != ConfirmNone || got.ConfirmExempt || got.ConfirmSince != nil {
		t.Errorf("ticket = %+v", got)
	}
}

func TestProcessConfirmations(t *testing.T) {
	ctx := context.Background()
	m := newMem(pendingTicket(1, StatusDeployed), pendingTicket(2, StatusReleased), issueTicket(3, StatusDeployed))
	s, now := confirmService(t, m, false)
	step := func(at time.Duration, want ...string) {
		t.Helper()
		*now = t0.Add(at)
		m.events = nil
		if _, err := s.ProcessConfirmations(ctx, []string{"demo"}, 0); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range m.events {
			got = append(got, string(e.Kind)+":"+e.Action)
			// 接入方会跳过提交人自己触发的事件：系统发出的提醒与自动确认不能带操作人
			if e.ActorID != "" || e.UserID != "u1" {
				t.Errorf("at %v: %s actor = %q user = %q", at, e.Kind, e.ActorID, e.UserID)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("at %v: events = %v, want %v", at, got, want)
		}
	}
	step(6*day - time.Minute)
	step(6*day, "ticket.confirm_required:remind", "ticket.confirm_required:remind")
	step(6*day + time.Hour) // 只提醒一次
	if _, err := s.Confirm(ctx, alice, 2); err != nil {
		t.Fatal(err)
	}
	step(7*day - time.Minute)
	step(7*day, "ticket.confirmed:auto")
	step(8 * day)
	if tk := m.tickets[1]; tk.Status != StatusDeployed || tk.ConfirmStatus != ConfirmAutoDone || tk.ConfirmVia != ConfirmViaAuto {
		t.Errorf("ticket = %+v", tk)
	}

	// 停机错过提醒：先补提醒，再过提前量才自动确认
	m = newMem(pendingTicket(1, StatusDeployed))
	s, now = confirmService(t, m, true)
	step(30*day, "ticket.confirm_required:remind")
	step(30*day + time.Hour)
	step(31*day, "ticket.confirmed:auto")

	// 关闭自动确认：不提醒、不确认
	m = newMem(pendingTicket(1, StatusDeployed))
	s, now = confirmService(t, m, true)
	s.o.Confirm.AutoAfter = 0
	step(30 * day)
}

func TestRecordFix(t *testing.T) {
	ctx := context.Background()
	at := t0.Add(-time.Hour)
	future := t0.Add(time.Hour)
	for name, c := range map[string]struct {
		from   Status
		exempt bool
		signal bool
		p      auth.Principal
		in     FixRecord
		err    error
		events []string
	}{
		"closed to deployed": {StatusClosed, false, true, reviewer, FixRecord{Status: StatusDeployed, Basis: "Issue 评论已上线", DeployedAt: &at}, nil,
			[]string{"ticket.deployed", "ticket.confirm_required"}},
		"historical closed": {StatusClosed, true, true, reviewer, FixRecord{Status: StatusDeployed, Basis: "b"}, nil, []string{"ticket.deployed"}},
		"skip confirm":      {StatusClosed, false, true, reviewer, FixRecord{Status: StatusDeployed, Basis: "b", SkipConfirm: true}, nil, []string{"ticket.deployed"}},
		"cross repo fixed": {StatusClosed, false, true, reviewer, FixRecord{Status: StatusFixed, Basis: "b", Repo: "Demo/Web", PR: 9, Commit: "abcdef1"}, nil,
			[]string{"ticket.status"}},
		"released with signal":    {StatusInProgress, false, true, reviewer, FixRecord{Status: StatusReleased, Basis: "b", Tag: "v1.0.0"}, nil, []string{"ticket.released"}},
		"released without signal": {StatusFixed, false, false, reviewer, FixRecord{Status: StatusReleased, Basis: "b", Tag: "v1.0.0"}, nil, []string{"ticket.released", "ticket.confirm_required"}},
		"released to deployed":    {StatusReleased, false, true, reviewer, FixRecord{Status: StatusDeployed, Basis: "b"}, nil, []string{"ticket.deployed", "ticket.confirm_required"}},
		"no basis":                {StatusClosed, false, true, reviewer, FixRecord{Status: StatusDeployed, Basis: " "}, ErrInvalid, nil},
		"bad status":              {StatusClosed, false, true, reviewer, FixRecord{Status: StatusOpen, Basis: "b"}, ErrInvalid, nil},
		"bad commit":              {StatusClosed, false, true, reviewer, FixRecord{Status: StatusFixed, Basis: "b", Commit: "main"}, ErrInvalid, nil},
		"released needs tag":      {StatusClosed, false, true, reviewer, FixRecord{Status: StatusReleased, Basis: "b"}, ErrInvalid, nil},
		"unknown tag":             {StatusClosed, false, true, reviewer, FixRecord{Status: StatusReleased, Basis: "b", Tag: "v9"}, ErrInvalid, nil},
		"prerelease":              {StatusClosed, false, true, reviewer, FixRecord{Status: StatusReleased, Basis: "b", Tag: "v2.0.0-rc.1"}, ErrInvalid, nil},
		"foreign repo":            {StatusClosed, false, true, reviewer, FixRecord{Status: StatusFixed, Basis: "b", Repo: "x/y"}, ErrInvalid, nil},
		"future deployment":       {StatusClosed, false, true, reviewer, FixRecord{Status: StatusDeployed, Basis: "b", DeployedAt: &future}, ErrInvalid, nil},
		"backwards":               {StatusDeployed, false, true, reviewer, FixRecord{Status: StatusFixed, Basis: "b"}, ErrConflict, nil},
		"same":                    {StatusDeployed, false, true, reviewer, FixRecord{Status: StatusDeployed, Basis: "b"}, ErrConflict, nil},
		"not forwarded":           {StatusPendingTriage, false, true, reviewer, FixRecord{Status: StatusDeployed, Basis: "b"}, ErrConflict, nil},
		"rejected":                {StatusRejected, false, true, reviewer, FixRecord{Status: StatusDeployed, Basis: "b"}, ErrConflict, nil},
		"submitter":               {StatusClosed, false, true, alice, FixRecord{Status: StatusDeployed, Basis: "b"}, ErrForbidden, nil},
		"agent":                   {StatusClosed, false, true, agent, FixRecord{Status: StatusDeployed, Basis: "b"}, ErrForbidden, nil},
		"other project":           {StatusClosed, false, true, outsider, FixRecord{Status: StatusDeployed, Basis: "b"}, ErrNotFound, nil},
	} {
		tk := issueTicket(1, c.from)
		tk.ConfirmExempt = c.exempt
		m := newMem(tk)
		s, _ := confirmService(t, m, c.signal)
		got, err := s.RecordFix(ctx, c.p, 1, c.in)
		if !errors.Is(err, c.err) || !slices.Equal(kinds(m.events), c.events) {
			t.Errorf("%s: err = %v, events = %v", name, err, kinds(m.events))
			continue
		}
		if c.err != nil {
			if m.tickets[1].Status != c.from || len(m.history) != 0 {
				t.Errorf("%s: ticket changed: %+v", name, m.tickets[1])
			}
			continue
		}
		wantConfirm := slices.Contains(c.events, "ticket.confirm_required")
		if got.Status != c.in.Status || (got.ConfirmStatus == ConfirmPending) != wantConfirm || m.events[0].PrevStatus != string(c.from) {
			t.Errorf("%s: ticket = %+v", name, got)
		}
		if (got.DeployedAt != nil) != (c.in.Status == StatusDeployed) || (c.in.DeployedAt != nil && !got.DeployedAt.Equal(at)) {
			t.Errorf("%s: deployed at %v", name, got.DeployedAt)
		}
		// 上线时间可能很早：待确认从补记时起算，不会立即自动确认
		if wantConfirm && !got.ConfirmSince.Equal(t0) {
			t.Errorf("%s: confirm since %v", name, got.ConfirmSince)
		}
		if h := m.history[0]; h.Kind != "ticket.fix_recorded" || h.Payload["note"] != c.in.Basis || h.Payload["prev_status"] != string(c.from) || h.ActorID != "r1" {
			t.Errorf("%s: history = %+v", name, h)
		}
		if name == "cross repo fixed" && (got.FixedRepo != "demo/web" || got.FixedPR != 9 || got.FixedCommit != "abcdef1") {
			t.Errorf("%s: fix = %+v", name, got)
		}
		if c.in.Tag != "" && (got.FixedReleaseID != 110 || got.FixedTag != c.in.Tag) {
			t.Errorf("%s: release = %+v", name, got)
		}
		// Issue 仍为关闭：之后的对账不改变纠正结果
		if err := newSync(t, m, t0).ApplyIssue(ctx, IssueUpdate{Change: IssueSynced, Repo: "demo/api", Number: 60,
			Current: IssueState{State: "closed", UpdatedAt: t0.Add(time.Hour)}}); err != nil || m.tickets[1].Status != c.in.Status {
			t.Errorf("%s: after reconcile %s %v", name, m.tickets[1].Status, err)
		}
	}
}

// 补记修复 / 上线后 Issue 仍打开的工单：Issue 短暂读不到（404）又恢复时保留原状态、修复记录与确认记录；
// 恢复是由研发重开 Issue 触发的，仍回到处理中；没有修复的照旧回到处理中。
func TestAbnormalRecoveryWithOpenIssue(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		from    Status
		confirm ConfirmStatus
		change  IssueChange
		bot     bool
		want    Status
		keep    bool
	}{
		"deployed pending":        {StatusDeployed, ConfirmPending, IssueSynced, false, StatusDeployed, true},
		"deployed confirmed":      {StatusDeployed, ConfirmDone, IssueLabeled, false, StatusDeployed, true},
		"deployed auto confirmed": {StatusDeployed, ConfirmAutoDone, IssueAssigned, false, StatusDeployed, true},
		"released pending":        {StatusReleased, ConfirmPending, IssueSynced, false, StatusReleased, true},
		"fixed":                   {StatusFixed, ConfirmNone, IssueSynced, false, StatusFixed, true},
		"late bot reopen":         {StatusDeployed, ConfirmPending, IssueReopened, true, StatusDeployed, true},
		"developer reopen":        {StatusDeployed, ConfirmPending, IssueReopened, false, StatusInProgress, false},
		"not fixed":               {StatusOpen, ConfirmNone, IssueSynced, false, StatusInProgress, false},
	} {
		tk := issueTicket(1, c.from)
		if c.from.fixed() {
			tk = pendingTicket(1, c.from)
			tk.ConfirmStatus = c.confirm
			if c.confirm == ConfirmNone { // 仅已修复：还没进入待确认
				tk.ConfirmSince = nil
			}
		}
		before := tk
		m := newMem(tk)
		sy := newSync(t, m, t0)
		for range 2 { // 连续两次读到 404
			if err := sy.ApplyIssue(ctx, IssueUpdate{Change: IssueDeleted, Repo: "demo/api", Number: 60}); err != nil || m.tickets[1].Status != StatusAbnormal {
				t.Fatalf("%s: abnormal: %+v %v", name, m.tickets[1], err)
			}
		}
		if err := sy.ApplyIssue(ctx, IssueUpdate{Change: c.change, Repo: "demo/api", Number: 60, FromBot: c.bot,
			Current: IssueState{State: "open", UpdatedAt: t0.Add(time.Hour)}}); err != nil {
			t.Fatal(err)
		}
		got := m.tickets[1]
		if got.Status != c.want {
			t.Errorf("%s: status = %s, want %s", name, got.Status, c.want)
		}
		if c.keep && (got.ConfirmStatus != before.ConfirmStatus || (got.ConfirmSince == nil) != (before.ConfirmSince == nil) ||
			(got.ConfirmSince != nil && !got.ConfirmSince.Equal(*before.ConfirmSince)) || got.FixedPR != before.FixedPR ||
			got.FixedReleaseID != before.FixedReleaseID || (got.DeployedAt == nil) != (before.DeployedAt == nil)) {
			t.Errorf("%s: records lost: %+v", name, got)
		}
		if !c.keep && (got.ConfirmStatus != ConfirmNone || got.FixedPR != 0 || got.DeployedAt != nil) {
			t.Errorf("%s: records kept: %+v", name, got)
		}
	}
}

// 人工记为已上线、没有 PR 的工单：Issue 暂时读不到又恢复后，仍是已上线、仍待确认。
func TestAbnormalRecoveryKeepsDeployed(t *testing.T) {
	ctx := context.Background()
	tk := pendingTicket(1, StatusDeployed)
	tk.FixedPR, tk.FixedCommit, tk.FixedReleaseID = 0, "", 0
	m := newMem(tk)
	sy := newSync(t, m, t0)
	if err := sy.ApplyIssue(ctx, IssueUpdate{Change: IssueDeleted, Repo: "demo/api", Number: 60}); err != nil || m.tickets[1].Status != StatusAbnormal {
		t.Fatalf("abnormal: %+v %v", m.tickets[1], err)
	}
	if err := sy.ApplyIssue(ctx, IssueUpdate{Change: IssueSynced, Repo: "demo/api", Number: 60,
		Current: IssueState{State: "closed", UpdatedAt: t0.Add(time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	if got := m.tickets[1]; got.Status != StatusDeployed || got.ConfirmStatus != ConfirmPending {
		t.Errorf("recovered = %+v", got)
	}
}
