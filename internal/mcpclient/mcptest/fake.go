// Package mcptest is a small MCP server for tests: a test binary that calls
// Serve in its TestMain becomes the server when started with Env set.
package mcptest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
)

// Env, in a test binary's environment, makes Serve run the fake server.
const Env = "FAKE_MCP=1"

// Serve runs the fake server and exits, when the binary was started as one.
func Serve() {
	if os.Getenv("FAKE_MCP") == "1" {
		FakeServer()
		os.Exit(0)
	}
}

// FakeServer is a small MCP server: tools echo (paged list), fail, and
// roots (asks the client for its roots first). It writes a log line to
// standard output before answering, as some servers do.
func FakeServer() {
	fmt.Println("starting fake server")
	sc := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for sc.Scan() {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params map[string]any  `json:"params"`
			Result json.RawMessage `json:"result"`
		}
		if json.Unmarshal(sc.Bytes(), &req) != nil || len(req.ID) == 0 || req.Method == "" {
			continue
		}
		reply := func(r any) { _ = out.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": r}) }
		switch req.Method {
		case "initialize":
			reply(map[string]any{"protocolVersion": "2025-06-18", "serverInfo": map[string]any{"name": "fake", "version": "1.2"}, "capabilities": map[string]any{"tools": map[string]any{}}})
		case "tools/list":
			if req.Params["cursor"] == "p2" {
				reply(map[string]any{"tools": []any{map[string]any{"name": "fail", "description": "Fails", "inputSchema": map[string]any{"type": "object"}}}})
				continue
			}
			reply(map[string]any{"nextCursor": "p2", "tools": []any{
				map[string]any{"name": "echo", "description": "Echoes text", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string", "description": "What to echo"}}, "required": []any{"text"}}},
				map[string]any{"name": "roots", "description": "Lists roots", "inputSchema": map[string]any{"type": "object"}},
			}})
		case "tools/call":
			args, _ := req.Params["arguments"].(map[string]any)
			switch req.Params["name"] {
			case "echo":
				reply(map[string]any{"content": []any{map[string]any{"type": "text", "text": fmt.Sprint(args["text"])}, map[string]any{"type": "text", "text": "secret=" + os.Getenv("FAKE_API_KEY")}}})
			case "fail":
				reply(map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": "it went wrong"}}})
			case "roots":
				_ = out.Encode(map[string]any{"jsonrpc": "2.0", "id": "r1", "method": "roots/list"})
				sc.Scan()
				var ans struct {
					Result struct {
						Roots []struct{ URI string } `json:"roots"`
					} `json:"result"`
				}
				_ = json.Unmarshal(sc.Bytes(), &ans)
				uri := ""
				if len(ans.Result.Roots) > 0 {
					uri = ans.Result.Roots[0].URI
				}
				reply(map[string]any{"content": []any{map[string]any{"type": "text", "text": uri}}})
			}
		default:
			_ = out.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32601, "message": "no " + req.Method}})
		}
	}
}
