//go:build e2e

// Package e2e holds end-to-end smoke tests: the real app layer (core.Hub,
// through the methods app.go binds) on a temporary project, with a fake
// Claude Code CLI (./fakeclaude) on PATH that prints canned stream-json.
//
// Run them with `make e2e` (go test -tags e2e -race ./e2e/...). They use
// only exported API, spend nothing, and touch nothing outside temporary
// folders: HOME, Workflow Studio's own folder and the machine policy all point
// into one.
package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/core"
	"workflowstudio/internal/speckit"
	"workflowstudio/internal/workflow"
)

// binDir holds the fake claude, its rules.json and its calls.jsonl.
var binDir string

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	tmp, err := os.MkdirTemp("", "flowwright-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(tmp)
	binDir = filepath.Join(tmp, "bin")
	if err := buildFake(binDir); err != nil {
		fmt.Fprintln(os.Stderr, "build the fake claude:", err)
		return 1
	}
	if err := isolate(tmp); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	core.AskPermissionTimeout = 3 * time.Second // an unanswered prompt fails fast
	return m.Run()
}

// buildFake compiles ./fakeclaude as dir/claude.
func buildFake(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	name := "claude"
	if os.PathSeparator == '\\' {
		name += ".exe"
	}
	cmd := exec.Command("go", "build", "-tags", "e2e", "-o", filepath.Join(dir, name), "./fakeclaude")
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

// isolate points everything the app reads or writes outside the project
// into tmp, and puts the fake claude first on PATH (with no copilot).
func isolate(tmp string) error {
	// keep Go's caches where they are: the build check compiles a project
	for _, k := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		out, err := exec.Command("go", "env", k).Output()
		if err != nil {
			return fmt.Errorf("go env %s: %w", k, err)
		}
		os.Setenv(k, strings.TrimSpace(string(out)))
	}
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		return err
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		return err
	}
	env := map[string]string{
		"HOME":                home,
		"XDG_CONFIG_HOME":     filepath.Join(home, ".config"),
		"FLOWWRIGHT_HOME":     filepath.Join(tmp, "flowwright"),
		"PATH":                strings.Join([]string{binDir, filepath.Dir(goBin), "/usr/bin", "/bin", "/usr/sbin", "/sbin"}, string(os.PathListSeparator)),
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     "e2e",
		"GIT_AUTHOR_EMAIL":    "e2e@example.invalid",
		"GIT_COMMITTER_NAME":  "e2e",
		"GIT_COMMITTER_EMAIL": "e2e@example.invalid",
		"GOFLAGS":             "-mod=mod",
		"GOTOOLCHAIN":         "local",
	}
	for k, v := range env {
		os.Setenv(k, v)
	}
	core.PolicyPath = filepath.Join(tmp, "policy.json") // no machine policy
	return nil
}

// Rule is one canned answer of the fake claude (see fakeclaude/main.go).
type Rule struct {
	Match  []string          `json:"match"`
	Writes map[string]string `json:"writes,omitempty"`
	Reply  string            `json:"reply"`
	Fail   bool              `json:"fail,omitempty"`
}

// Call is one invocation of the fake claude.
type Call struct {
	Args   []string `json:"args"`
	Dir    string   `json:"dir"`
	Prompt string   `json:"prompt"`
	Rule   int      `json:"rule"`
}

// script sets the fake claude's answers and clears its call log.
func script(t *testing.T, rules ...Rule) {
	t.Helper()
	if rules == nil {
		rules = []Rule{}
	}
	b, _ := json.MarshalIndent(rules, "", "  ")
	if err := os.WriteFile(filepath.Join(binDir, "rules.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(binDir, "calls.jsonl"))
}

// calls is what the app sent the fake claude so far in this test.
func calls(t *testing.T) []Call {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(binDir, "calls.jsonl"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []Call
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l == "" {
			continue
		}
		var c Call
		if err := json.Unmarshal([]byte(l), &c); err != nil {
			t.Fatalf("calls.jsonl: %v: %s", err, l)
		}
		out = append(out, c)
	}
	return out
}

// app is the hub as app.go builds it, on a fresh project folder.
type app struct {
	*core.Hub
	ws    string
	ch    <-chan bus.Event
	store string
}

// newApp opens a hub (its data in a temp folder) with the real Claude
// driver, and opens ws (a fresh temp folder, with files) as the project.
func newApp(t *testing.T, files map[string]string) *app {
	t.Helper()
	script(t)
	storeDir := filepath.Join(t.TempDir(), "store")
	h, err := core.New(core.Options{StoreDir: storeDir, Agent: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	ch, unsub := h.Bus.Subscribe(1<<14, nil)
	t.Cleanup(unsub)
	ws := filepath.Join(t.TempDir(), "shop")
	writeFiles(t, ws, files)
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := h.OpenWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	return &app{Hub: h, ws: ws, ch: ch, store: storeDir}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, s := range files {
		abs := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// specKitReady puts a sample Spec Kit in the hub's download cache (no
// network) and sets it up in the project, as Settings › Spec Kit does.
func (a *app) specKitReady(t *testing.T) {
	t.Helper()
	cache := speckit.Cache{Dir: filepath.Join(a.Store.Dir(), "speckit")}
	for _, in := range speckit.Integrations {
		if err := speckit.WriteSample(cache.Source("1.4.0", in), in, "1.4.0"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.InitSpecKit("", "claude"); err != nil {
		t.Fatal(err)
	}
}

// setInput sets a workflow step's input, as the step editor does.
func (a *app) setInput(t *testing.T, step, text string) {
	t.Helper()
	wf, err := a.Workflow()
	if err != nil {
		t.Fatal(err)
	}
	i := wf.Index(step)
	if i < 0 {
		t.Fatalf("no step %q in %s", step, wf.ID)
	}
	wf.Steps[i].Input = text
	if err := a.SaveWorkflow(*wf); err != nil {
		t.Fatal(err)
	}
}

// step is a workflow step's state.
func (a *app) step(t *testing.T, id string) workflow.Step {
	t.Helper()
	wf, err := a.Workflow()
	if err != nil {
		t.Fatal(err)
	}
	i := wf.Index(id)
	if i < 0 {
		t.Fatalf("no step %q", id)
	}
	return wf.Steps[i]
}

// waitEvent waits for an event of run runID ("" = any run) of type typ.
func (a *app) waitEvent(t *testing.T, runID, typ string) bus.Event {
	t.Helper()
	to := time.After(30 * time.Second)
	for {
		select {
		case e := <-a.ch:
			if (runID == "" || e.RunID == runID) && e.Type == typ {
				return e
			}
			if e.RunID == runID && e.Type == "run.end" && typ != "run.end" {
				t.Fatalf("run %s ended (%v) while waiting for %s", runID, e.Data, typ)
			}
		case <-to:
			t.Fatalf("timed out waiting for %s of run %s", typ, runID)
		}
	}
}

// eventually polls f until it returns "" (or fails the test with its last answer).
func eventually(t *testing.T, what string, f func() string) {
	t.Helper()
	var why string
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(25 * time.Millisecond) {
		if why = f(); why == "" {
			return
		}
	}
	t.Fatalf("%s: %s", what, why)
}
