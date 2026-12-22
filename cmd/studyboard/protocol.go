package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

type rule struct {
	View  string `yaml:"view"`
	Date  string `yaml:"date_field"`
	Tasks bool   `yaml:"collect_tasks"`
}
type protocol struct {
	Types   map[string]rule `yaml:"types"`
	Exclude []string        `yaml:"exclude"`
}
type properties struct {
	Type       string
	Name       string
	Title      string
	Course     string
	Chapter    string
	Status     string
	Location   string
	Scope      []string
	Mastery    *int
	Importance int
	Start      string
	End        string
	Fields     map[string]yaml.Node `yaml:",inline"`
}
type note struct {
	Path       string   `json:"path"`
	Title      string   `json:"title"`
	Course     string   `json:"course"`
	Chapter    string   `json:"chapter,omitempty"`
	View       string   `json:"view"`
	Mastery    *int     `json:"mastery,omitempty"`
	Importance int      `json:"importance,omitempty"`
	Total      int      `json:"total"`
	Completed  int      `json:"completed"`
	Mtime      int64    `json:"mtime,omitempty"`
	Start      string   `json:"start,omitempty"`
	End        string   `json:"end,omitempty"`
	Location   string   `json:"location,omitempty"`
	Scope      []string `json:"scope,omitempty"`
}
type event struct {
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Path     string `json:"path"`
	At       int    `json:"at,omitempty"`
	Course   string `json:"course"`
	Day      string `json:"day"`
	Clock    string `json:"clock,omitempty"`
	Due      string `json:"due,omitempty"`
	Planned  string `json:"planned,omitempty"`
	Done     bool   `json:"done"`
	State    string `json:"state"`
	Days     int    `json:"days"`
	Priority string `json:"priority,omitempty"`
}
type overview struct {
	Today  string           `json:"today"`
	Notes  map[string]*note `json:"notes"`
	Events []event          `json:"events"`
	Issues []string         `json:"issues"`
}
type source struct {
	path  string
	props properties
	rule  rule
	mtime int64
}

func readMarkdown(root *os.Root, file string, limit int64) ([]byte, error) {
	f, err := root.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("文件超过索引上限")
	}
	return bytes.TrimPrefix(bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")), []byte("\xef\xbb\xbf")), err
}
func splitFrontmatter(data []byte, p *properties) ([]byte, error) {
	if !bytes.HasPrefix(data, []byte("---\n")) {
		return data, nil
	}
	end := bytes.Index(data[3:], []byte("\n---\n"))
	if end < 0 {
		if !bytes.HasSuffix(data, []byte("\n---")) {
			return nil, errors.New("属性区缺少结束标记")
		}
		end = len(data) - 7
	}
	return data[min(len(data), end+8):], yaml.Unmarshal(data[3:end+3], p)
}
func (o *overview) warn(file, msg string) { o.Issues = append(o.Issues, file+" · "+msg) }

// defaultProtocol is the built-in mapping; the vault's protocol.config.yaml overrides it.
func defaultProtocol() protocol {
	return protocol{
		Types: map[string]rule{
			"resource":   {View: "resource"},
			"course":     {View: "course"},
			"chapter":    {View: "chapter"},
			"concept":    {View: "concept"},
			"exam":       {View: "exam", Date: "date"},
			"deadline":   {View: "deadline", Date: "due", Tasks: true},
			"assignment": {View: "deadline", Date: "due", Tasks: true},
			"slides":     {View: "deadline", Date: "present_at", Tasks: true},
			"plan":       {View: "plan", Tasks: true},
			"daily":      {View: "daily", Date: "date", Tasks: true},
		},
		Exclude: []string{"Inbox", "00-Inbox", "Templates", "99-Templates", "模板", "99-模板", ".obsidian"},
	}
}

func (o *overview) loadConfig(root *os.Root) protocol {
	cfg := defaultProtocol()
	if data, err := readMarkdown(root, "protocol.config.yaml", 256<<10); err == nil {
		var custom protocol
		if yaml.Unmarshal(data, &custom) != nil {
			o.warn("protocol.config.yaml", "配置无法解析，已使用默认值")
			return cfg
		}
		for k, v := range custom.Types {
			cfg.Types[k] = v
		}
		if custom.Exclude != nil {
			cfg.Exclude = custom.Exclude
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		o.warn("protocol.config.yaml", "无法读取配置")
	}
	return cfg
}

func basename(file string) string { return strings.TrimSuffix(path.Base(file), path.Ext(file)) }
func label(s string) string {
	if strings.HasPrefix(s, "[[") && strings.HasSuffix(s, "]]") {
		name, _, _ := strings.Cut(s[2:len(s)-2], "|")
		return path.Base(strings.TrimSuffix(name, ".md"))
	}
	return strings.TrimSpace(s)
}
func inherit(dir string, values map[string]string) string {
	for dir != "." && dir != "/" {
		if v := values[dir]; v != "" {
			return v
		}
		dir = path.Dir(dir)
	}
	return values["."]
}
func scan(root *os.Root, now time.Time) ([]string, overview, error) {
	o := overview{now.Format(time.DateOnly), map[string]*note{}, []event{}, []string{}}
	cfg := o.loadConfig(root)
	files := []string{}
	sources := []source{}
	courses := map[string]string{}
	chapters := map[string]string{}
	err := fs.WalkDir(root.FS(), ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			if file == "." {
				return err
			}
			o.warn(file, "无法读取")
			return nil
		}
		if file == "." {
			return nil
		}
		if !visible(file) || d.Name() == "node_modules" {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		files = append(files, file)
		if !strings.EqualFold(path.Ext(file), ".md") {
			return nil
		}
		for _, part := range strings.Split(path.Dir(file), "/") {
			if slices.Contains(cfg.Exclude, part) {
				return nil
			}
		}
		b, err := readMarkdown(root, file, 4<<20)
		if err != nil {
			o.warn(file, "无法索引或大于 4 MiB")
			return nil
		}
		var p properties
		body, err := splitFrontmatter(b, &p)
		if err != nil {
			o.warn(file, "笔记属性格式有误")
			return nil
		}
		dir := path.Dir(file)
		if p.Type == "" {
			switch basename(file) {
			case "_course":
				p.Type = "course"
			case "_index":
				p.Type = "chapter"
			default:
				if _, err := time.Parse(time.DateOnly, basename(file)); err == nil && strings.EqualFold(path.Base(dir), "Daily") {
					p.Type = "daily"
				}
			}
		}
		rule := cfg.Types[p.Type]
		title := p.Title
		if title == "" {
			title = p.Name
		}
		if title == "" {
			title = basename(file)
			if title == "_course" || title == "_index" {
				title = path.Base(dir)
			}
		}
		switch rule.View {
		case "course":
			courses[dir] = title
		case "chapter":
			chapters[dir] = title
		}
		if rule.View == "" && !rule.Tasks && !bytes.Contains(body, []byte("#todo")) {
			return nil
		}
		if p.Mastery != nil && (*p.Mastery < 0 || *p.Mastery > 4) {
			o.warn(file, "掌握度应为 0–4")
			p.Mastery = nil
		}
		if p.Importance < 1 || p.Importance > 5 {
			p.Importance = 3
		}
		mtime := int64(0)
		if info, e := d.Info(); e == nil {
			mtime = info.ModTime().UnixNano()
		}
		n := &note{Path: file, Title: title, View: rule.View, Mastery: p.Mastery, Importance: p.Importance, Location: p.Location, Scope: p.Scope, Start: p.Start, End: p.End, Mtime: mtime}
		o.Notes[file] = n
		sources = append(sources, source{file, p, rule, mtime})
		o.collect(n, p, rule, body, now)
		return nil
	})
	if err != nil {
		return nil, o, err
	}
	var concepts []*note
	for _, s := range sources {
		dir := path.Dir(s.path)
		n := o.Notes[s.path]
		n.Course = label(s.props.Course)
		if n.Course == "" {
			n.Course = inherit(dir, courses)
		}
		if n.Course == "" {
			parts := strings.Split(dir, "/")
			for i, x := range parts {
				if (x == "课程" || x == "01-课程") && i+1 < len(parts) {
					n.Course = parts[i+1]
					break
				}
			}
		}
		n.Chapter = label(s.props.Chapter)
		if n.Chapter == "" {
			n.Chapter = inherit(dir, chapters)
		}
		if n.Chapter == "" {
			n.Chapter = path.Base(dir)
		}
		if n.View == "concept" {
			concepts = append(concepts, n)
		}
	}
	for _, s := range sources {
		n := o.Notes[s.path]
		if n.View != "exam" && n.View != "course" && n.View != "chapter" {
			continue
		}
		if n.Course == "" {
			o.warn(n.Path, "缺少课程归属")
			continue
		}
		for _, c := range concepts {
			if c.Course != n.Course || n.View == "chapter" && c.Chapter != n.Chapter {
				continue
			}
			if n.View == "exam" && len(n.Scope) > 0 && !slices.ContainsFunc(n.Scope, func(x string) bool {
				name := label(x)
				return name == c.Chapter || name == path.Base(path.Dir(c.Path)) || name == c.Title || name == basename(c.Path)
			}) {
				continue
			}
			n.Total++
			if c.Mastery != nil && *c.Mastery >= 3 {
				n.Completed++
			}
		}
		if n.View == "exam" && len(n.Scope) > 0 && n.Total == 0 {
			o.warn(n.Path, "考试范围未匹配知识点")
		}
	}
	for i, e := range o.Events {
		o.Events[i].Course = o.Notes[e.Path].Course
	}
	slices.SortStableFunc(o.Events, func(a, b event) int {
		if x := strings.Compare(a.Day, b.Day); x != 0 {
			return x
		}
		if (a.Clock == "") != (b.Clock == "") {
			if a.Clock == "" {
				return 1
			}
			return -1
		}
		return strings.Compare(a.Clock, b.Clock)
	})
	return files, o, nil
}
