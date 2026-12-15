package flowrun

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"workflowstudio/internal/flow"
)

// parHost is fakeHost with a list of n items, a pause in each item's step
// and a count of the items running at once.
type parHost struct {
	*fakeHost
	n           int
	mu          sync.Mutex
	now, most   int
	failAt      int // the item that fails (0: none)
	keys        []string
	gatheredOut []flow.ItemResult
}

func (h *parHost) RunStep(ctx context.Context, r *Run, n *flow.Node, d flow.Data, item string) (string, error) {
	switch n.ID {
	case "list":
		var b strings.Builder
		for i := 1; i <= h.n; i++ {
			fmt.Fprintf(&b, "i%d\n", i)
		}
		return b.String(), nil
	case "x":
		h.mu.Lock()
		h.now++
		h.most = max(h.most, h.now)
		h.keys = append(h.keys, ItemKey("x", d))
		h.mu.Unlock()
		select {
		case <-time.After(20 * time.Millisecond):
		case <-ctx.Done():
		}
		h.mu.Lock()
		h.now--
		h.mu.Unlock()
		if d.ItemIndex == h.failAt {
			return "", fmt.Errorf("item %d broke", d.ItemIndex)
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "x<" + d.Item + ">", nil
	case "all":
		r.Mu.Lock()
		h.gatheredOut = append([]flow.ItemResult(nil), r.Gathered["all"]...)
		r.Mu.Unlock()
	}
	return h.fakeHost.RunStep(ctx, r, n, d, item)
}

func parWalk(t *testing.T, h *parHost, f *flow.Flow) (*Run, error) {
	t.Helper()
	order, _ := f.Order()
	li, _ := f.Loops()
	r := &Run{Flow: f, St: FlowRunState{ID: "run1", Steps: StepStates(f), Options: FlowRunOptions{Review: "none"}}, Paired: map[string]PairedResult{}}
	d := flow.Data{Steps: map[string]string{}, Files: map[string]string{}, Branches: map[string][]string{}}
	stopped := false
	return r, Walk(context.Background(), h, r, order, li, &d, map[string]string{}, "", &stopped)
}

func TestParallelLoopKeepsItemOrder(t *testing.T) {
	f := loopFlow(false)
	f.Node("each").Parallel = 4
	h := &parHost{fakeHost: &fakeHost{}, n: 10}
	r, err := parWalk(t, h, f)
	if err != nil {
		t.Fatal(err)
	}
	if h.most < 2 || h.most > 4 {
		t.Fatalf("at most %d at once", h.most)
	}
	if len(h.gatheredOut) != 10 {
		t.Fatalf("gathered %d", len(h.gatheredOut))
	}
	for i, g := range h.gatheredOut {
		if g.Item != fmt.Sprintf("i%d", i+1) || g.Output != fmt.Sprintf("x<i%d>", i+1) {
			t.Fatalf("result %d: %+v", i, g)
		}
	}
	if s := stepOf(r, "each"); s.Status != "done" || s.Iterations != 10 {
		t.Fatalf("loop: %+v", s)
	}
	seen := map[string]bool{}
	for _, k := range h.keys {
		seen[k] = true
	}
	if len(seen) != 10 || !seen["x#3"] {
		t.Fatalf("keys %v", h.keys)
	}
}

func TestParallelLoopStopsAtAFailedItem(t *testing.T) {
	f := loopFlow(false)
	f.Node("each").Parallel = 3
	h := &parHost{fakeHost: &fakeHost{}, n: 30, failAt: 2}
	_, err := parWalk(t, h, f)
	if err == nil || !strings.Contains(err.Error(), "item 2 of 30 (i2): x failed: item 2 broke") {
		t.Fatalf("err %v", err)
	}
	if len(h.keys) > 6 { // the items not started yet never start
		t.Fatalf("%d items started", len(h.keys))
	}
}

func TestParallelLoopCanGoOn(t *testing.T) {
	f := loopFlow(true)
	f.Node("each").Parallel = 8
	h := &parHost{fakeHost: &fakeHost{}, n: 12, failAt: 5}
	r, err := parWalk(t, h, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.gatheredOut) != 12 || h.gatheredOut[4].Error != "x failed: item 5 broke" || h.gatheredOut[5].Error != "" {
		b, _ := json.Marshal(h.gatheredOut)
		t.Fatalf("%s", b)
	}
	if s := stepOf(r, "each"); s.Failed != 1 {
		t.Fatalf("loop: %+v", s)
	}
}

func TestParallelLoopRunsSeriallyWhenItMust(t *testing.T) {
	f := loopFlow(false)
	f.Node("each").Parallel = 4
	f.Node("x").Review = true
	h := &parHost{fakeHost: &fakeHost{}, n: 4}
	r, err := parWalk(t, h, f)
	if err != nil {
		t.Fatal(err)
	}
	if h.most != 1 {
		t.Fatalf("at most %d at once", h.most)
	}
	if s := stepOf(r, "each"); len(s.Notes) == 0 || !strings.Contains(s.Notes[0], "pauses for review") {
		t.Fatalf("notes %q", s.Notes)
	}
}

func TestItemKey(t *testing.T) {
	if ItemKey("a", flow.Data{}) != "a" {
		t.Fatal("outside a loop")
	}
	d := flow.Data{Loops: map[string]flow.LoopItem{"outer": {Index: 2}, "inner": {Index: 7}}}
	if k := ItemKey("a", d); k != "a#7.2" {
		t.Fatal(k)
	}
}
