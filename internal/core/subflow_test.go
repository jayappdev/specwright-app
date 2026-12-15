package core

import (
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/flow"
)

// A flow step runs another flow with inputs and passes its output on; a
// flow cannot call itself.
func TestSubflowStep(t *testing.T) {
	usePolicy(t, "")
	h, _ := newHub(t)
	child := flow.New("greet", "Greet")
	child.Inputs = []flow.Input{{Name: "who", Label: "Who", Type: "text", Required: true}}
	child.Nodes = append(child.Nodes, flow.Node{ID: "out", Type: "output", Title: "Greeting", Format: "txt", Template: "Hello, {{inputs.who}}!", X: 300})
	child.Edges = []flow.Edge{{From: "start", To: "out"}}
	if _, err := h.SaveFlow(*child); err != nil {
		t.Fatal(err)
	}

	parent := flow.New("welcome", "Welcome")
	parent.Inputs = []flow.Input{{Name: "name", Label: "Name", Type: "text", Required: true}}
	parent.Nodes = append(parent.Nodes,
		flow.Node{ID: "g", Type: "tool", Tool: "builtin:run_flow", Args: map[string]string{"flow_id": "greet", "input.who": `{{inputs.name}} "the great"`}, X: 200},
		flow.Node{ID: "out", Type: "output", Format: "txt", Template: "{{input}} Welcome.", X: 400})
	parent.Edges = []flow.Edge{{From: "start", To: "g"}, {From: "g", To: "out"}}
	if _, err := h.SaveFlow(*parent); err != nil {
		t.Fatal(err)
	}
	for _, i := range h.ValidateFlow(*parent) {
		if i.Level == "error" {
			t.Fatalf("issue: %+v", i)
		}
	}
	st, err := h.RunFlow("welcome", FlowRunOptions{Review: "none", Inputs: map[string]string{"name": "Ada"}})
	if err != nil {
		t.Fatal(err)
	}
	st = waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if st.Status != "done" {
		t.Fatalf("%s %s %+v", st.Status, st.Error, st.Steps)
	}
	if len(st.Outputs) != 1 || st.Outputs[0].Content != `Hello, Ada "the great"! Welcome.` {
		t.Fatalf("outputs: %+v", st.Outputs)
	}
	// the child run is an ordinary run, tagged as started by the step
	found := false
	list, _ := h.FlowRuns(50)
	for _, x := range list {
		r, err := h.FlowRun(x.ID)
		if err == nil && r.FlowID == "greet" && r.Options.Trigger != nil && r.Options.Trigger.Kind == "step" && r.Options.Trigger.ID == st.ID {
			found = true
		}
	}
	if !found {
		t.Error("the child run is not tagged with its parent run")
	}

	// a flow that calls itself fails at that step, without starting a run
	self := flow.New("loopy", "Loopy")
	self.Nodes = append(self.Nodes, flow.Node{ID: "again", Type: "tool", Tool: "builtin:run_flow", Args: map[string]string{"flow_id": "loopy"}, X: 200})
	self.Edges = []flow.Edge{{From: "start", To: "again"}}
	if _, err := h.SaveFlow(*self); err != nil {
		t.Fatal(err)
	}
	st, err = h.RunFlow("loopy", FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	st = waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if st.Status != "failed" || !strings.Contains(st.Error+stepErrors(st), "call itself") {
		t.Fatalf("self call: %s %s %+v", st.Status, st.Error, st.Steps)
	}
}

func stepErrors(st FlowRunState) string {
	var b strings.Builder
	for _, s := range st.Steps {
		b.WriteString(s.Error + " " + s.Output + "\n")
	}
	return b.String()
}

func TestSubflowResultShapes(t *testing.T) {
	r := subflowResult(FlowRunState{Status: "done", Outputs: []FlowOutputState{
		{Node: "a", Title: "Report", Format: "md", Content: "# hi"},
		{Node: "b", Title: "Data", Format: "json", Content: `{"n": 2}`},
	}}, time.Now())
	if !r.OK || !strings.Contains(r.Output, `"Data": {`) || !strings.Contains(r.Output, `"n": 2`) || !strings.Contains(r.Output, `"Report": "# hi"`) {
		t.Errorf("two outputs: %s", r.Output)
	}
	if r := subflowResult(FlowRunState{Status: "failed", FlowID: "x", ID: "r1", Error: "boom"}, time.Now()); r.OK || !strings.Contains(r.Error, "boom") {
		t.Errorf("failed: %+v", r)
	}
	in, err := subflowInputs(map[string]any{"inputs": `{"a": 1, "b": "x"}`, "input.b": "y", "input.c": []any{"p"}})
	if err != nil || in["a"] != "1" || in["b"] != "y" || in["c"] != `["p"]` {
		t.Errorf("inputs: %v %v", in, err)
	}
}
