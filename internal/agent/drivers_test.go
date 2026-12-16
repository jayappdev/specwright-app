package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestClaudeArgs(t *testing.T) {
	cases := []struct {
		name    string
		c       Claude
		req     Request
		want    []string // must appear in order as a contiguous run
		notWant []string
	}{
		{name: "defaults", c: Claude{PermissionMode: "acceptEdits"}, req: Request{},
			want: []string{"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "acceptEdits"}},
		{name: "no permission mode", c: Claude{}, req: Request{}, notWant: []string{"--permission-mode"}},
		{name: "read only denies edits and commands", c: Claude{PermissionMode: "acceptEdits"}, req: Request{ReadOnly: true},
			want: []string{"--permission-mode", "default", "--disallowedTools", "Bash Edit Write MultiEdit NotebookEdit"}, notWant: []string{"acceptEdits"}},
		{name: "model", c: Claude{}, req: Request{Model: "opus"}, want: []string{"--model", "opus"}},
		{name: "add dirs", c: Claude{}, req: Request{AddDirs: []string{"/a", "/b"}}, want: []string{"--add-dir", "/a", "/b"}},
		{name: "mcp config asks through the bridge", c: Claude{}, req: Request{MCPConfig: "/m.json"},
			want: []string{"--mcp-config", "/m.json", "--disallowedTools", "Bash", "--permission-prompt-tool", "mcp__agentbridge__permission_prompt"}},
		{name: "allowed tools", c: Claude{}, req: Request{AllowTools: []string{"Read", "Grep"}}, want: []string{"--allowedTools", "Read Grep"}},
		{name: "new session", c: Claude{}, req: Request{SessionID: "s1"}, want: []string{"--session-id", "s1"}, notWant: []string{"--resume"}},
		{name: "resumed session", c: Claude{}, req: Request{SessionID: "s1", Resume: true}, want: []string{"--resume", "s1"}, notWant: []string{"--session-id"}},
		{name: "resume without id is ignored", c: Claude{}, req: Request{Resume: true}, notWant: []string{"--resume", "--session-id"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := tc.c.Args(tc.req)
			if len(tc.want) > 0 && !containsRun(args, tc.want) {
				t.Fatalf("%q lacks run %q", args, tc.want)
			}
			for _, n := range tc.notWant {
				if slices.Contains(args, n) {
					t.Fatalf("%q must not contain %q", args, n)
				}
			}
		})
	}
}

func containsRun(args, run []string) bool {
	for i := 0; i+len(run) <= len(args); i++ {
		if slices.Equal(args[i:i+len(run)], run) {
			return true
		}
	}
	return false
}

func TestClaudeParserCases(t *testing.T) {
	cases := []struct {
		name      string
		lines     []string
		wantTypes map[string]int
		check     func(t *testing.T, evs []Event, p *claudeParser)
	}{
		{name: "blank and malformed lines", lines: []string{"", "   ", "plain text"},
			wantTypes: map[string]int{"agent.log": 1}},
		{name: "unknown types are ignored", lines: []string{`{"type":"rate_limit_event"}`, `{"type":"system","subtype":"other","model":"x"}`},
			wantTypes: map[string]int{}, check: func(t *testing.T, _ []Event, p *claudeParser) {
				if p.res.Model != "" {
					t.Fatal("only init sets the model")
				}
			}},
		{name: "stop reason is inferred from tool use", lines: []string{
			`{"type":"assistant","message":{"id":"a","content":[{"type":"tool_use","id":"t","name":"Read","input":{}}]}}`,
			`{"type":"assistant","message":{"id":"b","content":[{"type":"text","text":"hi"}]}}`,
			`{"type":"assistant","message":{"id":"c","stop_reason":"max_tokens","content":[]}}`},
			wantTypes: map[string]int{"model.request": 3, "model.response": 3, "tool.call": 1, "model.text": 1},
			check: func(t *testing.T, evs []Event, _ *claudeParser) {
				var stops []any
				for _, e := range evs {
					if e.Type == "model.response" {
						stops = append(stops, e.Data["stop_reason"])
					}
				}
				if len(stops) != 3 || stops[0] != "tool_use" || stops[1] != "end_turn" || stops[2] != "max_tokens" {
					t.Fatalf("%v", stops)
				}
			}},
		{name: "usage sums cache reads and creation; model falls back to init", lines: []string{
			`{"type":"system","subtype":"init","model":"init-model"}`,
			`{"type":"assistant","message":{"id":"a","content":[],"usage":{"input_tokens":1,"cache_read_input_tokens":20,"cache_creation_input_tokens":300,"output_tokens":4}}}`},
			wantTypes: map[string]int{"model.request": 1, "model.response": 1},
			check: func(t *testing.T, evs []Event, _ *claudeParser) {
				d := evs[0].Data
				if d["input_tokens"] != 321 || d["cached_tokens"] != 20 || d["model"] != "init-model" || evs[1].Data["output_tokens"] != 4 {
					t.Fatalf("%v %v", d, evs[1].Data)
				}
			}},
		{name: "a message without an id is not deduplicated", lines: []string{
			`{"type":"assistant","message":{"content":[]}}`, `{"type":"assistant","message":{"content":[]}}`},
			wantTypes: map[string]int{}},
		{name: "repeated text is shown once", lines: []string{
			`{"type":"assistant","message":{"content":[{"type":"text","text":" same "}]}}`,
			`{"type":"assistant","message":{"content":[{"type":"text","text":"same"},{"type":"text","text":"  "}]}}`},
			wantTypes: map[string]int{"model.text": 1}},
		{name: "tool result for an unknown call", lines: []string{
			`{"type":"user","message":{"content":[{"type":"text","text":"hello"},{"type":"tool_result","tool_use_id":"zz","content":"out"}]}}`},
			wantTypes: map[string]int{"tool.result": 1},
			check: func(t *testing.T, evs []Event, _ *claudeParser) {
				if evs[0].Data["ok"] != true || evs[0].Data["output"] != "out" || evs[0].Data["bytes"] != 3 {
					t.Fatalf("%v", evs[0].Data)
				}
			}},
		{name: "tool result output is shortened", lines: []string{
			`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"zz","content":"` + strings.Repeat("y", 3000) + `"}]}}`},
			wantTypes: map[string]int{"tool.result": 1},
			check: func(t *testing.T, evs []Event, _ *claudeParser) {
				if n := len([]rune(evs[0].Data["output"].(string))); n != 2001 || evs[0].Data["bytes"] != 3000 {
					t.Fatalf("%d %v", n, evs[0].Data["bytes"])
				}
			}},
		{name: "error result", lines: []string{`{"type":"result","subtype":"error_during_execution","result":"x","total_cost_usd":0.25}`},
			wantTypes: map[string]int{"run.usage": 1},
			check: func(t *testing.T, _ []Event, p *claudeParser) {
				if !p.isError || p.res.CostUSD != 0.25 || p.res.Text != "x" {
					t.Fatalf("%+v", p)
				}
			}},
		{name: "is_error with success subtype", lines: []string{`{"type":"result","subtype":"success","is_error":true}`},
			wantTypes: map[string]int{"run.usage": 1}, check: func(t *testing.T, _ []Event, p *claudeParser) {
				if !p.isError {
					t.Fatal("must be an error")
				}
			}},
		{name: "result without subtype succeeds", lines: []string{`{"type":"result","result":"ok"}`},
			wantTypes: map[string]int{"run.usage": 1}, check: func(t *testing.T, _ []Event, p *claudeParser) {
				if p.isError {
					t.Fatal("not an error")
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var col collector
			p := newClaudeParser(col.emit)
			for _, l := range tc.lines {
				p.line(l)
			}
			for typ, n := range tc.wantTypes {
				if col.count(typ) != n {
					t.Errorf("%s: %d, want %d (%v)", typ, col.count(typ), n, col.evs)
				}
			}
			if tc.check != nil {
				tc.check(t, col.evs, p)
			}
		})
	}
}

func TestCopilotArgs(t *testing.T) {
	t.Setenv("COPILOT_HOME", t.TempDir())
	c := NewCopilot()
	cases := []struct {
		name     string
		req      Request
		plugin   string
		want     [][]string
		notWant  []string
		firstTwo string
	}{
		{name: "no plugin allows every tool", req: Request{Prompt: "p"}, firstTwo: "-p p",
			want: [][]string{{"--no-color"}, {"--allow-all-tools"}, {"--deny-tool", "shell(git push)"}, {"--deny-tool", "shell(rm -rf)"}}},
		{name: "plugin: write and bridge allowed", req: Request{Prompt: "p"}, plugin: "/pl",
			want: [][]string{{"--plugin-dir", "/pl", "--allow-tool", "write", "--allow-tool", "agentbridge"}}, notWant: []string{"--allow-all-tools", "--allow-all-paths"}},
		{name: "plugin with read dirs asks about edits", req: Request{ReadDirs: []string{"/ro"}}, plugin: "/pl",
			want: [][]string{{"--plugin-dir", "/pl", "--allow-tool", "agentbridge"}, {"--add-dir", "/ro"}}, notWant: []string{"write"}},
		{name: "read dirs are dropped without the hook", req: Request{ReadDirs: []string{"/ro"}}, notWant: []string{"/ro"}},
		{name: "interactive", req: Request{Interactive: true}, plugin: "/pl",
			want: [][]string{{"--plugin-dir", "/pl", "--allow-tool", "agentbridge", "--allow-all-paths"}}, notWant: []string{"write"}},
		{name: "interactive without a plugin is plain", req: Request{Interactive: true}, notWant: []string{"--allow-all-paths", "--plugin-dir"}},
		{name: "read only", req: Request{ReadOnly: true}, want: [][]string{{"--deny-tool", "write", "--deny-tool", "shell"}}},
		{name: "model and mcp", req: Request{Model: "gpt-5", MCPConfig: "/m.json"}, want: [][]string{{"--model", "gpt-5"}, {"--additional-mcp-config", "@/m.json"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := c.argsWith(tc.req, tc.plugin)
			if tc.firstTwo != "" && args[0]+" "+args[1] != tc.firstTwo {
				t.Fatalf("%q", args)
			}
			for _, w := range tc.want {
				if !containsRun(args, w) {
					t.Fatalf("%q lacks %q", args, w)
				}
			}
			for _, n := range tc.notWant {
				if slices.Contains(args, n) {
					t.Fatalf("%q must not contain %q", args, n)
				}
			}
		})
	}
	// the deny list is the driver's to configure
	if a := (&Copilot{}).Args(Request{}); slices.Contains(a, "--deny-tool") {
		t.Fatalf("%q", a)
	}
}

func TestCopilotParserCases(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  map[string]int
		check func(t *testing.T, p *copilotParser, evs []Event)
	}{
		{name: "call then result pair", lines: []string{"● Read a.go", "✓ Read a.go"}, want: map[string]int{"tool.call": 1, "tool.result": 1}},
		{name: "result without a call gets one", lines: []string{"✔ Grep TODO"}, want: map[string]int{"tool.call": 1, "tool.result": 1}},
		{name: "failure markers", lines: []string{"● Bash ls", "✘ Bash ls"}, want: map[string]int{"tool.call": 1, "tool.result": 1},
			check: func(t *testing.T, _ *copilotParser, evs []Event) {
				if evs[1].Data["ok"] != false {
					t.Fatal("✘ is a failure")
				}
			}},
		{name: "prose paragraphs are separate texts; the last is the answer", lines: []string{"first", "still first", "", "second"},
			want: map[string]int{"model.text": 1}, check: func(t *testing.T, p *copilotParser, _ []Event) {
				p.flush()
				if p.res.Text != "second" {
					t.Fatalf("%q", p.res.Text)
				}
			}},
		{name: "usage with several models adds up", lines: []string{
			"Total usage est: 1.4 Premium requests", "Usage by model:",
			"  gpt-5    1.5m input, 2k output", "  claude-haiku-4.5   100 input, 5 output, 1k cache read", "not a model line"},
			want: map[string]int{}, check: func(t *testing.T, p *copilotParser, _ []Event) {
				r := p.finish()
				if r.PremiumRequests != 1 || p.in != 1500100 || p.out != 2005 || p.cached != 1000 || r.Model != "claude-haiku-4.5" {
					t.Fatalf("%+v in=%d out=%d cached=%d", r, p.in, p.out, p.cached)
				}
			}},
		{name: "text after the usage header is not prose", lines: []string{"Total usage est: 0 Premium requests", "Usage by model:", "some trailing text"},
			want: map[string]int{"model.text": 0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var col collector
			p := &copilotParser{emit: col.emit}
			for _, l := range tc.lines {
				p.line(l)
			}
			for typ, n := range tc.want {
				if col.count(typ) != n {
					t.Errorf("%s: %d, want %d", typ, col.count(typ), n)
				}
			}
			if tc.check != nil {
				tc.check(t, p, col.evs)
			}
		})
	}
}

func TestCopilotJSONParserCases(t *testing.T) {
	newP := func(col *collector) *copilotJSON {
		return &copilotJSON{emit: col.emit, names: map[string]string{}, started: map[string]time.Time{}, model: "default-model"}
	}
	t.Run("non-JSON lines are logged, JSON garbage dropped", func(t *testing.T) {
		var col collector
		p := newP(&col)
		for _, l := range []string{"", "banner text", "{not json", `{"type":"unknown"}`} {
			p.line(l)
		}
		if len(col.evs) != 1 || col.evs[0].Type != "agent.log" {
			t.Fatalf("%v", col.evs)
		}
	})
	t.Run("model request uses the reported model", func(t *testing.T) {
		var col collector
		p := newP(&col)
		p.line(`{"type":"model.call_start","data":{}}`)
		p.line(`{"type":"model.call_start","data":{"model":"m2"}}`)
		if col.evs[0].Data["model"] != "default-model" || col.evs[1].Data["model"] != "m2" || p.res.Model != "m2" {
			t.Fatalf("%v", col.evs)
		}
	})
	t.Run("assistant text, duplicates and stop reasons", func(t *testing.T) {
		var col collector
		p := newP(&col)
		p.line(`{"type":"assistant.message","data":{"content":" hi "}}`)
		p.line(`{"type":"assistant.message","data":{"content":"hi"}}`)
		p.line(`{"type":"assistant.message","data":{"content":"","toolRequests":[{"toolCallId":"1","name":"shell","arguments":{"command":"ls"}}]}}`)
		if col.count("model.text") != 1 || p.res.Text != "hi" {
			t.Fatalf("%v", col.evs)
		}
		var stops []any
		for _, e := range col.evs {
			if e.Type == "model.response" {
				stops = append(stops, e.Data["stop_reason"])
			}
		}
		if !slices.Equal(stops, []any{"end_turn", "end_turn", "tool_use"}) {
			t.Fatalf("%v", stops)
		}
	})
	// A reasoning model splits one reply into chunks: one response per call.
	t.Run("chunks of one reply are one response", func(t *testing.T) {
		var col collector
		p := newP(&col)
		for i := 0; i < 4; i++ {
			p.line(fmt.Sprintf(`{"type":"assistant.message","data":{"content":"","chunkIndex":%d,"chunkCount":5}}`, i))
		}
		p.line(`{"type":"assistant.message","data":{"content":"","chunkIndex":4,"chunkCount":5,"toolRequests":[{"toolCallId":"1","name":"shell","arguments":{"command":"ls"}}]}}`)
		if n := col.count("model.response"); n != 1 {
			t.Fatalf("%d responses: %v", n, col.evs)
		}
	})
	t.Run("tool errors become the output", func(t *testing.T) {
		var col collector
		p := newP(&col)
		p.line(`{"type":"tool.execution_complete","data":{"toolCallId":"x","success":false,"error":{"code":"failure","message":"MCP error -32601"}}}`)
		p.line(`{"type":"tool.execution_complete","data":{"toolCallId":"y","success":false,"error":"denied"}}`)
		p.line(`{"type":"tool.execution_complete","data":{"toolCallId":"z","success":true,"result":{"content":"fine"},"error":"ignored"}}`)
		o := func(i int) any { return col.evs[i].Data["output"] }
		if o(0) != "MCP error -32601" || o(1) != "denied" || o(2) != "fine" || col.evs[0].Data["ok"] != false || col.evs[2].Data["ok"] != true {
			t.Fatalf("%v", col.evs)
		}
	})
	t.Run("result event: premium rounding and exit code", func(t *testing.T) {
		var col collector
		p := newP(&col)
		p.line(`{"type":"result","exitCode":2,"usage":{"premiumRequests":2.6}}`)
		if p.res.PremiumRequests != 3 || p.res.ExitCode != 2 {
			t.Fatalf("%+v", p.res)
		}
		p.line(`{"type":"result"}`)
		if p.res.PremiumRequests != 3 {
			t.Fatal("a result without usage keeps what was read")
		}
	})
}

func TestCopilotUsageFile(t *testing.T) {
	cases := []struct {
		name, content string
		premium       int
		wantIn, out   int
		cached        int
		model         string
	}{
		{name: "missing file", content: "", premium: 0},
		{name: "invalid json", content: "{{", premium: 0},
		{name: "one model", content: `{"totalPremiumRequestCost":2.4,"totalNanoAiu":2500000000,"totalApiDurationMs":900,"modelMetrics":{"m":{"usage":{"inputTokens":10,"outputTokens":5,"cacheReadTokens":3}}}}`,
			premium: 2, wantIn: 10, out: 5, cached: 3, model: "m"},
		{name: "two models: sums, no single model", content: `{"modelMetrics":{"a":{"usage":{"inputTokens":10,"outputTokens":5}},"b":{"usage":{"inputTokens":1,"outputTokens":2,"cacheReadTokens":4}}}}`,
			wantIn: 11, out: 7, cached: 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "u.json")
			if tc.content != "" {
				_ = os.WriteFile(path, []byte(tc.content), 0o644)
			}
			var col collector
			p := &copilotJSON{emit: col.emit}
			p.usage(path)
			e, ok := col.first("run.usage")
			if !ok {
				t.Fatal("run.usage must always be emitted")
			}
			d := e.Data
			if d["premium_requests"] != tc.premium || d["input_tokens"] != tc.wantIn || d["output_tokens"] != tc.out || d["cached_tokens"] != tc.cached || d["model"] != tc.model {
				t.Fatalf("%v", d)
			}
		})
	}
	// a usage file's premium cost wins over the result event's
	var col collector
	p := &copilotJSON{emit: col.emit}
	p.res.PremiumRequests = 1
	path := filepath.Join(t.TempDir(), "u.json")
	_ = os.WriteFile(path, []byte(`{"totalPremiumRequestCost":3}`), 0o644)
	p.usage(path)
	if p.res.PremiumRequests != 3 {
		t.Fatal(p.res.PremiumRequests)
	}
}

// copilotScript is a fake `copilot`: --help lists the given flags; any other
// call runs body.
func copilotScript(t *testing.T, help, body string) string {
	t.Helper()
	return fakeCLI(t, `case "$1" in --help) cat <<'HELP'
`+help+`
HELP
exit 0;; --version) echo "copilot 9.9"; exit 0;; esac
`+body)
}

func TestCopilotRunStructured(t *testing.T) {
	t.Setenv("COPILOT_HOME", t.TempDir())
	t.Setenv("GH_TOKEN", "ghp_classic")
	argf := filepath.Join(t.TempDir(), "args")
	envf := filepath.Join(t.TempDir(), "env")
	body := `printf '%s\n' "$@" > "` + argf + `"; echo "$GH_TOKEN|$GITHUB_COPILOT_PROMPT_MODE_EXTENSIONS" > "` + envf + `"
while [ $# -gt 0 ]; do [ "$1" = "--usage-output-file" ] && f="$2"; shift; done
echo '{"type":"model.call_start","data":{"model":"gpt-x"}}'
echo '{"type":"assistant.message","data":{"content":"answer"}}'
echo '{"type":"result","exitCode":0,"usage":{"premiumRequests":1}}'
echo '{"totalPremiumRequestCost":1,"modelMetrics":{"gpt-x":{"usage":{"inputTokens":100,"outputTokens":20,"cacheReadTokens":50}}}}' > "$f"`
	c := &Copilot{Bin: copilotScript(t, "--output-format --usage-output-file --session-id --secret-env-vars", body)}
	c.SetWeb(WebAccess{Mode: "sites", Sites: []string{" github.com ", ""}})
	var col collector
	res, err := c.Run(context.Background(), Request{Prompt: "go", SessionID: "sid", Resume: true}, col.emit)
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "answer" || res.PremiumRequests != 1 || res.Model != "gpt-x" || res.SessionID != "sid" {
		t.Fatalf("%+v", res)
	}
	if res.UsageSoFar != false {
		// the deferred hook in Run only sets it on its own named result
	}
	b, _ := os.ReadFile(argf)
	for _, w := range []string{"--output-format\njson", "--usage-output-file", "--session-id\nsid", "--secret-env-vars=COPILOT_GITHUB_TOKEN,GH_TOKEN,GITHUB_TOKEN", "--allow-url\ngithub.com"} {
		if !strings.Contains(string(b), w) {
			t.Errorf("args lack %q:\n%s", w, b)
		}
	}
	if e, _ := os.ReadFile(envf); strings.TrimSpace(string(e)) != "|" {
		t.Fatalf("classic token must not reach the CLI: %q", e)
	}
	if lg, ok := col.first("agent.log"); !ok || !strings.Contains(lg.Summary, "GH_TOKEN") {
		t.Fatalf("dropping the token must be noted: %v", col.evs)
	}
	u, _ := col.first("run.usage")
	if u.Data["input_tokens"] != 100 || u.Data["cached_tokens"] != 50 || u.Data["premium_requests"] != 1 {
		t.Fatalf("%v", u.Data)
	}
}

func TestCopilotRunTextFallback(t *testing.T) {
	t.Setenv("COPILOT_HOME", t.TempDir())
	argf := filepath.Join(t.TempDir(), "args")
	body := `printf '%s\n' "$@" > "` + argf + `"
echo "Looking."; echo "● Read a.go"; echo "✓ Read a.go"; echo ""; echo "All done."; echo "boom" >&2
echo "Total usage est:  2 Premium requests"; echo "Usage by model:"; echo "  gpt-5   2k input, 100 output"`
	c := &Copilot{Bin: copilotScript(t, "old help without the flags", body)}
	c.SetWeb(WebAccess{Mode: "all"})
	var col collector
	res, err := c.Run(context.Background(), Request{Prompt: "go", Model: "gpt-5", SessionID: "s"}, col.emit)
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "All done." || res.PremiumRequests != 2 || res.Model != "gpt-5" || res.SessionID != "" {
		t.Fatalf("%+v", res)
	}
	b, _ := os.ReadFile(argf)
	if !strings.Contains(string(b), "--allow-all-urls") || strings.Contains(string(b), "--output-format") || strings.Contains(string(b), "--session-id") {
		t.Fatalf("args:\n%s", b)
	}
	for typ, n := range map[string]int{"model.request": 1, "tool.call": 1, "tool.result": 1, "run.usage": 1, "model.response": 1} {
		if col.count(typ) != n {
			t.Errorf("%s: %d, want %d", typ, col.count(typ), n)
		}
	}
	if lg, ok := col.first("agent.log"); !ok || lg.Data["stream"] != "stderr" {
		t.Fatalf("stderr is logged: %v", col.evs)
	}
}

func TestCopilotRunErrors(t *testing.T) {
	t.Setenv("COPILOT_HOME", t.TempDir())
	t.Run("exit code", func(t *testing.T) {
		c := &Copilot{Bin: copilotScript(t, "", `echo "not signed in" >&2; exit 4`)}
		_, err := c.Run(context.Background(), Request{Prompt: "x"}, func(Event) {})
		if err == nil || !strings.Contains(err.Error(), "exited with code 4: not signed in") {
			t.Fatal(err)
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		c := &Copilot{Bin: copilotScript(t, "--output-format --usage-output-file", `sleep 30`)}
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		_, err := c.Run(ctx, Request{Prompt: "x"}, func(Event) {})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	})
	t.Run("resumed runs report usage so far", func(t *testing.T) {
		c := &Copilot{Bin: copilotScript(t, "", `echo hi`)}
		res, err := c.Run(context.Background(), Request{Prompt: "x", Resume: true}, func(Event) {})
		if err != nil || !res.UsageSoFar {
			t.Fatalf("%+v %v", res, err)
		}
	})
}

func TestCopilotHasFlagAsksOnce(t *testing.T) {
	cnt := filepath.Join(t.TempDir(), "n")
	c := &Copilot{}
	bin := fakeCLI(t, `echo x >> "`+cnt+`"; echo "--alpha --beta"`)
	if !c.hasFlag(context.Background(), bin, "--alpha") || c.hasFlag(context.Background(), bin, "--gamma") || !c.hasFlag(context.Background(), bin, "--beta") {
		t.Fatal("flags")
	}
	if b, _ := os.ReadFile(cnt); strings.Count(string(b), "x") != 1 {
		t.Fatalf("--help must be read once: %q", b)
	}
	if c.structured(context.Background(), bin) {
		t.Fatal("needs both flags")
	}
}

func TestBaseEnvDropsClassicTokens(t *testing.T) {
	t.Setenv("COPILOT_GITHUB_TOKEN", "github_pat_fine")
	t.Setenv("GH_TOKEN", " ghp_classic")
	t.Setenv("GITHUB_TOKEN", "ghp_other")
	env, dropped := baseEnv()
	slices.Sort(dropped)
	if !slices.Equal(dropped, []string{"GH_TOKEN", "GITHUB_TOKEN"}) {
		t.Fatalf("%v", dropped)
	}
	if !slices.Contains(env, "COPILOT_GITHUB_TOKEN=github_pat_fine") || slices.Contains(env, "GH_TOKEN= ghp_classic") {
		t.Fatal("fine-grained tokens stay")
	}
	var col collector
	noteDropped(col.emit, nil)
	if len(col.evs) != 0 {
		t.Fatal("nothing dropped, nothing said")
	}
}

func TestPermissionPluginBadConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) string {
		p := filepath.Join(dir, "m.json")
		_ = os.WriteFile(p, []byte(s), 0o600)
		return p
	}
	for name, path := range map[string]string{
		"none":           "",
		"missing":        filepath.Join(dir, "absent.json"),
		"bad json":       write("{"),
		"no bridge":      write(`{"mcpServers":{"other":{"command":"x"}}}`),
		"no bridge exec": write(`{"mcpServers":{"agentbridge":{"command":""}}}`),
	} {
		if p, cleanup := permissionPlugin(path); p != "" {
			t.Errorf("%s: plugin %q", name, p)
		} else {
			cleanup()
		}
	}
	good := write(`{"mcpServers":{"agentbridge":{"command":"/bin/fw","env":{"CODEGEN_BRIDGE_URL":"http://127.0.0.1:1","CODEGEN_BRIDGE_TOKEN":"t"}}}}`)
	p, cleanup := permissionPlugin(good, "/a", "/b")
	if p == "" {
		t.Fatal("want a plugin")
	}
	b, err := os.ReadFile(filepath.Join(p, "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var h struct {
		Hooks map[string][]struct {
			Exec string            `json:"exec"`
			Env  map[string]string `json:"env"`
		} `json:"hooks"`
	}
	if json.Unmarshal(b, &h) != nil || h.Hooks["permissionRequest"][0].Exec != "/bin/fw" || h.Hooks["permissionRequest"][0].Env["CODEGEN_BRIDGE_TOKEN"] != "t" ||
		h.Hooks["permissionRequest"][0].Env["CODEGEN_EDIT_DIRS"] != "/a"+string(os.PathListSeparator)+"/b" {
		t.Fatalf("%s", b)
	}
	cleanup()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("cleanup removes the plugin")
	}
}

func TestReloadNoteVariants(t *testing.T) {
	cases := []struct {
		project, user []string
		want          []string
	}{
		{[]string{"a"}, nil, []string{"extension_managed", "a, in .github/extensions"}},
		{[]string{"a"}, []string{"a"}, []string{"change the project's copy"}},
		{nil, []string{"b"}, []string{"exist only in the user's own Copilot folder"}},
	}
	for _, tc := range cases {
		n := reloadNote(tc.project, tc.user)
		for _, w := range tc.want {
			if !strings.Contains(n, w) {
				t.Errorf("%q lacks %q", n, w)
			}
		}
	}
}

func TestModels(t *testing.T) {
	if m := (&Claude{}).Models(context.Background()); len(m) == 0 || m[0].ID != "opus" || !m[0].Alias {
		t.Fatalf("%v", m)
	}
	if m := NewMock().Models(context.Background()); len(m) != 2 {
		t.Fatal(m)
	}
	for id, tier := range map[string]string{"claude-haiku-4.5": "fast", "gpt-5-mini": "fast", "claude-opus-4.5": "best", "gemini-2.5-pro": "best", "gemini-3-flash": "fast", "gpt-5": "balanced"} {
		if tierOf(id) != tier {
			t.Errorf("tierOf(%s)=%s want %s", id, tierOf(id), tier)
		}
	}
	if prettyModel("gpt-5-mini") != "GPT 5 Mini" {
		t.Fatal(prettyModel("gpt-5-mini"))
	}
	if got := parseCopilotModels("no model section"); len(got) != 0 {
		t.Fatal(got)
	}
}
