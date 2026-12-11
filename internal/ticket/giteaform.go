package ticket

import (
	"encoding/json"
	"strings"
)

// Gitea Issue 表单模板（REQ-013 增补）：由 FormFor 与首段提出人定义导出，供接入仓库放进 .gitea/ISSUE_TEMPLATE/，
// 使研发或业务在 Gitea 网页上手工提交的 Issue 与灵工转出的 Issue 段落一致。不另维护一套规则：段落、说明、
// 必填与首段格式都取自本包，仓库中提交的 YAML 文件由测试核对与这里的输出一致。
//
// 与灵工转出 Issue 的差异（Gitea 表单渲染决定）：首段“提出人”为预填的多行文本，由提交人按行填写（Gitea 无法校验
// 姓名与业务账号是否都已填写）；选填段落未填时 Gitea 写 "_No response_"；没有技术上下文、确认人、原话等折叠段与工单标记。

// SubmitterFieldID 是 Gitea 表单中首段提出人的字段 ID。
const SubmitterFieldID = "submitter"

// GiteaIssueFormFile 返回类型对应的表单文件名（lingo_<type>.yaml）。
func GiteaIssueFormFile(typ string) string { return "lingo_" + typ + ".yaml" }

// GiteaIssueForm 把类型的模板导出为 Gitea Issue 表单 YAML；类型不合法时返回 nil。
// 字符串一律写成 JSON 字符串（YAML 双引号标量的子集），不依赖 YAML 库。
func GiteaIssueForm(typ string) []byte {
	f := FormFor(typ)
	if f.Type == "" {
		return nil
	}
	var b strings.Builder
	b.WriteString("# 由灵工统一工单模板生成（github.com/zhouhao4221/lingo，internal/ticket/form.go），请勿手改；\n")
	b.WriteString("# 升级灵工后用 lingo.GiteaIssueForms() 或仓库 assets/gitea/ISSUE_TEMPLATE/ 中的同名文件更新。\n")
	b.WriteString("name: " + q(f.Name) + "\n")
	b.WriteString("about: " + q(f.About) + "\n")
	b.WriteString("body:\n")
	b.WriteString("  - type: markdown\n    attributes:\n      value: " +
		q("请用业务语言描述，不清楚的写“"+PendingText+"”，不要编造；不要填写手机号、邮箱。") + "\n")
	field(&b, SubmitterFieldID, SubmitterHeading,
		"必须在冒号后填写"+SubmitterNameLabel+"与"+SubmitterAccountLabel+"（缺一不可，网页不会替你检查），"+SubmitterPositionLabel+
			"没有登记保留“"+PositionUnregistered+"”；填原始提出人，不填机器人或代为提交的人；业务账号填工号或登录名，不要填手机号（打码的也不行）、邮箱",
		"", strings.Join(SubmitterLines("", "", ""), "\n"), true)
	for _, ff := range f.Fields {
		field(&b, ff.ID, ff.Label, ff.Description, ff.Placeholder, "", ff.Required)
	}
	return []byte(b.String())
}

func field(b *strings.Builder, id, label, desc, placeholder, value string, required bool) {
	b.WriteString("  - type: textarea\n    id: " + id + "\n    attributes:\n")
	b.WriteString("      label: " + q(label) + "\n")
	if desc != "" {
		b.WriteString("      description: " + q(desc) + "\n")
	}
	if placeholder != "" {
		b.WriteString("      placeholder: " + q(placeholder) + "\n")
	}
	if value != "" {
		b.WriteString("      value: " + q(value) + "\n")
	}
	if required {
		b.WriteString("    validations:\n      required: true\n")
	}
}

// q 把 s 写成 JSON 字符串（不转义 HTML 字符），也是合法的 YAML 双引号标量。
func q(s string) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}
