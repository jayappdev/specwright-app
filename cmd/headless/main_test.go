package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/extension"
)

func TestParseOptionsDefaults(t *testing.T) {
	o, err := parseOptions(nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.ws != "." || o.agent != "claude" || o.approve != "prompt" || o.perms != "ask" || o.speed != 4 {
		t.Fatalf("defaults: %+v", o)
	}
	if o.storeDir != "" || o.asJSON || o.listRuns || o.reset {
		t.Fatalf("defaults: %+v", o)
	}
}

func TestParseOptionsFlags(t *testing.T) {
	o, err := parseOptions([]string{"-agent", "mock", "-approve", "auto", "-input", "specify=An order service", "-input", "plan=Go",
		"-store", "rel/store", "-json", "-steps", "plan,tasks", "-speed", "0"})
	if err != nil {
		t.Fatal(err)
	}
	if o.agent != "mock" || o.approve != "auto" || !o.asJSON || o.steps != "plan,tasks" || o.speed != 0 {
		t.Fatalf("%+v", o)
	}
	if len(o.inputs) != 2 || o.inputs[0] != "specify=An order service" || o.inputs[1] != "plan=Go" {
		t.Fatalf("inputs: %v", o.inputs)
	}
	// the agent runs in the project's folder: the store must be absolute
	if !filepath.IsAbs(o.storeDir) || !strings.HasSuffix(o.storeDir, filepath.Join("rel", "store")) {
		t.Fatalf("store: %q", o.storeDir)
	}
}

func TestParseOptionsErrors(t *testing.T) {
	quiet(t)
	if _, err := parseOptions([]string{"-nope"}); err == nil {
		t.Fatal("an unknown flag parsed")
	}
	if _, err := parseOptions([]string{"-h"}); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("-h: %v", err)
	}
	if got := run([]string{"-nope"}); got != 2 {
		t.Fatalf("run with a bad flag = %d, want 2", got)
	}
	if got := run([]string{"-h"}); got != 0 {
		t.Fatalf("run -h = %d, want 0", got)
	}
}

func TestDecide(t *testing.T) {
	quiet(t)
	gate := bus.Event{Type: "gate.wait", Data: map[string]any{"gate": "approval"}}
	loop := bus.Event{Type: "gate.wait", Data: map[string]any{"gate": "loop"}}
	none := bufio.NewReader(strings.NewReader(""))
	for _, c := range []struct {
		mode, in   string
		e          bus.Event
		kind, text string
	}{
		{"auto", "", gate, "approve", ""},
		{"auto", "", loop, "reject", "loop detected"}, // never approve a loop unattended
		{"stop", "", gate, "", ""},
		{"prompt", "a\n", gate, "approve", ""},
		{"prompt", "what\nyes\n", gate, "approve", ""}, // asks again until it understands
		{"prompt", "c add a test\n", gate, "changes", "add a test"},
		{"prompt", "Reject not this\n", gate, "reject", "not this"},
		{"prompt", "", gate, "", ""}, // stdin closed: pause
	} {
		in := none
		if c.in != "" {
			in = bufio.NewReader(strings.NewReader(c.in))
		}
		kind, text := decide(c.mode, c.e, in)
		if kind != c.kind || text != c.text {
			t.Errorf("decide(%s, %q) = %q, %q; want %q, %q", c.mode, c.in, kind, text, c.kind, c.text)
		}
	}
}

func TestPermissionAskerModes(t *testing.T) {
	req := extension.PermissionRequest{Tool: "Bash"}
	if a := permissionAsker(nil, "allow")(context.Background(), req); !a.Allow {
		t.Fatalf("allow: %+v", a)
	}
	a := permissionAsker(nil, "deny")(context.Background(), req)
	if a.Allow || !strings.Contains(a.Message, "Bash is not allowed") {
		t.Fatalf("deny: %+v", a)
	}
}

func TestPrinter(t *testing.T) {
	e := bus.Event{Type: "run.end", Summary: "Run done", TS: time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)}
	text := capture(t, func() { newPrinter(false).print(e) })
	if !strings.Contains(text, "03:04:05") || !strings.Contains(text, "run.end") || !strings.Contains(text, "Run done") {
		t.Fatalf("text: %q", text)
	}
	if out := capture(t, func() { newPrinter(false).print(bus.Event{Type: "agent.log", Summary: "noise"}) }); out != "" {
		t.Fatalf("agent.log printed: %q", out)
	}
	js := capture(t, func() { newPrinter(true).print(e) })
	if !strings.HasPrefix(js, "{") || !strings.Contains(js, `"run.end"`) {
		t.Fatalf("json: %q", js)
	}
}

// A prompt with the mock agent runs, is recorded, and lists with -runs.
func TestRunPromptAndListRuns(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the mock agent")
	}
	dir := t.TempDir()
	ws, st := filepath.Join(dir, "ws"), filepath.Join(dir, "store")
	_ = os.MkdirAll(ws, 0o755)
	var code int
	out := capture(t, func() {
		code = run([]string{"-agent", "mock", "-workspace", ws, "-store", st, "-permissions", "deny", "-prompt", "say hi"})
	})
	if code != 0 {
		t.Fatalf("prompt exited %d:\n%s", code, out)
	}
	if !strings.Contains(out, "run.end") {
		t.Fatalf("no run.end printed:\n%s", out)
	}
	list := capture(t, func() { code = run([]string{"-store", st, "-runs"}) })
	if code != 0 || !strings.Contains(list, "playground") || !strings.Contains(list, "done") {
		t.Fatalf("-runs exited %d:\n%s", code, list)
	}
}

// A step input naming no step of the workflow fails before anything runs.
func TestRunBadInput(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a workspace")
	}
	quiet(t)
	dir := t.TempDir()
	ws := filepath.Join(dir, "ws")
	_ = os.MkdirAll(ws, 0o755)
	if code := run([]string{"-agent", "mock", "-workspace", ws, "-store", filepath.Join(dir, "store"), "-input", "nosuchstep=x"}); code != 1 {
		t.Fatalf("exited %d, want 1", code)
	}
}

// capture returns what f prints on stdout.
func capture(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() { b, _ := io.ReadAll(r); done <- string(b) }()
	defer func() { os.Stdout = old }()
	f()
	w.Close()
	os.Stdout = old
	return <-done
}

// quiet drops stderr for the test (usage text, prompts).
func quiet(t *testing.T) {
	t.Helper()
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = null
	t.Cleanup(func() { os.Stderr = old; null.Close() })
}

// A workflow step with the mock agent, its gate approved unattended.
func TestRunStepApprovedAuto(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the mock agent")
	}
	dir := t.TempDir()
	ws := filepath.Join(dir, "ws")
	_ = os.MkdirAll(ws, 0o755)
	var code int
	out := capture(t, func() {
		code = run([]string{"-agent", "mock", "-workspace", ws, "-store", filepath.Join(dir, "store"), "-permissions", "allow",
			"-init", "claude", "-project", "orders", "-approve", "auto", "-steps", "constitution", "-input", "constitution=Keep it simple"})
	})
	if code != 0 {
		t.Fatalf("exited %d:\n%s", code, out)
	}
	if !strings.Contains(out, "gate.wait") || !strings.Contains(out, "run.end") {
		t.Fatalf("no gate or end printed:\n%s", out)
	}
}
