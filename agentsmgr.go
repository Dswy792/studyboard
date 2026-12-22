package main

// agentsmgr.go —— Agent 注册表与运行时（批次 2）。
//
// 每个课程目录在启动时自动注册一个持久 agent（cwd = 课程目录，pi --continue
// 续接会话），外加一个 Vault 全局 agent（cwd = Vault 根，自动读 AGENTS.md）。
// 注册表持久化在 Vault 的 .studyboard/agents.json——点开头目录不进版本库、
// 不进文件列表。消息端点同步等待 done 事件后返回全文；流式 SSE 在批次 3
// 接入同一事件通道，端点形状不变。

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// AgentConfig 是注册表里的一条持久配置（随 Vault 走）。
type AgentConfig struct {
	Name  string `json:"name"`
	Dir   string `json:"dir"`   // Vault 相对路径；"." = Vault 根
	Tools string `json:"tools"` // full | read | none
}

type agentInstance struct {
	cfg     AgentConfig
	vault   string // Vault 根（绝对路径）
	h       Harness
	started bool
	busy    bool
}

type AgentManager struct {
	vault   string // Vault 根（绝对路径）
	mu      sync.Mutex
	configs []AgentConfig
	inst    map[string]*agentInstance
}

const agentTurnTimeout = 10 * time.Minute

func NewAgentManager(vault string) *AgentManager {
	return &AgentManager{vault: vault, inst: map[string]*agentInstance{}}
}

// AutoRegister 启动时调用：扫 课程/* 的 _course.md，为每门课补一个 agent，
// 加上 Vault 全局 agent；结果合并进持久注册表。
func (m *AgentManager) AutoRegister(writeEnabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.load()
	known := map[string]bool{}
	for _, c := range m.configs {
		known[strings.ToLower(c.Dir)] = true
	}
	add := func(cfg AgentConfig) {
		if !known[strings.ToLower(cfg.Dir)] {
			m.configs = append(m.configs, cfg)
			known[strings.ToLower(cfg.Dir)] = true
		}
	}
	vaultTools := "read"
	if writeEnabled {
		vaultTools = "full"
	}
	add(AgentConfig{Name: "Vault", Dir: ".", Tools: vaultTools})
	courseRoot := filepath.Join(m.vault, "课程")
	entries, err := os.ReadDir(courseRoot)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		rel := filepath.ToSlash(filepath.Join("课程", e.Name()))
		if known[strings.ToLower(rel)] {
			continue
		}
		name, title := courseMeta(filepath.Join(courseRoot, e.Name(), "_course.md"))
		display := title
		if display == "" {
			display = e.Name()
		}
		tools := "read"
		if writeEnabled {
			tools = "full"
		}
		add(AgentConfig{Name: name, Dir: rel, Tools: tools})
		_ = display
	}
	sort.Slice(m.configs, func(i, j int) bool {
		vi, vj := m.configs[i].Dir == ".", m.configs[j].Dir == "."
		if vi != vj {
			return vi
		}
		return m.configs[i].Name < m.configs[j].Name
	})
	m.persist()
}

// courseMeta 从 _course.md 里取 name 与 title（都没有则回退目录名）。
func courseMeta(path string) (string, string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", ""
	}
	var p properties
	if _, err := splitFrontmatter(data, &p); err != nil {
		return "", ""
	}
	if p.Name != "" {
		return p.Name, p.Title
	}
	return p.Title, ""
}

func (m *AgentManager) persist() {
	path := filepath.Join(m.vault, ".studyboard", "agents.json")
	os.MkdirAll(filepath.Dir(path), 0o755)
	b, err := json.MarshalIndent(map[string]any{"agents": m.configs}, "", "  ")
	if err == nil {
		os.WriteFile(path, b, 0o644)
	}
}

func (m *AgentManager) load() {
	path := filepath.Join(m.vault, ".studyboard", "agents.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var saved struct {
		Agents []AgentConfig `json:"agents"`
	}
	if json.Unmarshal(b, &saved) == nil {
		m.configs = saved.Agents
	}
}

func (m *AgentManager) instance(name string) *agentInstance {
	m.mu.Lock()
	defer m.mu.Unlock()
	in := m.inst[name]
	if in == nil {
		for _, c := range m.configs {
			if c.Name == name {
				h := NewHarness("pi", "")
				if h == nil {
					h = NewHCHarness(c.Name)
				}
				in = &agentInstance{cfg: c, vault: m.vault, h: h}
				m.inst[name] = in
				break
			}
		}
	}
	return in
}

// runTurn 发送消息并等 done 事件，返回终稿文本与工具活动。
func (in *agentInstance) runTurn(text string) (map[string]any, error) {
	if !in.started {
		if err := in.h.Start(Scope{Dir: in.cwd(), Tools: in.cfg.Tools}); err != nil {
			return nil, err
		}
		in.started = true
	}
	if err := in.h.Send(text); err != nil {
		return nil, err
	}
	var final string
	var activity []map[string]any
	deadline := time.After(agentTurnTimeout)
	for {
		select {
		case e := <-in.h.Events():
			switch e.Type {
			case "message":
				final = e.Text
			case "tool":
				activity = append(activity, map[string]any{"tool": e.Tool, "detail": e.Detail})
			case "error":
				return nil, errors.New(e.Text)
			case "done":
				out := map[string]any{"text": final}
				if len(activity) > 0 {
					out["activity"] = activity
				}
				return out, nil
			}
		case <-deadline:
			return nil, errors.New("agent 回复超时（10 分钟），可用中止端点停止")
		}
	}
}

func (in *agentInstance) cwd() string {
	return filepath.Join(in.vault, filepath.FromSlash(in.cfg.Dir))
}

// ---------- HTTP 端点 ----------

func (m *AgentManager) handleList(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	type row struct {
		Name  string `json:"name"`
		Dir   string `json:"dir"`
		Tools string `json:"tools"`
		Busy  bool   `json:"busy"`
	}
	rows := make([]row, 0, len(m.configs))
	for _, c := range m.configs {
		in := m.inst[c.Name]
		rows = append(rows, row{Name: c.Name, Dir: c.Dir, Tools: c.Tools, Busy: in != nil && in.busy})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	respond(w, map[string]any{"agents": rows})
}

func (m *AgentManager) handleCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string `json:"name"`
		Dir   string `json:"dir"`
		Tools string `json:"tools"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		http.Error(w, "请求格式无效", 400)
		return
	}
	if in.Name == "" || in.Dir == "" {
		http.Error(w, "name 与 dir 必填", 400)
		return
	}
	switch in.Tools {
	case "", "full", "read", "none":
	default:
		http.Error(w, "tools 应为 full/read/none", 400)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.configs {
		if strings.EqualFold(c.Name, in.Name) {
			http.Error(w, "同名 agent 已存在", 400)
			return
		}
	}
	m.configs = append(m.configs, AgentConfig{Name: in.Name, Dir: in.Dir, Tools: in.Tools})
	m.persist()
	respond(w, map[string]any{"ok": true})
}

func (m *AgentManager) handleMessage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		http.Error(w, "请填写消息内容", 400)
		return
	}
	in := m.instance(name)
	if in == nil {
		http.Error(w, "未找到该 agent", 404)
		return
	}
	in.busy = true
	defer func() { in.busy = false }()
	out, err := in.runTurn(req.Text)
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	respond(w, out)
}

func (m *AgentManager) handleAbort(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	in := m.instance(name)
	if in == nil {
		http.Error(w, "未找到该 agent", 404)
		return
	}
	if err := in.h.Abort(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	respond(w, map[string]any{"ok": true})
}
