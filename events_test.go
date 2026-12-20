package main

import (
	"strings"
	"testing"
	"time"
)

func runCollect(t *testing.T, body string, now time.Time) (*note, []event) {
	t.Helper()
	o := &overview{Today: now.Format(time.DateOnly), Notes: map[string]*note{}, Events: []event{}, Issues: []string{}}
	n := &note{Path: "课程/测试课/复习计划.md", View: "plan"}
	o.collect(n, n2p(n), rule{View: "plan", Tasks: true}, []byte(body), now)
	return n, o.Events
}

// collect 只用 properties.Fields 与 Status；计划笔记两者皆零值。
func n2p(n *note) properties {
	return properties{}
}

func TestCollectMatrix(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	body := strings.Join([]string{
		"- [ ] 作业一 📅 2026-12-20",
		"- [ ] 作业二 📅 2027-01-01",
		"- [ ] 作业三 ⏳ 2026-06-01",
		"- [ ] 自由任务",
		"- [x] 已完成 ✅ 2026-12-31",
		"- [ ] 09:30-11:00 带钟点 📅 2027-01-01",
		"- [ ] 看 [[条件概率]] ⏳ 2027-01-03",
		"- [ ] 高优先 ⏫ 📅 2026-12-01",
		"- [ ] 私事 #local",
		"",
		"正文不含任务",
	}, "\n")
	n, events := runCollect(t, body, now)
	byTitle := map[string]event{}
	for _, e := range events {
		byTitle[e.Title] = e
	}
	if len(events) != 8 {
		t.Fatalf("events: %d (%v)", len(events), byTitle)
	}
	if e := byTitle["作业一"]; e.State != "overdue" || e.Due != "2026-12-20" {
		t.Fatalf("overdue: %+v", e)
	}
	if e := byTitle["作业二"]; e.State != "" || e.Day != "2027-01-01" || e.Days != 0 {
		t.Fatalf("due today: %+v", e)
	}
	if e := byTitle["作业三"]; e.State != "missed" || e.Planned != "2026-06-01" {
		t.Fatalf("missed: %+v", e)
	}
	if e := byTitle["自由任务"]; e.State != "unscheduled" {
		t.Fatalf("unscheduled: %+v", e)
	}
	if e := byTitle["已完成"]; !e.Done || e.State != "done" {
		t.Fatalf("done: %+v", e)
	}
	if e := byTitle["带钟点"]; e.Clock != "09:30-11:00" || e.Due != "2027-01-01" {
		t.Fatalf("clock: %+v", e)
	}
	if e := byTitle["看 条件概率"]; e.Planned != "2027-01-03" || e.State != "" {
		t.Fatalf("wiki title: %+v", e)
	}
	if e := byTitle["高优先"]; e.Priority != "⏫" || e.State != "overdue" {
		t.Fatalf("priority: %+v", e)
	}
	if _, ok := byTitle["私事"]; ok {
		t.Fatal("#local task must stay local")
	}
	if n.Total != 8 || n.Completed != 1 {
		t.Fatalf("plan counters: total=%d completed=%d", n.Total, n.Completed)
	}
}

func TestCollectTodoOptIn(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	// 非 collect_tasks 类型：无 #todo 不收录，有 #todo 收录。
	o := &overview{Today: now.Format(time.DateOnly), Notes: map[string]*note{}, Events: []event{}, Issues: []string{}}
	n := &note{Path: "p.md"}
	o.collect(n, properties{}, rule{}, []byte("- [ ] 无标记任务"), now)
	if len(o.Events) != 0 {
		t.Fatalf("opt-out: %+v", o.Events)
	}
	o.collect(n, properties{}, rule{}, []byte("- [ ] 标记任务 #todo"), now)
	if len(o.Events) != 1 || o.Events[0].Title != "标记任务" {
		t.Fatalf("opt-in: %+v", o.Events)
	}
}
