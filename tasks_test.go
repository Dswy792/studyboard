package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestTasksHandler(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	a := &app{root: root, dir: dir}
	mux := http.NewServeMux()
	registerTasks(mux, a)
	ts := httptest.NewServer(mux)
	defer ts.Close()
	note := filepath.Join(dir, "复习计划.md")

	body := `{"path":"复习计划.md","items":[
		{"text":"复习 贝叶斯公式","planned":"2027-01-05"},
		{"text":"- [x] 邪恶行","planned":"bad-date"},
		{"text":""}
	]}`
	r := postJSON(t, ts.URL+"/api/tasks", body)
	var out struct {
		Appended int `json:"appended"`
	}
	if err := json.NewDecoder(r.Body).Decode(&out); err != nil || out.Appended != 2 {
		t.Fatalf("create: %v %+v", err, out)
	}
	data, err := os.ReadFile(note)
	if err != nil {
		t.Fatal(err)
	}
	want := "---\ntype: plan\n---\n\n# 复习计划\n\n- [ ] 复习 贝叶斯公式 ⏳ 2027-01-05\n- [ ] 邪恶行\n"
	if !bytes.Equal(data, []byte(want)) {
		t.Fatalf("seeded note:\n got %q\nwant %q", data, want)
	}

	r = postJSON(t, ts.URL+"/api/tasks", `{"path":"复习计划.md","items":[{"text":"第二轮"}]}`)
	if r.StatusCode != 200 {
		t.Fatalf("append: %d", r.StatusCode)
	}
	data, _ = os.ReadFile(note)
	if !bytes.Contains(data, []byte("- [ ] 第二轮")) || !bytes.Contains(data, []byte("贝叶斯公式")) {
		t.Fatalf("append content: %q", data)
	}
	if r := postJSON(t, ts.URL+"/api/tasks", `{"path":"复习计划.md","items":[]}`); r.StatusCode != 400 {
		t.Fatalf("empty items: %d", r.StatusCode)
	}
	if r := postJSON(t, ts.URL+"/api/tasks", `{"path":"../逃逸.md","items":[{"text":"x"}]}`); r.StatusCode != 400 {
		t.Fatalf("escape: %d", r.StatusCode)
	}
}
