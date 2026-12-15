package builtin

import (
	"strings"
	"testing"
)

func TestFindTools(t *testing.T) {
	b, _ := box(t)
	// query: matching tools, a line each, the best first
	out := call(t, b, "find_tools", map[string]any{"query": "draw a chart"})
	lines := strings.Split(out, "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[1], "- chart (built-in): ") {
		t.Fatalf("chart first:\n%s", out)
	}
	if strings.Contains(out, `"properties"`) || !strings.Contains(out, "extension_managed") {
		t.Fatalf("a query lists names and a line, and says how to call them:\n%s", out)
	}
	for q, want := range map[string]string{"call a REST API": "http_request", "git history": "git", "run the tests": "test_runner"} {
		if out := call(t, b, "find_tools", map[string]any{"query": q, "max_results": 3}); !strings.Contains(out, "- "+want+" ") {
			t.Fatalf("%q does not find %s:\n%s", q, want, out)
		}
	}
	if out := call(t, b, "find_tools", map[string]any{"query": "zzqx"}); !strings.Contains(out, "No tool matches") {
		t.Fatal(out)
	}
	// names: the full description and the input schema (agent prefixes too)
	out = call(t, b, "find_tools", map[string]any{"names": []any{"mcp__agentbridge__chart", "nope"}})
	// how to run it, with or without Workflow Studio's MCP server
	for _, want := range []string{"## chart (built-in)", `"show_values"`, `{"name": "chart"`, "specwright_tool", `"$CODEGEN_TOOL" tool chart`, "No tool is named \"nope\""} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	// no arguments: every tool
	if out := call(t, b, "find_tools", map[string]any{}); !strings.Contains(out, "Every tool") || !strings.Contains(out, "- dashboard ") {
		t.Fatal(out)
	}
}

func TestFindToolsCatalog(t *testing.T) {
	b, _ := box(t)
	b.catalogFn = func() []CatalogTool {
		return []CatalogTool{
			{Name: "orders-db", Desc: "Runs read-only SQL on the orders database. Prints JSON rows.", Args: "sql (string): one SELECT", Kind: "project"},
			{Name: "read_file", Desc: "Read files.", Schema: map[string]any{"type": "object"}, Kind: "built-in", Listed: true},
		}
	}
	out := call(t, b, "find_tools", map[string]any{"query": "orders database"})
	if !strings.Contains(out, "- orders-db (project): Runs read-only SQL on the orders database.\n") {
		t.Fatal(out)
	}
	out = call(t, b, "find_tools", map[string]any{"names": []any{"orders-db", "read_file"}})
	if !strings.Contains(out, "Arguments: sql (string): one SELECT") || !strings.Contains(out, "Call it as your tool read_file") {
		t.Fatal(out)
	}
}
