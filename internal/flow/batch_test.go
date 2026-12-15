package flow

import (
	"strings"
	"testing"
)

func TestPerItemShapeAndChecks(t *testing.T) {
	n := Node{ID: "a", Type: "ai", PerItem: true, OutputSchema: &Schema{Type: "object"}}
	o := AIOutput(n)
	if o.Type != "array" || o.Items.Properties[1].Schema.Type != "object" {
		t.Fatalf("%+v", o)
	}
	if AIOutput(Node{PerItem: true}).Items.Properties[1].Schema.Type != "string" || AIOutput(Node{}) != nil {
		t.Fatal("defaults")
	}
	if BatchSizeOf(Node{}) != DefaultBatchSize || BatchSizeOf(Node{BatchSize: 500}) != MaxBatchSize {
		t.Fatal("batch size")
	}
	f := sample()
	s := f.Node("spec")
	s.PerItem, s.BatchSize, s.Split, s.Prompt = true, 101, "regex", "Tag {{item}}"
	var all []string
	for _, i := range Validate(f, tools) {
		all = append(all, i.Message)
	}
	got := strings.Join(all, "\n")
	for _, want := range []string{"between 1 and 100", `not "regex"`, "{{item}} is empty"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}
