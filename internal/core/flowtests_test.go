package core

import (
	"slices"
	"strings"
	"testing"

	"workflowstudio/internal/flow"
)

func TestKeepRunAsTestCatchesALaterBreak(t *testing.T) {
	h, _ := flowHub(t)
	f := flow.New("tag", "Tag it")
	f.Inputs = []flow.Input{{Name: "word", Label: "Word", Type: "text", Required: true}, {Name: "key", Label: "Key", Type: "secret"}}
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "echo", Type: "tool", Tool: "echo-arg", Args: map[string]string{"v": "{{inputs.word}}"}, X: 200},
		flow.Node{ID: "up", Type: "transform", Op: "uppercase", X: 400},
		flow.Node{ID: "out", Type: "output", Format: "txt", Template: "Tag: {{steps.up}}", X: 600})
	f.Edges = []flow.Edge{{From: "start", To: "echo"}, {From: "echo", To: "up"}, {From: "up", To: "out"}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	st, err := h.RunFlow("tag", FlowRunOptions{Inputs: map[string]string{"word": "hello", "key": "s3cret"}, Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	st = waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if st.Status != "done" {
		t.Fatalf("run %s: %s", st.Status, st.Error)
	}
	kept, err := h.KeepRunAsTest(st.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	tests := kept.Flow.Tests
	if len(tests) != 1 || tests[0].ID != "test-1" || !strings.HasPrefix(tests[0].Name, "Run of ") {
		t.Fatalf("tests %+v", tests)
	}
	tt := tests[0].Test
	if tt.Inputs["word"] != "hello" || tt.Inputs["key"] != "" { // secret inputs are never kept
		t.Fatalf("inputs %v", tt.Inputs)
	}
	if m, _ := tt.Mocks["echo"].(string); strings.TrimSpace(m) != "hello" || tt.Mocks["up"] != nil {
		t.Fatalf("mocks %v", tt.Mocks)
	}
	if len(tt.Expect) != 1 || tt.Expect[0].Step != "out" || !slices.Equal(tt.Expect[0].Contains, []string{"Tag: HELLO"}) {
		t.Fatalf("expect %+v", tt.Expect)
	}
	if len(kept.Tests) != 1 || !kept.Tests[0].Result.OK {
		t.Fatalf("the kept test fails at once: %+v", kept.Tests)
	}
	// a later edit breaks the flow's own logic: the save says so
	g := *kept.Flow
	g.Node("out").Template = "Label: {{steps.up}}"
	saved, err := h.SaveFlow(g)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Tests) != 1 || saved.Tests[0].Result.OK || !strings.Contains(strings.Join(saved.Notes, " "), "The test fails") {
		t.Fatalf("tests %+v, notes %v", saved.Tests, saved.Notes)
	}
	rs, err := h.RunFlowTests("tag")
	if err != nil || len(rs) != 1 || rs[0].Result.OK {
		t.Fatalf("%v %+v", err, rs)
	}
}

func TestExpectFor(t *testing.T) {
	if e := expectFor("o", `{"b": 1, "a": [2]}`); !slices.Equal(e.Fields, []string{"a", "b"}) || len(e.Contains) != 0 {
		t.Fatalf("%+v", e)
	}
	long := strings.Repeat("x", 100) + "\nmore"
	if e := expectFor("o", long); len(e.Contains) != 1 || strings.HasSuffix(e.Contains[0], "…") || !strings.HasPrefix(long, e.Contains[0]) {
		t.Fatalf("%+v", e)
	}
}
