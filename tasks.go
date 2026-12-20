package main

import (
	"errors"
	"io/fs"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
)

// tasks.go writes agent-proposed todos back into a plan note. It is
// isomorphic to upload.go — one route, one policy file — but it extends an
// existing Markdown note (or seeds a plan note) instead of storing uploads.
// Lines are sanitized server-side: the model output is never trusted as-is.

var (
	plannedDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	listMarker  = regexp.MustCompile(`^[-*+]\s+(\[[ xX]\]\s+)?`)
)

func registerTasks(mux *http.ServeMux, a *app) {
	mux.HandleFunc("POST /api/tasks", appendTasks(a))
}

func appendTasks(a *app) http.HandlerFunc {
	type req struct {
		Path  string     `json:"path"`
		Items []taskItem `json:"items"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		in, ok := decodeBody[req](w, r, 64<<10)
		if !ok {
			return
		}
		if len(in.Items) == 0 || len(in.Items) > 20 {
			http.Error(w, "任务数量应为 1–20", 400)
			return
		}
		if !visible(in.Path) || !strings.HasSuffix(strings.ToLower(in.Path), ".md") {
			http.Error(w, "路径无效", 400)
			return
		}
		lines := make([]string, 0, len(in.Items))
		for _, it := range in.Items {
			text := strings.TrimSpace(listMarker.ReplaceAllString(strings.TrimSpace(it.Text), ""))
			if text == "" || len(text) > 200 {
				continue
			}
			if plannedDate.MatchString(it.Planned) {
				text += " ⏳ " + it.Planned
			}
			lines = append(lines, "- [ ] "+text)
		}
		if len(lines) == 0 {
			http.Error(w, "没有可写入的任务", 400)
			return
		}
		slash := filepath.FromSlash(in.Path)
		data, err := readRaw(a.root, slash, 4<<20)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				http.Error(w, "无法读取目标笔记", 400)
				return
			}
			// Seed a minimal plan note; inside a course dir it inherits course.
			data = []byte("---\ntype: plan\n---\n\n# 复习计划\n\n" + strings.Join(lines, "\n") + "\n")
		} else {
			text := string(data)
			if !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			text += "\n" + strings.Join(lines, "\n") + "\n"
			data = []byte(text)
		}
		mtime, err := writeNote(a.root, in.Path, string(data))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		respond(w, map[string]any{"path": in.Path, "appended": len(lines), "mtime": mtime})
	}
}

type taskItem struct {
	Text    string `json:"text"`
	Planned string `json:"planned"`
}
