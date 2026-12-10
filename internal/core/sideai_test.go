package core

import (
	"context"
	"slices"
	"testing"
)

// background AI work is an Ask AI run, beside the person's own
func TestSideAIBesideAskAI(t *testing.T) {
	h, _ := newHub(t)
	mine, err := h.RunPrompt("What does this project do?", PromptOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var first string
	out, id, _, err := h.sideAI(context.Background(), "Summarise the project.", sideCall{Title: "Condense the knowledge base Docs", Ask: "Condense README.md",
		Started: func(id string) { first = id }})
	if err != nil || out == "" || id == "" || id != first || id == mine {
		t.Fatalf("%v %q %q %q", err, out, id, first)
	}
	r, err := h.Store.GetRun(id)
	if err != nil || r.Step != PlaygroundStep || r.Title != "Condense the knowledge base Docs" || r.Ask != "Condense README.md" {
		t.Fatalf("%v %+v", err, r)
	}
	// the next call continues it: one conversation in Ask AI
	_, id2, _, err := h.sideAI(context.Background(), "And the tests?", sideCall{Title: "Condense the knowledge base Docs", Ask: "Summarise", Parent: id})
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := h.Store.GetRun(id2); !slices.Equal(r.Parents, []string{id}) {
		t.Fatalf("%+v", r.Parents)
	}
	// stopped: the run is cancelled
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, err := h.sideAI(ctx, "x", sideCall{Title: "t"}); err == nil {
		t.Fatal("a stopped job's call must fail")
	}
}
