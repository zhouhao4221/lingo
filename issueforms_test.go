package lingo

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhouhao4221/lingo/internal/ticket"
)

var updateForms = flag.Bool("update-forms", false, "rewrite assets/gitea/ISSUE_TEMPLATE/*.yaml from GiteaIssueForms")

// TestGiteaIssueFormsMatchAssets 保证仓库中提交的三份 YAML 就是 GiteaIssueForms 的输出（只有一处定义）。
// 修改 internal/ticket/form.go 后用 go test -run TestGiteaIssueFormsMatchAssets -update-forms 重新生成。
func TestGiteaIssueFormsMatchAssets(t *testing.T) {
	dir := filepath.Join("assets", "gitea", "ISSUE_TEMPLATE")
	forms := GiteaIssueForms()
	if len(forms) != 3 {
		t.Fatalf("forms = %d", len(forms))
	}
	if *updateForms {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]bool{}
	for _, f := range forms {
		path := filepath.Join(dir, f.FileName)
		want[f.FileName] = true
		if *updateForms {
			if err := os.WriteFile(path, f.Content, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(f.Content) {
			t.Errorf("%s differs from GiteaIssueForms(); regenerate with -update-forms", path)
		}
	}
	// 目录中不能有过期的多余文件
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		if !want[e.Name()] {
			t.Errorf("stale file %s", filepath.Join(dir, e.Name()))
		}
	}
}

// TestGiteaIssueFormsAlignWithTicketTypes 表单段落与 TicketTypes、Issue 首段格式一致。
func TestGiteaIssueFormsAlignWithTicketTypes(t *testing.T) {
	for _, f := range GiteaIssueForms() {
		y := string(f.Content)
		form := ticket.FormFor(string(f.Type))
		if !strings.Contains(y, "name: \""+form.Name+"\"\n") {
			t.Errorf("%s: name", f.FileName)
		}
		// 首段：与 Issue 正文同一标题与行格式，必填
		head := "id: submitter\n    attributes:\n      label: \"提出人\""
		if !strings.Contains(y, head) || !strings.Contains(y, `value: "- 姓名：\n- 业务账号：\n- 岗位：未登记"`) {
			t.Errorf("%s: submitter section:\n%s", f.FileName, y)
		}
		last := strings.Index(y, head)
		for _, ff := range form.Fields {
			block := "id: " + ff.ID + "\n    attributes:\n      label: \"" + ff.Label + "\"\n"
			i := strings.Index(y, block)
			if i < last {
				t.Errorf("%s: field %s missing or out of order", f.FileName, ff.ID)
				continue
			}
			last = i
			rest := y[i:]
			if j := strings.Index(rest[1:], "  - type:"); j >= 0 {
				rest = rest[:j+1]
			}
			if strings.Contains(rest, "required: true") != ff.Required {
				t.Errorf("%s: field %s required mismatch", f.FileName, ff.ID)
			}
		}
		for _, bad := range []string{"@", "13800"} {
			if strings.Contains(y, bad) {
				t.Errorf("%s contains %q", f.FileName, bad)
			}
		}
	}
}
