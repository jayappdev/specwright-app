// Package mcpclient talks to an MCP server program over standard input and
// output (the stdio transport: one JSON-RPC message per line). Workflow
// Studio uses it to offer an MCP server's tools as project tools: the app
// starts the server itself, so the agent CLI never has to load an MCP
// server (the office laptop's agent CLIs cannot).
package mcpclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"workflowstudio/internal/procutil"
)

// ProtocolVersion is the MCP version the client asks for; a server answers
// with the one it speaks, and every version since 2024-11-05 has the
// tools/list and tools/call this client uses.
const ProtocolVersion = "2025-06-18"

// Server is how to start an MCP server program.
type Server struct {
	Argv []string // the program and its arguments (no shell)
	Dir  string   // the folder it runs in
	Env  []string // its whole environment
}

// Tool is one tool a server offers.
type Tool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations struct {
		ReadOnly bool `json:"readOnlyHint"`
	} `json:"annotations"`
}

// Result is what a tool call returned, as text.
type Result struct {
	Text    string
	IsError bool
}

// Client is one running server.
type Client struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	root   string
	mu     sync.Mutex // writes
	nextID int
	wait   map[int]chan response
	waitMu sync.Mutex
	done   chan struct{} // closed when the server's output ends
	stderr *tail
	Info   struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
}

type response struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// maxLine is the longest message read from a server (a big tool result).
const maxLine = 16 << 20

// Start runs the server and completes the MCP handshake.
func Start(ctx context.Context, s Server) (*Client, error) {
	if len(s.Argv) == 0 || strings.TrimSpace(s.Argv[0]) == "" {
		return nil, errors.New("the MCP server has no command")
	}
	// not CommandContext: the server outlives the call that starts it;
	// Close (or the caller's context, below) stops it
	cmd := procutil.Command(s.Argv[0], s.Argv[1:]...)
	cmd.Dir, cmd.Env = s.Dir, s.Env
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	c := &Client{cmd: cmd, stdin: in, root: s.Dir, wait: map[int]chan response{}, done: make(chan struct{}), stderr: &tail{n: 4000}}
	cmd.Stderr = c.stderr
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, fmt.Errorf("%s was not found on PATH", filepath.Base(s.Argv[0]))
		}
		return nil, err
	}
	go c.read(out)
	var init struct {
		ServerInfo *struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	err = c.call(ctx, "initialize", map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{"roots": map[string]any{}},
		"clientInfo":      map[string]any{"name": "WorkflowStudio", "version": "1"},
	}, &init)
	if err != nil {
		c.Close()
		return nil, err
	}
	if init.ServerInfo != nil {
		c.Info.Name, c.Info.Version = init.ServerInfo.Name, init.ServerInfo.Version
	}
	if err := c.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// ListTools returns every tool the server offers (all pages).
func (c *Client) ListTools(ctx context.Context) ([]Tool, error) {
	var all []Tool
	cursor := ""
	for range 100 {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var page struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := c.call(ctx, "tools/list", params, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Tools...)
		if page.NextCursor == "" || page.NextCursor == cursor {
			break
		}
		cursor = page.NextCursor
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	return all, nil
}

// CallTool calls one tool and returns its result as text.
func (c *Client) CallTool(ctx context.Context, name string, args map[string]any) (Result, error) {
	if args == nil {
		args = map[string]any{}
	}
	var r struct {
		Content           []json.RawMessage `json:"content"`
		StructuredContent json.RawMessage   `json:"structuredContent"`
		IsError           bool              `json:"isError"`
	}
	if err := c.call(ctx, "tools/call", map[string]any{"name": name, "arguments": args}, &r); err != nil {
		return Result{}, err
	}
	var parts []string
	for _, raw := range r.Content {
		parts = append(parts, contentText(raw))
	}
	text := strings.Join(parts, "\n")
	if strings.TrimSpace(text) == "" && len(r.StructuredContent) > 0 && string(r.StructuredContent) != "null" {
		text = string(r.StructuredContent)
	}
	return Result{Text: text, IsError: r.IsError}, nil
}

// contentText is one content block as text: images and audio are named,
// not inlined (a tool result is read as text).
func contentText(raw json.RawMessage) string {
	var b struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		MimeType string `json:"mimeType"`
		Data     string `json:"data"`
		URI      string `json:"uri"`
		Name     string `json:"name"`
		Resource *struct {
			URI  string `json:"uri"`
			Text string `json:"text"`
			Blob string `json:"blob"`
		} `json:"resource"`
	}
	if json.Unmarshal(raw, &b) != nil {
		return string(raw)
	}
	switch b.Type {
	case "text":
		return b.Text
	case "image", "audio":
		return fmt.Sprintf("[%s, %s, %d bytes base64]", b.Type, b.MimeType, len(b.Data))
	case "resource":
		if b.Resource != nil {
			if b.Resource.Text != "" {
				return b.Resource.Text
			}
			return "[resource " + b.Resource.URI + "]"
		}
	case "resource_link":
		return "[link " + textOr(b.Name, b.URI) + ": " + b.URI + "]"
	}
	return string(raw)
}

func textOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Close stops the server: its input is closed (the stdio transport's way
// to ask it to exit), and it is killed if it is still running a moment
// later.
func (c *Client) Close() {
	_ = c.stdin.Close()
	exited := make(chan struct{})
	go func() { _ = c.cmd.Wait(); close(exited) }()
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		_ = c.cmd.Process.Kill()
		<-exited
	}
}

// Stderr is the end of what the server wrote to its standard error (why
// it failed, usually).
func (c *Client) Stderr() string { return strings.TrimSpace(c.stderr.String()) }

func (c *Client) send(msg any) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err = c.stdin.Write(append(b, '\n'))
	return err
}

func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	c.waitMu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan response, 1)
	c.wait[id] = ch
	c.waitMu.Unlock()
	defer func() {
		c.waitMu.Lock()
		delete(c.wait, id)
		c.waitMu.Unlock()
	}()
	if err := c.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return c.failure(method, err)
	}
	select {
	case r := <-ch:
		if r.Error != nil {
			return fmt.Errorf("%s: %s", method, r.Error.Message)
		}
		if out != nil && len(r.Result) > 0 {
			if err := json.Unmarshal(r.Result, out); err != nil {
				return fmt.Errorf("%s: unexpected answer: %v", method, err)
			}
		}
		return nil
	case <-c.done:
		// an answer may have come with the last line
		select {
		case r := <-ch:
			if r.Error == nil && out != nil && len(r.Result) > 0 {
				return json.Unmarshal(r.Result, out)
			}
		default:
		}
		return c.failure(method, errors.New("the server stopped"))
	case <-ctx.Done():
		return fmt.Errorf("%s: %w", method, ctx.Err())
	}
}

// failure explains a server that stopped or could not be written to,
// with what it said on standard error.
//
// A write can fail (a broken pipe) a moment before the reader sees the
// server's output end, so after a write error it waits briefly for that
// before deciding the server is still running.
func (c *Client) failure(method string, err error) error {
	t := time.NewTimer(500 * time.Millisecond)
	defer t.Stop()
	select {
	case <-c.done:
		time.Sleep(50 * time.Millisecond) // let stderr be read
		err = errors.New("the server stopped")
	case <-t.C:
	}
	if s := c.Stderr(); s != "" {
		return fmt.Errorf("%s: %v: %s", method, err, lastLines(s, 8))
	}
	return fmt.Errorf("%s: %v", method, err)
}

func lastLines(s string, n int) string {
	l := strings.Split(s, "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}

// read hands each answer to the call waiting for it, and answers the few
// requests a server may send the client. A line that is not JSON-RPC (a
// server that logs to standard output) is skipped.
func (c *Client) read(r io.Reader) {
	defer close(c.done)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			response
		}
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		if m.Method != "" {
			if len(m.ID) > 0 && string(m.ID) != "null" {
				c.answer(m.ID, m.Method)
			}
			continue // a notification (progress, logging)
		}
		var id int
		if json.Unmarshal(m.ID, &id) != nil {
			continue
		}
		c.waitMu.Lock()
		ch := c.wait[id]
		c.waitMu.Unlock()
		if ch != nil {
			ch <- m.response
		}
	}
}

// answer replies to a request from the server: ping, and roots/list (the
// workspace is the one root). Sampling and elicitation are not offered
// (the client does not declare them), so anything else is refused.
func (c *Client) answer(id json.RawMessage, method string) {
	resp := map[string]any{"jsonrpc": "2.0", "id": id}
	switch method {
	case "ping":
		resp["result"] = map[string]any{}
	case "roots/list":
		u := url.URL{Scheme: "file", Path: filepath.ToSlash(c.root)}
		if !strings.HasPrefix(u.Path, "/") {
			u.Path = "/" + u.Path
		}
		resp["result"] = map[string]any{"roots": []map[string]any{{"uri": u.String(), "name": filepath.Base(c.root)}}}
	default:
		resp["error"] = map[string]any{"code": -32601, "message": "method not supported: " + method}
	}
	go func() { _ = c.send(resp) }()
}

// tail keeps the last n bytes written to it.
type tail struct {
	mu  sync.Mutex
	n   int
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.n {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-t.n:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}
