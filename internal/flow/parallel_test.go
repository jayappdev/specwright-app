package flow

import (
	"strings"
	"testing"
)

func TestValidateParallel(t *testing.T) {
	f := New("t", "T")
	f.Nodes = append(f.Nodes,
		Node{ID: "each", Type: "loop", Title: "Each", Source: "{{inputs.x}}", Parallel: 4},
		Node{ID: "fix", Type: "ai", Title: "Fix", Prompt: "Fix {{item}}", Review: true},
		Node{ID: "all", Type: "gather"},
		Node{ID: "m", Type: "merge", Parallel: 2})
	f.Inputs = []Input{{Name: "x", Type: "text"}}
	f.Edges = []Edge{{From: "start", To: "each"}, {From: "each", To: "fix"}, {From: "fix", To: "all"}, {From: "all", To: "m"}}
	var all []string
	for _, i := range Validate(f, nil) {
		all = append(all, i.Node+": "+i.Message)
	}
	got := strings.Join(all, "\n")
	for _, want := range []string{"each: Each runs one item at a time: Fix pauses for review.", "m: m: only a Loop runs items at once."} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	f.Node("each").Parallel = 9
	if errs := strings.Join(errorsOf(Validate(f, nil)), "\n"); !strings.Contains(errs, "between 1 and 8") {
		t.Fatal(errs)
	}
	if ParallelOf(Node{}) != 1 || ParallelOf(Node{Parallel: 20}) != MaxParallel {
		t.Fatal("ParallelOf")
	}
}
