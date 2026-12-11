package lingo

import "github.com/zhouhao4221/lingo/internal/ticket"

// GiteaIssueForm 是一份 Gitea Issue 表单模板（YAML），放进接入仓库的 .gitea/ISSUE_TEMPLATE/ 后，在 Gitea 网页手工提交的
// Issue 与灵工转出的 Issue 段落一致（REQ-013）。
type GiteaIssueForm struct {
	Type     TicketType
	FileName string // lingo_<type>.yaml
	Content  []byte
}

// GiteaIssueForms 返回三类工单（咨询、问题、需求）的 Gitea Issue 表单模板。它们与 TicketTypes 的表单、转出 Issue 的段落
// 由同一处定义导出，不另维护规则；仓库 assets/gitea/ISSUE_TEMPLATE/ 下的文件即本函数的输出（由测试保证一致）。
//
// 与灵工转出的 Issue 的差异：首段“提出人”是预填的多行文本，由提交人自己填写（Gitea 无法校验姓名与业务账号都已填写）；
// 选填段落未填时 Gitea 写 "_No response_"；没有技术上下文、确认人、原话等折叠段，也没有工单标记，灵工不会关联这类 Issue。
func GiteaIssueForms() []GiteaIssueForm {
	out := make([]GiteaIssueForm, 0, len(ticket.FormTypes))
	for _, typ := range ticket.FormTypes {
		out = append(out, GiteaIssueForm{Type: TicketType(typ), FileName: ticket.GiteaIssueFormFile(typ), Content: ticket.GiteaIssueForm(typ)})
	}
	return out
}
