package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/zhouhao4221/lingo/internal/gitea"
	"github.com/zhouhao4221/lingo/internal/llm"
	"github.com/zhouhao4221/lingo/internal/notify"
	"github.com/zhouhao4221/lingo/internal/store"
	"github.com/zhouhao4221/lingo/internal/ticket"
	"github.com/zhouhao4221/lingo/internal/webhook"
)

// DeliveryStore 是待处理 Webhook 投递的队列，由 store.Store 实现。
type DeliveryStore interface {
	ClaimDeliveries(ctx context.Context, limit int, lease time.Duration) ([]store.Delivery, error)
	CompleteDelivery(ctx context.Context, d store.Delivery) error
	RetryDelivery(ctx context.Context, d store.Delivery, reason string, retryAt time.Time) error
	ReleaseDelivery(ctx context.Context, d store.Delivery, reason string, retryAt time.Time) error
	AbandonDelivery(ctx context.Context, d store.Delivery, reason string) error
}

// NotificationStore 是待投递通知的队列，由 store.Store 实现。
type NotificationStore interface {
	ClaimNotifications(ctx context.Context, limit int, lease time.Duration) ([]store.Notification, error)
	CompleteNotification(ctx context.Context, n store.Notification) error
	RetryNotification(ctx context.Context, n store.Notification, reason string, retryAt time.Time) error
	ReleaseNotification(ctx context.Context, n store.Notification, reason string, retryAt time.Time) error
	FailNotification(ctx context.Context, n store.Notification, reason string) error
}

// IssueReader 读取 Issue 当前状态，由 gitea.Client 实现。
type IssueReader interface {
	GetIssue(ctx context.Context, owner, repo string, index int64) (*gitea.Issue, error)
}

// Tickets 把 Gitea 变化同步到工单，由 ticket.Sync 实现。
type Tickets interface {
	Tracks(ctx context.Context, repo string, number int64) (bool, error)
	ApplyIssue(ctx context.Context, u ticket.IssueUpdate) error
	ApplyComment(ctx context.Context, u ticket.CommentUpdate) error
	ResyncComment(ctx context.Context, u ticket.CommentUpdate) (ticket.CommentResult, error)
	ApplyPull(ctx context.Context, u ticket.PullUpdate) error
}

// Options 是 Worker 配置。
type Options struct {
	Deliveries DeliveryStore // 必填
	Gitea      IssueReader   // 必填
	Tickets    Tickets       // 必填
	// BotLogin 返回机器人账号 login，未就绪时返回空串（依赖它判定的投递会推迟处理）。
	BotLogin func() string
	// WaitBotLogin 非空时，任务或投递依赖机器人账号而 BotLogin 为空，就用它等待进行中的获取结束（须有时限、随 ctx 取消返回），
	// 仍未知时返回空串；为空时不等待，直接推迟。
	WaitBotLogin func(ctx context.Context) string
	ReplyMode    webhook.ReplyMode

	// Notifications 与 Notify 同时非空时运行通知投递循环。
	Notifications NotificationStore
	Notify        func(ctx context.Context, e notify.Event) error

	// Tasks、Issues、Drafts 同时非空时运行 Gitea 写操作循环（建 Issue 等）。
	Tasks      TaskStore
	Issues     IssueWriter
	Drafts     Drafts
	Forwarding Forwarding
	// Drafter 非空时建 Issue 前用轻量模型整理工单内容（失败时按原内容建单）。
	Drafter Drafter
	// DrafterFor 非空时每次整理前调用，取当前的整理模型（运行时可更换模型），返回 nil 表示按原内容建单；优先于 Drafter。
	DrafterFor func() Drafter
	// Ready 非空且返回假时（Gitea 尚未配置），不领取 Webhook 投递与 Gitea 任务、不对账：不计失败，配置好后下一次轮询恢复。
	Ready func() bool
	Usage UsageRecorder // 模型调用用量；为空时只写日志
	// FetchAttachment 非空时读取附件内容上传为 Gitea 附件；为空时只把附件地址写进 Issue。
	FetchAttachment func(ctx context.Context, a ticket.Attachment) (io.ReadCloser, error)
	Repos           func(repo string) RepoConfig // 仓库建单配置；为空时不指派
	LabelPrefix     string                       // 默认 "lingo"

	// Releases 非空时处理 Release、tag、提交状态与 Actions 运行事件；Repos 提供各仓库的上线信号配置。
	Releases Releases
	Git      GitReader // Releases 非空时必填

	// Reconcile 配置定时对账（Interval > 0 时运行）。
	Reconcile ReconcileOptions

	// Reminder 非空且 RemindEvery > 0 时每分钟检查待确认超时（triage.overdue）。
	Reminder       Reminder
	RemindEvery    time.Duration
	RemindProjects []string // 只提醒这些项目（当前声明的项目）
	// Confirmer 非空时每分钟处理待提交人确认的到期提醒与自动确认（范围同 RemindProjects）。
	Confirmer Confirmer

	Logger       *slog.Logger
	PollInterval time.Duration // 队列为空时的轮询间隔，默认 1 秒
	BatchSize    int           // 每次领取条数，默认 20
	MaxAttempts  int           // 单条最多失败次数（推迟与释放不计），达到后放弃，默认 10
	Lease        time.Duration // 领取租约，默认 store.DefaultLease
	// TaskTimeout 是单条投递或通知的处理时限，默认 1 分钟，最长 Lease 的一半。一批条目共用一个租约，
	// 剩余租约不足以再处理一条时，其余条目释放回队列，避免租约过期后被其他实例重复处理。
	TaskTimeout time.Duration
	Now         func() time.Time
}

// Drafter 整理待建 Issue 的工单内容，由 llm.Drafter 实现。
type Drafter interface {
	DraftIssue(ctx context.Context, in llm.DraftInput) (*llm.Draft, llm.Usage, error)
}

// UsageRecorder 记录模型调用用量，由 store.Store 实现。
type UsageRecorder interface {
	RecordLLMUsage(ctx context.Context, u store.LLMUsage) error
}

// Reminder 发出待确认超时提醒，由 ticket.Service 实现。
type Reminder interface {
	RemindOverdue(ctx context.Context, projects []string, every time.Duration, limit int) (int, error)
}

// Confirmer 处理待提交人确认的到期提醒与自动确认，由 ticket.Service 实现。
type Confirmer interface {
	ProcessConfirmations(ctx context.Context, projects []string, limit int) (int, error)
}

// reconcileStartDelay 是 Run 启动后首次对账前的等待。
const reconcileStartDelay = 30 * time.Second

// remindInterval 是检查待确认超时（后台确认与提交人确认）的间隔。
const remindInterval = time.Minute

// Worker 消费 Webhook 投递与通知 outbox；多实例运行安全（领取用 SKIP LOCKED + 租约）。
type Worker struct {
	o      Options
	log    *slog.Logger
	labels labelCache
	drafts draftCache
}

// New 校验配置并创建 Worker。
func New(o Options) (*Worker, error) {
	switch {
	case o.Deliveries == nil:
		return nil, errors.New("worker: Deliveries is required")
	case o.Gitea == nil:
		return nil, errors.New("worker: Gitea is required")
	case o.Tickets == nil:
		return nil, errors.New("worker: Tickets is required")
	}
	if o.BotLogin == nil {
		o.BotLogin = func() string { return "" }
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.PollInterval <= 0 {
		o.PollInterval = time.Second
	}
	if o.BatchSize <= 0 {
		o.BatchSize = 20
	}
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = 10
	}
	if o.Lease <= 0 {
		o.Lease = store.DefaultLease
	}
	if o.TaskTimeout <= 0 {
		o.TaskTimeout = time.Minute
	}
	o.TaskTimeout = min(o.TaskTimeout, o.Lease/2)
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Repos == nil {
		o.Repos = func(string) RepoConfig { return RepoConfig{} }
	}
	if o.LabelPrefix == "" {
		o.LabelPrefix = "lingo"
	}
	if o.Releases != nil && o.Git == nil {
		return nil, errors.New("worker: Git is required with Releases")
	}
	if o.Tasks != nil && (o.Issues == nil || o.Drafts == nil || o.Forwarding == nil) {
		return nil, errors.New("worker: Issues, Drafts and Forwarding are required with Tasks")
	}
	return &Worker{o: o, log: o.Logger.With("component", "lingo.worker")}, nil
}

// ready 报告 Gitea 是否已配置（未设置 Ready 时视为已配置）。
func (w *Worker) ready() bool { return w.o.Ready == nil || w.o.Ready() }

// Run 运行各处理循环直到 ctx 取消；取消后处理完在途的一条再返回，已领取未开始的条目立即释放。
func (w *Worker) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	loop := func(name string, step func(context.Context) (int, error)) {
		defer wg.Done()
		for {
			n, err := step(ctx)
			if err != nil && (ctx.Err() == nil || errors.Is(err, store.ErrClaimStranded)) {
				w.log.Error("worker loop failed", "loop", name, "err", err)
			}
			if n > 0 && err == nil {
				continue // 队列可能还有积压，立即领取下一批
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(w.o.PollInterval):
			}
		}
	}
	wg.Add(1)
	go loop("webhook", w.ProcessWebhooks)
	if w.o.Notifications != nil && w.o.Notify != nil {
		wg.Add(1)
		go loop("notify", w.DeliverNotifications)
	}
	if w.o.Tasks != nil {
		wg.Add(1)
		go loop("gitea", w.ProcessTasks)
	}
	if ro := w.o.Reconcile; ro.Interval > 0 && ro.Gitea != nil && ro.Cursors != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// 启动后稍等再对账：机器人账号获取、积压的 Webhook 投递先处理
			select {
			case <-ctx.Done():
				return
			case <-time.After(min(ro.Interval, reconcileStartDelay)):
			}
			t := time.NewTicker(ro.Interval)
			defer t.Stop()
			for {
				if err := w.Reconcile(ctx); err != nil && ctx.Err() == nil {
					w.log.Warn("reconcile run incomplete", "err", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}()
	}
	// periodic 每 remindInterval 执行一次 step，一次处理满 limit 条时立即继续
	periodic := func(name string, step func(limit int) (int, error)) {
		defer wg.Done()
		t := time.NewTicker(remindInterval)
		defer t.Stop()
		limit := min(w.o.BatchSize, ticket.MaxLimit)
		for {
			for {
				n, err := step(limit)
				if err != nil && ctx.Err() == nil {
					w.log.Error("worker loop failed", "loop", name, "err", err)
				}
				if err != nil || n < limit {
					break
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}
	if w.o.Reminder != nil && w.o.RemindEvery > 0 {
		wg.Add(1)
		go periodic("remind", func(limit int) (int, error) {
			return w.o.Reminder.RemindOverdue(ctx, w.o.RemindProjects, w.o.RemindEvery, limit)
		})
	}
	if w.o.Confirmer != nil {
		wg.Add(1)
		go periodic("confirm", func(limit int) (int, error) {
			return w.o.Confirmer.ProcessConfirmations(ctx, w.o.RemindProjects, limit)
		})
	}
	wg.Wait()
	return nil
}

// backoff 是第 attempts 次失败后的重试间隔：10 秒起翻倍，最长 1 小时。
func backoff(attempts int) time.Duration {
	d := 10 * time.Second
	for i := 1; i < attempts && d < time.Hour; i++ {
		d *= 2
	}
	return min(d, time.Hour)
}

// permanentError 表示重试也不会成功的错误，直接放弃。
type permanentError struct{ err error }

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

func permanent(err error) error { return &permanentError{err: err} }

// unconfiguredRetry 是 Gitea 未配置时推迟的时长。
const unconfiguredRetry = 30 * time.Second

// deferUnconfigured 把"Gitea 未配置"（处理中途连接被清空）转为推迟：不计失败、不放弃，配置好后重新处理。
func deferUnconfigured(now time.Time, err error) error {
	if errors.Is(err, gitea.ErrNotConfigured) {
		return &ticket.DeferError{Until: now.Add(unconfiguredRetry), Reason: "gitea not configured"}
	}
	return err
}

// ResetLabels 丢弃标签缓存（Gitea 连接更换后调用：标签 ID 属于原实例）。
func (w *Worker) ResetLabels() { w.labels.reset() }

// finishTimeout 是写回处理结果的时限，与任务本身的时限分开，任务耗尽时限后结果仍能保存。
const finishTimeout = 10 * time.Second

// taskContext 让单条任务在 ctx 取消后仍能处理完（优雅退出），但不超过 TaskTimeout。
func (w *Worker) taskContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), w.o.TaskTimeout)
}

// parentCtxKey 在任务 context 中携带可取消的上层 context：退出时停止等待机器人账号与整理工单，不拖住退出。
type parentCtxKey struct{}

// botLogin 返回机器人账号；首次获取还在进行时等它结束（见 Options.WaitBotLogin），仍未知时返回推迟错误，退出中则立即释放。
func (w *Worker) botLogin(ctx context.Context) (string, error) {
	bot := w.o.BotLogin()
	if bot != "" {
		return bot, nil
	}
	parent, _ := ctx.Value(parentCtxKey{}).(context.Context)
	if w.o.WaitBotLogin != nil {
		wctx, cancel := context.WithCancel(ctx)
		defer cancel()
		if parent != nil {
			defer context.AfterFunc(parent, cancel)()
		}
		if bot = w.o.WaitBotLogin(wctx); bot != "" {
			return bot, nil
		}
	}
	if parent != nil && parent.Err() != nil {
		return "", &ticket.DeferError{Until: w.o.Now(), Reason: "worker shutting down"}
	}
	return "", &ticket.DeferError{Until: w.o.Now().Add(botRetry), Reason: "bot login not yet known"}
}

// finishContext 用于写回处理结果：不受 ctx 取消与任务超时影响。
func finishContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
}

// batchRelease 提供退出时释放一批未开始条目的 context：整批共用一个 finishTimeout，数据库卡住时关停不随条数变长。
type batchRelease struct {
	parent context.Context
	ctx    context.Context
	stop   context.CancelFunc
}

func releaseContext(ctx context.Context) *batchRelease { return &batchRelease{parent: ctx} }

// shutdown 返回整批共用的 context，从第一次调用起计时。
func (b *batchRelease) shutdown() context.Context {
	if b.ctx == nil {
		b.ctx, b.stop = finishContext(b.parent)
	}
	return b.ctx
}

func (b *batchRelease) cancel() {
	if b.stop != nil {
		b.stop()
	}
}

// batchBudget 返回一批条目在租约内还能开始处理新条目的截止时间；每批的第一条总会处理。
func (w *Worker) batchBudget(claimed time.Time) time.Time {
	return claimed.Add(w.o.Lease - w.o.TaskTimeout - finishTimeout)
}
