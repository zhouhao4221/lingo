package ticket

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zhouhao4221/lingo/internal/auth"
	"github.com/zhouhao4221/lingo/internal/notify"
)

// Scope 是查询的项目范围。store 的列表查询一律带 Scope，没有不带范围的版本（PRD 3.2.0.6）。
type Scope struct {
	All      bool     // 不限项目
	Projects []string // All 为假时只含这些项目
}

func scopeOf(p auth.Principal) Scope {
	if len(p.Projects) == 0 {
		return Scope{All: true}
	}
	return Scope{Projects: p.Projects}
}

// projectScope 返回调用者范围收窄到项目 key（为空不收窄）后的范围；key 不在范围内时 ok=false。
func projectScope(p auth.Principal, key string) (Scope, bool) {
	switch {
	case key == "":
		return scopeOf(p), true
	case !p.InProject(key):
		return Scope{}, false
	}
	return Scope{Projects: []string{key}}, true
}

// DefaultLimit / MaxLimit 是列表查询的默认与最大条数。
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// Limit 把请求的条数规范到 [1, MaxLimit]，≤0 时取 def。
func Limit(n, def int) int { return limitOf(n, def) }

func limitOf(n, def int) int {
	switch {
	case n <= 0:
		return def
	case n > MaxLimit:
		return MaxLimit
	}
	return n
}

// TriageQuery 是待确认列表的条件。
type TriageQuery struct {
	Scope         Scope
	Type          string
	PendingBefore time.Time // 非零时只返回在此之前进入待确认的
	AfterID       int64     // 游标：按 ID 升序
	Limit         int
}

// TriageCount 是单个项目的待确认统计。
type TriageCount struct {
	ProjectKey string
	Pending    int
	Overdue    int
}

// MineQuery 是提交人本人工单列表的条件。
type MineQuery struct {
	UserID   string
	Status   string
	BeforeID int64 // 游标：按 ID 降序（新的在前）
	Limit    int
}

// VisibleQuery 是可见工单列表的条件：本人提交的，加上 external 被放宽可见的提交人的（REQ-004）。
type VisibleQuery struct {
	Scope    Scope
	UserIDs  []string // 由 Service.ListVisible 填写
	Status   string
	BeforeID int64 // 游标：按 ID 降序（新的在前）
	Limit    int
}

// EventQuery 是变更流的条件。
type EventQuery struct {
	AfterID       int64
	Limit         int
	Scope         Scope
	UserID        string // 非空时只返回该提交人的工单事件
	ExcludeTriage bool   // 不返回 triage.* 事件
	ForwardedOnly bool   // 只返回已转出工单的事件
}

// 检索时间字段（SearchQuery.TimeField）。
const (
	TimeCreated   = "created"
	TimeUpdated   = "updated"
	TimeForwarded = "forwarded" // 转出时间：后台确认转出的时间，自动转出的为提交时间
)

// 检索排序（SearchQuery.Order）。
const (
	// OrderIDDesc 是默认排序：ID 降序（新的在前），游标为 BeforeID。
	OrderIDDesc = ""
	// OrderTriageAsc 按实际进入待确认（pending_triage）的时间 triage_since 正序、同一时间按 ID 正序（REQ-010 增补，待办 #789）；
	// 只含当前待确认的工单，游标为 AfterTriage + AfterID（见 TriageCursor）。
	OrderTriageAsc = "triage_since"
)

// SearchQuery 是工单检索的条件，供知识问答按自然语言条件查找工单。范围（Scope、UserID、ForwardedOnly）由
// Service.Search 按调用者角色填写，调用方传入的值会被覆盖。
type SearchQuery struct {
	Scope         Scope
	UserID        string   // 非空时只含该提交人的工单
	UserIDs       []string // 非空时只含这些提交人的工单（external 本人 + 被放宽可见的，REQ-004）
	ForwardedOnly bool     // 只含已转出的工单（agent）
	IDs           []int64
	IssueNumber   int64 // 主 Issue 编号（与 Repo 一起使用时更精确）
	Repo          string
	Type          string
	Statuses      []string
	Keywords      []string  // 各关键词须同时命中，每个匹配标题或正文（不区分大小写）
	TimeField     string    // TimeCreated | TimeUpdated | TimeForwarded；为空时按 TimeCreated
	From, To      time.Time // 零值不限；To 不含
	BeforeID      int64     // 游标：按 ID 降序
	// SubmitterName 非空时只含提交人姓名（Ticket.UserName 快照）包含该文本的工单（不区分大小写）。
	SubmitterName string
	Order         string // OrderIDDesc | OrderTriageAsc
	// AfterTriage / AfterID 是 OrderTriageAsc 的游标：只含 (triage_since, id) 大于它的；AfterID 为 0 表示首页。
	AfterTriage time.Time
	AfterID     int64
	// Offset 非空时按偏移翻页：跳过排在前面的 *Offset 张（须 >= 0，由 List 校验），不能与任何游标同用。
	Offset *int
	Limit  int
}

// StatRow 是工单统计的一行。
type StatRow struct {
	ProjectKey string
	Type       string
	Status     string
	Count      int
}

// QueryStore 是只读查询，由 internal/store 实现。
type QueryStore interface {
	ListTriage(ctx context.Context, q TriageQuery) ([]*Ticket, error)
	TriageCounts(ctx context.Context, s Scope, overdueBefore time.Time) ([]TriageCount, error)
	ListMine(ctx context.Context, q MineQuery) ([]*Ticket, error)
	ListVisible(ctx context.Context, q VisibleQuery) ([]*Ticket, error)
	// Search 按条件检索工单（新的在前）。
	Search(ctx context.Context, q SearchQuery) ([]*Ticket, error)
	// Stats 按项目、类型、状态统计符合条件的工单数（忽略 BeforeID、Offset 与 Limit）。
	Stats(ctx context.Context, q SearchQuery) ([]StatRow, error)
	Events(ctx context.Context, q EventQuery) ([]notify.Event, error)
	Comments(ctx context.Context, ticketID int64, publicOnly bool) ([]Comment, error)
	// Perspectives 返回工单的视角补充（不含首段），按时间升序。
	Perspectives(ctx context.Context, ticketID int64) ([]Perspective, error)
	AutoForwardOverrides(ctx context.Context, keys []string) (map[string]map[string]bool, error)
	// TicketAttachments 返回工单的附件（不含内容）；publicOnly 时排除随内部评论上传的，forwardedOnly 时只含已上传到 Gitea 的。
	TicketAttachments(ctx context.Context, ticketID int64, publicOnly, forwardedOnly bool) ([]Attachment, error)
}

// ListTriage 列出调用者项目范围内的待确认工单（reviewer / admin），按进入待确认的先后（ID 升序）。
func (s *Service) ListTriage(ctx context.Context, p auth.Principal, project string, q TriageQuery) ([]*Ticket, error) {
	if !p.Staff() {
		return nil, fmt.Errorf("%w: triage requires reviewer or admin", ErrForbidden)
	}
	if q.Type != "" && !ValidType(q.Type) {
		return nil, fmt.Errorf("%w: type %q", ErrInvalid, q.Type)
	}
	sc, ok := projectScope(p, project)
	if !ok {
		return nil, nil
	}
	q.Scope, q.Limit = sc, limitOf(q.Limit, DefaultLimit)
	return s.queries().ListTriage(ctx, q)
}

// TriageSummary 返回调用者项目范围内各项目的待确认数与超过 overdueAfter 的数量（reviewer / admin）。
func (s *Service) TriageSummary(ctx context.Context, p auth.Principal, overdueAfter time.Duration) ([]TriageCount, error) {
	if !p.Staff() {
		return nil, fmt.Errorf("%w: triage requires reviewer or admin", ErrForbidden)
	}
	return s.queries().TriageCounts(ctx, scopeOf(p), s.o.Now().Add(-overdueAfter))
}

// ListMine 返回调用者本人提交的工单（新的在前）。
func (s *Service) ListMine(ctx context.Context, p auth.Principal, q MineQuery) ([]*Ticket, error) {
	if !p.Known() || p.ID == "" {
		return nil, fmt.Errorf("%w: caller has no user id or role", ErrForbidden)
	}
	if q.Status != "" && !validStatus(Status(q.Status)) {
		return nil, fmt.Errorf("%w: status %q", ErrInvalid, q.Status)
	}
	q.UserID, q.Limit = p.ID, limitOf(q.Limit, DefaultLimit)
	return s.queries().ListMine(ctx, q)
}

// ListVisible 返回调用者本人提交的工单，external 另含被放宽可见的提交人（Principal.Peers）在其项目内的工单
// （新的在前）；project 非空时只含该项目，不在范围内时为空。
func (s *Service) ListVisible(ctx context.Context, p auth.Principal, project string, q VisibleQuery) ([]*Ticket, error) {
	if !p.Known() || p.ID == "" {
		return nil, fmt.Errorf("%w: caller has no user id or role", ErrForbidden)
	}
	if q.Status != "" && !validStatus(Status(q.Status)) {
		return nil, fmt.Errorf("%w: status %q", ErrInvalid, q.Status)
	}
	q.UserIDs = []string{p.ID}
	if p.Role == auth.RoleExternal {
		q.UserIDs = append(q.UserIDs, p.Peers...)
	}
	sc, ok := projectScope(p, project)
	if !ok {
		return nil, nil
	}
	q.Scope, q.Limit = sc, limitOf(q.Limit, DefaultLimit)
	return s.queries().ListVisible(ctx, q)
}

// Search 在调用者可读的工单中按条件检索（新的在前），可见范围与 Readable 一致：external 含本人的与被放宽可见的
// 提交人的，agent 只含已转出的，reviewer / admin 为项目范围内全部；mine 为真时只含调用者本人提交的。project 不在范围内时为空。
func (s *Service) Search(ctx context.Context, p auth.Principal, project string, mine bool, q SearchQuery) ([]*Ticket, error) {
	q, ok, err := s.searchScope(p, project, mine, q)
	if err != nil || !ok {
		return nil, err
	}
	q.Limit = limitOf(q.Limit, DefaultLimit)
	return s.queries().Search(ctx, q)
}

// Stats 按项目、类型、状态统计调用者可见、符合条件的工单数，可见范围同 Search。
func (s *Service) Stats(ctx context.Context, p auth.Principal, project string, mine bool, q SearchQuery) ([]StatRow, error) {
	q, ok, err := s.searchScope(p, project, mine, q)
	if err != nil || !ok {
		return nil, err
	}
	return s.queries().Stats(ctx, q)
}

// 管理列表（List）的关键词与提交人姓名上限。
const (
	MaxListKeywords     = 10
	MaxListKeywordRunes = 100
	MaxListNameRunes    = 100
)

// TriageCursor 返回 OrderTriageAsc 排序下排在 t 之后的游标（不透明字符串）；t 不是待确认工单时返回空。
func TriageCursor(t *Ticket) string {
	if t == nil || t.TriageSince == nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(t.TriageSince.UnixMicro(), 10) + ":" + strconv.FormatInt(t.ID, 10)))
}

// 游标时间的合法范围（0001-01-01 至 9999-12-31，UTC），超出即视为伪造或损坏的游标。
var (
	minCursorTime = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	maxCursorTime = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
)

// ParseTriageCursor 解析 TriageCursor 的结果；格式不对或时间超出 0001–9999 年时返回 ErrInvalid。
func ParseTriageCursor(s string) (time.Time, int64, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err == nil {
		if a, b, ok := strings.Cut(string(raw), ":"); ok {
			us, err1 := strconv.ParseInt(a, 10, 64)
			id, err2 := strconv.ParseInt(b, 10, 64)
			if err1 == nil && err2 == nil && id > 0 && us >= minCursorTime.UnixMicro() && us < maxCursorTime.UnixMicro() {
				return time.UnixMicro(us), id, nil
			}
		}
	}
	return time.Time{}, 0, fmt.Errorf("%w: cursor %q", ErrInvalid, s)
}

// List 返回调用者可读、符合条件的一页工单（新的在前）与符合条件的总数（忽略游标、Offset 与 Limit），供接入方的反馈管理列表
// 使用（REQ-010）。可见范围与 Search 完全一致（同一个 searchScope）：external 为本人的（mine 为假且 Principal.Peers 非空时
// 另含被放宽可见的提交人的），agent 只含已转出的（mine 为真时为空），reviewer / admin 为项目范围内全部（mine 为真时只含本人
// 提交的）；project 不在范围内时为空。hasMore 报告本页之后是否还有下一页。
//
// q.Order 为 OrderTriageAsc 时只含当前待确认的工单，按 triage_since、ID 正序，游标为 AfterTriage / AfterID（BeforeID 须为 0）；
// 默认排序下 AfterID 须为 0。q.SubmitterName 按提交人姓名子串匹配（最多 MaxListNameRunes 字）。
//
// q.Offset 非空（含指向 0）时按偏移翻页，两种排序都可用，不能与 BeforeID、AfterTriage / AfterID 同用，负数返回 ErrInvalid；
// 越界时 ts 为空、total 仍为总数。
func (s *Service) List(ctx context.Context, p auth.Principal, project string, mine bool, q SearchQuery) (ts []*Ticket, total int, hasMore bool, err error) {
	switch q.Order {
	case OrderIDDesc:
		if q.AfterID != 0 || !q.AfterTriage.IsZero() {
			return nil, 0, false, fmt.Errorf("%w: cursor requires sort %s", ErrInvalid, OrderTriageAsc)
		}
	case OrderTriageAsc:
		if q.BeforeID != 0 {
			return nil, 0, false, fmt.Errorf("%w: before cannot be used with sort %s", ErrInvalid, OrderTriageAsc)
		}
	default:
		return nil, 0, false, fmt.Errorf("%w: sort %q", ErrInvalid, q.Order)
	}
	if q.Offset != nil {
		if *q.Offset < 0 {
			return nil, 0, false, fmt.Errorf("%w: offset must not be negative", ErrInvalid)
		}
		if q.BeforeID != 0 || q.AfterID != 0 || !q.AfterTriage.IsZero() {
			return nil, 0, false, fmt.Errorf("%w: offset cannot be used with a cursor", ErrInvalid)
		}
	}
	if utf8.RuneCountInString(q.SubmitterName) > MaxListNameRunes {
		return nil, 0, false, fmt.Errorf("%w: submitter name longer than %d characters", ErrInvalid, MaxListNameRunes)
	}
	if len(q.Keywords) > MaxListKeywords {
		return nil, 0, false, fmt.Errorf("%w: at most %d keywords", ErrInvalid, MaxListKeywords)
	}
	for _, k := range q.Keywords {
		if utf8.RuneCountInString(k) > MaxListKeywordRunes {
			return nil, 0, false, fmt.Errorf("%w: keyword longer than %d characters", ErrInvalid, MaxListKeywordRunes)
		}
	}
	if len(q.Statuses) > 1 { // 去重：先校验再去重，遇到非法值立即返回，uniq 最多为合法状态数（13 个），整体 O(n)
		uniq := make([]string, 0, min(len(q.Statuses), 16))
		for _, st := range q.Statuses {
			if !validStatus(Status(st)) {
				return nil, 0, false, fmt.Errorf("%w: status %q", ErrInvalid, st)
			}
			if !slices.Contains(uniq, st) {
				uniq = append(uniq, st)
			}
		}
		q.Statuses = uniq
	}
	q, ok, err := s.searchScope(p, project, mine, q)
	if err != nil || !ok {
		return nil, 0, false, err
	}
	rows, err := s.queries().Stats(ctx, q)
	if err != nil {
		return nil, 0, false, err
	}
	for _, r := range rows {
		total += r.Count
	}
	if total == 0 {
		return nil, 0, false, nil
	}
	if q.Offset != nil && *q.Offset >= total { // 越界：不必再查
		return nil, total, false, nil
	}
	n := limitOf(q.Limit, DefaultLimit)
	q.Limit = n + 1 // 多取一条判断是否还有下一页
	if ts, err = s.queries().Search(ctx, q); err != nil {
		return nil, 0, false, err
	}
	if len(ts) > n {
		ts, hasMore = ts[:n], true
	}
	return ts, total, hasMore, nil
}

func (s *Service) searchScope(p auth.Principal, project string, mine bool, q SearchQuery) (SearchQuery, bool, error) {
	if q.Type != "" && !ValidType(q.Type) {
		return q, false, fmt.Errorf("%w: type %q", ErrInvalid, q.Type)
	}
	for _, st := range q.Statuses {
		if !validStatus(Status(st)) {
			return q, false, fmt.Errorf("%w: status %q", ErrInvalid, st)
		}
	}
	switch q.TimeField {
	case "", TimeCreated, TimeUpdated, TimeForwarded:
	default:
		return q, false, fmt.Errorf("%w: time field %q", ErrInvalid, q.TimeField)
	}
	q.UserID, q.UserIDs, q.ForwardedOnly = "", nil, false
	switch p.Role {
	case auth.RoleExternal:
		if p.ID == "" {
			return q, false, fmt.Errorf("%w: caller has no user id", ErrForbidden)
		}
		q.UserID = p.ID
		if !mine && len(p.Peers) > 0 {
			q.UserID, q.UserIDs = "", append([]string{p.ID}, p.Peers...)
		}
	case auth.RoleAgent:
		q.ForwardedOnly = true
		if mine { // agent 不提交工单
			return q, false, nil
		}
	case auth.RoleReviewer, auth.RoleAdmin:
		if mine {
			if p.ID == "" {
				return q, false, nil
			}
			q.UserID = p.ID
		}
	default:
		return q, false, fmt.Errorf("%w: unknown role", ErrForbidden)
	}
	sc, ok := projectScope(p, project)
	q.Scope = sc
	return q, ok, nil
}

// ListEvents 返回调用者可见的、ID 大于 afterID 的事件（升序）：external 只看本人工单的非 triage 事件；
// agent 看项目内已转出工单的非 triage 事件；reviewer / admin 看项目内全部。
func (s *Service) ListEvents(ctx context.Context, p auth.Principal, afterID int64, limit int) ([]notify.Event, error) {
	q := EventQuery{AfterID: afterID, Limit: limitOf(limit, 100), Scope: scopeOf(p)}
	switch p.Role {
	case auth.RoleExternal:
		if p.ID == "" {
			return nil, fmt.Errorf("%w: caller has no user id", ErrForbidden)
		}
		q.UserID, q.ExcludeTriage = p.ID, true
	case auth.RoleAgent:
		q.ExcludeTriage, q.ForwardedOnly = true, true
	case auth.RoleReviewer, auth.RoleAdmin:
	default:
		return nil, fmt.Errorf("%w: unknown role", ErrForbidden)
	}
	return s.queries().Events(ctx, q)
}

// Comments 返回工单评论：external 只看对外评论（被放宽可见的同事工单同样只读对外评论），其他可见该工单的角色看全部
// （含研发内部讨论）。
func (s *Service) Comments(ctx context.Context, p auth.Principal, id int64) ([]Comment, error) {
	if _, err := s.View(ctx, p, id); err != nil {
		return nil, err
	}
	return s.queries().Comments(ctx, id, p.Role == auth.RoleExternal)
}

// ModelComments 返回 cs 中可作为模型输入的评论（Comment.Model，REQ-012），顺序不变。
func ModelComments(cs []Comment) []Comment {
	out := make([]Comment, 0, len(cs))
	for _, c := range cs {
		if c.Model {
			out = append(out, c)
		}
	}
	return out
}

// Detail 返回工单、评论与附件（一次鉴权），可见范围同 Comments；附件只对 Visible 的调用者返回（被放宽可见的同事
// 看不到附件：截图可能含敏感信息）。
func (s *Service) Detail(ctx context.Context, p auth.Principal, id int64) (*Ticket, []Comment, []Attachment, error) {
	t, err := s.View(ctx, p, id)
	if err != nil {
		return nil, nil, nil, err
	}
	ext := p.Role == auth.RoleExternal
	cs, err := s.queries().Comments(ctx, id, ext)
	if err != nil {
		return nil, nil, nil, err
	}
	if !Visible(p, t) {
		return t, cs, nil, nil
	}
	// agent 只看已转出到 Gitea 的附件：后台人员没勾选的截图可能含敏感信息（附件地址本身的访问控制由接入方负责）
	as, err := s.queries().TicketAttachments(ctx, id, ext, p.Role == auth.RoleAgent)
	if err != nil {
		return nil, nil, nil, err
	}
	if ext {
		for i := range as { // 转出失败的原因（Gitea / 接入方返回的错误原文）与 Gitea 地址是内部信息
			as[i].Error, as[i].GiteaURL = "", ""
		}
	}
	return t, cs, as, nil
}

// RemindOverdue 对项目 projects 中待确认超过 every（自进入待确认或上次提醒起）的工单发出 triage.overdue，
// 最多 limit 条（上限 MaxLimit）；多实例并发执行时各自领取不同的工单（SKIP LOCKED）。返回提醒的条数。
func (s *Service) RemindOverdue(ctx context.Context, projects []string, every time.Duration, limit int) (int, error) {
	n := 0
	err := s.o.Store.InTx(ctx, func(tx Tx) error {
		now := s.o.Now()
		ts, err := tx.LockOverdue(ctx, Scope{Projects: projects}, now.Add(-every), limitOf(limit, DefaultLimit))
		if err != nil {
			return err
		}
		for _, t := range ts {
			if err := tx.MarkReminded(ctx, t.ID, now); err != nil {
				return err
			}
			e := s.event(t, notify.TriageOverdue, "", "", "")
			if err := tx.Emit(ctx, e); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// AutoForwardSetting 是一个项目 + 类型当前生效的开关。
type AutoForwardSetting struct {
	ProjectKey string
	Type       string
	On         bool
	Overridden bool
}

// AutoForwardSettings 返回 projects 中调用者可见的项目的自动转出开关（reviewer / admin）。
func (s *Service) AutoForwardSettings(ctx context.Context, p auth.Principal, projects []string) ([]AutoForwardSetting, error) {
	if !p.Staff() {
		return nil, fmt.Errorf("%w: settings require reviewer or admin", ErrForbidden)
	}
	var keys []string
	for _, key := range projects {
		if p.InProject(key) {
			keys = append(keys, key)
		}
	}
	overrides, err := s.queries().AutoForwardOverrides(ctx, keys)
	if err != nil {
		return nil, err
	}
	var out []AutoForwardSetting
	for _, key := range keys {
		for _, typ := range []string{TypeConsult, TypeBug, TypeFeature} {
			on, ok := overrides[key][typ]
			if !ok {
				on = s.o.AutoForward(key, typ)
			}
			out = append(out, AutoForwardSetting{ProjectKey: key, Type: typ, On: on, Overridden: ok})
		}
	}
	return out, nil
}

func (s *Service) queries() QueryStore { return s.o.Queries }

func validStatus(st Status) bool {
	switch st {
	case StatusPendingTriage, StatusAnswered, StatusMerged, StatusRejected, StatusSubmitted, StatusOpen, StatusInProgress,
		StatusNeedInfo, StatusFixed, StatusReleased, StatusDeployed, StatusClosed, StatusAbnormal:
		return true
	}
	return false
}
