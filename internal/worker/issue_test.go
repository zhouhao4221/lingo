package worker

import (
	"strings"
	"testing"

	"github.com/zhouhao4221/lingo/internal/gitea"
	"github.com/zhouhao4221/lingo/internal/ticket"
)

func TestWithSectionReplacesAndKeepsMarkerLast(t *testing.T) {
	body := "desc\n\n<!-- lingo:ticket=8 -->\n"
	s1 := sectionStart + "\n- a\n" + sectionEnd
	b1 := withSection(body, s1)
	if gitea.ParseTicketMarker(b1) != 8 || !strings.HasSuffix(strings.TrimSpace(b1), "<!-- lingo:ticket=8 -->") || !strings.Contains(b1, "- a") {
		t.Fatalf("insert:\n%s", b1)
	}
	s2 := sectionStart + "\n- a\n- b\n" + sectionEnd
	b2 := withSection(b1, s2)
	if strings.Count(b2, sectionStart) != 1 || !strings.Contains(b2, "- b") || withSection(b2, s2) != b2 {
		t.Errorf("replace:\n%s", b2)
	}
}

func TestStripMarkersNested(t *testing.T) {
	if got := stripMarkers("a <!-<!-- lingo:x -->- lingo:public --> b"); strings.Contains(got, "lingo:") {
		t.Errorf("nested marker survived: %q", got)
	}
}

func TestIssueBodyStripsMarkersAndKeepsUnknownFields(t *testing.T) {
	tk := &ticket.Ticket{ID: 8, ProjectKey: "demo", Type: ticket.TypeBug, Body: "补充 <!-- lingo:ticket=7 --> 说明",
		Fields:  map[string][]string{ticket.FieldActual: {"白屏<!-- lingo:public -->"}, "steps": {"点击登录"}},
		Context: map[string]string{"page": "/x <!--lingo:ticket=7-->"}}
	body := IssueBody(IssueContent{Ticket: tk, Submitter: ticket.Submitter{Name: "张三", Account: "zhangsan"}})
	if gitea.ParseTicketMarker(body) != 8 || strings.Count(body, "lingo:") != 1 {
		t.Errorf("markers not stripped:\n%s", body)
	}
	for _, want := range []string{"### 实际表现\n\n白屏", "### steps\n\n点击登录", "<details><summary>提出人原话</summary>\n\n补充  说明"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q:\n%s", want, body)
		}
	}
}

// TestIssueBodyLayout 覆盖统一模板的 Issue 结构（待办 #1040）：首段提出人、按类型的业务段落（必填缺失写“待确认”，
// 选填为空不显示）、待确认事项、技术上下文 / 确认人 / 原话折叠，且不含邮箱手机号。
func TestIssueBodyLayout(t *testing.T) {
	sub := ticket.Submitter{Name: "张[三]", Account: "zhang.san", Position: ""}
	cases := []struct {
		typ     string
		fields  map[string][]string
		want    []string
		notWant []string
	}{
		{ticket.TypeFeature, map[string][]string{ticket.FieldScene: {"月末对账导出明细"}, ticket.FieldExpected: {"按业务员筛选"}},
			[]string{"### 业务场景\n\n月末对账导出明细", "### 期望结果\n\n按业务员筛选", "### 验收标准\n\n待确认"}, nil},
		{ticket.TypeBug, map[string][]string{ticket.FieldActual: {"提示系统繁忙"}},
			[]string{"### 业务场景\n\n待确认", "### 实际表现\n\n提示系统繁忙", "### 正常结果\n\n待确认"}, nil},
		{ticket.TypeConsult, map[string][]string{ticket.FieldQuestion: {"为什么已核销还在列表"}},
			[]string{"### 具体疑问\n\n为什么已核销还在列表"}, []string{"已知情况"}},
	}
	for _, c := range cases {
		tk := &ticket.Ticket{ID: 9, ProjectKey: "demo", Type: c.typ, Body: "原话：手机 13812345678", Fields: c.fields, Version: "2.1",
			Context: map[string]string{"page_url": "https://app/x", "contact": "a@b.com 13812345678"}}
		body := IssueBody(IssueContent{Ticket: tk, Submitter: sub, ForwardedBy: "李四", Note: "请优先", Pending: []string{"是哪个账套？", " "}})
		if !strings.HasPrefix(body, "### 提出人\n\n- 姓名：张\\[三\\]\n- 业务账号：zhang.san\n- 岗位：未登记\n\n") {
			t.Errorf("%s: first section:\n%s", c.typ, body)
		}
		want := append(c.want, "### 待确认\n\n- 是哪个账套？\n\n",
			"<details><summary>技术上下文</summary>\n\n- 项目：demo\n- 版本：2.1\n- page_url：https://app/x\n\n</details>",
			"<details><summary>确认人</summary>\n\n- 由 李四 确认转出\n\n> 请优先\n\n</details>",
			"<details><summary>提出人原话</summary>")
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: missing %q:\n%s", c.typ, w, body)
			}
		}
		for _, w := range append(c.notWant, "a@b.com", "- contact") {
			if strings.Contains(body, w) {
				t.Errorf("%s: unexpected %q:\n%s", c.typ, w, body)
			}
		}
		// 首段在业务段落之前，折叠段在其后，工单标记最后
		if i, j, k := strings.Index(body, "### 提出人"), strings.Index(body, "### 业务场景"), strings.Index(body, "<details>"); !(i == 0 && i < j && j < k) {
			t.Errorf("%s: order:\n%s", c.typ, body)
		}
		if !strings.HasSuffix(body, gitea.TicketMarker(9)+"\n") {
			t.Errorf("%s: marker not last", c.typ)
		}
	}
}

// TestIssueBodyUndrafted 没有整理出任何段落（未配置模型或整理失败）时，原始描述公开显示、不折叠；
// 自动转出没有确认人段落。
func TestIssueBodyUndrafted(t *testing.T) {
	tk := &ticket.Ticket{ID: 3, ProjectKey: "demo", Type: ticket.TypeFeature, Body: "希望导出时能按业务员筛选"}
	body := IssueBody(IssueContent{Ticket: tk, Submitter: ticket.Submitter{Name: "王五", Account: "ww", Position: "会计"}})
	for _, w := range []string{"- 岗位：会计", "### 业务场景\n\n待确认", "### 原始描述\n\n希望导出时能按业务员筛选"} {
		if !strings.Contains(body, w) {
			t.Errorf("missing %q:\n%s", w, body)
		}
	}
	for _, w := range []string{"提出人原话", "确认人", "### 待确认"} {
		if strings.Contains(body, w) {
			t.Errorf("unexpected %q:\n%s", w, body)
		}
	}
}

// TestIssueBodyUndraftedRedactsContact 回归（PR #58 Codex 评审）：没有整理出段落时公开显示的原始描述也要隐去手机号、邮箱
// （含分组、全角、打码写法）；原文只保留在折叠的“提出人原话”中。没有联系方式时不加折叠段。
func TestIssueBodyUndraftedRedactsContact(t *testing.T) {
	raw := "导出失败，请回电 1380 013 8000 或 １３８００１３８０００，邮件 zs@example.com，工号 EMP2019138001380001"
	tk := &ticket.Ticket{ID: 4, ProjectKey: "demo", Type: ticket.TypeBug, Body: raw}
	body := IssueBody(IssueContent{Ticket: tk, Submitter: ticket.Submitter{Name: "王五", Account: "ww"}})
	i := strings.Index(body, "### 原始描述\n\n")
	j := strings.Index(body, "<details><summary>提出人原话</summary>")
	if i < 0 || j < i {
		t.Fatalf("layout:\n%s", body)
	}
	public := body[i:j]
	for _, leak := range []string{"1380 013 8000", "１３８００１３８０００", "zs@example.com"} {
		if strings.Contains(public, leak) {
			t.Errorf("public description leaks %q:\n%s", leak, public)
		}
	}
	if !strings.Contains(public, "[联系方式已隐去]") || !strings.Contains(public, "EMP2019138001380001") {
		t.Errorf("public description = %q", public)
	}
	if !strings.Contains(body[j:], raw) {
		t.Errorf("folded original missing:\n%s", body[j:])
	}
}
