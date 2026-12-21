package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// buildFakePi 用 go build 造一个跨平台的假 pi 可执行文件。
func buildFakePi(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "fakepi")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, "./testdata/fakepi")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("构建 fakepi: %v\n%s", err, out)
	}
	return bin
}

func TestPiHarnessNormalize(t *testing.T) {
	h := NewPiHarness("", "")
	h.bin = buildFakePi(t)
	if err := h.Start(Scope{Dir: t.TempDir(), Tools: "full"}); err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := h.Send("测试"); err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	done := false
	deadline := time.After(5 * time.Second)
	for !done {
		select {
		case e := <-h.Events():
			switch e.Type {
			case "delta":
				got.WriteString(e.Text)
			case "done":
				done = true
			}
		case <-deadline:
			t.Fatalf("超时，已收集 %q", got.String())
		}
	}
	if got.String() != "你好" {
		t.Fatalf("增量拼接: %q", got.String())
	}
}

func TestPiHarnessAbort(t *testing.T) {
	h := NewPiHarness("", "")
	h.bin = buildFakePi(t)
	if err := h.Start(Scope{Dir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := h.Abort(); err != nil {
		t.Fatalf("abort: %v", err)
	}
}
