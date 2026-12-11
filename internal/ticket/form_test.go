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
	if err != nil || s.Name != "张 三" || s.Account != "zhangsan" || s.Position != "会计" {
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
	if HasContact("工号 10086") || !HasContact("call 13900001111") || StripContact("a@b.cn 会计") != "会计" {
		t.Error("contact detection")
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
