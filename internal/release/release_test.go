package release

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/zhouhao4221/lingo/internal/notify"
	"github.com/zhouhao4221/lingo/internal/ticket"
)

// memTx 是只含一张工单的版本仓储；未实现的方法被调用时 panic。
type memTx struct {
	Tx
	Store
	t        ticket.Ticket
	deployed map[string]time.Time
	events   []notify.Event
}

func (m *memTx) InReleaseTx(_ context.Context, fn func(Tx) error) error { return fn(m) }
func (m *memTx) RepoID(context.Context, string) (int64, error)          { return 10, nil }
func (m *memTx) LinkTicket(context.Context, int64, int64, string) error { return nil }
func (m *memTx) AddHistory(context.Context, ticket.History) error       { return nil }
func (m *memTx) Deployments(context.Context, *Release) (map[string]time.Time, error) {
	return m.deployed, nil
}
func (m *memTx) UpsertRelease(_ context.Context, r *Release, _ bool) error { r.ID = 5; return nil }
func (m *memTx) FindRelease(context.Context, int64, string, string) (*Release, error) {
	return &Release{ID: 5, Tag: "v1.0.0"}, nil
}
func (m *memTx) AddDeployment(context.Context, int64, string, string, string, time.Time) error {
	return nil
}
func (m *memTx) Candidates(_ context.Context, _ int64, st ticket.Status) ([]Candidate, error) {
	if m.t.Status != st {
		return nil, nil
	}
	return []Candidate{{ID: m.t.ID, FixedCommit: m.t.FixedCommit, FixedReleaseID: m.t.FixedReleaseID}}, nil
}
func (m *memTx) LockByID(context.Context, int64) (*ticket.Ticket, error) { c := m.t; return &c, nil }
func (m *memTx) Update(_ context.Context, t *ticket.Ticket) error        { m.t = *t; return nil }
func (m *memTx) Emit(_ context.Context, e notify.Event) error {
	m.events = append(m.events, e)
	return nil
}

type allGit struct{}

func (allGit) TagCommit(context.Context, string, string) (string, error)      { return "sha", nil }
func (allGit) Contains(context.Context, string, string, string) (bool, error) { return true, nil }

func TestConfirmAfterReleaseAndDeploy(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	online := now.Add(-30 * 24 * time.Hour) // 很早以前的上线记录
	for name, c := range map[string]struct {
		signal, exempt bool
		deployed       map[string]time.Time
		release        []string // 发布后的事件
		deploy         []string // 随后上线的事件
	}{
		"signal":    {true, false, nil, []string{"ticket.released"}, []string{"ticket.deployed", "ticket.confirm_required"}},
		"no signal": {false, false, nil, []string{"ticket.released", "ticket.confirm_required"}, []string{"ticket.deployed"}},
		"already online": {true, false, map[string]time.Time{"production": online},
			[]string{"ticket.released", "ticket.deployed", "ticket.confirm_required"}, nil},
		"historical": {false, true, nil, []string{"ticket.released"}, []string{"ticket.deployed"}},
	} {
		m := &memTx{t: ticket.Ticket{ID: 1, ProjectKey: "demo", UserID: "u1", Status: ticket.StatusFixed, FixedCommit: "abc", ConfirmExempt: c.exempt}, deployed: c.deployed}
		s, err := New(Options{Store: m, Git: allGit{}, Now: func() time.Time { return now },
			Confirm: ticket.ConfirmPolicy{AutoAfter: time.Hour, HasDeploySignal: func(string) bool { return c.signal }}})
		if err != nil {
			t.Fatal(err)
		}
		check := func(step string, want []string) {
			t.Helper()
			var got []string
			for _, e := range m.events {
				got = append(got, string(e.Kind))
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s: %s events = %v, want %v", name, step, got, want)
			}
			m.events = nil
		}
		if err := s.Published(ctx, Release{Repo: "demo/api", Tag: "v1.0.0-rc.1", Prerelease: true}, nil, false); err != nil {
			t.Fatal(err)
		}
		check("prerelease", nil)
		if err := s.Published(ctx, Release{Repo: "demo/api", Tag: "v1.0.0"}, nil, false); err != nil {
			t.Fatal(err)
		}
		check("release", c.release)
		if err := s.Deployed(ctx, Deployment{Repo: "demo/api", Tag: "v1.0.0", At: online}); err != nil {
			t.Fatal(err)
		}
		check("deploy", c.deploy)
		if m.t.Status != ticket.StatusDeployed || (m.t.ConfirmStatus == ticket.ConfirmPending) == c.exempt || (!c.exempt && !m.t.ConfirmSince.Equal(now)) {
			t.Errorf("%s: ticket = %+v", name, m.t)
		}
	}
}
