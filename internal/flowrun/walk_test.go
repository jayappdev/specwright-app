package flowrun

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"workflowstudio/internal/flow"
)

// fakeHost runs steps without the app: each step's output is its id and
// what it got ("b<a>"); fail makes a step fail, branches is what a
// Decision takes, and every call is recorded.
type fakeHost struct {
	mu       sync.Mutex
	fail     map[string]bool
	failN    map[string]int // fail a step's first N runs
	branches map[string][]string
	ran      []string // step ids, in order ("x@item" inside a loop)
	reviewed []string
	events   []string
	gathered map[string]int // a Gather's results, as it saw them
}

func (h *fakeHost) RunStep(ctx context.Context, r *Run, n *flow.Node, d flow.Data, item string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	id := n.ID
	if d.Item != "" {
		id += "@" + d.Item
	}
	h.ran = append(h.ran, id)
	if h.fail[n.ID] || h.fail[id] {
		return "", errors.New("boom")
	}
	if h.failN[n.ID] > 0 {
		h.failN[n.ID]--
		return "", errors.New("flaky secret")
	}
	switch n.Type {
	case "decision":
		r.Update(func(st *FlowRunState) { r.Step(n.ID).Branches = h.branches[n.ID] })
	case "gather":
		r.Mu.Lock()
		if h.gathered == nil {
			h.gathered = map[string]int{}
		}
		h.gathered[n.ID] = len(r.Gathered[n.ID])
		r.Mu.Unlock()
	}
	var in []string
	for _, p := range r.Flow.Parents(n.ID) {
		in = append(in, d.Steps[p])
	}
	if n.Type == "start" {
		return "", nil
	}
	if n.ID == "list" {
		return "p\nq", nil
	}
	return n.ID + "<" + strings.Join(in, ",") + ">", nil
}

func (h *fakeHost) Review(ctx context.Context, r *Run, n *flow.Node, d flow.Data, item, out string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reviewed = append(h.reviewed, n.ID)
	return out + " (edited)", nil
}

func (h *fakeHost) State(r *Run) {}

func (h *fakeHost) Publish(r *Run, typ, summary string, data map[string]any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.events = append(h.events, typ+": "+summary)
}

func (h *fakeHost) OutputFile(r *Run, step, out string) string          { return "" }
func (h *fakeHost) ItemFile(r *Run, step string, index int, out string) {}
func (h *fakeHost) Redact(s string) string                              { return strings.ReplaceAll(s, "secret", "***") }

// chain builds a flow start -> ids[0] -> ids[1] -> …; types default to transform
func chain(ids ...string) *flow.Flow {
	f := flow.New("t", "T")
	prev := "start"
	for _, id := range ids {
		f.Nodes = append(f.Nodes, flow.Node{ID: id, Type: "transform", Title: strings.ToUpper(id)})
		f.Edges = append(f.Edges, flow.Edge{From: prev, To: id})
		prev = id
	}
	return f
}

// walk runs f with options o on host h; it returns the run, the data the
// steps produced and the walk's error
func walk(t *testing.T, h *fakeHost, f *flow.Flow, o FlowRunOptions) (*Run, flow.Data, error) {
	t.Helper()
	order, err := f.Order()
	if err != nil {
		t.Fatal(err)
	}
	li, _ := f.Loops()
	r := &Run{Flow: f, St: FlowRunState{ID: "run1", Steps: StepStates(f), Options: o}, Paired: map[string]PairedResult{}}
	d := flow.Data{Steps: map[string]string{}, Files: map[string]string{}, Branches: map[string][]string{}}
	stopped := false
	err = Walk(context.Background(), h, r, order, li, &d, map[string]string{}, "", &stopped)
	return r, d, err
}

func stepOf(r *Run, id string) FlowStepState {
	var s FlowStepState
	r.Update(func(st *FlowRunState) { s = *r.Step(id) })
	return s
}

func TestWalkPassesOutputsInOrder(t *testing.T) {
	h := &fakeHost{}
	_, d, err := walk(t, h, chain("a", "b"), FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.ran, []string{"start", "a", "b"}) || d.Steps["b"] != "b<a<>>" {
		t.Fatalf("ran %v, b gave %q", h.ran, d.Steps["b"])
	}
}

func TestWalkFailureBlocksTheStepsAfterIt(t *testing.T) {
	h := &fakeHost{fail: map[string]bool{"a": true}}
	r, _, err := walk(t, h, chain("a", "b", "c"), FlowRunOptions{Review: "none"})
	if err == nil || err.Error() != "A failed: boom" {
		t.Fatalf("err %v", err)
	}
	if slices.Contains(h.ran, "b") || slices.Contains(h.ran, "c") {
		t.Fatalf("ran %v", h.ran)
	}
	for _, id := range []string{"b", "c"} {
		if s := stepOf(r, id); s.Status != "skipped" || s.Error != "a step before it failed" {
			t.Fatalf("%s: %+v", id, s)
		}
	}
}

func TestWalkSkipAndStopAfter(t *testing.T) {
	h := &fakeHost{}
	r, _, err := walk(t, h, chain("a", "b", "c"), FlowRunOptions{Review: "none", Skip: []string{"a"}, StopAfter: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.ran, []string{"start", "b"}) {
		t.Fatalf("ran %v", h.ran)
	}
	if s := stepOf(r, "a"); s.Status != "skipped" || s.Error != "skipped by you" {
		t.Fatalf("a: %+v", s)
	}
	if s := stepOf(r, "c"); s.Status != "skipped" || s.Error != "the run stops after B" {
		t.Fatalf("c: %+v", s)
	}
}

func TestWalkFollowsTheDecisionsPath(t *testing.T) {
	f := flow.New("t", "T")
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "pick", Type: "decision", Branches: []flow.Branch{{ID: "yes"}}},
		flow.Node{ID: "y", Type: "transform"}, flow.Node{ID: "n", Type: "transform"}, flow.Node{ID: "after", Type: "transform"})
	f.Edges = []flow.Edge{{From: "start", To: "pick"}, {From: "pick", To: "y", Branch: "yes"}, {From: "pick", To: "n", Branch: "else"},
		{From: "n", To: "after"}}
	h := &fakeHost{branches: map[string][]string{"pick": {"yes"}}}
	r, d, err := walk(t, h, f, FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.ran, []string{"start", "pick", "y"}) || !slices.Equal(d.Branches["pick"], []string{"yes"}) {
		t.Fatalf("ran %v, branches %v", h.ran, d.Branches)
	}
	for _, id := range []string{"n", "after"} { // off the path, and so is what follows it
		if s := stepOf(r, id); s.Status != "skipped" || s.Error != "not on the path the flow took" {
			t.Fatalf("%s: %+v", id, s)
		}
	}
}

func TestWalkReusesAnEarlierResult(t *testing.T) {
	h := &fakeHost{}
	r, d, err := walk(t, h, chain("a", "b"), FlowRunOptions{Review: "none", Reuse: map[string]ReusedStep{"a": {Output: "old"}}})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(h.ran, "a") || d.Steps["b"] != "b<old>" {
		t.Fatalf("ran %v, b gave %q", h.ran, d.Steps["b"])
	}
	if s := stepOf(r, "a"); s.Status != "done" || !slices.Contains(s.Notes, "reused from the earlier run") {
		t.Fatalf("a: %+v", s)
	}
}

func TestWalkReviewChangesTheOutput(t *testing.T) {
	f := chain("a", "b")
	f.Nodes[1].Review = true // a
	h := &fakeHost{}
	_, d, err := walk(t, h, f, FlowRunOptions{Review: "marked"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.reviewed, []string{"a"}) || d.Steps["b"] != "b<a<> (edited)>" {
		t.Fatalf("reviewed %v, b gave %q", h.reviewed, d.Steps["b"])
	}
}

// loopFlow: start -> list -> each (loop) -> x -> all (gather) -> end
func loopFlow(continueOnError bool) *flow.Flow {
	f := flow.New("t", "T")
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "list", Type: "transform"},
		flow.Node{ID: "each", Type: "loop", Title: "Each", ContinueOnError: continueOnError},
		flow.Node{ID: "x", Type: "transform"},
		flow.Node{ID: "all", Type: "gather", Mode: "sections"},
		flow.Node{ID: "end", Type: "transform"})
	f.Edges = []flow.Edge{{From: "start", To: "list"}, {From: "list", To: "each"}, {From: "each", To: "x"}, {From: "x", To: "all"}, {From: "all", To: "end"}}
	return f
}

func TestWalkLoopRunsEachItemAndGathers(t *testing.T) {
	h := &fakeHost{}
	r, d, err := walk(t, h, loopFlow(false), FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.ran, []string{"start", "list", "x@p", "x@q", "all", "end"}) {
		t.Fatalf("ran %v", h.ran)
	}
	if h.gathered["all"] != 2 || d.Steps["end"] != "end<all<>>" {
		t.Fatalf("gathered %v, end gave %q", h.gathered, d.Steps["end"])
	}
	if s := stepOf(r, "each"); s.Status != "done" || s.Iterations != 2 || s.Iteration != 2 {
		t.Fatalf("loop: %+v", s)
	}
}

func TestWalkLoopStopsAtAFailedItem(t *testing.T) {
	h := &fakeHost{fail: map[string]bool{"x@p": true}}
	r, _, err := walk(t, h, loopFlow(false), FlowRunOptions{Review: "none"})
	if err == nil || !strings.Contains(err.Error(), "item 1 of 2 (p)") {
		t.Fatalf("err %v", err)
	}
	if slices.Contains(h.ran, "x@q") || slices.Contains(h.ran, "all") || slices.Contains(h.ran, "end") {
		t.Fatalf("ran %v", h.ran)
	}
	if s := stepOf(r, "all"); s.Status != "skipped" || s.Error != "the loop Each failed" {
		t.Fatalf("gather: %+v", s)
	}
}

func TestWalkLoopCanGoOnAfterAFailedItem(t *testing.T) {
	h := &fakeHost{fail: map[string]bool{"x@p": true}}
	r, _, err := walk(t, h, loopFlow(true), FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(h.ran, "x@q") || h.gathered["all"] != 2 {
		t.Fatalf("ran %v, gathered %v", h.ran, h.gathered)
	}
	if s := stepOf(r, "each"); s.Failed != 1 || !slices.Contains(s.Notes, "1 of 2 items failed; the loop went on") {
		t.Fatalf("loop: %+v", s)
	}
}

func TestWantsReview(t *testing.T) {
	r := &Run{}
	ai, marked, tool := &flow.Node{Type: "ai"}, &flow.Node{Type: "tool", Review: true}, &flow.Node{Type: "tool"}
	for _, c := range []struct {
		review string
		n      *flow.Node
		inLoop bool
		want   bool
	}{
		{"", ai, false, true}, {"", tool, false, false}, {"", marked, false, true},
		{"none", ai, false, false}, {"each", tool, false, true}, {"marked", ai, false, false},
		{"", ai, true, false}, {"", marked, true, true}, {"each", tool, true, true},
	} {
		r.St.Options.Review = c.review
		if got := WantsReview(r, c.n, c.inLoop); got != c.want {
			t.Errorf("review %q, %s (review %v), in a loop %v: got %v", c.review, c.n.Type, c.n.Review, c.inLoop, got)
		}
	}
}
