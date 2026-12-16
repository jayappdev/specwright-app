package flow

import (
	"strings"
	"testing"
)

func TestCheckPublish(t *testing.T) {
	f := New("f", "F")
	f.Nodes = append(f.Nodes,
		Node{ID: "a", Type: "transform", Publish: &Publish{Name: "open-tickets"}},
		Node{ID: "b", Type: "transform", Publish: &Publish{Name: "open-tickets", Format: "table"}},
		Node{ID: "c", Type: "transform", Publish: &Publish{Name: "Bad Name"}},
	)
	var msgs []string
	for _, is := range Validate(f, nil) {
		if is.Level == "error" && is.Node != "" && is.Node != "start" {
			msgs = append(msgs, is.Node+": "+is.Message)
		}
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{"b: ", "already publishes", "not \"table\"", "c: ", "lowercase"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
	if strings.Contains(all, "a: ") && strings.Contains(all, "a: "+"another") {
		t.Errorf("the first step with a name should not be flagged:\n%s", all)
	}
	if got := (Publish{}).KeepOr(); got != DefaultKeep {
		t.Errorf("KeepOr() = %d", got)
	}
	if len(f.Published()) != 3 {
		t.Errorf("Published() = %d", len(f.Published()))
	}
}

// The AI Designer marks steps to publish; reading its design keeps that.
func TestParseDesignedKeepsPublish(t *testing.T) {
	f, _, err := ParseDesigned([]byte(`{"name":"X","nodes":[{"id":"start","type":"start"},{"id":"a","type":"transform","op":"template","template":"[]","publish":{"name":"open-tickets","format":"rows"}},{"id":"o","type":"output","format":"md"}],"edges":[{"from":"start","to":"a"},{"from":"a","to":"o"}]}`))
	if err != nil || f.Nodes[1].Publish == nil || f.Nodes[1].Publish.Name != "open-tickets" {
		t.Fatalf("%+v %v", f, err)
	}
}
