package ticket

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/zhouhao4221/lingo/internal/auth"
)

// 工单模板（待办 #1040）：三类工单在弹窗表单（lingo.TicketTypes）、模型整理（llm.Drafter）与最终 Gitea Issue
// （worker.IssueBody）中共用这一处定义，不再读取仓库的 Issue 模板。
//
// Issue 首段公开展示原始提出人（姓名、业务账号、岗位），其后按类型的业务段落：
//   - 需求 feature：业务场景 / 期望结果 / 验收标准
//   - 问题 bug：业务场景 / 实际表现 / 正常结果
//   - 咨询 consult：业务场景 / 具体疑问 / 已知情况（选填）
//
// 用户可只用自然语言描述（content），由模型按段落整理；必填段落没有依据时写“待确认”，不编造。

// FormField 是模板中的一个段落，弹窗按它渲染输入框（多行文本），Issue 按它输出 "### Label" 段落。
type FormField struct {
	ID          string
	Label       string
	Description string
	Placeholder string
	// Required 表示 Issue 中必须有这一段：提交时不强制（用户可只写自然描述），整理后仍为空时在 Issue 中写“待确认”；
	// 非必填段落为空时 Issue 中不显示。
	Required bool
}

// Form 是一类工单的模板。
type Form struct {
	Type   string
	Name   string // 模板名称，如“需求”
	About  string // 一句话说明，用于 Gitea 表单模板的 about
	Fields []FormField
}

// 模板段落 ID（TicketInput.Fields 的键）。
const (
	FieldScene      = "scene"      // 业务场景（三类共用）
	FieldExpected   = "expected"   // 期望结果（需求）
	FieldAcceptance = "acceptance" // 验收标准（需求）
	FieldActual     = "actual"     // 实际表现（问题）
	FieldNormal     = "normal"     // 正常结果（问题）
	FieldQuestion   = "question"   // 具体疑问（咨询）
	FieldKnown      = "known"      // 已知情况（咨询，选填）
)

// PendingText 是必填段落没有依据时在 Issue 中的写法；PositionUnregistered 是岗位缺失时的写法。
const (
	PendingText          = "待确认"
	PositionUnregistered = "未登记"
)

var sceneField = FormField{ID: FieldScene, Label: "业务场景", Required: true,
	Description: "在什么业务、什么环节、做什么事情时遇到",
	Placeholder: "例：月末对账时，在“应收台账”页面按客户导出明细"}

var forms = map[string]Form{
	TypeFeature: {Type: TypeFeature, Name: "需求", About: "提出新的业务需求：业务场景、期望结果、验收标准", Fields: []FormField{
		sceneField,
		{ID: FieldExpected, Label: "期望结果", Required: true, Description: "希望系统怎样支持，做完后业务上是什么样子",
			Placeholder: "例：导出时可以按业务员筛选"},
		{ID: FieldAcceptance, Label: "验收标准", Required: true, Description: "怎样算做好了，可逐条列出",
			Placeholder: "例：选择业务员后，导出的明细只含该业务员的客户"},
	}},
	TypeBug: {Type: TypeBug, Name: "问题", About: "反馈系统问题：业务场景、实际表现、正常结果", Fields: []FormField{
		sceneField,
		{ID: FieldActual, Label: "实际表现", Required: true, Description: "实际看到了什么：报错原文、错误数据、操作步骤",
			Placeholder: "例：点击导出后提示“系统繁忙”，没有文件"},
		{ID: FieldNormal, Label: "正常结果", Required: true, Description: "正常情况下应该是什么样子",
			Placeholder: "例：下载包含本月全部明细的 Excel"},
	}},
	TypeConsult: {Type: TypeConsult, Name: "咨询", About: "咨询业务或系统用法：业务场景、具体疑问、已知情况", Fields: []FormField{
		sceneField,
		{ID: FieldQuestion, Label: "具体疑问", Required: true, Description: "想弄清楚的问题",
			Placeholder: "例：已核销的单据为什么还出现在未结清列表里"},
		{ID: FieldKnown, Label: "已知情况", Description: "选填：已经了解或尝试过的情况",
			Placeholder: "例：刷新、重新登录后仍一样"},
	}},
}

// FormTypes 是模板的固定顺序（咨询、问题、需求），弹窗类型列表与 Gitea 表单文件共用。
var FormTypes = []string{TypeConsult, TypeBug, TypeFeature}

// 首段（提出人）的标题与各行名称：Issue 正文（worker.IssueBody）与 Gitea 表单模板（GiteaIssueForm）共用。
const (
	SubmitterHeading       = "提出人"
	SubmitterNameLabel     = "姓名"
	SubmitterAccountLabel  = "业务账号"
	SubmitterPositionLabel = "岗位"
)

// SubmitterLines 返回首段的三行（"- 姓名：张三" 等），值由调用方转义；position 为空时写“未登记”。
func SubmitterLines(name, account, position string) []string {
	if position == "" {
		position = PositionUnregistered
	}
	return []string{"- " + SubmitterNameLabel + "：" + name, "- " + SubmitterAccountLabel + "：" + account,
		"- " + SubmitterPositionLabel + "：" + position}
}

// FormFor 返回工单类型的模板；类型不合法时返回零值。返回值是副本，调用方可以修改。
func FormFor(typ string) Form {
	f, ok := forms[typ]
	if !ok {
		return Form{}
	}
	f.Fields = append([]FormField(nil), f.Fields...)
	return f
}

// Submitter 是 Issue 首段公开展示的原始提出人：取自提交时接入方 Authenticate 返回的 lingo.User 快照
// （工单的 UserName / UserAccount / UserPosition），不取请求正文、表单字段、提交环境或模型输出，
// 也不以机器人（agent 角色）或确认转出的后台人员代替。
type Submitter struct {
	Name     string
	Account  string
	Position string // 已去掉手机号、邮箱；为空时 Issue 中写“未登记”
}

// 联系方式识别（手机号、邮箱）：在原文上匹配，容忍全角数字、空白、- . 与括号分隔，打码（中间 4 位为 * 或 x）的手机号
// 也算；手机号前后须不是数字（工号等长数字串中的 11 位片段不算）。只用于判定与隐去，不改写用户原文以外的内容。
var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-Ａ-Ｚａ-ｚ０-９]+[@＠][A-Za-z0-9.\-Ａ-Ｚａ-ｚ０-９．]+[.．][A-Za-zＡ-Ｚａ-ｚ]{2,}`)
	phoneRe = regexp.MustCompile(phonePattern())
)

// phonePattern 是中国大陆手机号：可带 +86 / 86 前缀，各位之间允许分隔符，第 4–7 位可打码。
// 前后数字边界由捕获组表达（Go regexp 不支持环视）：(^|非数字)号码(非数字|$)。
func phonePattern() string {
	const d, m, sep = "[0-9０-９]", "[0-9０-９*＊xX×]", "[\\s\\-.．－—()（）]*"
	parts := []string{"[1１]", "[3-9３-９]", d, m, m, m, m, d, d, d, d}
	num := strings.Join(parts, sep)
	prefix := "(?:(?:\\+|＋)?(?:86|８６)" + sep + ")?[(（]?"
	return "(^|[^0-9０-９])(" + prefix + num + ")([^0-9０-９]|$)"
}

// HasContact 报告 s 中是否含手机号（含分组、全角、打码写法）或邮箱。
func HasContact(s string) bool { return emailRe.MatchString(s) || phoneRe.MatchString(s) }

// RedactContact 把 s 中的手机号与邮箱替换为“[联系方式已隐去]”，其余文字不变。
func RedactContact(s string) string {
	const mask = "[联系方式已隐去]"
	s = emailRe.ReplaceAllString(s, mask)
	for i := 0; i < 3 && phoneRe.MatchString(s); i++ { // 相邻号码共用边界字符：重复替换直到没有
		s = phoneRe.ReplaceAllString(s, "${1}"+mask+"${3}")
	}
	return s
}

// StripContact 用于公开的短值（岗位、版本、提交环境）：含联系方式时整项丢弃，返回空串。
func StripContact(s string) string {
	if HasContact(s) {
		return ""
	}
	return strings.TrimSpace(s)
}

// ErrSubmitterIncomplete 表示工单缺少可公开展示的原始提出人，不能转出到 Gitea（errors.Is 同时匹配 ErrInvalid）。
var ErrSubmitterIncomplete = fmt.Errorf("%w: submitter identity incomplete", ErrInvalid)

// IssueSubmitter 返回 Issue 首段展示的提出人；姓名与业务账号缺一、任一含手机号或邮箱、或工单由 agent 角色
// （机器人服务账号）提交时返回 ErrSubmitterIncomplete（说明原因），工单不能转出。岗位缺失不阻止转出。
func IssueSubmitter(t *Ticket) (Submitter, error) {
	s := Submitter{Name: oneLine(t.UserName), Account: oneLine(t.UserAccount), Position: oneLine(StripContact(t.UserPosition))}
	var why []string
	switch {
	case t.UserRole == auth.RoleAgent:
		why = append(why, "submitted by an agent (bot) account")
	default:
		if s.Name == "" {
			why = append(why, "name is missing")
		} else if HasContact(s.Name) {
			why = append(why, "name contains a phone number or email")
		}
		if s.Account == "" {
			why = append(why, "business account is missing")
		} else if HasContact(s.Account) {
			why = append(why, "business account must not be a phone number or email")
		}
	}
	if len(why) > 0 {
		return Submitter{}, fmt.Errorf("%w (%s): the original submitter's name and business account are both required "+
			"to forward to Gitea", ErrSubmitterIncomplete, strings.Join(why, "; "))
	}
	if s.Position == "" {
		s.Position = PositionUnregistered
	}
	return s, nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
