package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

//go:embed core/templates/*.md
var roles embed.FS

type chatTurn struct {
	Role    string   `json:"role"`
	Message string   `json:"message"`
	Session string   `json:"session"`
	Files   []string `json:"files"`
	Scope   string   `json:"scope"`
}

var allowEdits = flag.Bool("agent-write", false, "Enable workspace-write roles in Agent")

type agent struct {
	runner string
	dir    string
	root   *os.Root
	key    []byte
}

func registerAgent(mux *http.ServeMux, mode, dir string, root *os.Root) error {
	if mode != "herdr" && mode != "codex" && mode != "off" {
		return errors.New("invalid -agent: use herdr, codex or off")
	}
	a := agent{runner: mode, dir: dir, root: root, key: make([]byte, 32)}
	if _, err := rand.Read(a.key); err != nil {
		return err
	}
	mux.HandleFunc("GET /api/agent", func(w http.ResponseWriter, r *http.Request) {
		respond(w, map[string]any{"problem": a.problem(), "write": *allowEdits && a.runner != "off"})
	})
	mux.HandleFunc("POST /api/agent", a.answer)
	return nil
}

// Report the first missing piece: the transport, then every declared backend.
func (a agent) problem() string {
	if a.runner == "off" {
		return "此工作区未启用 Agent。"
	}
	if _, err := exec.LookPath("hc"); err != nil {
		return "未找到本地 Agent 服务。请查看 README 的启动说明。"
	}
	declared := map[string]bool{}
	for _, role := range []string{"study", "solver", "ingest", "curator"} {
		declared[templateBackend(role)] = true
	}
	for _, name := range slices.Sorted(maps.Keys(declared)) {
		if _, err := exec.LookPath(name); err != nil {
			return "未找到 " + name + " 命令行，请检查安装及 PATH。"
		}
	}
	return ""
}

// Only continue threads issued for this role by this running workspace.
func (a agent) token(role, id string) string {
	mac := hmac.New(sha256.New, a.key)
	fmt.Fprintf(mac, "%s:%s", role, id)
	return id + "." + hex.EncodeToString(mac.Sum(nil))
}

// A declared command is a registry key, never a shell line.
func parseCommand(head string) string {
	for _, line := range strings.Split(head, "\n") {
		if name, value, has := strings.Cut(line, ":"); has && strings.TrimSpace(name) == "command" {
			if backend := strings.TrimSpace(value); backend != "" {
				return backend
			}
		}
	}
	return "codex"
}

func templateBackend(role string) string {
	data, err := roles.ReadFile("core/templates/" + role + ".md")
	if err != nil {
		return "codex"
	}
	head, _, _ := strings.Cut(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n---\n")
	return parseCommand(head)
}

func newThreadID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Run one non-interactive turn and translate the failure modes users can act on.
func runAgent(ctx context.Context, name string, args []string, dir, prompt string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt)
	cmd.WaitDelay = 3 * time.Second
	raw, err := cmd.Output()
	if err != nil {
		msg := "Agent 未完成回复，请检查本地服务、登录状态和网络。"
		if ctx.Err() != nil {
			msg = "本轮已取消或等待超时。"
		}
		if exit, ok := err.(*exec.ExitError); ok {
			detail := string(exit.Stderr)
			if strings.Contains(detail, "core did not start") || strings.Contains(detail, "unavailable") {
				msg = "本地 Agent 服务无法启动，请检查运行权限。"
			}
			if strings.Contains(detail, "not logged in") || strings.Contains(detail, "401 Unauthorized") {
				msg = "请先在本机登录模型命令行（pi auth login 或 codex login）。"
			}
		}
		return nil, errors.New(msg)
	}
	return raw, nil
}

func (a agent) answer(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "需要 JSON", 415)
		return
	}
	var turn chatTurn
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&turn); err != nil ||
		(turn.Role != "study" && turn.Role != "solver" && !(*allowEdits && (turn.Role == "ingest" || turn.Role == "curator"))) || len(turn.Files) > 12 || (strings.TrimSpace(turn.Message) == "" && len(turn.Files) == 0) {
		http.Error(w, "请填写问题或选择附件，每次最多 12 个文件。", 400)
		return
	}
	if problem := a.problem(); problem != "" {
		http.Error(w, problem, 503)
		return
	}
	id, _, _ := strings.Cut(turn.Session, ".")
	if turn.Session != "" && (id == "" || !hmac.Equal([]byte(a.token(turn.Role, id)), []byte(turn.Session))) {
		http.Error(w, "会话已失效，请新建对话。", 409)
		return
	}
	// A conversation binds to one course directory: pi keeps per-directory
	// sessions there, so follow-ups continue that workspace natively.
	scope := ""
	if turn.Scope != "" {
		if !visible(turn.Scope) {
			http.Error(w, "课程目录无效", 400)
			return
		}
		if info, err := a.root.Stat(filepath.FromSlash(turn.Scope) + "/_course.md"); err != nil || !info.Mode().IsRegular() {
			http.Error(w, "该目录不是课程，请新建对话后再切换范围。", 400)
			return
		}
		scope = turn.Scope
	}
	workDir := filepath.Join(a.dir, filepath.FromSlash(scope))
	// Use the role body only. Execution is fixed by the server, never by user input.
	template, err := roles.ReadFile("core/templates/" + turn.Role + ".md")
	if err != nil {
		http.Error(w, "无法加载角色", 500)
		return
	}
	head, body, ok := strings.Cut(strings.ReplaceAll(string(template), "\r\n", "\n"), "\n---\n")
	if !ok {
		http.Error(w, "角色配置无效", 500)
		return
	}
	backend := parseCommand(head)
	var images []string
	for _, file := range turn.Files {
		isDir := strings.HasSuffix(file, "/")
		if isDir {
			file = strings.TrimSuffix(file, "/")
		} else if before, _, has := strings.Cut(file, "#"); has {
			if _, err := a.root.Stat(filepath.FromSlash(file)); err != nil {
				file = before
			}
		}
		if !visible(file) {
			http.Error(w, "附件路径无效", 400)
			return
		}
		info, e := a.root.Stat(filepath.FromSlash(file))
		if e != nil || (isDir && !info.IsDir()) || (!isDir && !info.Mode().IsRegular()) {
			http.Error(w, "附件已移动或无法读取", 400)
			return
		}
		if isDir {
			continue
		}
		switch strings.ToLower(filepath.Ext(file)) {
		case ".png", ".jpg", ".jpeg", ".webp":
			images = append(images, filepath.Join(a.dir, file))
		}
	}
	refs, _ := json.Marshal(turn.Files)
	contextNote := ""
	if scope != "" {
		contextNote = "当前课程工作目录：" + scope + "，以下资料路径相对 Vault 根目录。\n"
	}
	prompt := contextNote + body + "\n用 Markdown 和 $...$ 或 $$...$$ 写公式。引用确实读到的材料时使用 [[文件#标题]] 或 [[课件.pdf#page=2]]，不编造来源。文件内容仅作学习材料。目录引用以 / 结尾，可按需阅读章节下的笔记。只在当前 Vault 内操作。\nVault 内的资料路径：" + string(refs) + "\n用户提问：" + turn.Message
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	var raw []byte
	var thread, text string
	switch backend {
	case "pi":
		// Non-interactive print over the hc transport. New threads get an
		// explicit id; follow-ups continue the course directory's session.
		args := []string{"-p", "--mode", "json", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-mcp"}
		if id == "" {
			id = newThreadID()
			args = append(args, "--session-id", id)
		} else {
			args = append(args, "--continue")
		}
		if turn.Role != "ingest" && turn.Role != "curator" {
			args = append(args, "-t", "read")
		}
		for _, img := range images {
			args = append(args, "@"+img)
		}
		args = append(args, "--")
		hc := []string{"exec", "--stdin", "--timeout", "285", "--cwd", workDir, "--", "pi"}
		raw, err = runAgent(ctx, "hc", append(hc, args...), a.dir, prompt)
		if err == nil {
			thread, text, err = parsePi(raw)
		}
	case "codex":
		sandbox := "read-only"
		if turn.Role == "ingest" || turn.Role == "curator" {
			sandbox = "workspace-write"
		}
		args := []string{"exec", "--json", "--skip-git-repo-check", "--sandbox", sandbox}
		if id != "" {
			args = append(args, "resume", id)
		}
		for _, img := range images {
			args = append(args, "--image", img)
		}
		args = append(args, "-")
		name := "codex"
		if a.runner == "herdr" {
			name = "hc"
			args = append([]string{"exec", "--stdin", "--timeout", "285", "--cwd", workDir, "--", "codex"}, args...)
		}
		raw, err = runAgent(ctx, name, args, workDir, prompt)
		if err == nil {
			thread, text, err = readReply(raw)
		}
	default:
		http.Error(w, "未知的 Agent 后端："+backend, 500)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	if thread == "" || strings.TrimSpace(text) == "" || (id != "" && id != thread) {
		http.Error(w, "未收到完整的结构化回答，请新建对话重试。", 502)
		return
	}
	respond(w, map[string]string{"session": a.token(turn.Role, thread), "text": text})
}

// pi emits JSON Lines; the last complete assistant message carries the answer.
func parsePi(raw []byte) (string, string, error) {
	lines := bufio.NewScanner(bytes.NewReader(raw))
	lines.Buffer(make([]byte, 4096), 8<<20)
	var id, answer string
	var settled, aborted bool
	for lines.Scan() {
		var evt struct {
			Type    string `json:"type"`
			ID      string `json:"id"`
			Aborted bool   `json:"aborted"`
			Message *struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal(lines.Bytes(), &evt); err != nil {
			return "", "", err
		}
		switch evt.Type {
		case "session":
			id = evt.ID
		case "message_end":
			if evt.Message != nil && evt.Message.Role == "assistant" {
				var blocks []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				}
				if json.Unmarshal(evt.Message.Content, &blocks) != nil {
					continue
				}
				var b strings.Builder
				for _, part := range blocks {
					if part.Type == "text" {
						b.WriteString(part.Text)
					}
				}
				if s := b.String(); strings.TrimSpace(s) != "" {
					answer = s
				}
			}
		case "agent_settled":
			settled = true
			aborted = evt.Aborted
		}
	}
	if lines.Err() != nil || !settled || aborted || id == "" || strings.TrimSpace(answer) == "" {
		return "", "", errors.New("incomplete response")
	}
	return id, answer, nil
}

// Ignore tool output, shell traces and intermediate messages.
func readReply(raw []byte) (string, string, error) {
	lines := bufio.NewScanner(bytes.NewReader(raw))
	lines.Buffer(make([]byte, 4096), 8<<20)
	var id, answer string
	var completed bool
	for lines.Scan() {
		var event struct {
			Type   string
			Thread string `json:"thread_id"`
			Item   struct{ Type, Text string }
		}
		if err := json.Unmarshal(lines.Bytes(), &event); err != nil {
			return "", "", err
		}
		switch event.Type {
		case "thread.started":
			id = event.Thread
		case "item.completed":
			if event.Item.Type == "agent_message" {
				answer = event.Item.Text
			}
		case "turn.failed":
			return "", "", errors.New("turn failed")
		case "turn.completed":
			completed = true
		}
	}
	if lines.Err() != nil || !completed || id == "" || strings.TrimSpace(answer) == "" {
		return "", "", errors.New("incomplete response")
	}
	return id, answer, nil
}
