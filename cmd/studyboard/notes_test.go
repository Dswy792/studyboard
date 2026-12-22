package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestCutFrontmatter(t *testing.T) {
	head, tail, has := cutFrontmatter("---\na: 1\n---\nbody")
	if !has || head != "---\na: 1\n---" || tail != "\nbody" {
		t.Fatalf("cut: has=%v head=%q tail=%q", has, head, tail)
	}
	head, tail, has = cutFrontmatter("---\na: 1\n---")
	if !has || head != "---\na: 1\n---" || tail != "" {
		t.Fatalf("cut eof: has=%v head=%q tail=%q", has, head, tail)
	}
	if _, _, has := cutFrontmatter("正文"); has {
		t.Fatal("cut none: want has=false")
	}
}

func TestPatchMastery(t *testing.T) {
	if got := patchMastery([]byte("---\ntype: concept\nmastery: 1\n---\n正文"), 3); got != "---\ntype: concept\nmastery: 3\n---\n正文" {
		t.Fatalf("replace lf: %q", got)
	}
	if got := patchMastery([]byte("---\r\ntype: concept\r\nmastery: 1\r\n---\r\n正文"), 4); got != "---\r\ntype: concept\r\nmastery: 4\r\n---\r\n正文" {
		t.Fatalf("replace crlf: %q", got)
	}
	if got := patchMastery([]byte("---\ntype: concept\n---\n正文"), 2); got != "---\ntype: concept\nmastery: 2\n---\n正文" {
		t.Fatalf("append: %q", got)
	}
	if got := patchMastery([]byte("正文"), 0); got != "---\nmastery: 0\n---\n\n正文" {
		t.Fatalf("create: %q", got)
	}
}

func newNotesServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	if err := os.MkdirAll(filepath.Join(dir, "课程"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "课程", "知识点.md"), []byte("---\ntype: concept\nmastery: 1\n---\n正文"), 0644); err != nil {
		t.Fatal(err)
	}
	a := &app{root: root, dir: dir}
	mux := http.NewServeMux()
	registerNotes(mux, a)
	return httptest.NewServer(mux), dir
}

func postJSON(t *testing.T, url, body string) *http.Response {
	t.Helper()
	r, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Body.Close() })
	return r
}

func TestMasteryHandler(t *testing.T) {
	ts, dir := newNotesServer(t)
	defer ts.Close()
	note := filepath.Join(dir, "课程", "知识点.md")

	r := postJSON(t, ts.URL+"/api/notes/mastery", `{"path":"课程/知识点.md","value":3}`)
	var out struct {
		Mtime int64 `json:"mtime"`
	}
	if err := json.NewDecoder(r.Body).Decode(&out); err != nil || out.Mtime == 0 {
		t.Fatalf("decode: %v %+v", err, out)
	}
	data, err := os.ReadFile(note)
	if err != nil || !bytes.Contains(data, []byte("mastery: 3")) {
		t.Fatalf("file: %q err=%v", data, err)
	}
	if r := postJSON(t, ts.URL+"/api/notes/mastery", `{"path":"课程/知识点.md","value":9}`); r.StatusCode != 400 {
		t.Fatalf("bad value: %d", r.StatusCode)
	}
	if r := postJSON(t, ts.URL+"/api/notes/mastery", `{"path":"../知识点.md","value":1}`); r.StatusCode != 400 {
		t.Fatalf("escape: %d", r.StatusCode)
	}
	if r := postJSON(t, ts.URL+"/api/notes/mastery", `{"path":"没有.md","value":1}`); r.StatusCode != 404 {
		t.Fatalf("missing: %d", r.StatusCode)
	}
	// mastery 已无锁：不带/带过期 mtime 都应成功（服务端 CAS 自愈）
	if r := postJSON(t, ts.URL+"/api/notes/mastery", `{"path":"课程/知识点.md","value":2,"mtime":1}`); r.StatusCode != 200 {
		t.Fatalf("stale mastery: %d want 200", r.StatusCode)
	}
	data, _ = os.ReadFile(note)
	if !bytes.Contains(data, []byte("mastery: 2")) {
		t.Fatalf("stale mastery content: %q", data)
	}
}

func TestSaveHandler(t *testing.T) {
	ts, dir := newNotesServer(t)
	defer ts.Close()
	note := filepath.Join(dir, "课程", "知识点.md")

	body := `{"path":"课程/知识点.md","text":"---\ntype: concept\nmastery: 1\n---\n新正文","mtime":0}`
	var out struct {
		Mtime int64 `json:"mtime"`
	}
	if err := json.NewDecoder(postJSON(t, ts.URL+"/api/files/content", body).Body).Decode(&out); err != nil || out.Mtime == 0 {
		t.Fatalf("first save: %v %+v", err, out)
	}
	data, _ := os.ReadFile(note)
	if !bytes.Contains(data, []byte("新正文")) {
		t.Fatalf("content: %q", data)
	}
	stale := strings.Replace(body, `"mtime":0`, `"mtime":123`, 1)
	if r := postJSON(t, ts.URL+"/api/files/content", stale); r.StatusCode != 409 {
		t.Fatalf("stale save: %d want 409", r.StatusCode)
	}
	fresh := strings.Replace(body, `"mtime":0`, `"mtime":`+strconv.FormatInt(out.Mtime, 10), 1)
	if r := postJSON(t, ts.URL+"/api/files/content", fresh); r.StatusCode != 200 {
		t.Fatalf("fresh save: %d", r.StatusCode)
	}
	if r := postJSON(t, ts.URL+"/api/files/content", `{"path":"../逃逸.md","text":"x","mtime":0}`); r.StatusCode != 400 {
		t.Fatalf("escape: %d", r.StatusCode)
	}
}
