package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"workflowstudio/internal/extension"
)

// toolBudgetTokens caps what agentbridge's tools/list sends: the tool
// definitions an agent's CLI puts in front of the model on every turn (at
// about 4 bytes a token). Before the tool index it was about 14.9K tokens.
const toolBudgetTokens = 4000

type listedTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func mcpLines(t *testing.T, in ...string) []string {
	t.Helper()
	var out bytes.Buffer
	if err := extension.ServeMCP(strings.NewReader(strings.Join(in, "\n")), &out); err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(out.String()), "\n")
}

func toolsListed(t *testing.T, line string) ([]listedTool, []json.RawMessage) {
	t.Helper()
	var r struct {
		Result struct {
			Tools []json.RawMessage `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(line), &r); err != nil {
		t.Fatal(err)
	}
	var ts []listedTool
	for _, raw := range r.Result.Tools {
		var lt listedTool
		_ = json.Unmarshal(raw, &lt)
		ts = append(ts, lt)
	}
	return ts, r.Result.Tools
}

func TestToolListBudgetAndIndex(t *testing.T) {
	usePolicy(t, "")
	h, _ := newHub(t)
	if _, err := h.SaveExtension(extension.Extension{Name: "orders-db", Desc: "Runs read-only SQL on the orders database. It connects with PG_URL and prints the rows as JSON, one object per row.",
		Lang: "Bash", Scope: "project", Command: "echo {{sql}}", Params: []extension.Param{{Name: "sql", Type: "string", Required: true, Desc: "PARAM-TEXT-ONLY-IN-FIND-TOOLS: one SELECT"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ApproveExtension("orders-db"); err != nil {
		t.Fatal(err)
	}
	for _, kv := range h.Bridge.Env() {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	call := func(id int, name, args string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, id, name, args)
	}
	lines := mcpLines(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		call(2, "find_tools", `{"names":["orders-db","chart"]}`),
		call(3, "extension_managed", `{"name":"todo_list","arguments":{"items":[{"title":"chart the totals"}]}}`),
		call(4, "find_tools", `{"query":"orders database"}`))
	tools, raws := toolsListed(t, lines[0])

	// the budget
	size := 0
	for _, r := range raws {
		size += len(r)
	}
	t.Logf("tools/list: %d tools, %d bytes, about %d tokens", len(tools), size, size/4)
	if size/4 > toolBudgetTokens {
		t.Fatalf("tools/list is about %d tokens, over the budget of %d: keep descriptions short and move detail to app_guide (tools.md)", size/4, toolBudgetTokens)
	}

	// the core tools in full; every other tool reachable through extension_managed
	listed := map[string]bool{}
	var managed listedTool
	for _, lt := range tools {
		listed[lt.Name] = true
		if lt.Name == extension.ToolName {
			managed = lt
		}
	}
	for _, n := range extension.CoreTools {
		if !listed[n] {
			t.Errorf("core tool %s is not listed", n)
		}
	}
	enum := map[string]bool{}
	if p, ok := managed.InputSchema["properties"].(map[string]any)["name"].(map[string]any); ok {
		for _, n := range p["enum"].([]any) {
			enum[n.(string)] = true
		}
	}
	for _, b := range h.Builtins() {
		if !listed[b.Name] && !enum[b.Name] {
			t.Errorf("%s is neither listed nor in extension_managed's enum", b.Name)
		}
		if listed[b.Name] && enum[b.Name] {
			t.Errorf("%s is both listed and in extension_managed's enum", b.Name)
		}
	}
	if !enum["orders-db"] || !listed["find_tools"] || listed["chart"] || listed["save_flow"] {
		t.Fatalf("enum %v, listed %v", enum, listed)
	}

	// extension_managed's description is an index: names and a short line
	if strings.Contains(managed.Description, "PARAM-TEXT-ONLY-IN-FIND-TOOLS") || strings.Contains(managed.Description, "Workflow Studio's own tools (") ||
		!strings.Contains(managed.Description, "- orders-db: Runs read-only SQL on the orders database.") || strings.Contains(managed.Description, "PG_URL") {
		t.Fatalf("extension_managed:\n%s", managed.Description)
	}

	// find_tools gives the arguments: a project tool's, a built-in's schema
	if !strings.Contains(lines[1], "PARAM-TEXT-ONLY-IN-FIND-TOOLS") || !strings.Contains(lines[1], "## chart (built-in)") || !strings.Contains(lines[1], "show_values") {
		t.Fatalf("find_tools names: %s", lines[1])
	}
	// a deferred built-in runs through extension_managed
	if strings.Contains(lines[2], `"isError":true`) || !strings.Contains(lines[2], "chart the totals") {
		t.Fatalf("todo_list through extension_managed: %s", lines[2])
	}
	if !strings.Contains(lines[3], "orders-db (project)") {
		t.Fatalf("find_tools query: %s", lines[3])
	}

	// CODEGEN_BRIDGE_ALL_TOOLS=1: everything in full, as before
	t.Setenv("CODEGEN_BRIDGE_ALL_TOOLS", "1")
	tools, _ = toolsListed(t, mcpLines(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)[0])
	all := map[string]bool{}
	for _, lt := range tools {
		all[lt.Name] = true
		if lt.Name == extension.ToolName && !strings.Contains(lt.Description, "PARAM-TEXT-ONLY-IN-FIND-TOOLS") {
			t.Fatalf("all tools: extension_managed without the arguments:\n%s", lt.Description)
		}
	}
	for _, b := range h.Builtins() {
		if !all[b.Name] {
			t.Errorf("all tools: %s is not listed", b.Name)
		}
	}
}

// captureListTools records the tools each agent run's MCP config lists in
// full beside the core ones (StartOptions.ListTools).
func captureListTools(h *Hub) func() [][]string {
	var mu sync.Mutex
	var got [][]string
	h.mu.Lock()
	next := h.runner.MCPConfig
	h.runner.MCPConfig = func(ext bool, token string, list []string) (string, func(), error) {
		mu.Lock()
		got = append(got, list)
		mu.Unlock()
		return next(ext, token, list)
	}
	h.mu.Unlock()
	return func() [][]string { mu.Lock(); defer mu.Unlock(); return slices.Clone(got) }
}

func TestSpecStepsListSpecTools(t *testing.T) {
	usePolicy(t, "")
	h, _ := newHub(t)
	// the run's MCP config names them; the server then lists them in full
	p, done, err := h.mcpConfigFor(true, "", extension.SpecTools)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	done()
	if !strings.Contains(string(b), `"`+extension.ListToolsEnv+`": "spec_index,spec_report"`) {
		t.Fatalf("MCP config:\n%s", b)
	}
	for _, kv := range h.Bridge.Env() {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	t.Setenv(extension.ListToolsEnv, "spec_index,spec_report")
	tools, raws := toolsListed(t, mcpLines(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)[0])
	size := 0
	for _, r := range raws {
		size += len(r)
	}
	t.Logf("tools/list for a Spec step: %d tools, about %d tokens", len(tools), size/4)
	listed := map[string]bool{}
	for _, lt := range tools {
		listed[lt.Name] = true
		if lt.Name == extension.ToolName && strings.Contains(fmt.Sprint(lt.InputSchema), "spec_index") {
			t.Fatal("spec_index is listed in full and in extension_managed's enum")
		}
	}
	if !listed["spec_index"] || !listed["spec_report"] || !listed["read_file"] || listed["chart"] {
		t.Fatalf("listed: %v", listed)
	}
}
