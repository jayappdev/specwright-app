package core

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"codegen/internal/agent"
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

// capture records what an agent is asked, then answers
type capture struct {
	agent.Driver
	mu   sync.Mutex
	reqs []agent.Request
}

func (c *capture) Run(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	c.mu.Lock()
	c.reqs = append(c.reqs, req)
	c.mu.Unlock()
	emit(agent.Event{Type: "model.text", Data: map[string]any{"text": "done"}})
	return agent.Result{Text: "done"}, nil
}

// Condense's runs get no tools and may not edit or run anything; the
// person's own Ask AI runs keep theirs
func TestSideAIIsBare(t *testing.T) {
	h, _ := newHub(t)
	h.mu.RLock()
	d, err := h.Agents.Get(h.agentName)
	h.mu.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	c := &capture{Driver: d}
	h.Agents.Add(c)
	if _, _, _, err := h.sideAI(context.Background(), "Condense this.", sideCall{Title: "t"}); err != nil {
		t.Fatal(err)
	}
	id, err := h.RunPrompt("What does this project do?", PromptOptions{Tools: true})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200 && h.liveHere(id); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.reqs) != 2 {
		t.Fatal(len(c.reqs))
	}
	bare, ask := c.reqs[0], c.reqs[1]
	if bare.MCPConfig != "" || len(bare.AllowTools) != 0 || !bare.ReadOnly || bare.Interactive {
		t.Fatalf("condensing: %+v", bare)
	}
	if ask.MCPConfig == "" || len(ask.AllowTools) == 0 || ask.ReadOnly {
		t.Fatalf("Ask AI keeps its tools: %+v", ask)
	}
}
