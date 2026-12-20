package main

import (
	"crypto/rand"
	"strings"
	"testing"
)

var piStream = strings.Join([]string{
	`{"type":"session","id":"s1","version":3}`,
	`{"type":"message_end","message":{"role":"system","content":"sys"}}`,
	`{"type":"message_end","message":{"role":"user","content":[{"type":"text","text":"问"}]}}`,
	`{"type":"message_end","message":{"role":"assistant","content":[{"type":"thinking","text":"嗯"},{"type":"text","text":"答案"}]}}`,
	`{"type":"agent_settled","aborted":false}`,
}, "\n")

func TestParsePi(t *testing.T) {
	id, text, err := parsePi([]byte(piStream))
	if err != nil || id != "s1" || text != "答案" {
		t.Fatalf("parsePi: id=%q text=%q err=%v", id, text, err)
	}
	noEnd := strings.Replace(piStream, "\n"+`{"type":"agent_settled","aborted":false}`, "", 1)
	if _, _, err := parsePi([]byte(noEnd)); err == nil {
		t.Fatal("unsettled: want error")
	}
	aborted := strings.Replace(piStream, `"aborted":false`, `"aborted":true`, 1)
	if _, _, err := parsePi([]byte(aborted)); err == nil {
		t.Fatal("aborted: want error")
	}
	if _, _, err := parsePi([]byte("{broken")); err == nil {
		t.Fatal("broken json: want error")
	}
}

func TestReadReply(t *testing.T) {
	raw := []byte(strings.Join([]string{
		`{"type":"thread.started","thread_id":"t9"}`,
		`{"type":"item.started","item":{"type":"command_execution"}}`,
		`{"type":"item.completed","item":{"type":"agent_message","text":"你好"}}`,
		`{"type":"turn.completed"}`,
	}, "\n"))
	id, text, err := readReply(raw)
	if err != nil || id != "t9" || text != "你好" {
		t.Fatalf("readReply: id=%q text=%q err=%v", id, text, err)
	}
	failed := strings.Replace(string(raw), `"turn.completed"`, `"turn.failed"`, 1)
	if _, _, err := readReply([]byte(failed)); err == nil {
		t.Fatal("failed turn: want error")
	}
	if _, _, err := readReply(nil); err == nil {
		t.Fatal("empty: want error")
	}
}

func TestParseCommand(t *testing.T) {
	if got := parseCommand("---\ndescription: 学习问答\ncommand: pi\n---"); got != "pi" {
		t.Fatalf("declared: %q", got)
	}
	if got := parseCommand("---\ncommand:   codex  \n---"); got != "codex" {
		t.Fatalf("spaces: %q", got)
	}
	if got := parseCommand("---\ndescription: x\n---"); got != "codex" {
		t.Fatalf("default: %q", got)
	}
}

func TestTemplateBackendsDeclared(t *testing.T) {
	for _, role := range []string{"study", "solver", "ingest", "curator"} {
		if got := templateBackend(role); got != "pi" {
			t.Errorf("templateBackend(%q) = %q, want pi", role, got)
		}
	}
}

func TestSessionToken(t *testing.T) {
	a := agent{key: make([]byte, 32)}
	if _, err := rand.Read(a.key); err != nil {
		t.Fatal(err)
	}
	tok := a.token("study", "t1")
	id, _, _ := strings.Cut(tok, ".")
	if id != "t1" || a.token("study", "t1") != tok {
		t.Fatalf("token roundtrip: %q", tok)
	}
	if a.token("solver", "t1") == tok {
		t.Fatal("token must bind the role")
	}
}
