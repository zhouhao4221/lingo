package ticket

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zhouhao4221/lingo/internal/auth"
)

func off(n int) *int { return &n }

// 待办 #1826：两种排序按 offset + limit 跳页——首页、中间、末页、越界；并列时间按 ID；Total 固定；与游标翻页同序。
func TestListOffsetPages(t *testing.T) {
	s := newService(t, triageFixture(), nil)
	ctx := context.Background()
	rev := auth.Principal{ID: "r1", Role: auth.RoleReviewer, Projects: []string{"demo"}}
	for _, c := range []struct {
		name   string
		q      SearchQuery
		offset int
		want   []int64
		total  int
		more   bool
	}{
		{"default first", SearchQuery{}, 0, []int64{8, 7, 5}, 7, true},
		{"default middle", SearchQuery{}, 3, []int64{4, 3, 2}, 7, true},
		{"default last", SearchQuery{}, 6, []int64{1}, 7, false},
		{"default at total", SearchQuery{}, 7, []int64{}, 7, false},
		{"default beyond", SearchQuery{}, 1 << 30, []int64{}, 7, false},
		{"default empty", SearchQuery{Keywords: []string{"不存在"}}, 0, []int64{}, 0, false},
		{"default filtered", SearchQuery{Type: TypeBug, SubmitterName: "alice"}, 1, []int64{4, 2}, 3, false},
		{"triage first", SearchQuery{Order: OrderTriageAsc}, 0, []int64{5, 2, 3}, 5, true}, // 2、3、7 并列
		{"triage middle", SearchQuery{Order: OrderTriageAsc}, 1, []int64{2, 3, 7}, 5, true},
		{"triage last", SearchQuery{Order: OrderTriageAsc}, 3, []int64{7, 1}, 5, false},
		{"triage beyond", SearchQuery{Order: OrderTriageAsc}, 5, []int64{}, 5, false},
		{"triage empty", SearchQuery{Order: OrderTriageAsc, Statuses: []string{"open"}}, 0, []int64{}, 0, false},
		{"triage filtered", SearchQuery{Order: OrderTriageAsc, SubmitterName: "alice"}, 1, []int64{7}, 2, false},
	} {
		c.q.Offset, c.q.Limit = off(c.offset), 3
		ts, total, more, err := s.List(ctx, rev, "", false, c.q)
		if err != nil || !slices.Equal(listIDs(ts), c.want) || total != c.total || more != c.more {
			t.Errorf("%s: %v total %d more %v err %v, want %v %d %v", c.name, listIDs(ts), total, more, err, c.want, c.total, c.more)
		}
	}
}

// external 按偏移翻页只含本人，Total 也只统计本人的；范围外项目为空。
func TestListOffsetSubmitterIsolation(t *testing.T) {
	s := newService(t, triageFixture(), nil)
	ctx := context.Background()
	ext := auth.Principal{ID: "u1", Role: auth.RoleExternal, Projects: []string{"demo", "other"}}
	for _, c := range []struct {
		order  string
		offset int
		want   []int64
	}{
		{OrderIDDesc, 0, []int64{6, 3}}, {OrderIDDesc, 2, []int64{1}}, {OrderIDDesc, 4, []int64{}},
		{OrderTriageAsc, 0, []int64{6, 3}}, {OrderTriageAsc, 2, []int64{1}}, {OrderTriageAsc, 4, []int64{}},
	} {
		ts, total, _, err := s.List(ctx, ext, "", true, SearchQuery{Order: c.order, Offset: off(c.offset), Limit: 2})
		if err != nil || !slices.Equal(listIDs(ts), c.want) || total != 3 {
			t.Errorf("%q offset %d: %v total %d err %v, want %v", c.order, c.offset, listIDs(ts), total, err, c.want)
		}
	}
	if ts, total, _, err := s.List(ctx, ext, "", true, SearchQuery{SubmitterName: "alice", Offset: off(0)}); err != nil || len(ts) != 0 || total != 0 {
		t.Errorf("other submitter: %v total %d err %v", listIDs(ts), total, err)
	}
	ext.Projects = []string{"demo"}
	if ts, total, _, err := s.List(ctx, ext, "other", true, SearchQuery{Offset: off(0)}); err != nil || len(ts) != 0 || total != 0 {
		t.Errorf("outside project: %v total %d err %v", listIDs(ts), total, err)
	}
}

func TestListOffsetRejects(t *testing.T) {
	s := newService(t, triageFixture(), nil)
	rev := auth.Principal{ID: "r1", Role: auth.RoleReviewer, Projects: []string{"demo"}}
	for _, c := range []struct {
		name string
		q    SearchQuery
	}{
		{"negative", SearchQuery{Offset: off(-1)}},
		{"negative triage", SearchQuery{Order: OrderTriageAsc, Offset: off(-1)}},
		{"zero with before", SearchQuery{Offset: off(0), BeforeID: 3}},
		{"with before", SearchQuery{Offset: off(2), BeforeID: 3}},
		{"zero with triage cursor", SearchQuery{Order: OrderTriageAsc, Offset: off(0), AfterID: 3, AfterTriage: time.Now()}},
		{"with triage cursor", SearchQuery{Order: OrderTriageAsc, Offset: off(2), AfterID: 3, AfterTriage: time.Now()}},
	} {
		if ts, total, _, err := s.List(context.Background(), rev, "", false, c.q); !errors.Is(err, ErrInvalid) || ts != nil || total != 0 {
			t.Errorf("%s: %v %v %d", c.name, err, ts, total)
		}
	}
}
