package core

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/extension"
)

// Without MCP, an agent runs Workflow Studio's tools with its shell:
// "$CODEGEN_TOOL" tool <name> '<json>'.
func TestToolCommandWithoutMCP(t *testing.T) {
	h, _ := flowHub(t)
	allowAgentActions(h) // the person says yes to the AI's actions (agentactions.go)
	for _, kv := range h.Bridge.Env() {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	run := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := extension.RunToolCLI(args, strings.NewReader(`{"tool":{"name":"from-stdin","command":"echo x"}}`), &out, &errb)
		return code, out.String(), errb.String()
	}
	code, out, _ := run("list")
	for _, want := range []string{"save_flow\t", "save_tool\t", "read_file\t", "echo-arg\t(project tool)"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("list lacks %q (%d):\n%s", want, code, out)
		}
	}
	if code, out, _ := run("save_tool", `{"tool":{"name":"greet","command":"echo hi"}}`); code != 0 || !strings.Contains(out, "Proposed a new tool greet") {
		t.Fatalf("save_tool: %d %s", code, out)
	}
	if code, out, _ := run("agentbridge-save_tool", "-"); code != 0 || !strings.Contains(out, "from-stdin") {
		t.Fatalf("arguments from stdin, with the Copilot prefix: %d %s", code, out)
	}
	if code, out, _ := run("echo-arg", `{"v":"hello"}`); code != 0 || strings.TrimSpace(out) != "hello" {
		t.Fatalf("a project tool: %d %q", code, out)
	}
	// a built-in that makes a page: the presentation tool, its schema and a deck saved in the folder
	if code, out, _ := run("presentation", "--schema"); code != 0 || !strings.Contains(out, "slides") || !strings.Contains(out, "accent") {
		t.Fatalf("presentation schema: %d %s", code, out)
	}
	code, out, e := run("presentation", `{"title":"Q3 review","style":"midnight","path":"out/q3","embed_fonts":false,"slides":[{"title":"Plan","bullets":["One","Two"]}]}`)
	if code != 0 || !strings.Contains(out, builtin.DeckMarker) || !strings.Contains(out, `data-style="midnight"`) || strings.Count(out, `<section class="slide`) != 2 {
		t.Fatalf("presentation: %d %s %s", code, e, out)
	}
	if page, err := os.ReadFile(filepath.Join(h.Root(), "out", "q3.html")); err != nil || !strings.Contains(string(page), "<h1>Q3 review</h1>") {
		t.Fatalf("the deck was not saved: %v", err)
	}
	if code, out, e := run("presentation", `{"markdown":"# a","style":"neon"}`); code == 0 || !strings.Contains(out+e, "studio, midnight, plain") {
		t.Fatalf("an unknown style: %d %s %s", code, out, e)
	}
	if code, _, e := run("save_tool", "not json"); code == 0 || !strings.Contains(e, "not a JSON object") {
		t.Fatalf("bad arguments: %d %s", code, e)
	}
	if code, out, _ := run("save_flow", "--schema"); code != 0 || !strings.Contains(out, "base_flow_id") {
		t.Fatalf("schema: %d %s", code, out)
	}
	if code, _, _ := run("no_such_tool", "{}"); code == 0 {
		t.Fatal("an unknown tool should fail")
	}
}

// The coding tools added for the office laptop (backlog N1, N2, N11) work
// through the tool command, with no MCP: one process start each.
func TestNewToolsThroughTheToolCommand(t *testing.T) {
	h, ws := flowHub(t)
	for _, kv := range h.Bridge.Env() {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	if err := os.WriteFile(filepath.Join(ws, "shop.py"), []byte("class Cart:\n    def add(self, x):\n        return x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := extension.RunToolCLI(args, strings.NewReader(""), &out, &errb)
		return code, out.String(), errb.String()
	}
	code, out, _ := run("list")
	for _, want := range []string{"read_outline\t", "read_symbol\t", "apply_edits\t", "state_store\t"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("list lacks %q:\n%s", want, out)
		}
	}
	if code, out, e := run("read_outline", `{"path":"shop.py"}`); code != 0 || !strings.Contains(out, "method  def add(self, x):") {
		t.Fatalf("read_outline: %d %s %s", code, out, e)
	}
	if code, out, e := run("read_symbol", `{"path":"shop.py","symbol":"Cart.add"}`); code != 0 || !strings.Contains(out, "3 |         return x") {
		t.Fatalf("read_symbol: %d %s %s", code, out, e)
	}
	if code, out, e := run("apply_edits", `{"changes":[{"path":"shop.py","edits":[{"old_text":"return x","new_text":"return x * 2"}]},{"path":"notes.md","content":"# Notes\n"}]}`); code != 0 || !strings.Contains(out, "Changed 2 files.") {
		t.Fatalf("apply_edits: %d %s %s", code, out, e)
	}
	if b, _ := os.ReadFile(filepath.Join(ws, "shop.py")); !strings.Contains(string(b), "x * 2") {
		t.Fatal("apply_edits did not write")
	}
	if code, out, e := run("state_store", `{"store":"triage","action":"seen","items":["A-1"]}`); code != 0 || !strings.Contains(out, `"new":["A-1"]`) {
		t.Fatalf("state_store: %d %s %s", code, out, e)
	}
	if code, out, _ := run("state_store", `{"store":"triage","action":"seen","items":["A-1"]}`); code != 0 || !strings.Contains(out, `"new":[]`) {
		t.Fatalf("state_store second run: %d %s", code, out)
	}
}

// noMCP is an agent whose CLI never loads Workflow Studio's MCP server.
type noMCP struct{}

func (noMCP) Name() string { return "nomcp" }
func (noMCP) Status(context.Context) agent.Status {
	return agent.Status{Name: "nomcp", Available: true}
}
func (noMCP) Run(_ context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	emit(agent.Event{Type: "model.text", Data: map[string]any{"text": "done"}})
	return agent.Result{Text: "done"}, nil
}

// A run whose agent never reached Workflow Studio's tools says so, and its
// prompt told the agent about the tool command.
func TestRunWarnsWhenToolsDidNotReachTheAgent(t *testing.T) {
	h, _ := newHub(t)
	h.Agents.Add(noMCP{})
	if err := h.SetAgent("nomcp", "", ""); err != nil {
		t.Fatal(err)
	}
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	id, err := h.RunPrompt("hello", PromptOptions{Tools: true})
	if err != nil {
		t.Fatal(err)
	}
	warned, noted := false, false
	for to := time.After(10 * time.Second); ; {
		select {
		case e := <-ch:
			if e.RunID != id {
				continue
			}
			if e.Type == "prompt.compose" && strings.Contains(e.Str("prompt"), `"$CODEGEN_TOOL" tool list`) {
				noted = true
			}
			if e.Type == "tools.unreachable" {
				warned = e.Seq > 0 && strings.Contains(e.Summary, "agentbridge")
			}
			if e.Type == "run.end" {
				if !noted || !warned {
					t.Fatalf("note in the prompt %v, warning %v", noted, warned)
				}
				return
			}
		case <-to:
			t.Fatal("timed out")
		}
	}
}
