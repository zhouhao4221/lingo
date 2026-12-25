package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zhouhao4221/lingo"
)

// 迁移 0011：升级前已关闭、已上线的工单标记为历史（不发起确认），处理中的不标记；都不进入待确认。
func TestConfirmMigrationExemptsHistory(t *testing.T) {
	db := testDB(t, false)
	files, err := filepath.Glob("../migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	seeded := map[string]int64{}
	for _, f := range files {
		if strings.HasPrefix(filepath.Base(f), "0011_") {
			seeded["closed"] = seedTicket(t, db, "closed")
			for _, st := range []string{"deployed", "in_progress"} {
				var id int64
				if err := db.QueryRow(`INSERT INTO lingo_tickets (user_id, project_id, repo_id, type, title, status)
					SELECT user_id, project_id, repo_id, type, title, $1 FROM lingo_tickets WHERE id = $2 RETURNING id`, st, seeded["closed"]).Scan(&id); err != nil {
					t.Fatal(err)
				}
				seeded[st] = id
			}
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(b)); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
	for st, id := range seeded {
		var exempt bool
		var confirm string
		if err := db.QueryRow("SELECT confirm_exempt, confirm_status FROM lingo_tickets WHERE id = $1", id).Scan(&exempt, &confirm); err != nil {
			t.Fatal(err)
		}
		if exempt != (st != "in_progress") || confirm != "" {
			t.Errorf("%s: exempt %v confirm %q", st, exempt, confirm)
		}
	}
}

// 手动关闭 Issue 的工单补记上线 → 待确认 → 提交人退回并重开 Issue → 再次上线 → 提醒 → 自动确认。
func TestRecordFixReturnAndAutoConfirm(t *testing.T) {
	g := &giteaServer{templates: bugTemplate}
	l, db, count, id := newForwarded(t, g)
	ctx := context.Background()
	g.mu.Lock()
	g.issues[0]["state"] = "closed"
	g.issues[0]["updated_at"] = time.Now().Add(-time.Minute).Format(time.RFC3339)
	g.mu.Unlock()
	if _, err := db.Exec("UPDATE lingo_tickets SET status = 'closed' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}

	fix := lingo.TicketFix{Status: "deployed", Repo: "demo/web", PR: 34, Basis: "Issue 评论已上线"}
	if _, err := l.RecordTicketFix(ctx, alice, id, fix); !errors.Is(err, lingo.ErrForbidden) {
		t.Errorf("submitter records fix: %v", err)
	}
	tk, err := l.RecordTicketFix(ctx, rita, id, fix)
	if err != nil || tk.Status != "deployed" || tk.Confirmation == nil || tk.Confirmation.Status != lingo.ConfirmPending || tk.Confirmation.DueAt == nil {
		t.Fatalf("record fix = %+v %v", tk, err)
	}
	if _, err := l.ConfirmTicket(ctx, rita, id); !errors.Is(err, lingo.ErrForbidden) {
		t.Errorf("reviewer confirms: %v", err)
	}
	if tk, err = l.ReturnTicket(ctx, alice, id, "仍然登录不了"); err != nil || tk.Status != "in_progress" || tk.Confirmation.Status != lingo.ConfirmReturned {
		t.Fatalf("return = %+v %v", tk, err)
	}
	waitUntil(t, "issue reopened with reason", func() bool {
		_, cs, state := g.snapshot()
		return state == "open" && len(cs) == 1 && strings.Contains(cs[0], "仍然登录不了")
	})
	waitUntil(t, "reopening cleared", func() bool {
		return count("SELECT count(*) FROM lingo_tickets WHERE issue_reopening") == 0
	})
	if tk, err = l.GetTicket(ctx, alice, id); err != nil || tk.Status != "in_progress" {
		t.Fatalf("after reopen = %+v %v", tk, err)
	}

	if tk, err = l.RecordTicketFix(ctx, rita, id, fix); err != nil || tk.Confirmation.Status != lingo.ConfirmPending {
		t.Fatalf("second round = %+v %v", tk, err)
	}
	// 新的 Run 启动即检查一次：先提醒，提醒满 1 天后才自动确认
	age := func(q string) {
		t.Helper()
		if _, err := db.Exec(q, id); err != nil {
			t.Fatal(err)
		}
		runLingo(t, l)
	}
	age("UPDATE lingo_tickets SET confirm_since = now() - interval '30 days' WHERE id = $1")
	waitUntil(t, "reminder", func() bool {
		return count("SELECT count(*) FROM lingo_tickets WHERE confirm_status = 'pending' AND confirm_reminded_at IS NOT NULL") == 1
	})
	age("UPDATE lingo_tickets SET confirm_reminded_at = now() - interval '25 hours' WHERE id = $1")
	waitUntil(t, "auto confirm", func() bool {
		tk, err := l.GetTicket(ctx, alice, id)
		return err == nil && tk.Status == "deployed" && tk.Confirmation.Status == lingo.ConfirmAutoConfirmed && tk.Confirmation.Via == "auto"
	})
	evs, err := l.ListEvents(ctx, alice, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range evs {
		if e.Kind == lingo.EventTicketConfirmRequired || e.Kind == lingo.EventTicketConfirmed || e.Kind == lingo.EventTicketDeployed {
			got = append(got, string(e.Kind)+":"+string(e.Action))
		}
	}
	want := []string{"ticket.deployed:", "ticket.confirm_required:", "ticket.deployed:", "ticket.confirm_required:", "ticket.confirm_required:remind", "ticket.confirmed:auto"}
	if !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

// REST 与 MCP 入口，以及合并工单只由主工单提交人确认。
func TestConfirmOverRESTAndMCP(t *testing.T) {
	l, c := newRESTLingo(t)
	mc := mcpClient{t: t, h: l.MCPHandler()}
	const ext, rev = "external", "reviewer"
	create := func(user, typ string) string {
		t.Helper()
		code, tk, _ := c.do(user, ext, "POST", "/tickets", map[string]any{"type": typ, "content": "导出报错"})
		if code != 201 {
			t.Fatalf("create: %d %v", code, tk)
		}
		return jsonNum(int64(tk["id"].(float64)))
	}
	runLingo(t, l)
	id, dup := create("u1", "bug"), create("u2", "feature")
	waitUntil(t, "issue created", func() bool {
		_, tk, _ := c.do("u1", ext, "GET", "/tickets/"+id, nil)
		return tk["status"] == "open"
	})
	if code, body, _ := c.do("r1", rev, "POST", "/tickets/"+dup+"/merge", map[string]any{"target_ticket_id": json.Number(id)}); code != 200 {
		t.Fatalf("merge: %d %v", code, body)
	}
	fix := map[string]any{"status": "deployed", "basis": "研发确认已上线", "commit": "abcdef1"}
	for _, bad := range []struct {
		user, role string
		body       map[string]any
		code       int
	}{
		{"u1", ext, fix, 403},
		{"r1", rev, map[string]any{"status": "deployed"}, 400},
		{"r1", rev, map[string]any{"status": "released", "basis": "x", "tag": "v9.9.9"}, 400},
	} {
		if code, body, _ := c.do(bad.user, bad.role, "POST", "/tickets/"+id+"/fix", bad.body); code != bad.code {
			t.Errorf("fix %v: %d %v", bad.body, code, body)
		}
	}
	if code, body, _ := c.do("u1", ext, "POST", "/tickets/"+id+"/confirm", nil); code != 409 {
		t.Errorf("confirm before online: %d %v", code, body)
	}
	confirmation := func(tk map[string]any) any {
		m, _ := tk["confirmation"].(map[string]any)
		return m["status"]
	}
	if code, tk, _ := c.do("r1", rev, "POST", "/tickets/"+id+"/fix", fix); code != 200 || tk["status"] != "deployed" || confirmation(tk) != "pending" {
		t.Fatalf("fix: %d %v", code, tk)
	}
	if code, _, _ := c.do("u1", ext, "POST", "/tickets/"+id+"/return", map[string]any{"reason": " "}); code != 400 {
		t.Errorf("return without reason: %d", code)
	}
	if code, _, _ := c.do("u2", ext, "POST", "/tickets/"+id+"/confirm", nil); code != 404 {
		t.Errorf("other user confirms: %d", code)
	}
	if code, _, _ := c.do("u2", ext, "POST", "/tickets/"+dup+"/confirm", nil); code != 409 {
		t.Errorf("merged submitter confirms: %d", code)
	}
	if tk, ok := mc.call("u1", ext, "return_ticket", map[string]any{"id": json.Number(id), "reason": "还是报错"}); !ok || tk["status"] != "in_progress" || confirmation(tk) != "returned" {
		t.Fatalf("mcp return: %v", tk)
	}
	if tk, ok := mc.call("r1", rev, "record_ticket_fix", map[string]any{"id": json.Number(id), "status": "deployed", "basis": "再次上线"}); !ok || confirmation(tk) != "pending" {
		t.Fatalf("mcp record fix: %v", tk)
	}
	if tk, ok := mc.call("u1", ext, "confirm_ticket", map[string]any{"id": json.Number(id)}); !ok || tk["status"] != "deployed" || confirmation(tk) != "confirmed" {
		t.Fatalf("mcp confirm: %v", tk)
	}
	if code, tk, _ := c.do("u1", ext, "POST", "/tickets/"+id+"/confirm", nil); code != 200 || confirmation(tk) != "confirmed" {
		t.Errorf("repeated confirm: %d %v", code, tk)
	}
	// 被合并工单的提交人收到上线进展，但不收确认事件，也看不到退回原因
	evs, err := l.ListEvents(context.Background(), lingo.User{ID: "u2", Role: lingo.RoleExternal}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	deployed := 0
	for _, e := range evs {
		if e.Kind == lingo.EventTicketDeployed {
			deployed++
		}
		if e.Kind == lingo.EventTicketConfirmRequired || e.Kind == lingo.EventTicketConfirmed || (e.Kind == lingo.EventTicketStatus && strings.Contains(e.Body, "还是报错")) {
			t.Errorf("merged submitter got %+v", e)
		}
	}
	if deployed != 2 {
		t.Errorf("merged submitter deployed events = %d, want 2", deployed)
	}
}
