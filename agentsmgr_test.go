package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

// fakeHarness 是 Harness 的测试替身：收到 Send 立即回放
// 增量 → 整段 → done 的标准事件序列。
type fakeHarness struct {
	events chan AgentEvent
	sent   []string
}

func newFakeHarness() *fakeHarness {
	return &fakeHarness{events: make(chan AgentEvent, 16)}
}

func (f *fakeHarness) Start(Scope) error         { return nil }
func (f *fakeHarness) Events() <-chan AgentEvent { return f.events }
func (f *fakeHarness) Abort() error              { return nil }
func (f *fakeHarness) Close() error              { close(f.events); return nil }
func (f *fakeHarness) Send(msg string) error {
	f.sent = append(f.sent, msg)
	f.events <- AgentEvent{Type: "delta", Text: "回"}
	f.events <- AgentEvent{Type: "message", Text: "回复正文"}
	f.events <- AgentEvent{Type: "done"}
	return nil
}

func newTestManager(t *testing.T) (*AgentManager, string) {
	t.Helper()
	dir := t.TempDir()
	course := filepath.Join(dir, "课程", "测试课")
	os.MkdirAll(course, 0o755)
	os.WriteFile(filepath.Join(course, "_course.md"),
		[]byte("---\ntype: course\nname: 测试课\ntitle: 测试课\n---\n"), 0o644)
	m := NewAgentManager(dir)
	return m, dir
}

func TestAutoRegisterCourses(t *testing.T) {
	m, dir := newTestManager(t)
	m.AutoRegister(false)
	found := false
	for _, c := range m.configs {
		if c.Dir == "课程/测试课" && c.Name == "测试课" {
			found = true
		}
		if c.Dir == "." && c.Name != "Vault" {
			t.Fatalf("全局 agent 缺失: %+v", m.configs)
		}
	}
	if !found {
		t.Fatal("课程 agent 未自动注册")
	}
	if _, err := os.Stat(filepath.Join(dir, ".studyboard", "agents.json")); err != nil {
		t.Fatal("注册表未持久化")
	}
}

func TestAgentMessageEndpoint(t *testing.T) {
	m, dir := newTestManager(t)
	inst := &agentInstance{cfg: AgentConfig{Name: "测试", Dir: "."}, vault: dir, h: newFakeHarness()}
	m.mu.Lock()
	m.configs = append(m.configs, inst.cfg)
	m.inst["测试"] = inst
	m.mu.Unlock()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/agents/{name}/messages", m.handleMessage)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	r, err := http.Post(srv.URL+"/api/agents/"+url.PathEscape("测试")+"/messages", "application/json", bytes.NewReader([]byte(`{"text":"你好"}`)))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Text string `json:"text"`
	}
	json.NewDecoder(r.Body).Decode(&out)
	if out.Text != "回复正文" {
		t.Fatalf("text: %q", out.Text)
	}
	if len(inst.h.(*fakeHarness).sent) != 1 || inst.h.(*fakeHarness).sent[0] != "你好" {
		t.Fatalf("sent: %v", inst.h.(*fakeHarness).sent)
	}
}
