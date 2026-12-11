package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeCLI writes an executable shell script standing in for an agent CLI
// (no real CLI, network or login is used) and returns its path.
func fakeCLI(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake CLIs are shell scripts")
	}
	p := filepath.Join(t.TempDir(), "fakecli")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// collector gathers events; emit is called from the stdout and stderr
// readers at once, so it locks.
type collector struct {
	mu  sync.Mutex
	evs []Event
}

func (c *collector) emit(e Event) {
	c.mu.Lock()
	c.evs = append(c.evs, e)
	c.mu.Unlock()
}
func (c *collector) count(typ string) int {
	n := 0
	for _, e := range c.evs {
		if e.Type == typ {
			n++
		}
	}
	return n
}
func (c *collector) first(typ string) (Event, bool) {
	for _, e := range c.evs {
		if e.Type == typ {
			return e, true
		}
	}
	return Event{}, false
}

func TestProcRun(t *testing.T) {
	cases := []struct {
		name     string
		script   string
		stdin    string
		wantCode int
		wantErr  string
		lines    []string
		errLines []string
	}{
		{name: "stdout lines", script: `echo a; echo b`, lines: []string{"a", "b"}},
		{name: "stdin is the prompt", script: `cat`, stdin: "hello", lines: []string{"hello"}},
		{name: "stderr is kept and passed on", script: `echo oops >&2`, errLines: []string{"oops"}},
		{name: "non-zero exit carries stderr", script: `echo boom >&2; exit 3`, wantCode: 3, wantErr: "exited with code 3: boom", errLines: []string{"boom"}},
		{name: "non-zero exit without stderr", script: `exit 2`, wantCode: 2, wantErr: "exited with code 2"},
		{name: "long line", script: `head -c 300000 /dev/zero | tr '\0' x; echo`, lines: []string{strings.Repeat("x", 300000)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var lines, errs []string
			code, tail, err := proc{bin: fakeCLI(t, tc.script), stdin: tc.stdin,
				onLine: func(l string) { lines = append(lines, l) },
				onErr:  func(l string) { errs = append(errs, l) }}.run(context.Background())
			if code != tc.wantCode {
				t.Fatalf("code %d, want %d", code, tc.wantCode)
			}
			if tc.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("err %v, want %q", err, tc.wantErr)
			}
			if strings.Join(lines, "|") != strings.Join(tc.lines, "|") {
				t.Fatalf("lines %q", lines)
			}
			if strings.Join(errs, "|") != strings.Join(tc.errLines, "|") {
				t.Fatalf("stderr %q", errs)
			}
			if len(tc.errLines) > 0 && tail != strings.Join(tc.errLines, "\n") {
				t.Fatalf("tail %q", tail)
			}
		})
	}
}

func TestProcStartFailsAndEnv(t *testing.T) {
	_, _, err := proc{bin: "/no/such/binary", onLine: func(string) {}}.run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "start /no/such/binary") {
		t.Fatalf("err %v", err)
	}
	var got []string
	// base replaces os.Environ; env is added on top and wins
	_, _, err = proc{bin: fakeCLI(t, `echo "$A-$B-${HOME:-nohome}"`), base: []string{"A=1", "B=1"}, env: []string{"B=2"},
		onLine: func(l string) { got = append(got, l) }}.run(context.Background())
	if err != nil || len(got) != 1 || got[0] != "1-2-nohome" {
		t.Fatalf("%v %v", got, err)
	}
}

func TestProcCancelKillsTheGroup(t *testing.T) {
	// the shell starts a child that would outlive it: cancelling must end both
	pidf := filepath.Join(t.TempDir(), "pid")
	bin := fakeCLI(t, `sleep 30 & echo $! > "`+pidf+`"; wait`)
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, err := proc{bin: bin, onLine: func(string) {}}.run(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("cancel took too long")
	}
	b, _ := os.ReadFile(pidf)
	if len(b) == 0 {
		t.Fatal("child pid not written")
	}
}

func TestTailBufKeepsLastLines(t *testing.T) {
	var tb tailBuf
	for i := 0; i < 50; i++ {
		tb.add(strings.Repeat("l", 1) + string(rune('A'+i%26)))
	}
	s := strings.Split(tb.String(), "\n")
	if len(s) != 30 {
		t.Fatalf("%d lines", len(s))
	}
	if (&tailBuf{}).String() != "" {
		t.Fatal("empty tail")
	}
}

func TestClaudeRunWithFakeCLI(t *testing.T) {
	argf := filepath.Join(t.TempDir(), "args")
	stdinf := filepath.Join(t.TempDir(), "stdin")
	body := `printf '%s\n' "$@" > "` + argf + `"; cat > "` + stdinf + `"
echo "warn" >&2
echo '{"type":"system","subtype":"init","model":"claude-sonnet-5-5"}'
echo 'not json'
echo '{"type":"assistant","message":{"id":"m1","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls"}}],"usage":{"input_tokens":5,"output_tokens":7}}}'
echo '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"nope"}]}}'
echo '{"type":"result","subtype":"success","result":"all done","total_cost_usd":0.5,"num_turns":3,"usage":{"input_tokens":1,"cache_read_input_tokens":2,"cache_creation_input_tokens":3,"output_tokens":9}}'`
	c := &Claude{Bin: fakeCLI(t, body), PermissionMode: "acceptEdits"}
	var col collector
	res, err := c.Run(context.Background(), Request{Prompt: "do it", SessionID: "sess-1", Model: "sonnet"}, col.emit)
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "all done" || res.CostUSD != 0.5 || res.Model != "claude-sonnet-5-5" || res.SessionID != "sess-1" {
		t.Fatalf("%+v", res)
	}
	if b, _ := os.ReadFile(stdinf); string(b) != "do it" {
		t.Fatalf("prompt on stdin: %q", b)
	}
	if b, _ := os.ReadFile(argf); !strings.Contains(string(b), "--session-id\nsess-1") || !strings.Contains(string(b), "--model\nsonnet") {
		t.Fatalf("args %q", b)
	}
	for typ, n := range map[string]int{"agent.log": 2, "tool.call": 1, "tool.result": 1, "run.usage": 1, "model.request": 1} {
		if col.count(typ) != n {
			t.Errorf("%s: %d events, want %d", typ, col.count(typ), n)
		}
	}
	if e, _ := col.first("tool.result"); e.Data["ok"] != false || e.Data["tool"] != "Bash" {
		t.Fatalf("%+v", e)
	}
	u, _ := col.first("run.usage")
	if u.Data["cost_usd"] != 0.5 || u.Data["total_input_tokens"] != 6 || u.Data["total_cached_tokens"] != 2 || u.Data["total_output_tokens"] != 9 {
		t.Fatalf("usage %+v", u.Data)
	}
}

func TestClaudeRunFailures(t *testing.T) {
	cases := []struct {
		name, script, wantErr string
	}{
		{"is_error result", `echo '{"type":"result","subtype":"success","is_error":true,"result":"rate limited"}'`, "claude reported an error: rate limited"},
		{"error subtype", `echo '{"type":"result","subtype":"error_max_turns","result":"too many turns"}'`, "too many turns"},
		{"crash", `echo 'login required' >&2; exit 1`, "exited with code 1: login required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := (&Claude{Bin: fakeCLI(t, tc.script)}).Run(context.Background(), Request{Prompt: "x"}, func(Event) {})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestClaudeRunCancelled(t *testing.T) {
	ready := filepath.Join(t.TempDir(), "ready")
	c := &Claude{Bin: fakeCLI(t, `echo '{"type":"system","subtype":"init","model":"m"}'; touch "`+ready+`"; sleep 30`)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { // cancel once the CLI has printed its first line
		for {
			if _, err := os.Stat(ready); err == nil {
				cancel()
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	res, err := c.Run(ctx, Request{Prompt: "x"}, func(Event) {})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	if res.Model != "m" {
		t.Fatalf("what was parsed before the cancel is kept: %+v", res)
	}
}

func TestNotInstalled(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, d := range []Driver{&Claude{}, &Copilot{}} {
		if _, err := d.Run(context.Background(), Request{}, func(Event) {}); !errors.Is(err, ErrNotInstalled) {
			t.Fatalf("%s: %v", d.Name(), err)
		}
		if s := d.Status(context.Background()); s.Available || s.Problem == "" || s.Path != "" {
			t.Fatalf("%s: %+v", d.Name(), s)
		}
	}
}

func TestStatusWithBinary(t *testing.T) {
	bin := fakeCLI(t, `echo "fake 1.2.3"; echo second line`)
	for _, tc := range []struct {
		d       Driver
		billing string
	}{{&Claude{Bin: bin}, "usd"}, {&Copilot{Bin: bin}, "premium"}} {
		s := tc.d.Status(context.Background())
		if !s.Available || s.Path != bin || s.Version != "fake 1.2.3" || s.Billing != tc.billing || s.Label == "" {
			t.Fatalf("%+v", s)
		}
	}
	if v := version(context.Background(), fakeCLI(t, "exit 1")); v != "" {
		t.Fatalf("version of a failing CLI: %q", v)
	}
}

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	if got := strings.Join(r.Names(), ","); got != "claude,copilot,mock" {
		t.Fatal(got)
	}
	if d, err := r.Get("mock"); err != nil || d.Name() != "mock" {
		t.Fatal(d, err)
	}
	if _, err := r.Get("gpt"); err == nil || !strings.Contains(err.Error(), `unknown agent "gpt"`) {
		t.Fatal(err)
	}
	r.Add(&Claude{Bin: "x"}) // replaces the claude driver
	if d, _ := r.Get("claude"); d.(*Claude).Bin != "x" {
		t.Fatal("Add must replace")
	}
}

func TestHelpers(t *testing.T) {
	if short("  a   b\n c ", 100) != "a b c" || short("abcdef", 3) != "abc…" {
		t.Fatal("short")
	}
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"file_path": "a.go", "path": "b"}, "a.go"},
		{map[string]any{"path": "b", "command": "ls"}, "b"},
		{map[string]any{"pattern": "*.go"}, "*.go"},
		{map[string]any{"command": "ls"}, "ls"},
		{map[string]any{"name": "n"}, "n"},
		{map[string]any{"url": "http://x"}, "http://x"},
		{map[string]any{"query": "q"}, "q"},
		{map[string]any{"file_path": "", "query": "q"}, "q"},
		{map[string]any{"file_path": 5}, ""},
		{nil, ""},
	} {
		if got := toolTarget(tc.args); got != tc.want {
			t.Errorf("%v: %q, want %q", tc.args, got, tc.want)
		}
	}
	for _, tc := range []struct {
		s, unit string
		want    int
	}{{"12.3", "k", 12300}, {"1.5", "M", 1500000}, {"456", "", 456}, {"x", "k", 0}, {"0.4", "", 0}, {"0.5", "", 1}} {
		if got := num(tc.s, tc.unit); got != tc.want {
			t.Errorf("num(%q,%q)=%d want %d", tc.s, tc.unit, got, tc.want)
		}
	}
	if modelOr("", "d") != "d" || modelOr("m", "d") != "m" {
		t.Fatal("modelOr")
	}
	if cpToolName("agentbridge-read_file") != "mcp__agentbridge__read_file" || cpToolName("shell") != "shell" {
		t.Fatal("cpToolName")
	}
	for _, tc := range []struct {
		raw, want string
	}{
		{``, ""},
		{`"plain"`, "plain"},
		{`[{"type":"text","text":"a"},{"type":"text","text":"b"}]`, "ab"},
		{`{"weird":1}`, `{"weird":1}`},
	} {
		if got := blockText([]byte(tc.raw)); got != tc.want {
			t.Errorf("blockText(%s)=%q", tc.raw, got)
		}
	}
	for _, tc := range []struct {
		in   any
		want string
	}{
		{"s", "s"},
		{map[string]any{"code": "x", "message": "m"}, "m"},
		{map[string]any{"code": "x"}, `{"code":"x"}`},
		{42, "42"},
	} {
		if got := errorText(tc.in); got != tc.want {
			t.Errorf("errorText(%v)=%q", tc.in, got)
		}
	}
}
