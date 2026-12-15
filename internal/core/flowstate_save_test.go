package core

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"workflowstudio/internal/flow"
)

// A running flow's whole state is published at every change, but only
// checkpoints go to its history (P5); the last one, read back by FlowRun and
// the results, is the finished state.
func TestFlowStateHistoryKeepsCheckpoints(t *testing.T) {
	usePolicy(t, "")
	h, _ := newHub(t)
	f := flow.New("ckpt", "Checkpoints")
	prev := "start"
	for i := 1; i <= 6; i++ {
		id := fmt.Sprintf("t%d", i)
		f.Nodes = append(f.Nodes, flow.Node{ID: id, Type: "transform", Op: "template", Template: "step " + id, X: float64(200 * i)})
		f.Edges = append(f.Edges, flow.Edge{From: prev, To: id})
		prev = id
	}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	st, err := h.RunFlow("ckpt", FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if got := waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status != "running" }); got.Status != "done" {
		t.Fatalf("run %s: %s", got.Status, got.Error)
	}
	published := 0
	for drained := false; !drained; {
		select {
		case e := <-ch:
			if e.RunID == st.ID && e.Type == "flow.state" {
				published++
			}
		case <-time.After(200 * time.Millisecond):
			drained = true
		}
	}
	evs, err := h.Store.Events(st.ID)
	if err != nil {
		t.Fatal(err)
	}
	saved, last := 0, FlowRunState{}
	for _, e := range evs {
		if e.Type == "flow.state" {
			saved++
			b, _ := json.Marshal(e.Data["state"])
			_ = json.Unmarshal(b, &last)
		}
	}
	if saved == 0 || saved >= published {
		t.Fatalf("saved %d of %d published states: want fewer, and at least one", saved, published)
	}
	if last.Status != "done" || len(last.Steps) == 0 {
		t.Fatalf("last saved state: %q with %d steps", last.Status, len(last.Steps))
	}
	t.Logf("saved %d of %d flow.state events", saved, published)
}
