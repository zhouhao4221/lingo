package assistant

import (
	"testing"

	"github.com/zhouhao4221/lingo/internal/ticket"
)

func TestTicketStatusWithConfirmation(t *testing.T) {
	for _, c := range []struct {
		status  ticket.Status
		confirm ticket.ConfirmStatus
		want    string
	}{
		{ticket.StatusDeployed, ticket.ConfirmNone, "已上线"},
		{ticket.StatusDeployed, ticket.ConfirmPending, "已上线，待提交人确认"},
		{ticket.StatusReleased, ticket.ConfirmPending, "已发布，待提交人确认"},
		{ticket.StatusDeployed, ticket.ConfirmDone, "已完成（已上线，提交人已确认）"},
		{ticket.StatusDeployed, ticket.ConfirmAutoDone, "已完成（已上线，到期自动确认）"},
		{ticket.StatusInProgress, ticket.ConfirmReturned, "处理中（提交人反馈上线后仍有问题）"},
	} {
		if got := ticketStatus(&ticket.Ticket{Status: c.status, ConfirmStatus: c.confirm}); got != c.want {
			t.Errorf("%s/%s = %q, want %q", c.status, c.confirm, got, c.want)
		}
	}
}
