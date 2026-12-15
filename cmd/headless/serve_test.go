package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"workflowstudio/internal/core"
	"workflowstudio/internal/flow"
)

// syncBuf is a buffer serve writes to while the test reads it.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestServeRunsTriggersAndReportsTheirRuns(t *testing.T) {
	ws, st := flowWorkspace(t)
	quiet(t)
	// "after" runs once "shout" is done (an after-a-flow trigger)
	after := flow.New("after", "After shouting")
	after.Nodes = append(after.Nodes, flow.Node{ID: "out", Type: "output", Title: "Said", Format: "txt", Template: "{{trigger.status}}", X: 200})
	after.Edges = []flow.Edge{{From: "start", To: "out"}}
	after.Triggers = []flow.Trigger{{ID: "t", Kind: "flow", Name: "After shout", Enabled: true, After: &flow.AfterFlow{Flow: "shout"}}}
	if err := flow.Save(ws, after); err != nil {
		t.Fatal(err)
	}
	h, err := core.New(core.Options{StoreDir: st, Agent: "mock", Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if _, err := h.OpenWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	var out syncBuf
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- serve(ctx, h, ws, &out, true) }()
	// serve listens for events before it says it started; a run that
	// ended before then would fire its trigger unseen (a busy machine
	// starts the goroutine late).
	for start := time.Now(); !strings.Contains(out.String(), `"type":"serve.started"`); time.Sleep(10 * time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatal("serve did not start")
		}
	}
	if _, err := h.RunFlow("shout", core.FlowRunOptions{Inputs: map[string]string{"text": "hi"}, Review: "none"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for !strings.Contains(out.String(), `"type":"flow.ended"`) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("exited %d", code)
	}
	var kinds []string
	var ended map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("not JSON: %q", line)
		}
		kinds = append(kinds, e["type"].(string))
		if e["type"] == "flow.ended" {
			ended = e["data"].(map[string]any)
		}
	}
	want := []string{"serve.started", "trigger.fired", "flow.ended", "serve.stopped"}
	if strings.Join(kinds, " ") != strings.Join(want, " ") {
		t.Fatalf("got %v\n%s", kinds, out.String())
	}
	if ended["flow"] != "after" || ended["status"] != "done" {
		t.Fatalf("ended %v", ended)
	}
}

func TestOneOffRunsLeaveTheTriggersAlone(t *testing.T) {
	ws, st := flowWorkspace(t)
	quiet(t)
	h, err := core.New(core.Options{StoreDir: st, Agent: "mock", Headless: true, NoTriggers: true})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if _, err := h.OpenWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	// neither the folder (a window may open it meanwhile) nor its triggers
	// (the app or headless -serve runs them)
	claims, _ := filepath.Glob(filepath.Join(st, "windows", "*.lock"))
	for _, c := range claims {
		if b, _ := os.ReadFile(c); strings.TrimSpace(string(b)) == strconv.Itoa(os.Getpid()) && !strings.Contains(c, "housekeeping") && !strings.HasPrefix(filepath.Base(c), "app-") {
			t.Errorf("a one-off headless run holds %s", filepath.Base(c))
		}
	}
}

func TestFlowTestsForCI(t *testing.T) {
	ws, st := flowWorkspace(t)
	base := []string{"-agent", "mock", "-workspace", ws, "-store", st}
	if code, _ := headless(t, append(base, "-test", "all")...); code != 1 {
		t.Fatalf("no tests: exited %d", code)
	}
	f, err := flow.Load(ws, "shout")
	if err != nil {
		t.Fatal(err)
	}
	f.Tests = []flow.FlowTest{
		{ID: "test-1", Name: "Loud", Test: flow.DryTest{Inputs: map[string]string{"text": "hi"}, Expect: []flow.DryExpect{{Step: "out", Contains: []string{"HI!"}}}}},
		{ID: "test-2", Name: "Quiet", Test: flow.DryTest{Inputs: map[string]string{"text": "hi"}, Expect: []flow.DryExpect{{Step: "out", Contains: []string{"whisper"}}}}},
	}
	if err := flow.Save(ws, f); err != nil {
		t.Fatal(err)
	}
	code, out := headless(t, append(base, "-test", "Shout it")...)
	if code != 2 || !strings.Contains(out, "ok   shout › Loud") || !strings.Contains(out, "FAIL shout › Quiet") || !strings.Contains(out, `contains "whisper"`) || !strings.Contains(out, "1 of 2 flow tests pass") {
		t.Fatalf("exited %d:\n%s", code, out)
	}
	f.Tests = f.Tests[:1]
	_ = flow.Save(ws, f)
	code, out = headless(t, append(base, "-test", "all", "-json")...)
	if code != 0 || !strings.Contains(out, `"type":"flow.test"`) || !strings.Contains(out, `"ok":true`) {
		t.Fatalf("exited %d:\n%s", code, out)
	}
}
