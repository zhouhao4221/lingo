package worker

import (
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/zhouhao4221/lingo/internal/gitea"
	"github.com/zhouhao4221/lingo/internal/ticket"
)

type fakeReopenIssues struct {
	IssueWriter
	state  string
	getErr error
	edits  int
}

var reopenedAt = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func (f *fakeReopenIssues) GetIssue(context.Context, string, string, int64) (*gitea.Issue, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return &gitea.Issue{State: f.state, UpdatedAt: reopenedAt.Add(-time.Hour)}, nil
}

func (f *fakeReopenIssues) EditIssue(_ context.Context, _, _ string, _ int64, o gitea.EditIssueOption) (*gitea.Issue, error) {
	f.edits++
	f.state = *o.State
	return &gitea.Issue{State: f.state, UpdatedAt: reopenedAt}, nil
}

type fakeReopenDrafts struct {
	fakeCloseDrafts
	at []time.Time
}

func (f *fakeReopenDrafts) IssueReopened(_ context.Context, _ int64, at time.Time) error {
	f.at = append(f.at, at)
	return nil
}

func TestReopenIssue(t *testing.T) {
	waiting := ticket.Ticket{ID: 8, Repo: "demo/api", IssueNumber: 12, Status: ticket.StatusInProgress, IssueReopening: true}
	refixed, rejected := waiting, waiting
	refixed.IssueReopening, refixed.Status = false, ticket.StatusFixed
	rejected.Status = ticket.StatusRejected
	unavailable := &gitea.APIError{StatusCode: http.StatusBadGateway}
	for name, c := range map[string]struct {
		t      ticket.Ticket
		state  string
		getErr error
		how    string
		edits  int
		done   int
	}{
		"closed":            {waiting, gitea.StateClosed, nil, "complete", 1, 1},
		"already open":      {waiting, gitea.StateOpen, nil, "complete", 0, 1},
		"fixed again":       {refixed, gitea.StateClosed, nil, "complete", 0, 0},
		"rejected":          {rejected, gitea.StateClosed, nil, "complete", 0, 0},
		"gitea unavailable": {waiting, gitea.StateClosed, unavailable, "retry", 0, 0},
		"issue gone":        {waiting, gitea.StateClosed, gitea.ErrNotFound, "fail", 0, 0},
	} {
		g := &fakeReopenIssues{state: c.state, getErr: c.getErr}
		d := &fakeReopenDrafts{fakeCloseDrafts: fakeCloseDrafts{t: &c.t}}
		q := &fakeTaskQueue{got: map[int64]outcome{}}
		w := &Worker{o: Options{Issues: g, Drafts: d, Tasks: q, Now: time.Now, MaxAttempts: 10, TaskTimeout: time.Minute}, log: slog.New(slog.DiscardHandler)}
		w.handleTask(context.Background(), storeTask(1, ticket.OpReopenIssue, 8, 0))
		if q.got[1].how != c.how || g.edits != c.edits || len(d.at) != c.done {
			t.Errorf("%s: %+v edits %d done %v", name, q.got[1], g.edits, d.at)
		}
		if name == "closed" && (g.state != gitea.StateOpen || !d.at[0].Equal(reopenedAt)) {
			t.Errorf("%s: state %s at %v", name, g.state, d.at)
		}
	}
}
