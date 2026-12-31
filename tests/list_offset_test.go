package tests

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/zhouhao4221/lingo"
)

// 待办 #1826：offset + limit 按每页 20 条跳页，两种排序、并列时间、筛选总数、提交人隔离、冲突与负数、游标回归，Go 与 REST。
func TestListTicketsOffset(t *testing.T) {
	l, db, a := newAudienceLingo(t, nopModel{})
	ctx := context.Background()
	tie := time.Date(2026, 11, 1, 8, 0, 0, 123456000, time.UTC)
	var all, own, feature []int64 // ID 正序
	for i := range 45 {
		user, name, typ := "u2", "Bob", "bug"
		if i%2 == 0 { // u1 共 23 张
			user, name = "u1", "Alice"
		}
		if i%3 == 0 { // 15 张
			typ = "feature"
		}
		id := seedTriageRow(t, db, "demo", "api", user, name, typ, fmt.Sprintf("工单 %d", i), "pending_triage", tie)
		all = append(all, id)
		if user == "u1" {
			own = append(own, id)
		}
		if typ == "feature" {
			feature = append(feature, id)
		}
	}
	// 提交时间、待确认时间全部并列；再打乱物理行序，确认次序只由 ID 决定
	if _, err := db.Exec("UPDATE lingo_tickets SET created_at = $1", tie); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE lingo_tickets SET title = title || '。' WHERE id % 4 = 1"); err != nil {
		t.Fatal(err)
	}
	a.set("u1", "u2")
	desc := func(ids []int64) []int64 { out := slices.Clone(ids); slices.Reverse(out); return out }
	at := func(n int) *int { return &n }
	page := func(ids []int64, offset, limit int) []int64 {
		offset = min(offset, len(ids))
		return ids[offset:min(offset+limit, len(ids))]
	}
	rev := lingo.User{ID: "r9", Name: "r9", Account: "r9", Role: lingo.RoleReviewer, Projects: []string{"demo"}}

	for _, c := range []struct {
		name string
		u    lingo.User
		f    lingo.TicketListFilter
		full []int64 // ID 正序的全集
	}{
		{"reviewer", rev, lingo.TicketListFilter{}, all},
		{"reviewer filtered", rev, lingo.TicketListFilter{Type: lingo.TicketFeature}, feature},
		{"reviewer empty", rev, lingo.TicketListFilter{Keyword: "不存在"}, nil},
		{"external own", alice, lingo.TicketListFilter{}, own}, // 有同事放宽，但未传 IncludeShared：总数不含同事
		{"external shared", alice, lingo.TicketListFilter{IncludeShared: true}, all},
		{"external other submitter", alice, lingo.TicketListFilter{SubmitterName: "Bob"}, nil},
	} {
		for _, sort := range []string{"", lingo.TicketSortTriageSince} {
			want := c.full
			if sort == "" {
				want = desc(c.full)
			}
			for _, offset := range []int{0, 20, 40, 45, 60, 1 << 30} { // 首页、中间、末页、越界
				f := c.f
				f.Sort, f.Offset, f.Limit = sort, at(offset), 20
				p, err := l.ListTickets(ctx, c.u, f)
				if w := page(want, offset, 20); err != nil || !slices.Equal(pageIDs(p), w) || p.Total != len(want) {
					t.Errorf("%s sort %q offset %d: %v total %d err %v, want %v total %d", c.name, sort, offset, pageIDs(p), p.Total, err, w, len(want))
				}
			}
		}
	}

	// 旧游标用法回归：不传 Offset 时两种排序的序列与下一页游标不变
	var got []int64
	for f := (lingo.TicketListFilter{Limit: 20}); ; {
		p, err := l.ListTickets(ctx, rev, f)
		if err != nil || p.Total != 45 || p.NextCursor != "" {
			t.Fatalf("before paging: %+v %v", p, err)
		}
		got = append(got, pageIDs(p)...)
		if f.BeforeID = p.NextBefore; f.BeforeID == 0 {
			break
		}
	}
	if !slices.Equal(got, desc(all)) {
		t.Errorf("before paging: %v", got)
	}
	if ids, total, pages := collectTriage(t, l, rev, lingo.TicketListFilter{Limit: 20}); !slices.Equal(ids, all) || total != 45 || pages != 3 {
		t.Errorf("cursor paging: %v total %d pages %d", ids, total, pages)
	}

	// 冲突与负数
	first, err := l.ListTickets(ctx, rev, lingo.TicketListFilter{Sort: lingo.TicketSortTriageSince, Limit: 20})
	if err != nil || first.NextCursor == "" {
		t.Fatalf("first: %+v %v", first, err)
	}
	for name, f := range map[string]lingo.TicketListFilter{
		"negative":         {Offset: at(-1)},
		"negative triage":  {Offset: at(-1), Sort: lingo.TicketSortTriageSince},
		"zero with before": {Offset: at(0), BeforeID: all[9]},
		"with before":      {Offset: at(20), BeforeID: all[9]},
		"zero with cursor": {Offset: at(0), Sort: lingo.TicketSortTriageSince, Cursor: first.NextCursor},
		"with cursor":      {Offset: at(20), Sort: lingo.TicketSortTriageSince, Cursor: first.NextCursor},
	} {
		if p, err := l.ListTickets(ctx, rev, f); !errors.Is(err, lingo.ErrInvalidInput) || len(p.Tickets) != 0 || p.Total != 0 {
			t.Errorf("%s: %v %+v", name, err, p)
		}
	}

	// REST
	rc := restClient{t: t, h: l.Handler()}
	for _, c := range []struct {
		query     string
		total, n  int
		firstID   int64
		user, who string
	}{
		{"?offset=0&limit=20", 23, 20, own[22], "u1", "external"},
		{"?offset=20&limit=20", 23, 3, own[2], "u1", "external"},
		{"?offset=40&limit=20", 23, 0, 0, "u1", "external"},
		{"?sort=triage_since&offset=20&limit=20", 23, 3, own[20], "u1", "external"},
		{"?sort=triage_since&offset=40&limit=20", 45, 5, all[40], "r1", "reviewer"},
	} {
		code, obj, _ := rc.do(c.user, c.who, "GET", "/tickets"+c.query, nil)
		ts, _ := obj["tickets"].([]any)
		if code != 200 || obj["total"] != float64(c.total) || ts == nil || len(ts) != c.n ||
			(c.n > 0 && ts[0].(map[string]any)["id"] != float64(c.firstID)) {
			t.Errorf("rest %s: %d %v", c.query, code, obj)
		}
	}
	for _, q := range []string{"?offset=-1", "?offset=x", "?offset=0&before=5", "?offset=20&before=5",
		"?sort=triage_since&offset=0&cursor=" + url.QueryEscape(first.NextCursor)} {
		if code, obj, _ := rc.do("r1", "reviewer", "GET", "/tickets"+q, nil); code != 400 {
			t.Errorf("rest %s: %d %v", q, code, obj)
		}
	}
}
