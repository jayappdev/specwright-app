package core

import (
	"strings"
	"testing"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/flow"
)

// A flow run that goes over its cost limit is stopped, failed, with why.
func TestFlowRunCostLimit(t *testing.T) {
	usePolicy(t, "")
	h, _ := newHub(t)
	f := flow.New("pricey", "Pricey")
	f.CostLimit = &flow.CostLimit{MaxAICalls: 1}
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "a", Type: "ai", Prompt: "one", X: 200},
		flow.Node{ID: "b", Type: "ai", Prompt: "two", X: 400},
		flow.Node{ID: "c", Type: "ai", Prompt: "three", X: 600})
	f.Edges = []flow.Edge{{From: "start", To: "a"}, {From: "a", To: "b"}, {From: "b", To: "c"}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	ch, unsub := h.Bus.Subscribe(256, func(e bus.Event) bool { return e.Type == "flow.cost" })
	defer unsub()
	st, err := h.RunFlow("pricey", FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	st = waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status != "running" && s.Status != "scheduled" })
	if st.Status != "failed" || !strings.Contains(st.Error, "2 AI calls of the 1 allowed") {
		t.Fatalf("%s %q usage %+v", st.Status, st.Error, st.Usage)
	}
	for _, s := range st.Steps {
		if s.ID == "c" && s.Status == "done" {
			t.Error("the run went on after its cost limit")
		}
	}
	stopped := false
	for len(ch) > 0 {
		e := <-ch
		stopped = stopped || (e.Type == "flow.cost" && e.Data["level"] == "stopped")
	}
	if !stopped {
		t.Error("no flow.cost event")
	}

	g := *f
	g.CostLimit = &flow.CostLimit{MaxUSD: -1}
	bad := false
	for _, i := range h.ValidateFlow(g) {
		bad = bad || (i.Level == "error" && strings.Contains(i.Message, "cannot be negative"))
	}
	if !bad {
		t.Error("a negative limit passed")
	}
}
