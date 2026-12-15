package flowrun

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/flow"
)

// noWait records the waits before retries instead of waiting.
func noWait(t *testing.T) *[]time.Duration {
	var waits []time.Duration
	old := retryWait
	retryWait = func(ctx context.Context, d time.Duration) error { waits = append(waits, d); return ctx.Err() }
	t.Cleanup(func() { retryWait = old })
	return &waits
}

func TestStepRetriesUntilItWorks(t *testing.T) {
	waits := noWait(t)
	f := chain("a", "b")
	f.Nodes[1].Type, f.Nodes[1].Retries, f.Nodes[1].RetryDelay = "tool", 3, 1
	h := &fakeHost{failN: map[string]int{"a": 2}}
	r, d, err := walk(t, h, f, FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.ran, []string{"start", "a", "a", "a", "b"}) || d.Steps["b"] != "b<a<>>" {
		t.Fatalf("ran %v, b gave %q", h.ran, d.Steps["b"])
	}
	if !slices.Equal(*waits, []time.Duration{time.Second, 2 * time.Second}) {
		t.Fatalf("waits %v", *waits)
	}
	s := stepOf(r, "a")
	if len(s.Notes) != 2 || !strings.Contains(s.Notes[0], "retry 1 of 3") || strings.Contains(s.Notes[0], "secret") {
		t.Fatalf("notes %q", s.Notes)
	}
}

func TestStepRetriesRunOut(t *testing.T) {
	noWait(t)
	f := chain("a", "b")
	f.Nodes[1].Type, f.Nodes[1].Retries = "ai", 1
	h := &fakeHost{failN: map[string]int{"a": 5}}
	_, _, err := walk(t, h, f, FlowRunOptions{Review: "none"})
	if err == nil || !slices.Equal(h.ran, []string{"start", "a", "a"}) {
		t.Fatalf("err %v, ran %v", err, h.ran)
	}
}

func TestTransformStepsAreNotRetried(t *testing.T) {
	noWait(t)
	f := chain("a")
	f.Nodes[1].Retries = 3 // a transform fails the same way every time
	h := &fakeHost{failN: map[string]int{"a": 1}}
	if _, _, err := walk(t, h, f, FlowRunOptions{Review: "none"}); err == nil || len(h.ran) != 2 {
		t.Fatalf("err %v, ran %v", err, h.ran)
	}
}

func TestStoppedRunIsNotRetried(t *testing.T) {
	noWait(t)
	f := chain("a")
	f.Nodes[1].Type, f.Nodes[1].Retries = "tool", 3
	h := &fakeHost{failN: map[string]int{"a": 5}}
	r := &Run{Flow: f, St: FlowRunState{ID: "run1", Steps: StepStates(f)}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runStep(ctx, h, r, f.Node("a"), flow.Data{}, ""); err == nil || len(h.ran) != 1 {
		t.Fatalf("err %v, ran %v", err, h.ran)
	}
}

func TestFailedStepCarriesOn(t *testing.T) {
	noWait(t)
	f := chain("a", "b")
	f.Nodes[1].Type, f.Nodes[1].OnError, f.Nodes[1].ErrorOutput = "tool", "continue", "none ({{error}}) {{inputs.x}}"
	h := &fakeHost{fail: map[string]bool{"a": true}}
	r, d, err := walk(t, h, f, FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Steps["a"] != "none (boom) " || d.Steps["b"] != "b<none (boom) >" {
		t.Fatalf("a %q, b %q", d.Steps["a"], d.Steps["b"])
	}
	if s := stepOf(r, "a"); s.Status != "done" || s.Error != "boom" || len(s.Notes) != 1 {
		t.Fatalf("a: %+v", s)
	}
}

func TestErrorTextIsNotATemplate(t *testing.T) {
	f := chain("a")
	f.Nodes[1].Type, f.Nodes[1].ErrorOutput = "tool", "{{error}}"
	r := &Run{Flow: f, St: FlowRunState{ID: "run1", Steps: StepStates(f)}}
	out, err := carryOn(&fakeHost{}, r, f.Node("a"), flow.Data{Inputs: map[string]string{"x": "X"}}, errString("bad {{inputs.x}} secret"))
	if err != nil || out != "bad {{inputs.x}} ***" {
		t.Fatalf("%q %v", out, err)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestStepRetryWait(t *testing.T) {
	n := flow.Node{Type: "tool", RetryDelay: 20}
	got := []time.Duration{flow.StepRetryWait(n, 1), flow.StepRetryWait(n, 2), flow.StepRetryWait(n, 3)}
	if !slices.Equal(got, []time.Duration{20 * time.Second, 40 * time.Second, 60 * time.Second}) {
		t.Fatal(got)
	}
	if flow.StepRetryWait(flow.Node{}, 1) != 2*time.Second || flow.StepRetries(flow.Node{Type: "tool", Retries: 9}) != 5 {
		t.Fatal("defaults or limits")
	}
}
