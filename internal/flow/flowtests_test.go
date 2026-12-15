package flow

import (
	"strings"
	"testing"
)

func TestFlowTestsRunAndExplain(t *testing.T) {
	f := sample()
	f.Tests = []FlowTest{
		{ID: "a", Name: "Good", Test: DryTest{Inputs: map[string]string{"ticket": "T-1"}, Mocks: map[string]any{"jira": `{"summary": "Refunds"}`, "spec": "# Spec\nDone"}, Expect: []DryExpect{{Step: "md", Contains: []string{"# Spec"}}}}},
		{ID: "b", Name: "Bad", Test: DryTest{Mocks: map[string]any{"jira": `{"summary": "Refunds"}`, "spec": "nothing"}, Expect: []DryExpect{{Step: "md", Contains: []string{"# Spec"}}}}},
	}
	rs := RunTests(f, DryTools(tools))
	if len(rs) != 2 || !rs[0].Result.OK || rs[1].Result.OK {
		t.Fatalf("%+v", rs)
	}
	if s := TestsSummary(rs); !strings.HasPrefix(s, "1 of 2 tests pass. Bad: Spec (md) contains \"# Spec\"") {
		t.Fatal(s)
	}
	if !StandsIn(Node{Type: "tool"}) || StandsIn(Node{Type: "transform", Op: "uppercase"}) || !StandsIn(Node{Type: "transform", Op: "ai"}) {
		t.Fatal("StandsIn")
	}
	f.Tests = append(f.Tests, FlowTest{ID: "a", Name: "Copy", Test: DryTest{Mocks: map[string]any{"gone": "x"}}})
	var msgs []string
	for _, i := range Validate(f, tools) {
		msgs = append(msgs, i.Message)
	}
	got := strings.Join(msgs, "\n")
	for _, want := range []string{`Test "Copy" needs an id of its own.`, `gives a result for "gone"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if NewTestID(f) != "test-4" {
		t.Fatal(NewTestID(f))
	}
}
