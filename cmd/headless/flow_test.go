package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/core"
	"workflowstudio/internal/flow"
)

// flowWorkspace makes a workspace with two flows: "shout" (an input made
// upper case, no AI) and "ask-ai" (one AI step, which the review settings
// pause after).
func flowWorkspace(t *testing.T) (ws, store string) {
	t.Helper()
	if testing.Short() {
		t.Skip("opens a workspace")
	}
	dir := t.TempDir()
	ws, store = filepath.Join(dir, "ws"), filepath.Join(dir, "store")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	shout := flow.New("shout", "Shout it")
	shout.Inputs = []flow.Input{{Name: "text", Label: "Text", Type: "text", Required: true}}
	shout.Nodes = append(shout.Nodes,
		flow.Node{ID: "text", Type: "transform", Op: "template", Template: "{{inputs.text}}", X: 200},
		flow.Node{ID: "up", Type: "transform", Op: "uppercase", X: 400},
		flow.Node{ID: "out", Type: "output", Title: "Loud", Format: "txt", Template: "{{steps.up}}!", X: 600})
	shout.Edges = []flow.Edge{{From: "start", To: "text"}, {From: "text", To: "up"}, {From: "up", To: "out"}}
	ai := flow.New("ask-ai", "Ask the AI")
	ai.Nodes = append(ai.Nodes,
		flow.Node{ID: "write", Type: "ai", Title: "Write", Prompt: "Say hello", X: 200},
		flow.Node{ID: "out", Type: "output", Title: "Answer", Format: "txt", Template: "{{steps.write}}", X: 400})
	ai.Edges = []flow.Edge{{From: "start", To: "write"}, {From: "write", To: "out"}}
	for _, f := range []*flow.Flow{shout, ai} {
		if err := flow.Save(ws, f); err != nil {
			t.Fatal(err)
		}
	}
	return ws, store
}

func headless(t *testing.T, args ...string) (int, string) {
	t.Helper()
	if os.Getenv("HEADLESS_TEST_STDERR") == "" {
		quiet(t)
	}
	var code int
	out := capture(t, func() { code = run(args) })
	return code, out
}

func TestFlowListAndRunByName(t *testing.T) {
	ws, st := flowWorkspace(t)
	base := []string{"-agent", "mock", "-workspace", ws, "-store", st, "-permissions", "deny"}
	code, out := headless(t, append(base, "-flows")...)
	if code != 0 || !strings.Contains(out, "shout") || !strings.Contains(out, "-input text=") || !strings.Contains(out, "required") {
		t.Fatalf("-flows exited %d:\n%s", code, out)
	}
	code, out = headless(t, append(base, "-flow", "SHOUT IT", "-input", "text=hello")...)
	if code != 0 || !strings.Contains(out, "HELLO!") || !strings.Contains(out, "flow Shout it: done") {
		t.Fatalf("run by name exited %d:\n%s", code, out)
	}
}

func TestFlowRunJSONAndFileInput(t *testing.T) {
	ws, st := flowWorkspace(t)
	in := filepath.Join(t.TempDir(), "in.txt")
	if err := os.WriteFile(in, []byte("from a file"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := headless(t, "-agent", "mock", "-workspace", ws, "-store", st, "-json", "-flow", "shout", "-input", "text=@"+in)
	if code != 0 {
		t.Fatalf("exited %d:\n%s", code, out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var last struct {
		Type, Status string
		State        core.FlowRunState
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
		t.Fatalf("last line is not JSON: %v\n%s", err, out)
	}
	if last.Type != "flow.result" || last.Status != "done" || len(last.State.Outputs) != 1 || last.State.Outputs[0].Content != "FROM A FILE!" {
		t.Fatalf("result %+v", last)
	}
	for _, l := range lines {
		if !json.Valid([]byte(l)) {
			t.Fatalf("not JSON: %q", l)
		}
	}
}

func TestFlowEachItem(t *testing.T) {
	ws, st := flowWorkspace(t)
	code, out := headless(t, "-agent", "mock", "-workspace", ws, "-store", st, "-flow", "shout", "-input", "text=a\nb", "-each", "text")
	if code != 0 || !strings.Contains(out, "A!") || !strings.Contains(out, "B!") {
		t.Fatalf("exited %d:\n%s", code, out)
	}
}

// Problems found before the run starts exit 1 and run nothing.
func TestFlowRefusals(t *testing.T) {
	ws, st := flowWorkspace(t)
	base := []string{"-agent", "mock", "-workspace", ws, "-store", st}
	for name, args := range map[string][]string{
		"no such flow":         {"-flow", "nope"},
		"a required input":     {"-flow", "shout"},
		"an unknown input":     {"-flow", "shout", "-input", "text=x", "-input", "colour=red"},
		"a missing input file": {"-flow", "shout", "-input", "text=@/no/such/file"},
		"a bad review setting": {"-flow", "shout", "-input", "text=x", "-review", "sometimes"},
	} {
		if code, out := headless(t, append(base, args...)...); code != 1 {
			t.Errorf("%s: exited %d, want 1:\n%s", name, code, out)
		}
	}
}

// Unattended, a review is passed (auto) or ends the run with exit 3 (stop).
func TestFlowReviewModes(t *testing.T) {
	ws, st := flowWorkspace(t)
	base := []string{"-agent", "mock", "-workspace", ws, "-store", st, "-permissions", "deny", "-flow", "ask-ai", "-review", "ai"}
	if code, out := headless(t, append(base, "-approve", "auto")...); code != 0 || !strings.Contains(out, ": done") {
		t.Fatalf("auto exited %d:\n%s", code, out)
	}
	if code, out := headless(t, append(base, "-approve", "stop")...); code != exitFlowReview || !strings.Contains(out, ": stopped") {
		t.Fatalf("stop exited %d, want %d:\n%s", code, exitFlowReview, out)
	}
}

func TestReviewDecision(t *testing.T) {
	quiet(t)
	plain := core.FlowRunState{Review: &core.FlowReview{Title: "Write", Output: "hi"}}
	choose := core.FlowRunState{Review: &core.FlowReview{Title: "Route", Choices: []core.FlowChoice{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}, Suggested: "b"}}
	unsure := core.FlowRunState{Review: &core.FlowReview{Title: "Route", Choices: choose.Review.Choices}}
	in := func(s string) *bufio.Reader { return bufio.NewReader(strings.NewReader(s)) }
	for _, c := range []struct {
		name, mode, stdin string
		st                core.FlowRunState
		action, branch    string
		code              int
	}{
		{"auto continues", "auto", "", plain, "continue", "", 0},
		{"auto takes the AI's choice", "auto", "", choose, "choose", "b", 0},
		{"auto cannot choose for a person", "auto", "", unsure, "", "", exitFlowEnded},
		{"stop", "stop", "", plain, "", "", exitFlowReview},
		{"prompt continue", "prompt", "what\nc\n", plain, "continue", "", 0},
		{"prompt no more reviews", "prompt", "n\n", plain, "no-more-reviews", "", 0},
		{"prompt stop", "prompt", "s\n", plain, "", "", exitFlowEnded},
		{"prompt a path", "prompt", "9\n1\n", choose, "choose", "a", 0},
		{"prompt, no terminal", "prompt", "", plain, "", "", exitFlowEnded},
	} {
		d, code := reviewDecision(c.mode, c.st, in(c.stdin))
		if d.Action != c.action || d.Branch != c.branch || code != c.code {
			t.Errorf("%s: got %+v %d", c.name, d, code)
		}
	}
}
