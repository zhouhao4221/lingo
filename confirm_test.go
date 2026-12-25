package lingo

import (
	"testing"
	"time"

	"github.com/zhouhao4221/lingo/internal/ticket"
)

func TestConfirmPolicy(t *testing.T) {
	l := &Lingo{cfg: Config{Projects: []Project{
		{Key: "none", Repos: []Repo{{Owner: "o", Name: "a"}}},
		{Key: "workflow", Repos: []Repo{{Owner: "o", Name: "b"}, {Owner: "o", Name: "c", Deploy: DeploySignal{Workflow: "deploy.yml"}}}},
		{Key: "status", Repos: []Repo{{Owner: "o", Name: "d", Deploy: DeploySignal{StatusContext: "deploy/production"}}}},
		{Key: "manual", Repos: []Repo{{Owner: "o", Name: "e", Deploy: DeploySignal{Manual: true}}}},
		{Key: "env", Repos: []Repo{{Owner: "o", Name: "f", Deploy: DeploySignal{Env: "production"}}}},
	}}}
	for key, want := range map[string]bool{"none": false, "env": false, "workflow": true, "status": true, "manual": true, "undeclared": true} {
		if got := l.hasDeploySignal(key); got != want {
			t.Errorf("hasDeploySignal(%s) = %v", key, got)
		}
	}
	since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tk := &ticket.Ticket{Status: ticket.StatusDeployed, ConfirmStatus: ticket.ConfirmPending, ConfirmSince: &since}
	for days, want := range map[int]time.Duration{0: 7 * 24 * time.Hour, 3: 3 * 24 * time.Hour, -1: 0} {
		l.cfg.AutoConfirmDays = days
		if got := l.confirmPolicy().AutoAfter; got != want {
			t.Errorf("AutoConfirmDays %d = %v", days, got)
		}
		c := l.publicTicket(tk).Confirmation
		if c == nil || c.Status != ConfirmPending || (c.DueAt == nil) != (want == 0) || (c.DueAt != nil && !c.DueAt.Equal(since.Add(want))) {
			t.Errorf("AutoConfirmDays %d: confirmation = %+v", days, c)
		}
	}
	if c := l.publicTicket(&ticket.Ticket{Status: ticket.StatusDeployed}).Confirmation; c != nil {
		t.Errorf("historical ticket has confirmation %+v", c)
	}
}
