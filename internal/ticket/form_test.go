package ticket

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zhouhao4221/lingo/internal/auth"
)

func TestFormFor(t *testing.T) {
	want := map[string][]string{
		TypeFeature: {"业务场景", "期望结果", "验收标准"},
		TypeBug:     {"业务场景", "实际表现", "正常结果"},
		TypeConsult: {"业务场景", "具体疑问", "已知情况"},
	}
	for typ, labels := range want {
		f := FormFor(typ)
		if len(f.Fields) != len(labels) {
			t.Fatalf("%s fields = %+v", typ, f.Fields)
		}
		for i, l := range labels {
			// 只有咨询的“已知情况”选填
			if f.Fields[i].Label != l || f.Fields[i].Required == (l == "已知情况") {
				t.Errorf("%s[%d] = %+v", typ, i, f.Fields[i])
			}
		}
	}
	f := FormFor(TypeBug)
	f.Fields[0].Label = "改了"
	if FormFor(TypeBug).Fields[0].Label != "业务场景" {
		t.Error("FormFor returned shared slice")
	}
	if len(FormFor("question").Fields) != 0 {
		t.Error("unknown type has a form")
	}
}

func TestIssueSubmitter(t *testing.T) {
	ok := Ticket{UserName: " 张  三 ", UserAccount: "zhangsan", UserPosition: "会计 13812345678", UserRole: auth.RoleExternal}
	s, err := IssueSubmitter(&ok)
	if err != nil || s.Name != "张 三" || s.Account != "zhangsan" || s.Position != PositionUnregistered { // 岗位含手机号：整项丢弃
		t.Errorf("submitter = %+v %v", s, err)
	}
	legacy := ok
	legacy.UserRole, legacy.UserPosition = "", "" // 升级前的工单没有角色快照，岗位缺失写“未登记”
	if s, err := IssueSubmitter(&legacy); err != nil || s.Position != PositionUnregistered {
		t.Errorf("legacy = %+v %v", s, err)
	}
	for name, tk := range map[string]Ticket{
		"no account":    {UserName: "张三"},
		"no name":       {UserAccount: "zhangsan"},
		"email account": {UserName: "张三", UserAccount: "zs@example.com"},
		"phone account": {UserName: "张三", UserAccount: "+86 138-1234-5678"},
		"bot":           {UserName: "研发 Agent", UserAccount: "dev-agent", UserRole: auth.RoleAgent},
	} {
		_, err := IssueSubmitter(&tk)
		if !errors.Is(err, ErrSubmitterIncomplete) || !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if StripContact("a@b.cn 会计") != "" || StripContact(" 会计 ") != "会计" {
		t.Error("StripContact")
	}
}

// TestCreateAndForwardRequireSubmitter：缺业务账号的工单即使开启自动转出也进入待确认；后台转出被拒（不以确认人代替），
// 只能答复或驳回；机器人（agent）提交的工单同样不能转出。
func TestCreateAndForwardRequireSubmitter(t *testing.T) {
	m := newMem()
	s := newService(t, m, map[string]bool{TypeBug: true})
	ctx := context.Background()
	noAccount := auth.Principal{ID: "u3", Name: "Carol", Position: "出纳", Role: auth.RoleExternal}
	tk, err := s.Create(ctx, noAccount, NewTicket{Project: "demo", Type: TypeBug, Body: "导出失败"})
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != StatusPendingTriage || len(m.tasks) != 0 || tk.UserPosition != "出纳" || tk.UserRole != auth.RoleExternal {
		t.Errorf("ticket = %+v tasks %d", tk, len(m.tasks))
	}
	if _, err := s.Forward(ctx, reviewer, tk.ID, ForwardInput{}); !errors.Is(err, ErrInvalid) ||
		!strings.Contains(err.Error(), "business account is missing") {
		t.Errorf("forward without account: %v", err)
	}
	if _, err := s.Answer(ctx, reviewer, tk.ID, "已处理"); err != nil {
		t.Errorf("answer: %v", err)
	}

	bot := auth.Principal{ID: "a9", Name: "研发 Agent", Account: "dev-agent", Role: auth.RoleAgent}
	bt, err := s.Create(ctx, bot, NewTicket{Project: "demo", Type: TypeBug, Body: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if bt.Status != StatusPendingTriage || len(m.tasks) != 0 {
		t.Errorf("bot ticket auto-forwarded: %+v", bt)
	}
	if _, err := s.Forward(ctx, reviewer, bt.ID, ForwardInput{}); !errors.Is(err, ErrSubmitterIncomplete) {
		t.Errorf("forward bot ticket: %v", err)
	}

	ok, err := s.Create(ctx, alice, NewTicket{Project: "demo", Type: TypeBug, Body: "y"})
	if err != nil || ok.Status != StatusSubmitted || ok.UserAccount != "alice" || len(m.tasks) != 1 {
		t.Errorf("complete submitter = %+v %v", ok, err)
	}
}

// TestHasContact 覆盖评审 B2 的样例：工号等长数字串中的 11 位片段不算；分组、全角、点分、括号与打码的手机号都算。
func TestHasContact(t *testing.T) {
	for _, s := range []string{"工号 10086", "EMP2019138001380001", "zhangsan", "v1.3.8", "2026-12-11", "订单 913800138000123"} {
		if HasContact(s) {
			t.Errorf("false positive: %q", s)
		}
	}
	for _, s := range []string{"13800138000", "call 13900001111", "1380 013 8000", "１３８００１３８０００", "138.0013.8000",
		"(138)00138000", "138****8000", "138xxxx8000", "+86 138-0013-8000", "8613800138000", "u_17712345678_x",
		"zs@example.com", "ｚｓ＠ｅｘａｍｐｌｅ．ｃｏｍ"} {
		if !HasContact(s) {
			t.Errorf("missed: %q", s)
		}
	}
	if got := RedactContact("电话 1380 013 8000，邮箱 a@b.com，工号 EMP2019138001380001"); strings.Contains(got, "8000，") ||
		strings.Contains(got, "a@b.com") || !strings.Contains(got, "EMP2019138001380001") || !strings.HasPrefix(got, "电话 ") {
		t.Errorf("RedactContact = %q", got)
	}
}

// TestCreateDropsContactAccount 含联系方式的业务账号不落库（工单不能转出，审计记标志），岗位整项丢弃。
func TestCreateDropsContactAccount(t *testing.T) {
	m := newMem()
	s := newService(t, m, map[string]bool{TypeBug: true})
	ctx := context.Background()
	for _, acct := range []string{"13800138000", "138****8000", "１３８００１３８０００", "zs@example.com"} {
		p := auth.Principal{ID: "u7", Name: "赵六", Account: acct, Position: "出纳 13800138000", Role: auth.RoleExternal}
		tk, err := s.Create(ctx, p, NewTicket{Project: "demo", Type: TypeBug, Body: "x"})
		if err != nil {
			t.Fatal(err)
		}
		if tk.UserAccount != "" || tk.UserPosition != "" || tk.Status != StatusPendingTriage || m.tickets[tk.ID].UserAccount != "" {
			t.Errorf("%s: stored %+v", acct, tk)
		}
	}
	if len(m.tasks) != 0 {
		t.Errorf("tasks = %+v", m.tasks)
	}
	h := m.history[len(m.history)-1]
	if h.Payload["submitter_account_contact"] != true || h.Payload["submitter_incomplete"] != true {
		t.Errorf("history = %+v", h)
	}
}

// TestRefreshSubmitter 旧单补录（评审 B3）：原提交人本人查看或补充时补上业务账号；他人、含联系方式的账号、已有 Issue 的不补。
func TestRefreshSubmitter(t *testing.T) {
	m := newMem(
		Ticket{ID: 1, ProjectKey: "demo", Type: TypeBug, Status: StatusPendingTriage, UserID: "u1", UserName: "Alice"},
		Ticket{ID: 2, ProjectKey: "demo", Type: TypeBug, Status: StatusAbnormal, UserID: "u1", UserName: "Alice", Repo: "demo/api", RepoID: 10},
		Ticket{ID: 3, ProjectKey: "demo", Type: TypeBug, Status: StatusOpen, UserID: "u1", UserName: "Alice", IssueNumber: 9},
	)
	s := newService(t, m, nil)
	ctx := context.Background()
	if _, err := s.Forward(ctx, reviewer, 1, ForwardInput{}); !errors.Is(err, ErrSubmitterIncomplete) {
		t.Fatalf("legacy forward: %v", err)
	}
	// 他人（同事、后台）查看不补；本人带手机号账号不补
	peer := auth.Principal{ID: "u2", Name: "Bob", Account: "bob", Role: auth.RoleExternal, Peers: []string{"u1"}}
	s.View(ctx, peer, 1)
	s.Get(ctx, reviewer, 1)
	s.Get(ctx, auth.Principal{ID: "u1", Name: "Alice", Account: "138 0013 8000", Role: auth.RoleExternal}, 1)
	if m.tickets[1].UserAccount != "" {
		t.Fatalf("backfilled by wrong caller: %+v", m.tickets[1])
	}
	me := auth.Principal{ID: "u1", Name: "Alice", Account: "alice", Position: "出纳", Role: auth.RoleExternal}
	got, err := s.View(ctx, me, 1)
	if err != nil || got.UserAccount != "alice" || got.UserPosition != "出纳" || got.UserRole != auth.RoleExternal {
		t.Fatalf("view backfill = %+v %v", got, err)
	}
	if _, err := s.AddComment(ctx, me, 2, "补充", nil); err != nil {
		t.Fatal(err)
	}
	if m.tickets[2].UserAccount != "alice" {
		t.Errorf("comment backfill = %+v", m.tickets[2])
	}
	if _, err := s.Forward(ctx, reviewer, 1, ForwardInput{}); err != nil {
		t.Errorf("forward after backfill: %v", err)
	}
	if _, err := s.Forward(ctx, reviewer, 2, ForwardInput{}); err != nil {
		t.Errorf("re-forward abnormal after backfill: %v", err)
	}
	s.Get(ctx, me, 3)
	if m.tickets[3].UserAccount != "" {
		t.Errorf("ticket with issue backfilled: %+v", m.tickets[3])
	}
	n := 0
	for _, h := range m.history {
		if h.Kind == "submitter.backfilled" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("backfill history = %d", n)
	}
}
