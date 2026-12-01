package ai

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// ACP (Agent Client Protocol) providers: local coding-agent CLIs that speak
// JSON-RPC 2.0 over stdio. No API key is stored; the CLI keeps its own login.
// The agent gets read-only context in the prompt and is never granted tool
// permissions or file access (every permission request is answered
// "cancelled"), so it stays advisory.

type acpAgent struct {
	label   string
	command []string // candidate binaries, first found wins
	args    []string
	login   string
}

var acpAgents = map[string]acpAgent{
	"qoder":    {label: "Qoder", command: []string{"qodercli", "qoder"}, args: []string{"--acp"}, login: "qodercli login"},
	"opencode": {label: "OpenCode", command: []string{"opencode"}, args: []string{"acp"}, login: "opencode auth login"},
	"codex":    {label: "Codex", command: []string{"codex-acp"}, login: "codex-acp login"},
}

// IsACPProvider reports whether the provider is a local CLI agent.
func IsACPProvider(p string) bool { _, ok := acpAgents[p]; return ok }

func acpBinary(a acpAgent) (string, error) {
	for _, c := range a.command {
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s is not installed (expected %q on PATH); install it, then sign in with: %s", a.label, a.command[0], a.login)
}

type rpcMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int64          `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type acpConn struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	mu      sync.Mutex
	nextID  int64
	pending sync.Map // id -> chan rpcMsg
	onText  atomic.Value
	done    chan struct{}
	stderr  strings.Builder
}

func startACP(ctx context.Context, provider string) (*acpConn, error) {
	agent := acpAgents[provider]
	bin, err := acpBinary(agent)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, bin, agent.args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	cmd.Env = os.Environ()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	c := &acpConn{cmd: cmd, stdin: stdin, done: make(chan struct{})}
	cmd.Stderr = &limitedWriter{b: &c.stderr, max: 4000}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting %s: %w", agent.label, err)
	}
	go c.readLoop(stdout)
	return c, nil
}

type limitedWriter struct {
	b   *strings.Builder
	max int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if w.b.Len() < w.max {
		w.b.Write(p[:min(len(p), w.max-w.b.Len())])
	}
	return len(p), nil
}

func (c *acpConn) readLoop(r io.Reader) {
	defer close(c.done)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	for sc.Scan() {
		var m rpcMsg
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		switch {
		case m.Method != "" && m.ID != nil:
			c.answerRequest(m)
		case m.Method == "session/update":
			c.handleUpdate(m.Params)
		case m.ID != nil:
			if ch, ok := c.pending.LoadAndDelete(*m.ID); ok {
				ch.(chan rpcMsg) <- m
			}
		}
	}
}

// answerRequest handles agent→client requests: permissions are always
// declined and file/terminal access is unsupported.
func (c *acpConn) answerRequest(m rpcMsg) {
	if m.Method == "session/request_permission" {
		_ = c.send(rpcMsg{JSONRPC: "2.0", ID: m.ID, Result: json.RawMessage(`{"outcome":{"outcome":"cancelled"}}`)})
		return
	}
	resp := rpcMsg{JSONRPC: "2.0", ID: m.ID}
	resp.Error = &struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}{Code: -32601, Message: "not supported by Lilith"}
	_ = c.send(resp)
}

func (c *acpConn) handleUpdate(params json.RawMessage) {
	var p struct {
		Update struct {
			SessionUpdate string `json:"sessionUpdate"`
			Content       struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"update"`
	}
	if json.Unmarshal(params, &p) != nil || p.Update.SessionUpdate != "agent_message_chunk" || p.Update.Content.Type != "text" {
		return
	}
	if fn, ok := c.onText.Load().(func(string)); ok && fn != nil {
		fn(p.Update.Content.Text)
	}
}

func (c *acpConn) send(m rpcMsg) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err = c.stdin.Write(append(b, '\n'))
	return err
}

func (c *acpConn) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := atomic.AddInt64(&c.nextID, 1)
	raw, _ := json.Marshal(params)
	ch := make(chan rpcMsg, 1)
	c.pending.Store(id, ch)
	if err := c.send(rpcMsg{JSONRPC: "2.0", ID: &id, Method: method, Params: raw}); err != nil {
		return nil, err
	}
	select {
	case m := <-ch:
		if m.Error != nil {
			return nil, fmt.Errorf("%s: %s", method, m.Error.Message)
		}
		return m.Result, nil
	case <-c.done:
		msg := strings.TrimSpace(c.stderr.String())
		if msg == "" {
			msg = "the agent exited"
		}
		return nil, fmt.Errorf("%s: %s", method, msg)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *acpConn) close() {
	_ = c.stdin.Close()
	select {
	case <-c.done:
	case <-time.After(2 * time.Second):
		_ = c.cmd.Process.Kill()
	}
	_ = c.cmd.Wait()
}

// acpPrompt runs one prompt through a fresh agent session and streams the
// answer text.
func acpPrompt(ctx context.Context, provider, text string, onDelta func(string)) error {
	c, err := startACP(ctx, provider)
	if err != nil {
		return err
	}
	defer c.close()
	c.onText.Store(onDelta)
	if _, err := c.call(ctx, "initialize", map[string]any{
		"protocolVersion":    1,
		"clientCapabilities": map[string]any{"fs": map[string]bool{"readTextFile": false, "writeTextFile": false}, "terminal": false},
	}); err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	res, err := c.call(ctx, "session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "auth") {
			return fmt.Errorf("%w — sign in first with: %s", err, acpAgents[provider].login)
		}
		return err
	}
	var sess struct {
		SessionID string `json:"sessionId"`
	}
	if json.Unmarshal(res, &sess) != nil || sess.SessionID == "" {
		return errors.New("the agent did not open a session")
	}
	go func() {
		<-ctx.Done() // stop button: ask the agent to cancel the turn
		raw, _ := json.Marshal(map[string]string{"sessionId": sess.SessionID})
		_ = c.send(rpcMsg{JSONRPC: "2.0", Method: "session/cancel", Params: raw})
	}()
	_, err = c.call(ctx, "session/prompt", map[string]any{
		"sessionId": sess.SessionID,
		"prompt":    []map[string]string{{"type": "text", "text": text}},
	})
	return err
}

// TestACP checks that the agent starts and accepts a session.
func TestACP(ctx context.Context, provider string) error {
	got := false
	err := acpPrompt(ctx, provider, "Reply with the single word: ok", func(string) { got = true })
	if err == nil && !got {
		return errors.New("the agent answered with no text")
	}
	return err
}
