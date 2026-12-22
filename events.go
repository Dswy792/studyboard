package main

import (
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	task "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

var taskGoldmark = goldmark.New(goldmark.WithExtensions(extension.TaskList))

var (
	marker = regexp.MustCompile(`(📅|⏳|✅)\s*([0-9]{4}-[0-9]{2}-[0-9]{2})`)
	clock  = regexp.MustCompile(`^([01]?\d|2[0-3]):[0-5]\d(?:\s*[-–~至]\s*(?:[01]?\d|2[0-3]):[0-5]\d)?`)
	wiki   = regexp.MustCompile(`\[\[([^\]\n]+)\]\]`)
)

func stamp(raw string, loc *time.Location) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{time.DateOnly, "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02T15:04:05", time.RFC3339} {
		if t, e := time.ParseInLocation(layout, raw, loc); e == nil {
			return t.In(loc), layout != time.DateOnly
		}
	}
	return time.Time{}, false
}
func dayOffset(from, to string) int {
	a, _ := time.Parse(time.DateOnly, from)
	b, _ := time.Parse(time.DateOnly, to)
	return int(b.Sub(a).Hours() / 24)
}
func (o *overview) collect(n *note, p properties, r rule, body []byte, now time.Time) {
	raw := p.Fields[r.Date].Value
	var daily string
	closed := p.Status == "done" || p.Status == "completed" || p.Status == "已完成"
	if p.Status == "cancelled" || p.Status == "canceled" || p.Status == "已取消" {
		return
	}
	if r.View == "daily" || r.View == "deadline" || r.View == "exam" {
		if raw == "" && r.View == "daily" {
			raw = basename(n.Path)
		}
		when, timed := stamp(raw, now.Location())
		if when.IsZero() {
			o.warn(n.Path, "请检查日期字段 "+r.Date)
		} else if r.View == "daily" {
			daily = when.Format(time.DateOnly)
		} else {
			day := when.Format(time.DateOnly)
			ev := event{Kind: r.View, Path: n.Path, Title: n.Title, Day: day, Done: closed, Days: dayOffset(o.Today, day)}
			if timed {
				ev.Clock = when.Format("15:04")
			}
			if r.View == "deadline" {
				ev.Due = day
				if day < o.Today || timed && now.After(when) {
					ev.State = "overdue"
				}
			} else if day < o.Today {
				ev.State = "past"
			}
			if closed {
				ev.State = "done"
			}
			o.Events = append(o.Events, ev)
		}
	}
	if !r.Tasks && !strings.Contains(string(body), "#todo") {
		return
	}
	parser := taskGoldmark.Parser()
	doc := parser.Parse(text.NewReader(body))
	ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		box, ok := node.(*task.TaskCheckBox)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		parent := box.Parent()
		if parent == nil || parent.Lines().Len() == 0 {
			return ast.WalkContinue, nil
		}
		seg := parent.Lines().At(0)
		line := strings.TrimSpace(string(seg.Value(body)))
		if len(line) < 3 {
			return ast.WalkContinue, nil
		}
		line = strings.TrimSpace(line[3:])
		local, global := false, false
		for _, tag := range strings.Fields(line) {
			if tag == "#local" {
				local = true
			}
			if tag == "#todo" {
				global = true
			}
		}
		if local || (!r.Tasks && !global) {
			return ast.WalkContinue, nil
		}
		ev := event{Path: n.Path, Kind: "task", At: int(seg.Start), Planned: daily, Done: box.IsChecked}
		for _, m := range marker.FindAllStringSubmatch(line, -1) {
			if _, err := time.Parse(time.DateOnly, m[2]); err != nil {
				o.warn(n.Path, "无效日期 "+m[2])
				continue
			}
			switch m[1] {
			case "⏳":
				ev.Planned = m[2]
			case "📅":
				ev.Due = m[2]
			}
		}
		line = marker.ReplaceAllString(line, "")
		fields := strings.Fields(line)
		clean := fields[:0]
		for _, f := range fields {
			switch f {
			case "#todo", "#local":
			case "⏫", "🔼", "🔽":
				ev.Priority = f
			default:
				clean = append(clean, f)
			}
		}
		line = strings.Join(clean, " ")
		ev.Clock = clock.FindString(line)
		line = strings.TrimSpace(strings.TrimPrefix(line, ev.Clock))
		if len(ev.Clock) > 1 && ev.Clock[1] == ':' {
			ev.Clock = "0" + ev.Clock
		}
		ev.Title = wiki.ReplaceAllStringFunc(line, func(link string) string {
			name, alias, has := strings.Cut(link[2:len(link)-2], "|")
			if has {
				return alias
			}
			return path.Base(name)
		})
		if ev.Title == "" {
			return ast.WalkContinue, nil
		}
		ev.Day = ev.Planned
		if ev.Day == "" || ev.Due != "" && ev.Due < ev.Day {
			ev.Day = ev.Due
		}
		if ev.Day != "" {
			ev.Days = dayOffset(o.Today, ev.Day)
		}
		switch {
		case ev.Done:
			ev.State = "done"
		case ev.Due != "" && ev.Due < o.Today:
			ev.State = "overdue"
		case ev.Due == o.Today:
			ev.Day = o.Today
			ev.Days = 0
		case ev.Planned != "" && ev.Planned < o.Today:
			ev.State = "missed"
		case ev.Day == "":
			ev.State = "unscheduled"
		}
		if n.View == "plan" || n.View == "deadline" || n.View == "daily" {
			n.Total++
			if ev.Done {
				n.Completed++
			}
		}
		if !closed {
			o.Events = append(o.Events, ev)
		}
		return ast.WalkContinue, nil
	})
}
