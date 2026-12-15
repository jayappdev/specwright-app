package extension

import (
	"sync"

	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"workflowstudio/internal/builtin"
)

// ToolName is the single MCP tool the agentbridge server exposes.
const ToolName = "extension_managed"

// PermissionTool answers Claude's permission prompts
// (--permission-prompt-tool mcp__agentbridge__permission_prompt): the CLI
// calls it, not the model, and the user decides in the app.
const PermissionTool = "permission_prompt"

// ServeMCP runs the agentbridge MCP server over newline-delimited JSON-RPC
// on in/out. It forwards tools/call to the loopback bridge named by
// CODEGEN_BRIDGE_URL / CODEGEN_BRIDGE_TOKEN.
func ServeMCP(in io.Reader, out io.Writer) error {
	url, tok := os.Getenv("CODEGEN_BRIDGE_URL"), os.Getenv("CODEGEN_BRIDGE_TOKEN")
	// long enough for the user to type a secret the tool asks for
	c := &bridgeClient{url: url, tok: tok, hc: &http.Client{Timeout: 15 * time.Minute}, agent: agentID()}
	enc := json.NewEncoder(out)
	var (
		outMu sync.Mutex     // one answer written at a time
		werr  error          // the first answer that could not be written
		wg    sync.WaitGroup // the read-only calls still running
		slots = make(chan struct{}, maxParallelCalls)
	)
	answer := func(req rpcReq) {
		res, rerr := handleMCP(c, req)
		outMu.Lock()
		defer outMu.Unlock()
		if err := enc.Encode(rpcResp{JSONRPC: "2.0", ID: req.ID, Result: res, Error: rerr}); err != nil && werr == nil {
			werr = err
		}
	}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var req rpcReq
		if err := json.Unmarshal(line, &req); err != nil {
			outMu.Lock()
			_ = enc.Encode(rpcResp{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcErr{Code: -32700, Message: "parse error"}})
			outMu.Unlock()
			continue
		}
		if len(req.ID) == 0 { // notification
			continue
		}
		switch {
		case req.Method == "tools/call" && parallelCall(req.Params):
			// tool calls the AI makes at once run at once: the CLI sends
			// them together and waits for every answer (matched by id)
			slots <- struct{}{}
			wg.Add(1)
			go func() {
				defer func() { <-slots; wg.Done() }()
				answer(req)
			}()
		case req.Method == "tools/call":
			// one that may change something runs alone and in order, as
			// before: after the read-only calls still running
			wg.Wait()
			answer(req)
		default:
			answer(req)
		}
		outMu.Lock()
		err := werr
		outMu.Unlock()
		if err != nil {
			wg.Wait()
			return err
		}
	}
	wg.Wait()
	if werr != nil {
		return werr
	}
	return sc.Err()
}

// maxParallelCalls: tool calls answered at once at most.
const maxParallelCalls = 8

// parallelCall tells whether a tools/call may run alongside others: a
// read-only built-in tool (reading files, searching, a connector's query).
// spec_report records the work, and the project's tools (extension_managed)
// and permission questions may do anything: they run alone.
func parallelCall(params json.RawMessage) bool {
	var head struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(params, &head) != nil || head.Name == ToolName || head.Name == PermissionTool || head.Name == "spec_report" {
		return false
	}
	t, ok := builtin.Find(head.Name)
	return ok && t.ReadOnly
}

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcErr         `json:"error,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func handleMCP(c *bridgeClient, req rpcReq) (any, *rpcErr) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		v := p.ProtocolVersion
		if v == "" {
			v = "2025-06-18"
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "agentbridge", "version": "1.0.0"},
			"instructions":    "Workflow Studio's workspace tools: read_file, list_directory, file_search, text_search, create_file, edit_file, run_command and get_command_output; paths are relative to the workspace root. Prefer them over shell equivalents. More tools (charts, tables, reports, git, tests, HTTP APIs, web pages, data, notifications, the app's save_flow, run_flow, schedule_flow, history_search, and the project's own tools) are found with find_tools and run through extension_managed by name.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	// no resources or prompts: everything is a tool. Empty lists, and a read
	// that says where to look, rather than "method not found" (Copilot asks
	// for resources/read when the model tries to open one)
	case "resources/list":
		return map[string]any{"resources": []any{}}, nil
	case "resources/templates/list":
		return map[string]any{"resourceTemplates": []any{}}, nil
	case "prompts/list":
		return map[string]any{"prompts": []any{}}, nil
	case "resources/read":
		return nil, &rpcErr{Code: -32002, Message: "agentbridge has no resources: use its tools instead (read_file for a file; browse_page through extension_managed for a web page)"}
	case "tools/list":
		return map[string]any{"tools": c.toolsList()}, nil
	case "tools/call":
		var head struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &head); err != nil {
			return nil, &rpcErr{Code: -32602, Message: "invalid params"}
		}
		if head.Name == PermissionTool {
			return c.permission(head.Arguments), nil
		}
		if head.Name != ToolName {
			res, err := c.builtin(head.Name, decodeArgs(head.Arguments))
			if err != nil {
				return toolText(err.Error(), true), nil
			}
			return toolText(res.Output, res.Error != ""), nil
		}
		var p struct {
			Name      string `json:"name"`
			Arguments struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			} `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcErr{Code: -32602, Message: "invalid params"}
		}
		if p.Name != ToolName {
			return nil, &rpcErr{Code: -32602, Message: "unknown tool " + p.Name}
		}
		if os.Getenv("CODEGEN_BRIDGE_EXT") == "0" { // no project tools: Workflow Studio's own only
			res, err := c.builtin(AppToolName(p.Arguments.Name), decodeArgs(p.Arguments.Arguments))
			if err != nil {
				return toolText(err.Error(), true), nil
			}
			return toolText(res.Output, res.Error != ""), nil
		}
		res, err := c.call(p.Arguments.Name, decodeArgs(p.Arguments.Arguments))
		if err != nil {
			return toolText(err.Error(), true), nil
		}
		if res.Error != "" {
			return toolText(res.Error+"\n"+res.Output, true), nil
		}
		txt := res.Output
		if !res.OK {
			txt = fmt.Sprintf("exit code %d\n%s", res.ExitCode, res.Output)
		}
		return toolText(txt, !res.OK), nil
	}
	return nil, &rpcErr{Code: -32601, Message: "method not found: " + req.Method}
}

func toolText(s string, isErr bool) map[string]any {
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": s}}, "isError": isErr}
}

type bridgeClient struct {
	url, tok string
	hc       *http.Client
	agent    string // random id of this agent process (one run)
}

func agentID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// permission answers one permission prompt in the format Claude Code
// expects from a --permission-prompt-tool: a JSON text block with
// behavior allow (and the input to run with) or deny (and a message).
func (c *bridgeClient) permission(raw json.RawMessage) map[string]any {
	var p struct {
		Tool  string         `json:"tool_name"`
		Input map[string]any `json:"input"`
	}
	_ = json.Unmarshal(raw, &p)
	if p.Input == nil {
		p.Input = map[string]any{}
	}
	var ans PermissionAnswer
	if err := c.do("POST", "/permission", PermissionRequest{Agent: c.agent, Tool: p.Tool, Input: p.Input}, &ans); err != nil {
		ans = PermissionAnswer{Message: "could not ask the user: " + err.Error()}
	}
	var out map[string]any
	if ans.Allow {
		out = map[string]any{"behavior": "allow", "updatedInput": p.Input}
	} else {
		out = map[string]any{"behavior": "deny", "message": firstNonBlank(ans.Message, "The user denied this.")}
	}
	b, _ := json.Marshal(out)
	return toolText(string(b), false)
}

func firstNonBlank(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func (c *bridgeClient) do(method, path string, body any, out any) error {
	if c.url == "" {
		return fmt.Errorf("CODEGEN_BRIDGE_URL is not set; start agentbridge from the Codegen app")
	}
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.url+path, r)
	req.Header.Set("Authorization", "Bearer "+c.tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("bridge: %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *bridgeClient) list() ([]ToolInfo, error) {
	var out []ToolInfo
	return out, c.do("GET", "/list", nil, &out)
}

func (c *bridgeClient) call(name string, args map[string]any) (RunResult, error) {
	var out RunResult
	return out, c.do("POST", "/call", map[string]any{"name": name, "arguments": args, "agent": c.agent}, &out)
}

// decodeArgs accepts tool arguments as an object or a JSON-encoded string
// (some models send the nested object stringified).
func decodeArgs(raw json.RawMessage) map[string]any {
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		return m
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && json.Unmarshal([]byte(s), &m) == nil {
		return m
	}
	return nil
}

// BuiltinInfo is a built-in tool as the bridge lists it.
type BuiltinInfo struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	ReadOnly    bool           `json:"readOnly"`
	Group       string         `json:"group"`
	// App: one of Workflow Studio's own tools (save_flow, run_flow, …). Agents
	// can also call it through extension_managed, by its name.
	App bool `json:"app,omitempty"`
}

// AppToolName is name without the prefix an agent's CLI may add
// (agentbridge-save_flow in Copilot, mcp__agentbridge__save_flow in Claude).
func AppToolName(name string) string {
	return strings.TrimPrefix(strings.TrimPrefix(name, "mcp__agentbridge__"), "agentbridge-")
}

func (c *bridgeClient) builtins() ([]BuiltinInfo, error) {
	var out []BuiltinInfo
	return out, c.do("GET", "/builtins", nil, &out)
}

func (c *bridgeClient) builtin(name string, args map[string]any) (BuiltinResult, error) {
	var out BuiltinResult
	return out, c.do("POST", "/builtin", map[string]any{"name": name, "arguments": args}, &out)
}

// BuiltinResult is the bridge's answer to a built-in tool call.
type BuiltinResult struct {
	Output string `json:"output"`
	Error  string `json:"error,omitempty"`
}

// clipDesc is a description's first part, for a list of tools.
func clipDesc(s string, n int) string {
	if i := strings.Index(s, "\n"); i >= 0 {
		s = s[:i]
	}
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
