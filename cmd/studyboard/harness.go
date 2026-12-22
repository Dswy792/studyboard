package main

// harness.go —— 传输层抽象（批次 1 核心）。
//
// 设计目标：StudyBoard 的 agent 层不直接依赖任何模型 CLI。每种 agent harness
// （pi、codex、未来的其他框架）各自实现 Harness 接口，把自己 CLI 的进程形态、
// 参数构造与输出协议归一化为统一的事件流。web 端与上层只面对 Harness。
//
// 两条已定原则：
//   1. 会话持久性不依赖进程：会话真源在 pi 的 session 文件里，按 cwd 续接
//      （--continue 与 session-id 绑定同构）。进程死亡/服务重启 → 重新
//      Start 即恢复全部上下文。
//   2. cwd 即作用域：课程目录 = 课程 agent 的边界；Vault 根 = 全局 agent。
//
// 注册与路由：harness 注册表（本文件底部）按名字给出适配器；未注册的
// harness 名统一走 HC 托底（有专门走专门，无专门走 hc）。

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// AgentEvent 是归一化后的事件。各适配器负责把自家 CLI 的原始输出映射到这里，
// web 端（SSE）与上层只认这一种事件。
type AgentEvent struct {
	Type   string `json:"type"`             // delta | thinking | tool | message | done | error
	Text   string `json:"text,omitempty"`   // delta 的增量文本 / message 的完整文本
	Tool   string `json:"tool,omitempty"`   // tool 事件：工具名
	Detail string `json:"detail,omitempty"` // tool 事件：目标描述（如 读 第18讲 p23）
	Done   bool   `json:"done,omitempty"`   // done 事件：是否被中止
}

// Scope 描述一个 agent 的作用域：工作目录即会话键（-c 同构），Tools 是
// 工具档位（full / read / none），Provider/Model 为空时用 pi 默认值。
type Scope struct {
	Dir      string
	Tools    string // full | read | none
	Provider string
	Model    string
}

// Harness 是一个可持久对话的 agent 适配器。实现约定：
//   - 只用 argv 数组构造子进程，不经 shell，不生成落盘脚本（跨平台不变式）；
//   - Start 幂等恢复：重复调用等价于续接同一会话；
//   - Send 不等待模型完成——完成与否通过 Events 通知（done 事件）；
//   - 适配器不得要求调用方管理任何进程外状态。
type Harness interface {
	Start(scope Scope) error
	Send(userMsg string) error
	Events() <-chan AgentEvent
	Abort() error
	Close() error
}

// ---------- pi 专属适配器（--mode rpc） ----------

// PiHarness 通过 pi --mode rpc 驱动 pi（长驻子进程，JSONL over stdio）。
// 会话按 cwd 落在 pi 的 session 目录里：--continue 让每轮都续接本课程目录
// 下的最近会话。事件归一化：text_delta → delta；message_end(assistant) →
// message；agent_settled → done。
type PiHarness struct {
	scope    Scope
	provider string
	model    string
	bin      string // pi 可执行文件（测试可替换为假脚本）

	mu     sync.Mutex
	stdin  io.WriteCloser
	cmd    *exec.Cmd
	events chan AgentEvent
	seq    int
}

func NewPiHarness(provider, model string) *PiHarness {
	return &PiHarness{provider: provider, model: model, bin: "pi"}
}

func (h *PiHarness) Start(scope Scope) error {
	h.scope = scope
	args := []string{"--mode", "rpc", "--continue"}
	if h.provider != "" {
		args = append(args, "--provider", h.provider)
	}
	if h.model != "" {
		args = append(args, "--model", h.model)
	}
	switch h.scope.Tools {
	case "read":
		args = append(args, "-t", "read")
	case "none":
		args = append(args, "-nt")
	}
	h.cmd = exec.Command(h.bin, args...)
	h.cmd.Dir = h.scope.Dir
	stdin, err := h.cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := h.cmd.StdoutPipe()
	if err != nil {
		return err
	}
	h.stdin = stdin
	h.events = make(chan AgentEvent, 256)
	if err := h.cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() {
		h.cmd.Wait()
		close(exited)
	}()
	go h.readEvents(stdout, exited)
	return nil
}

// Send 投递一条用户消息。返回只代表投递成功（pi 已接受/排队），
// 模型完成经 Events 的 done 事件通知。
func (h *PiHarness) Send(userMsg string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq++
	rec, err := json.Marshal(map[string]any{
		"id":      fmt.Sprintf("m%d", h.seq),
		"type":    "prompt",
		"message": userMsg,
	})
	if err != nil {
		return err
	}
	if h.stdin == nil {
		return errors.New("agent 未启动")
	}
	_, err = h.stdin.Write(append(rec, '\n'))
	return err
}

func (h *PiHarness) Events() <-chan AgentEvent {
	return h.events
}

func (h *PiHarness) Abort() error {
	return h.writeCmd(map[string]any{"type": "abort"})
}

// NewSession 开一个全新对话（放弃本目录下的延续线）。
func (h *PiHarness) NewSession() error {
	return h.writeCmd(map[string]any{"type": "new_session"})
}

func (h *PiHarness) writeCmd(rec map[string]any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stdin == nil {
		return errors.New("agent 未启动")
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = h.stdin.Write(append(b, '\n'))
	return err
}

func (h *PiHarness) Close() error {
	h.mu.Lock()
	h.stdin.Close()
	h.mu.Unlock()
	done := make(chan struct{})
	go func() {
		h.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		h.cmd.Process.Kill()
	}
	return nil
}

// readEvents 把 pi 的 JSONL 输出归一化后推入事件通道。
func (h *PiHarness) readEvents(stdout io.Reader, exited chan struct{}) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 8<<20)
	for scanner.Scan() {
		var evt struct {
			Type    string `json:"type"`
			Command string `json:"command"`
			Success bool   `json:"success"`
			Error   string `json:"error"`
			Aborted bool   `json:"aborted"`
			Message *struct {
				Role    string `json:"role"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
			AssistantMessageEvent *struct {
				Type  string `json:"type"`
				Delta string `json:"delta"`
			} `json:"assistantMessageEvent"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &evt); err != nil {
			continue
		}
		push := func(e AgentEvent) {
			// delta/thinking 可丢（背压保护）；message/done 必须送达
			for {
				select {
				case h.events <- e:
					return
				case <-time.After(5 * time.Second):
					if e.Type != "delta" && e.Type != "thinking" {
						continue
					}
					return
				}
			}
		}
		switch evt.Type {
		case "message_update":
			if evt.AssistantMessageEvent != nil {
				switch evt.AssistantMessageEvent.Type {
				case "text_delta":
					push(AgentEvent{Type: "delta", Text: evt.AssistantMessageEvent.Delta})
				case "thinking_delta":
					push(AgentEvent{Type: "thinking", Text: evt.AssistantMessageEvent.Delta})
				}
			}
		case "message_end":
			if evt.Message != nil && evt.Message.Role == "assistant" {
				var b strings.Builder
				for _, part := range evt.Message.Content {
					if part.Type == "text" {
						b.WriteString(part.Text)
					}
				}
				if s := strings.TrimSpace(b.String()); s != "" {
					push(AgentEvent{Type: "message", Text: s})
				}
			}
		case "agent_settled":
			push(AgentEvent{Type: "done", Done: evt.Aborted})
		case "response":
			if !evt.Success {
				push(AgentEvent{Type: "error", Text: evt.Error})
			}
		}
	}
}

// ---------- hc 托底适配器 ----------

// HCHarness 用 hc 托底驱动没有专属传输的后端（如 codex）：每轮经
// hc exec 一次性执行并解析 JSONL，会话以 resume 线延续。无流式增量，
// 完成即整段 message 事件；中止以杀进程实现。
type HCHarness struct {
	scope     Scope
	backend   string // codex / 未来注册的后端
	sessionID string
	mu        sync.Mutex
	cmd       *exec.Cmd
	events    chan AgentEvent
}

func NewHCHarness(backend string) *HCHarness {
	return &HCHarness{backend: backend, events: make(chan AgentEvent, 16)}
}

func (h *HCHarness) Start(scope Scope) error {
	h.scope = scope
	return nil
}

func (h *HCHarness) Events() <-chan AgentEvent {
	return h.events
}

func (h *HCHarness) Send(userMsg string) error {
	h.mu.Lock()
	args := []string{"exec", "--stdin", "--timeout", "285", "--cwd", h.scope.Dir, "--", h.backend, "exec", "--json", "--skip-git-repo-check"}
	if h.sessionID != "" {
		args = append(args, "resume", h.sessionID)
	}
	args = append(args, "-")
	h.mu.Unlock()
	cmd := exec.Command("hc", args...)
	h.mu.Lock()
	h.cmd = cmd
	h.mu.Unlock()
	cmd.Dir = h.scope.Dir
	cmd.Stdin = strings.NewReader(userMsg)
	out, err := cmd.Output()
	if err != nil {
		h.push(AgentEvent{Type: "error", Text: "hc 托底执行失败：" + err.Error()})
		return nil
	}
	id, text, perr := readReply(out)
	if perr != nil {
		h.push(AgentEvent{Type: "error", Text: "托底后端回复解析失败"})
		return nil
	}
	if h.sessionID == "" {
		h.sessionID = id
	}
	h.push(AgentEvent{Type: "message", Text: text})
	h.push(AgentEvent{Type: "done"})
	return nil
}

func (h *HCHarness) push(e AgentEvent) {
	select {
	case h.events <- e:
	case <-time.After(5 * time.Second):
	}
}

func (h *HCHarness) Abort() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cmd != nil && h.cmd.Process != nil {
		return h.cmd.Process.Kill()
	}
	return nil
}

func (h *HCHarness) Close() error { return nil }

// ---------- 注册与路由 ----------

// harness 注册表：有专门适配器的走专门实现，未注册的名字统一走 hc 托底。
// 新增 harness（如 claude）= 实现一个适配器 + 在这里登记一行。
var harnessRegistry = map[string]func() Harness{
	"pi": func() Harness { return NewPiHarness("", "") },
}

// NewHarness 按 harness 名构造适配器；未注册的名字走 hc 托底，
// backend 指定托底时要驱动的后端命令。
func NewHarness(harness, backend string) Harness {
	if f, ok := harnessRegistry[harness]; ok {
		return f()
	}
	return NewHCHarness(backend)
}
