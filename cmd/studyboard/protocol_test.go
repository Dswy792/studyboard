package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVisible(t *testing.T) {
	cases := map[string]bool{
		"课程/条件概率.md":   true,
		"使用指南.md":      true,
		"Inbox/讲义.pdf": true,
		"":             false,
		"..":           false,
		"a/../../b.md": false,
		".obsidian/x":  false,
		"a/.hidden.md": false,
		`C:\notes.md`:  false,
		"a:b.md":       false,
	}
	for in, want := range cases {
		if got := visible(in); got != want {
			t.Errorf("visible(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestSplitFrontmatter(t *testing.T) {
	var p properties
	body, err := splitFrontmatter([]byte("---\ntype: concept\nmastery: 2\n---\n正文"), &p)
	if err != nil || string(body) != "正文" || p.Type != "concept" || p.Mastery == nil || *p.Mastery != 2 {
		t.Fatalf("valid: body=%q err=%v p=%+v", body, err, p)
	}
	body, err = splitFrontmatter([]byte("没有属性"), &p)
	if err != nil || string(body) != "没有属性" {
		t.Fatalf("none: body=%q err=%v", body, err)
	}
	if _, err := splitFrontmatter([]byte("---\ntype: x\n正文"), &p); err == nil {
		t.Fatal("unclosed: want error")
	}
	if _, err := splitFrontmatter([]byte("---\ntype: x\n---"), &p); err != nil {
		t.Fatalf("eof-close: %v", err)
	}
}

func writeVault(t *testing.T) *os.Root {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"课程/测试课/_course.md":      "---\ntype: course\nname: 测试课\n---\n",
		"课程/测试课/01-章节/_index.md": "---\ntype: chapter\n---\n",
		"课程/测试课/01-章节/知识点.md":    "---\ntype: concept\nmastery: 4\nimportance: 5\n---\n内容",
		"课程/测试课/01-章节/未学.md":     "---\ntype: concept\n---\n内容",
		"课程/测试课/考试.md":           "---\ntype: exam\ndate: 2099-01-01T09:00\nscope: [\"01-章节\"]\n---\n",
		"课程/测试课/过期截止.md":         "---\ntype: deadline\ndue: 2026-12-25\n---\n",
		"规划/Daily/2027-01-01.md": "---\ntype: daily\n---\n- [ ] 任务一 📅 2027-01-01 ⏳ 2026-12-31\n- [x] 任务二 ✅ 2026-12-31\n",
		"课程/测试课/01-章节/计划笔记.md":   "---\ntype: plan\n---\n- [ ] 错过的任务 ⏳ 2026-06-01\n- [ ] 未安排的任务\n",
	}
	for name, text := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func TestScanVault(t *testing.T) {
	root := writeVault(t)
	_, o, err := scan(root, time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if o.Today != "2027-01-01" || len(o.Issues) != 0 {
		t.Fatalf("today=%q issues=%v", o.Today, o.Issues)
	}
	c := o.Notes["课程/测试课/01-章节/知识点.md"]
	if c == nil || c.Course != "测试课" || c.Chapter != "01-章节" || c.Mastery == nil || *c.Mastery != 4 {
		t.Fatalf("concept note: %+v", c)
	}
	chapter := o.Notes["课程/测试课/01-章节/_index.md"]
	if chapter == nil || chapter.Total != 2 || chapter.Completed != 1 {
		t.Fatalf("chapter stats: %+v", chapter)
	}
	exam := o.Notes["课程/测试课/考试.md"]
	if exam == nil || exam.Total != 2 || exam.Completed != 1 {
		t.Fatalf("exam stats: %+v", exam)
	}
	events := map[string]event{}
	for _, e := range o.Events {
		if e.Kind == "task" {
			events["task:"+e.Title] = e
		} else {
			events[e.Kind] = e
		}
	}
	if e := events["exam"]; e.Day != "2099-01-01" || e.Clock != "09:00" || e.Days <= 0 {
		t.Fatalf("exam event: %+v", e)
	}
	if e := events["deadline"]; e.State != "overdue" || e.Due != "2026-12-25" {
		t.Fatalf("deadline event: %+v", e)
	}
	if e := events["task:任务一"]; e.State != "" || e.Day != "2027-01-01" || e.Due != "2027-01-01" || e.Planned != "2026-12-31" {
		t.Fatalf("today task: %+v", e)
	}
	if e := events["task:任务二"]; !e.Done || e.State != "done" {
		t.Fatalf("done task: %+v", e)
	}
	if e := events["task:错过的任务"]; e.State != "missed" || e.Planned != "2026-06-01" {
		t.Fatalf("missed task: %+v", e)
	}
	if e := events["task:未安排的任务"]; e.State != "unscheduled" {
		t.Fatalf("unscheduled task: %+v", e)
	}
}
