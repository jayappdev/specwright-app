package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fastMock() *Mock { return &Mock{Delay: time.Millisecond} }

func TestMockRunPurposes(t *testing.T) {
	cases := []struct {
		name  string
		req   Request
		check func(t *testing.T, res Result, col *collector)
	}{
		{name: "generate", req: Request{Purpose: "generate", Prompt: "Description: list the TODO comments\nRuns in: Bash"},
			check: func(t *testing.T, res Result, _ *collector) {
				var d map[string]any
				body := strings.Trim(strings.TrimSpace(res.Text), "`json\n")
				if err := json.Unmarshal([]byte(body), &d); err != nil || d["name"] != "find-todos" {
					t.Fatalf("%v %q", err, res.Text)
				}
			}},
		{name: "script", req: Request{Purpose: "script", Prompt: "x"},
			check: func(t *testing.T, res Result, _ *collector) {
				if !strings.Contains(res.Text, "count-todos.sh") {
					t.Fatal(res.Text)
				}
			}},
		{name: "review", req: Request{Purpose: "review", Prompt: "work [mock:critical]"},
			check: func(t *testing.T, res Result, _ *collector) {
				if !strings.Contains(res.Text, "CRITICAL") {
					t.Fatal(res.Text)
				}
			}},
		{name: "flow", req: Request{Purpose: "flow", Prompt: "Summarise this"},
			check: func(t *testing.T, res Result, col *collector) {
				if res.Text != "Summary: Summarise this" || col.count("model.text") != 1 {
					t.Fatalf("%q", res.Text)
				}
			}},
		{name: "unknown step answers generically", req: Request{Step: "nope", Prompt: "do the thing"},
			check: func(t *testing.T, res Result, _ *collector) {
				if res.Text != "Done: do the thing" {
					t.Fatal(res.Text)
				}
			}},
		{name: "test with a hint but no bridge", req: Request{Purpose: "test", Hints: []ToolHint{{Name: "t", Args: map[string]any{"a": 1}}}},
			check: func(t *testing.T, res Result, col *collector) {
				r, _ := col.first("tool.result")
				if r.Data["ok"] != false || !strings.Contains(res.Text, "no extension bridge configured") {
					t.Fatalf("%v %q", r.Data, res.Text)
				}
			}},
		{name: "resume is logged and the session kept", req: Request{Prompt: "x", SessionID: "s9", Resume: true},
			check: func(t *testing.T, res Result, col *collector) {
				if res.SessionID != "s9" || col.count("agent.log") != 1 {
					t.Fatalf("%+v", res)
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var col collector
			tc.req.Dir = t.TempDir()
			res, err := fastMock().Run(context.Background(), tc.req, col.emit)
			if err != nil {
				t.Fatal(err)
			}
			// token and cost accounting: one usage event, cost follows the context size
			u, ok := col.first("run.usage")
			if !ok || res.CostUSD <= 0 || u.Data["cost_usd"] != res.CostUSD {
				t.Fatalf("usage %v cost %v", u, res.CostUSD)
			}
			tc.check(t, res, &col)
		})
	}
}

func TestMockRunWritesSpecFiles(t *testing.T) {
	dir := t.TempDir()
	var col collector
	_, err := fastMock().Run(context.Background(), Request{Step: "specify", Prompt: "/speckit.specify an order service", Dir: dir}, col.emit)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "specs/001-feature/spec.md"))
	if err != nil || !strings.Contains(string(b), "an order service") {
		t.Fatalf("%v %s", err, b)
	}
	// clarify appends, read of a missing file says so
	_, _ = fastMock().Run(context.Background(), Request{Step: "clarify", Prompt: "/c EUR only", Dir: dir}, col.emit)
	b, _ = os.ReadFile(filepath.Join(dir, "specs/001-feature/spec.md"))
	if !strings.Contains(string(b), "Clarifications\n- EUR only") {
		t.Fatalf("%s", b)
	}
	_, _ = fastMock().Run(context.Background(), Request{Step: "analyze", Prompt: "x", Dir: t.TempDir()}, col.emit)
	found := false
	for _, e := range col.evs {
		if e.Type == "tool.result" && e.Data["output"] == "file does not exist yet" {
			found = true
		}
	}
	if !found {
		t.Fatal("reading a missing file must say so")
	}
}

func TestMockRunFailAndLoopAndCancel(t *testing.T) {
	if _, err := fastMock().Run(context.Background(), Request{Prompt: "[mock:fail]"}, func(Event) {}); err == nil || !strings.Contains(err.Error(), "failed on purpose") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	var col collector
	_, err := fastMock().Run(ctx, Request{Prompt: "[mock:loop]"}, col.emit)
	if !errors.Is(err, context.DeadlineExceeded) || col.count("tool.call") < 2 {
		t.Fatalf("%v, %d calls", err, col.count("tool.call"))
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if _, err := (&Mock{Delay: time.Hour}).Run(ctx2, Request{Step: "specify", Prompt: "x", Dir: t.TempDir()}, func(Event) {}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestMockBuiltinThroughBridge(t *testing.T) {
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		var in struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Name == "bad" {
			_, _ = w.Write([]byte(`{"error":"denied"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"output":"listed"}`))
	}))
	defer srv.Close()
	env := []string{"CODEGEN_BRIDGE_URL=" + srv.URL, "CODEGEN_BRIDGE_TOKEN=tok"}
	if out, ok := callBuiltin(env, "list_directory", nil); !ok || out != "listed" || gotAuth != "Bearer tok" || gotPath != "/builtin" {
		t.Fatalf("%q %v %q %q", out, ok, gotAuth, gotPath)
	}
	if _, ok := callBuiltin(env, "bad", nil); ok {
		t.Fatal("an error reply is a failure")
	}
	if out, ok := callBridge(env, "tool", map[string]any{"a": 1}); !ok || out != "listed" || gotPath != "/call" {
		t.Fatalf("%q %v", out, ok)
	}
	if out, ok := callBridge(env, "bad", nil); ok || out != "denied" {
		t.Fatalf("%q %v", out, ok)
	}
	for _, f := range []func([]string) (string, bool){
		func(e []string) (string, bool) { return callBuiltin(e, "x", nil) },
		func(e []string) (string, bool) { return callBridge(e, "x", nil) },
	} {
		if out, ok := f(nil); ok || !strings.Contains(out, "no ") {
			t.Fatalf("%q %v", out, ok)
		}
		if _, ok := f([]string{"CODEGEN_BRIDGE_URL=http://127.0.0.1:1"}); ok {
			t.Fatal("unreachable bridge is a failure")
		}
	}
	// the playground step calls built-ins; its tool.result carries the bridge's answer
	var col collector
	_, err := fastMock().Run(context.Background(), Request{Step: "playground", Prompt: "q", Env: env, Dir: t.TempDir()}, col.emit)
	if err != nil || col.count("tool.call") != 2 || col.count("tool.result") != 2 {
		t.Fatalf("%v %d", err, col.count("tool.call"))
	}
}

func TestMockHelpersTable(t *testing.T) {
	for in, want := range map[string]string{
		"/speckit.specify  build it \nmore": "build it", "plain first line\nsecond": "plain first line", "": "",
	} {
		if got := firstArg(in); got != want {
			t.Errorf("firstArg(%q)=%q want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"List the TODO comments in code": "list-the-todo", "  ": "tool", "123 go": "tool-123-go", "Hello, World!": "hello-world",
	} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q)=%q want %q", in, got, want)
		}
	}
}

func TestMockDraftCases(t *testing.T) {
	langs := map[string]string{"Go": "go run", "Java": "java ", "Bash": "bash ", "Node.js (20)": "node ", "": "node "}
	for lang, cmd := range langs {
		for _, desc := range []string{"count words", "find TODO markers"} {
			prompt := "Description: " + desc + "\n"
			if lang != "" {
				prompt += "Runs in: " + lang + "\n"
			}
			var d map[string]any
			if err := json.Unmarshal([]byte(strings.Trim(strings.TrimSpace(MockDraft(prompt)), "`json\n")), &d); err != nil {
				t.Fatalf("%s/%s: %v", lang, desc, err)
			}
			if !strings.Contains(d["command"].(string), cmd) || d["script"] == "" {
				t.Errorf("%s/%s: %v", lang, desc, d["command"])
			}
		}
	}
	draft := MockDraft("Description: count words\nRuns in: Bash")
	cur := strings.Trim(strings.TrimSpace(draft), "`json\n")
	rev := MockDraft("Change request: add a flag\nCurrent tool:\n" + cur)
	if !strings.Contains(rev, "# revised: add a flag") {
		t.Fatal(rev)
	}
	fixed := MockDraft("The test failed\nCurrent tool:\n" + cur)
	if !strings.Contains(fixed, "fixed after a failed test") {
		t.Fatal(fixed)
	}
}

func TestMockFlowAnswers(t *testing.T) {
	cases := []struct{ name, prompt, want string }{
		{"input from previous step", "Do\n## Input from the previous step\n```\nfirst line\nsecond\n```", "Saw input: first line"},
		{"revise", "x\nRevise it: shorter\nmore", "Revised answer (shorter)"},
		{"transform uppercases", "Data:\n```\nabc\n```\n", "ABC"},
		{"tool arguments", "What the call should achieve:\nopen it\nIts parameters:\n- path (string): where\n{\"arguments\":", `"path": "AI: open it"`},
		{"summary", "Just this line\nand more", "Summary: Just this line"},
	}
	for _, tc := range cases {
		if got := mockFlowAnswer(tc.prompt); !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q lacks %q", tc.name, got, tc.want)
		}
	}
}

func TestMockDecisionTable(t *testing.T) {
	prompt := func(data string) string {
		return "You decide which path a flow takes next.\n## Paths (choose exactly one)\n- a: Approve — ok\n- b: Reject — no\n- else: Other\n\n## The data that reached this step\n```\n" + data + "\n```\n\n"
	}
	cases := []struct {
		data, path string
		conf       float64
	}{
		{"nothing relevant", "a", 90},
		{"please reject this", "b", 90},
		{"approve [mock:unsure]", "a", 40},
		{"[mock:bad]", "no-such-path", 90},
	}
	for _, tc := range cases {
		var d struct {
			Path       string  `json:"path"`
			Confidence float64 `json:"confidence"`
		}
		if err := json.Unmarshal([]byte(mockFlowAnswer(prompt(tc.data))), &d); err != nil || d.Path != tc.path || d.Confidence != tc.conf {
			t.Errorf("%q: %+v %v", tc.data, d, err)
		}
	}
}

func TestMockImproveTable(t *testing.T) {
	cases := []struct {
		name, prompt string
		done         bool
		contains     string
	}{
		{"result already good", "You are improving\n## The tool's result\n```\ngood\n```\n", true, ""},
		{"result not good fills the arguments", "You are improving\n## The tool x\n\n- path (string): p\n\n## The tool's result\n```\nbad\n```\n", false, `"path":"good"`},
		{"check passes", "You are improving\n## What the check found\n```\nPASS\n```\n## Your current result\n```\nr\n```\n", true, ""},
		{"check fails", "You are improving\n## What the check found\n```\nFAIL\n```\n## Your current result\n```\nr\n```\n", false, "fixed r"},
		{"person asked for changes overrides a pass", "You are improving\nasked for changes\n## What the check found\n```\nPASS\n```\n## Your current result\n```\nr\n```\n", false, "fixed r"},
	}
	for _, tc := range cases {
		out := mockFlowAnswer(tc.prompt)
		var d struct{ Done bool }
		if err := json.Unmarshal([]byte(out), &d); err != nil || d.Done != tc.done || !strings.Contains(out, tc.contains) {
			t.Errorf("%s: %s", tc.name, out)
		}
	}
	if s := MockScript("Current script:\nx"); !strings.Contains(s, "tr -d") {
		t.Fatal("a revision changes the script")
	}
}
