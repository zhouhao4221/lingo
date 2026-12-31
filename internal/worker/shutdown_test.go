package worker

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/zhouhao4221/lingo/internal/notify"
	"github.com/zhouhao4221/lingo/internal/store"
)

// stuckQueue 领取时取消 ctx（取消落在提交途中而提交成功），之后每次释放都等到自己的时限（数据库卡住）。
type stuckQueue struct {
	DeliveryStore
	NotificationStore
	TaskStore
	cancel    func()
	deadlines []time.Time
}

func (q *stuckQueue) ClaimTasks(context.Context, int, time.Duration) ([]store.Task, error) {
	q.cancel()
	return make([]store.Task, 3), nil
}
func (q *stuckQueue) ClaimDeliveries(context.Context, int, time.Duration) ([]store.Delivery, error) {
	q.cancel()
	return make([]store.Delivery, 3), nil
}
func (q *stuckQueue) ClaimNotifications(context.Context, int, time.Duration) ([]store.Notification, error) {
	q.cancel()
	return make([]store.Notification, 3), nil
}
func (q *stuckQueue) release(ctx context.Context) error {
	d, _ := ctx.Deadline()
	q.deadlines = append(q.deadlines, d)
	time.Sleep(5 * time.Millisecond) // 各自计时的话，时限会依次后移
	return ctx.Err()
}
func (q *stuckQueue) ReleaseTask(ctx context.Context, _ store.Task, _ string, _ time.Time) error {
	return q.release(ctx)
}
func (q *stuckQueue) ReleaseDelivery(ctx context.Context, _ store.Delivery, _ string, _ time.Time) error {
	return q.release(ctx)
}
func (q *stuckQueue) ReleaseNotification(ctx context.Context, _ store.Notification, _ string, _ time.Time) error {
	return q.release(ctx)
}

// 退出时释放整批共用一个时限：数据库卡住时最多等 finishTimeout，而不是条数 × finishTimeout。
func TestShutdownReleaseSharesDeadline(t *testing.T) {
	for name, step := range map[string]func(*Worker, context.Context) (int, error){
		"tasks": (*Worker).ProcessTasks, "deliveries": (*Worker).ProcessWebhooks, "notifications": (*Worker).DeliverNotifications,
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			q := &stuckQueue{cancel: cancel}
			w := &Worker{o: Options{Deliveries: q, Notifications: q, Tasks: q, Notify: func(context.Context, notify.Event) error { return nil },
				Now: time.Now, BatchSize: 20, Lease: store.DefaultLease, TaskTimeout: time.Minute}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
			if n, err := step(w, ctx); err != nil || n != 3 {
				t.Fatalf("step = %d %v", n, err)
			}
			if len(q.deadlines) != 3 || q.deadlines[0].IsZero() || !q.deadlines[0].Equal(q.deadlines[1]) || !q.deadlines[0].Equal(q.deadlines[2]) {
				t.Errorf("release deadlines = %v, want one shared deadline", q.deadlines)
			}
		})
	}
}
