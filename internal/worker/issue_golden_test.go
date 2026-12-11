package worker

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zhouhao4221/lingo/internal/ticket"
)

var updateGolden = flag.Bool("update", false, "rewrite testdata/*.golden.md")

// TestIssueBodyGolden 固定三类工单的 Issue 正文样例（待办 #1040，供接入方核对）：testdata/issue_<type>.golden.md。
// 修改模板后用 go test ./internal/worker -run TestIssueBodyGolden -update 重新生成并人工检查差异。
func TestIssueBodyGolden(t *testing.T) {
	at := time.Date(2026, 12, 11, 2, 30, 0, 0, time.UTC)
	sub := ticket.Submitter{Name: "张三", Account: "zhangsan", Position: "应收会计"}
	cases := map[string]IssueContent{
		ticket.TypeFeature: {Ticket: &ticket.Ticket{ID: 101, ProjectKey: "erp", Type: ticket.TypeFeature, Version: "3.2.0",
			Body:    "月底对账导出应收明细的时候，希望能按业务员筛一下，不然几千行要手工删。",
			Context: map[string]string{"page_url": "https://erp.example/ar/ledger", "browser": "Chrome 131"},
			Fields: map[string][]string{
				ticket.FieldScene:    {"月末对账时，在“应收台账”页面按客户导出应收明细"},
				ticket.FieldExpected: {"导出前可以按业务员筛选，只导出该业务员负责客户的明细"},
			}},
			Submitter: sub, ForwardedBy: "李四", Note: "与财务确认过，本月内需要",
			Pending: []string{"按业务员筛选时，已离职业务员的客户是否需要单独列出？"}},
		ticket.TypeBug: {Ticket: &ticket.Ticket{ID: 102, ProjectKey: "erp", Type: ticket.TypeBug,
			Body: "导出应收明细一直提示系统繁忙，昨天还好好的",
			Fields: map[string][]string{
				ticket.FieldScene:  {"月末对账时，在“应收台账”页面按客户导出应收明细"},
				ticket.FieldActual: {"点击“导出”后提示“系统繁忙，请稍后再试”，没有生成文件；重试 3 次相同"},
				ticket.FieldNormal: {"下载包含所选客户本月全部应收明细的 Excel"},
			}},
			Submitter: ticket.Submitter{Name: "王五", Account: "wangwu"},
			Comments:  []ticket.Comment{{Source: "user", Body: "换了 Edge 也一样", At: at}}},
		ticket.TypeConsult: {Ticket: &ticket.Ticket{ID: 103, ProjectKey: "erp", Type: ticket.TypeConsult,
			Body: "已经核销的单子为什么还在未结清列表里？我刷新、重新登录都试过了。",
			Fields: map[string][]string{
				ticket.FieldScene:    {"日常核销后查看“未结清单据”列表"},
				ticket.FieldQuestion: {"已核销的单据为什么仍出现在未结清列表中"},
				ticket.FieldKnown:    {"刷新、重新登录后仍一样"},
			}},
			Submitter: sub},
	}
	for typ, c := range cases {
		got := IssueBody(c)
		path := filepath.Join("testdata", "issue_"+typ+".golden.md")
		if *updateGolden {
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s issue body differs from %s:\n%s", typ, path, got)
		}
	}
}
