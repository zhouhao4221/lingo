package ticket

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zhouhao4221/lingo/internal/auth"
	"github.com/zhouhao4221/lingo/internal/notify"
	"github.com/zhouhao4221/lingo/internal/textutil"
)

type sourceKey struct{}

// WithSource 标记调用入口（api | mcp | go），写入审计记录；未标记时为 go。
func WithSource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, sourceKey{}, source)
}

func sourceOf(ctx context.Context) string {
	if s, ok := ctx.Value(sourceKey{}).(string); ok && s != "" {
		return s
	}
	return "go"
}

// ServiceOptions 是 Service 的配置。
type ServiceOptions struct {
	Store   Store
	Queries QueryStore // 列表与变更流查询；为空时用 Store（若其实现了 QueryStore）
	// AutoForward 返回代码中声明的默认值（lingo.Project.AutoForward），运行时覆盖优先；为空时一律手动确认。
	AutoForward func(projectKey, typ string) bool
	IssueURL    func(repo string, number int64) string
	// Declared 报告项目（repo 为空时）或项目下的仓库是否在当前 Config 中声明；为空时不限。数据库里的项目与仓库
	// 不会因配置删除而停用（见 store.SyncProjects），以此保证只用当前声明的。
	Declared func(projectKey, repo string) bool
	// NeedInfoLabel 是“需补充信息”标签全名；提交人在 need_info 时补充后，由机器人从 Issue 上移除。为空时不移除。
	NeedInfoLabel string
	// RequiredPerspectives 返回项目的必填视角（lingo.Config / Project.RequiredPerspectives）；为空时不检查缺失。
	RequiredPerspectives func(projectKey string) []string
	// AuthorizePerspective 判断调用者能否补充（write）或查看需求工单 t 的视角补充（lingo.Config.AuthorizePerspective）；
	// 返回 ErrNotFound / ErrForbidden 等拒绝。为空时按 Visible 的可见范围。
	AuthorizePerspective func(ctx context.Context, p auth.Principal, t *Ticket, write bool) error
	// Confirm 是提交人确认的规则（待办 #1314）。
	Confirm ConfirmPolicy
	Now     func() time.Time
	// SendWait 是转研发后驳回等待正在发送的补充评论结束的最长时间，默认 5 秒；负数表示不等待（直接返回 ErrConflict）。
	SendWait time.Duration
}

// Service 是工单的提交、后台确认与查询；所有方法在领域层执行访问控制（PRD 3.2.0.6）。
type Service struct {
	o ServiceOptions
}

// NewService 创建 Service。
func NewService(o ServiceOptions) (*Service, error) {
	if o.Store == nil {
		return nil, errors.New("ticket: Store is required")
	}
	if o.AutoForward == nil {
		o.AutoForward = func(string, string) bool { return false }
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.SendWait == 0 {
		o.SendWait = 5 * time.Second
	}
	if o.Queries == nil {
		q, ok := o.Store.(QueryStore)
		if !ok {
			return nil, errors.New("ticket: Queries is required")
		}
		o.Queries = q
	}
	if o.Declared == nil {
		o.Declared = func(string, string) bool { return true }
	}
	return &Service{o: o}, nil
}

// NewTicket 是提交工单的输入。
type NewTicket struct {
	Project     string // 项目 key，必填（根包负责缺省为默认项目）
	Repo        string // "owner/name"，可选，须属于该项目；为空取项目默认仓库
	Type        string
	Title       string // 为空时取正文首行
	Body        string
	Fields      map[string][]string
	Context     map[string]string
	Version     string
	Source      string       // api | mcp | go
	Attachments []Attachment // 接入方附件系统中的附件引用
}

const (
	maxSummaryRunes = 80
	// MaxTitleRunes 是工单标题上限；Gitea Issue 标题上限 255，留出模板标题前缀的余量。
	MaxTitleRunes = 200
)

// Create 提交工单：按项目 + 类型的开关自动转出（submitted，入队建 Issue）或进入待确认（pending_triage）。
func (s *Service) Create(ctx context.Context, p auth.Principal, in NewTicket) (*Ticket, error) {
	switch {
	case !p.Known() || p.ID == "":
		return nil, fmt.Errorf("%w: caller has no user id or role", ErrForbidden)
	case !ValidType(in.Type):
		return nil, fmt.Errorf("%w: type %q", ErrInvalid, in.Type)
	case !p.InProject(in.Project) || !s.o.Declared(in.Project, ""):
		return nil, fmt.Errorf("%w: project %q", ErrNotFound, in.Project)
	}
	persp, ok := NormalizePerspective(p.Perspective)
	if !ok {
		return nil, fmt.Errorf("%w: perspective %q", ErrInvalid, p.Perspective)
	}
	in.Title, in.Body = textutil.ClipEllipsis(strings.TrimSpace(in.Title), MaxTitleRunes), strings.TrimSpace(in.Body)
	if in.Body == "" && !textutil.AnyValue(in.Fields) {
		return nil, fmt.Errorf("%w: content is required", ErrInvalid)
	}
	atts, err := CleanAttachments(in.Attachments)
	if err != nil {
		return nil, err
	}
	titleAuto := in.Title == ""
	if titleAuto {
		in.Title = summarize(in.Body, in.Fields)
	}
	if in.Source == "" {
		in.Source = sourceOf(ctx)
	}
	// 提出人快照（REQ-013）：手机号、邮箱不落库——含联系方式的业务账号存为空（工单不能转出，审计记标志），岗位整项丢弃
	account, accountContact := submitterAccount(p.Account)
	position := StripContact(p.Position)
	var t *Ticket
	err = s.o.Store.InTx(ctx, func(tx Tx) error {
		proj, err := tx.Project(ctx, in.Project)
		if err != nil {
			return err
		}
		t = &Ticket{ProjectID: proj.ID, ProjectKey: proj.Key, Type: in.Type, Title: in.Title, Body: in.Body,
			Fields: in.Fields, Context: in.Context, Version: in.Version, UserID: p.ID, UserName: p.Name, UserEmail: p.Email, UserAccount: account, UserPosition: position, UserRole: p.Role,
			UserPerspective: persp, TitleAuto: titleAuto, Attachments: atts}
		if err := s.setRepo(ctx, tx, t, proj, in.Repo); err != nil {
			return err
		}
		on, ok, err := tx.AutoForward(ctx, proj.ID, in.Type)
		if err != nil {
			return err
		}
		if !ok {
			on = s.o.AutoForward(proj.Key, in.Type)
		}
		if on && t.RepoID == 0 {
			on = false // 项目没有可用仓库：只能等后台人员确认并指定仓库
		}
		_, idErr := IssueSubmitter(t)
		if on && idErr != nil {
			on = false // 缺少可公开的原始提出人（姓名、业务账号）：不能转出，留在待确认由后台答复或驳回
		}
		if on {
			t.Status = StatusSubmitted
		} else {
			now := s.o.Now()
			t.Status, t.TriageSince = StatusPendingTriage, &now
		}
		if err := tx.Insert(ctx, t); err != nil {
			return err
		}
		if err := tx.AddHistory(ctx, History{TicketID: t.ID, ActorID: p.ID, Source: in.Source, Kind: string(notify.TicketCreated),
			Payload: createPayload(t, on, idErr, accountContact)}); err != nil {
			return err
		}
		if err := tx.Emit(ctx, s.event(t, notify.TicketCreated, "", p.ID, "")); err != nil {
			return err
		}
		if !on {
			return tx.Emit(ctx, s.event(t, notify.TriageRequired, "", p.ID, ""))
		}
		if err := enqueueCreate(ctx, tx, t, "", "", nil, time.Time{}); err != nil {
			return err
		}
		return s.emitMissing(ctx, tx, t, p.ID)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// createPayload 是提交审计的内容；提出人不完整时记下原因（不含身份本身）。
func createPayload(t *Ticket, on bool, idErr error, accountContact bool) map[string]any {
	m := map[string]any{"status": string(t.Status), "auto_forward": on}
	if idErr != nil {
		m["submitter_incomplete"] = true
	}
	if accountContact {
		m["submitter_account_contact"] = true // 业务账号是手机号或邮箱：未保存
	}
	return m
}

// submitterAccount 返回可保存的业务账号：含手机号或邮箱（含打码）时不保存，contact 为真。
func submitterAccount(account string) (string, bool) {
	account = strings.TrimSpace(account)
	if HasContact(account) {
		return "", true
	}
	return account, false
}

// refreshSubmitter 补录提出人快照（REQ-013）：升级前提交、或提交时接入方尚未提供业务账号的工单没有业务账号，不能转出。
// 原提交人本人（UserID 相同）之后查看或补充这张工单时，若工单还没有 Issue 且快照中业务账号为空，就用本次 Authenticate
// 的结果补上业务账号、岗位与（为空时的）角色；账号同样经联系方式校验，含手机号或邮箱时不补。只补空值，不覆盖已有快照，
// 记审计 submitter.backfilled（不含身份本身）。失败只影响补录，不影响本次请求，返回原工单。
func (s *Service) refreshSubmitter(ctx context.Context, p auth.Principal, t *Ticket) *Ticket {
	account, contact := submitterAccount(p.Account)
	if t.UserAccount != "" || t.IssueNumber != 0 || p.ID == "" || p.ID != t.UserID || account == "" || contact {
		return t
	}
	var out *Ticket
	err := s.o.Store.InTx(ctx, func(tx Tx) error {
		cur, err := tx.LockByID(ctx, t.ID)
		if err != nil {
			return err
		}
		if cur.UserAccount != "" || cur.IssueNumber != 0 || cur.UserID != p.ID {
			out = cur
			return nil
		}
		position, role := cur.UserPosition, cur.UserRole
		if position == "" {
			position = StripContact(p.Position)
		}
		if role == "" {
			role = p.Role
		}
		if err := tx.SetSubmitter(ctx, cur.ID, account, position, role); err != nil {
			return err
		}
		if err := tx.AddHistory(ctx, History{TicketID: cur.ID, ActorID: p.ID, Source: sourceOf(ctx), Kind: "submitter.backfilled"}); err != nil {
			return err
		}
		cur.UserAccount, cur.UserPosition, cur.UserRole = account, position, role
		out = cur
		return nil
	})
	if err != nil || out == nil {
		return t
	}
	return out
}

// setRepo 按“指定仓库 → 项目默认仓库”确定工单仓库。
func (s *Service) setRepo(ctx context.Context, tx Tx, t *Ticket, proj *Project, repo string) error {
	if repo != "" && !s.o.Declared(proj.Key, repo) {
		return fmt.Errorf("%w: repo %q is not in project %q", ErrInvalid, repo, proj.Key)
	}
	if repo == "" && t.Repo != "" {
		// 已选的仓库须仍声明在该项目下（配置可能已调整），否则退回默认仓库
		if r, err := tx.Repo(ctx, proj.ID, t.Repo); err == nil && s.o.Declared(proj.Key, r.Name) {
			t.RepoID, t.Repo = r.ID, r.Name
			return nil
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		t.RepoID, t.Repo = 0, ""
	}
	if repo != "" {
		r, err := tx.Repo(ctx, proj.ID, repo)
		if errors.Is(err, ErrNotFound) {
			return fmt.Errorf("%w: repo %q is not in project %q", ErrInvalid, repo, proj.Key)
		}
		if err != nil {
			return err
		}
		t.RepoID, t.Repo = r.ID, r.Name
		return nil
	}
	if t.RepoID == 0 && proj.DefaultRepo != nil && s.o.Declared(proj.Key, proj.DefaultRepo.Name) {
		t.RepoID, t.Repo = proj.DefaultRepo.ID, proj.DefaultRepo.Name
	}
	return nil
}

// enqueueCreate 入队建 Issue；attachments 为后台人员勾选转出的附件 ID，nil 表示全部。
func enqueueCreate(ctx context.Context, tx Tx, t *Ticket, forwardedBy, note string, attachments *[]string, retry time.Time) error {
	key := OpCreateIssue + ":ticket:" + strconv.FormatInt(t.ID, 10)
	if !retry.IsZero() {
		key += ":retry:" + strconv.FormatInt(retry.UnixNano(), 10) // 上次建单已放弃，重新入队需要新键
	}
	payload := map[string]any{"forwarded_by": forwardedBy, "note": note}
	if attachments != nil {
		// 记下未勾选的附件（含建单前补充评论的）：之后才补充的附件不受这次勾选限制
		have, err := tx.AttachmentIDs(ctx, t.ID)
		if err != nil {
			return err
		}
		exclude := []string{}
		for _, id := range have {
			if !slices.Contains(*attachments, id) {
				exclude = append(exclude, id)
			}
		}
		payload["exclude_attachment_ids"] = exclude
	}
	return tx.Enqueue(ctx, Task{Key: key, TicketID: t.ID, Op: OpCreateIssue, Payload: payload})
}

// summarize 取正文（或第一个字段值）首个非空行作标题，最长 80 个字符。
func summarize(body string, fields map[string][]string) string {
	src := body
	if src == "" {
		ids := make([]string, 0, len(fields))
		for id := range fields {
			ids = append(ids, id)
		}
		sort.Strings(ids) // map 无序：按字段 ID 排序，标题才稳定
		for _, id := range ids {
			if vs := fields[id]; len(vs) > 0 && strings.TrimSpace(vs[0]) != "" {
				src = vs[0]
				break
			}
		}
	}
	for _, line := range strings.Split(src, "\n") {
		if line = strings.TrimSpace(strings.TrimLeft(line, "#>-* ")); line != "" {
			return textutil.ClipEllipsis(line, maxSummaryRunes)
		}
	}
	return "未命名工单"
}

// ForwardInput 是转出时后台人员可修改的内容；空值表示不修改。
type ForwardInput struct {
	Title string
	Type  string
	Repo  string
	Note  string // 补充说明，写入 Issue
	// Attachments 是要随 Issue 转出的工单附件（截图可能含敏感信息，由后台人员勾选）；nil 表示全部，空切片表示不转出。
	Attachments *[]string // 附件 ID
}

// Forward 把待确认工单转出到 Gitea（reviewer / admin）；建 Issue 失败而变为 abnormal 的工单也可再次转出。
func (s *Service) Forward(ctx context.Context, p auth.Principal, id int64, in ForwardInput) (*Ticket, error) {
	if in.Type != "" && !ValidType(in.Type) {
		return nil, fmt.Errorf("%w: type %q", ErrInvalid, in.Type)
	}
	return s.triage(ctx, p, id, "forward", func(tx Tx, t *Ticket) (string, string, error) {
		retry := time.Time{}
		if t.Status == StatusAbnormal {
			retry = s.o.Now()
		}
		if in.Title = textutil.ClipEllipsis(strings.TrimSpace(in.Title), MaxTitleRunes); in.Title != "" {
			t.Title, t.TitleAuto = in.Title, false
		}
		if in.Type != "" {
			t.Type = in.Type
		}
		proj, err := tx.Project(ctx, t.ProjectKey)
		if err != nil {
			return "", "", err
		}
		if err := s.setRepo(ctx, tx, t, proj, in.Repo); err != nil {
			return "", "", err
		}
		if t.RepoID == 0 {
			return "", "", fmt.Errorf("%w: repo is required (project has no default repo)", ErrInvalid)
		}
		// Issue 首段公开原始提出人：缺姓名或业务账号、机器人提交时不能转出（不以确认人代替）
		if _, err := IssueSubmitter(t); err != nil {
			return "", "", err
		}
		t.Status = StatusSubmitted
		name := p.Name
		if name == "" {
			name = p.ID
		}
		if err := enqueueCreate(ctx, tx, t, name, in.Note, in.Attachments, retry); err != nil {
			return "", "", err
		}
		return "", in.Note, s.emitMissing(ctx, tx, t, p.ID)
	})
}

// Answer 直接答复待确认工单并结束（reviewer / admin），答复对提交人可见。
func (s *Service) Answer(ctx context.Context, p auth.Principal, id int64, answer string) (*Ticket, error) {
	return s.AnswerWith(ctx, p, id, answer, nil)
}

// AnswerWith 同 Answer，另在同一事务内、答复保存后调用 after（如答复时勾选入库知识，REQ-006）；after 返回错误时整体回滚。
func (s *Service) AnswerWith(ctx context.Context, p auth.Principal, id int64, answer string,
	after func(ctx context.Context, tx Tx, t *Ticket, answer string) error) (*Ticket, error) {
	if answer = strings.TrimSpace(answer); answer == "" {
		return nil, fmt.Errorf("%w: answer is required", ErrInvalid)
	}
	return s.triage(ctx, p, id, "answer", func(tx Tx, t *Ticket) (string, string, error) {
		t.Status = StatusAnswered
		if _, err := tx.AddComment(ctx, Comment{TicketID: t.ID, Source: "staff", AuthorID: p.ID, AuthorName: p.Name, Body: answer,
			Public: true, At: s.o.Now()}); err != nil {
			return "", "", err
		}
		if after != nil {
			if err := after(ctx, tx, t, answer); err != nil {
				return "", "", err
			}
		}
		return answer, "", nil // 答复已作为评论保存
	})
}

// Reject 驳回待确认工单（reviewer / admin），必须给出原因，原因对提交人可见。
func (s *Service) Reject(ctx context.Context, p auth.Principal, id int64, reason string) (*Ticket, error) {
	if reason = strings.TrimSpace(reason); reason == "" {
		return nil, fmt.Errorf("%w: reason is required", ErrInvalid)
	}
	return s.triage(ctx, p, id, "reject", func(tx Tx, t *Ticket) (string, string, error) {
		t.Status = StatusRejected
		return reason, reason, nil
	})
}

// Merge 把待确认工单合并到同项目的另一工单（reviewer / admin）。
func (s *Service) Merge(ctx context.Context, p auth.Principal, id, target int64, note string) (*Ticket, error) {
	if target == id || target <= 0 {
		return nil, fmt.Errorf("%w: invalid merge target", ErrInvalid)
	}
	return s.triageWith(ctx, p, id, target, "merge", func(tx Tx, t, dst *Ticket) (string, string, error) {
		// 目标在同一事务中按 ID 顺序加锁：两张工单互相合并时只有一个能成功
		if dst == nil || dst.ProjectID != t.ProjectID {
			return "", "", fmt.Errorf("%w: merge target %d not found in project", ErrInvalid, target)
		}
		if dst.Status == StatusMerged || dst.Status == StatusRejected {
			return "", "", fmt.Errorf("%w: merge target %d is %s", ErrConflict, target, dst.Status)
		}
		t.Status, t.MergedInto = StatusMerged, target
		// 之前合并到本工单的重复工单改为跟随最终目标
		if err := tx.RepointMerged(ctx, t.ID, target); err != nil {
			return "", "", err
		}
		return note, note, nil
	})
}

// triage 是四种后台处理的公共流程：鉴权、锁定待确认工单、执行 apply、留痕（审计 triage.<action>，含备注与合并目标）
// 并发出 ticket.status 与 triage.resolved。apply 返回事件正文 body 与写入审计的备注 note。
func (s *Service) triage(ctx context.Context, p auth.Principal, id int64, action string,
	apply func(tx Tx, t *Ticket) (body, note string, err error)) (*Ticket, error) {
	return s.triageWith(ctx, p, id, 0, action, func(tx Tx, t, _ *Ticket) (string, string, error) { return apply(tx, t) })
}

// triageWith 同 triage，另在同一事务内按 ID 顺序锁定关联工单 other（不存在时传给 apply 的为 nil）。
func (s *Service) triageWith(ctx context.Context, p auth.Principal, id, other int64, action string,
	apply func(tx Tx, t, other *Ticket) (body, note string, err error)) (*Ticket, error) {
	if !p.Staff() {
		return nil, fmt.Errorf("%w: triage requires reviewer or admin", ErrForbidden)
	}
	var t *Ticket
	err := s.o.Store.InTx(ctx, func(tx Tx) error {
		var o *Ticket
		lockOther := func() error {
			if other == 0 {
				return nil
			}
			var err error
			if o, err = tx.LockByID(ctx, other); errors.Is(err, ErrNotFound) {
				o, err = nil, nil
			}
			return err
		}
		if other != 0 && other < id {
			if err := lockOther(); err != nil {
				return err
			}
		}
		var err error
		if t, err = tx.LockByID(ctx, id); err != nil {
			return err
		}
		if other > id {
			if err := lockOther(); err != nil {
				return err
			}
		}
		if !p.InProject(t.ProjectKey) {
			return ErrNotFound
		}
		refwd := action == "forward" && t.Status == StatusAbnormal && t.IssueNumber == 0
		if t.Status != StatusPendingTriage && !refwd {
			return fmt.Errorf("%w: ticket %d is %s, not pending_triage", ErrConflict, id, t.Status)
		}
		prev := t.Status
		body, note, err := apply(tx, t, o)
		if err != nil {
			return err
		}
		t.TriageSince = nil
		if err := tx.Update(ctx, t); err != nil {
			return err
		}
		if err := tx.AddHistory(ctx, History{TicketID: t.ID, ActorID: p.ID, Source: sourceOf(ctx), Kind: "triage." + action,
			Payload: triagePayload(t, prev, note)}); err != nil {
			return err
		}
		if err := tx.Emit(ctx, s.event(t, notify.TicketStatus, prev, p.ID, body)); err != nil {
			return err
		}
		e := s.event(t, notify.TriageResolved, prev, p.ID, "")
		e.Action = action
		return tx.Emit(ctx, e)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// Get 返回调用者可见的工单；不可见与不存在一样返回 ErrNotFound。
func (s *Service) Get(ctx context.Context, p auth.Principal, id int64) (*Ticket, error) {
	t, err := s.o.Store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !Visible(p, t) {
		return nil, ErrNotFound
	}
	return s.refreshSubmitter(ctx, p, t), nil
}

// View 返回调用者可读的工单（Readable，含 external 被放宽可见的同事工单）；不可读与不存在一样返回 ErrNotFound。
// 只用于只读的查看，写操作用 Get。
func (s *Service) View(ctx context.Context, p auth.Principal, id int64) (*Ticket, error) {
	t, err := s.o.Store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !Readable(p, t) {
		return nil, ErrNotFound
	}
	return s.refreshSubmitter(ctx, p, t), nil
}

// Readable 是只读的可见范围：Visible，或 external 查看项目内被放宽可见的提交人（Principal.Peers，REQ-004）的工单。
// 写操作（留言、补附件、补充视角）、附件、事件流与需求视角仍用 Visible。
func Readable(p auth.Principal, t *Ticket) bool {
	if Visible(p, t) {
		return true
	}
	return p.Role == auth.RoleExternal && p.ID != "" && p.Peer(t.UserID) && p.InProject(t.ProjectKey)
}

// Visible 实现 PRD 3.2.0.6 的可见范围：external 只看本人；agent 看项目内已转出的；reviewer / admin 看项目内全部。
func Visible(p auth.Principal, t *Ticket) bool {
	switch p.Role {
	case auth.RoleExternal:
		return p.ID != "" && t.UserID == p.ID && p.InProject(t.ProjectKey)
	case auth.RoleAgent:
		return p.InProject(t.ProjectKey) && t.Status.forwarded()
	case auth.RoleReviewer, auth.RoleAdmin:
		return p.InProject(t.ProjectKey)
	}
	return false
}

// SetAutoForward 写入（on 非空）或删除（on 为空，恢复代码默认值）项目 + 类型的自动转出开关（仅 admin）。
func (s *Service) SetAutoForward(ctx context.Context, p auth.Principal, project, typ string, on *bool) error {
	switch {
	case !p.Admin():
		return fmt.Errorf("%w: auto-forward settings require admin", ErrForbidden)
	case !ValidType(typ):
		return fmt.Errorf("%w: type %q", ErrInvalid, typ)
	case !p.InProject(project):
		return fmt.Errorf("%w: project %q", ErrNotFound, project)
	}
	return s.o.Store.InTx(ctx, func(tx Tx) error {
		proj, err := tx.Project(ctx, project)
		if err != nil {
			return err
		}
		return tx.SetAutoForward(ctx, proj.ID, typ, on, p.ID)
	})
}

// GetMany 一次读取多张工单（不做访问控制，调用方用 Visible 过滤）。
func (s *Service) GetMany(ctx context.Context, ids []int64) ([]*Ticket, error) {
	return s.o.Store.GetMany(ctx, ids)
}

// Draft 读取待建 Issue 的工单（供 worker 使用，不做访问控制）。
func (s *Service) Draft(ctx context.Context, id int64) (*Ticket, error) {
	return s.o.Store.Get(ctx, id)
}

// IssueCreated 记录建好的 Issue：工单 submitted → open。工单已关联 Issue（如 Webhook 先按标记补记）时不覆盖，返回 false。
// commentIDs 是已写进 Issue 正文的补充评论，一并标记为已转出。
func (s *Service) IssueCreated(ctx context.Context, id int64, number int64, via string, commentIDs []int64) (linked bool, err error) {
	err = s.o.Store.InTx(ctx, func(tx Tx) error {
		t, err := tx.LockByID(ctx, id)
		if err != nil {
			return err
		}
		if t.IssueNumber == number {
			// Webhook 已按标记补记了同一个 Issue：正文里的补充评论仍要标记已转出，避免再单独发一遍
			return tx.MarkCommentsForwarded(ctx, t.ID, commentIDs)
		}
		if t.IssueNumber == 0 && t.Status == StatusRejected {
			// 建单途中工单被驳回：Issue 是为本工单建的，补记关联后入队关闭，避免 Gitea 中留下无人跟进的 Issue
			t.IssueNumber = number
			if err := tx.Update(ctx, t); err != nil {
				return err
			}
			if err := tx.MarkCommentsForwarded(ctx, t.ID, commentIDs); err != nil {
				return err
			}
			if err := tx.AddHistory(ctx, History{TicketID: t.ID, Source: "system", Kind: "issue.created",
				Payload: map[string]any{"issue": number, "repo": t.Repo, "via": via, "rejected": true}}); err != nil {
				return err
			}
			return enqueueClose(ctx, tx, t, 1)
		}
		if t.IssueNumber != 0 || t.Status != StatusSubmitted {
			return nil
		}
		t.IssueNumber, t.Status = number, StatusOpen
		if err := tx.Update(ctx, t); err != nil {
			return err
		}
		if err := tx.MarkCommentsForwarded(ctx, t.ID, commentIDs); err != nil {
			return err
		}
		linked = true
		if err := tx.AddHistory(ctx, History{TicketID: t.ID, Source: "system", Kind: "issue.created",
			Payload: map[string]any{"issue": number, "repo": t.Repo, "via": via}}); err != nil {
			return err
		}
		return tx.Emit(ctx, s.event(t, notify.TicketStatus, StatusSubmitted, "", ""))
	})
	return linked, err
}

// IssueFailed 在建 Issue 被放弃（仓库不可写、配置错误等重试无用的情况）时把工单标记为 abnormal 并通知，
// 后台人员据此排查；工单已关联 Issue 或不再待建时不变。
func (s *Service) IssueFailed(ctx context.Context, id int64, reason string) error {
	return s.o.Store.InTx(ctx, func(tx Tx) error {
		t, err := tx.LockByID(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if t.IssueNumber != 0 || t.Status != StatusSubmitted {
			return nil
		}
		t.Status = StatusAbnormal
		if err := tx.Update(ctx, t); err != nil {
			return err
		}
		if err := tx.AddHistory(ctx, History{TicketID: t.ID, Source: "system", Kind: "issue.create_failed",
			Payload: map[string]any{"repo": t.Repo, "reason": reason}}); err != nil {
			return err
		}
		return tx.Emit(ctx, s.event(t, notify.TicketStatus, StatusSubmitted, "", ""))
	})
}

// EventFor 构造工单的对外事件（不含链接），供其他领域（如版本）发事件使用。
func EventFor(t *Ticket, kind notify.Kind, prev Status, actor, body string) notify.Event {
	return notify.Event{Kind: kind, ProjectID: t.ProjectID, ProjectKey: t.ProjectKey, TicketID: t.ID, TicketType: t.Type,
		Title: t.Title, Status: string(t.Status), PrevStatus: string(prev), UserID: t.UserID, ActorID: actor, Body: body}
}

func (s *Service) event(t *Ticket, kind notify.Kind, prev Status, actor, body string) notify.Event {
	e := EventFor(t, kind, prev, actor, body)
	if s.o.IssueURL != nil && t.Repo != "" && t.IssueNumber != 0 {
		e.URL = s.o.IssueURL(t.Repo, t.IssueNumber)
	}
	return e
}

func triagePayload(t *Ticket, prev Status, note string) map[string]any {
	p := map[string]any{"status": string(t.Status), "prev_status": string(prev)}
	if note != "" {
		p["note"] = note
	}
	if t.MergedInto != 0 {
		p["merged_into"] = t.MergedInto
	}
	return p
}
