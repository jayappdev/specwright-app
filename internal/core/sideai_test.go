package core

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"workflowstudio/internal/agent"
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
	slow bool
}

func (c *capture) Run(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	ents, _ := os.ReadDir(req.Dir)
	req.Env = []string{fmt.Sprint(len(ents))} // the folder's entries when it ran
	c.mu.Lock()
	c.reqs = append(c.reqs, req)
	slow := c.slow
	c.mu.Unlock()
	if slow {
		<-ctx.Done() // never answers
		return agent.Result{}, ctx.Err()
	}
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
	// it works in an empty folder of its own, gone after, and is told to
	// use no tools
	if bare.Dir == "" || bare.Dir == h.Root() || bare.Env[0] != "0" || !strings.HasPrefix(bare.Prompt, bareNote) {
		t.Fatalf("condensing: dir %q (%s entries), prompt %.80q", bare.Dir, bare.Env[0], bare.Prompt)
	}
	if _, err := os.Stat(bare.Dir); !os.IsNotExist(err) {
		t.Fatal("its folder is left:", err)
	}
	if ask.Dir != h.Root() || strings.HasPrefix(ask.Prompt, bareNote) {
		t.Fatalf("Ask AI works in the project: %q", ask.Dir)
	}
	if ask.MCPConfig == "" || len(ask.AllowTools) == 0 || ask.ReadOnly {
		t.Fatalf("Ask AI keeps its tools: %+v", ask)
	}
}

// a call that takes too long is stopped, and says so
func TestSideAITimesOut(t *testing.T) {
	h, _ := newHub(t)
	h.mu.RLock()
	d, _ := h.Agents.Get(h.agentName)
	h.mu.RUnlock()
	h.Agents.Add(&capture{Driver: d, slow: true})
	old := sideTimeout
	sideTimeout = 100 * time.Millisecond
	t.Cleanup(func() { sideTimeout = old })
	_, id, _, err := h.sideAI(context.Background(), "x", sideCall{Title: "t"})
	if err == nil || !strings.Contains(err.Error(), "took longer") {
		t.Fatal(err)
	}
	if h.liveHere(id) {
		t.Fatal("the run is still live")
	}
	if r, _ := h.Store.GetRun(id); r.Ended.IsZero() {
		t.Fatalf("the run did not end: %+v", r.State)
	}
}

// Stop in Ask AI on one of Condense's requests stops the whole job, as
// Stop on the card does
func TestStopInAskAIStopsCondense(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	os.MkdirAll(root+"/big", 0o755)
	for i := 0; i < 5; i++ {
		os.WriteFile(fmt.Sprintf("%s/big/d%d.md", root, i), []byte(strings.Repeat("Orders ship from the warehouse. ", 200)), 0o644)
	}
	kb, _ := h.SaveKnowledgeBase(KnowledgeBase{Name: "Big", Sources: []KBSource{{Kind: "folder", Value: "big"}}})
	h.IndexKnowledgeBase(kb.ID)
	h.mu.RLock()
	d, _ := h.Agents.Get(h.agentName)
	h.mu.RUnlock()
	c := &capture{Driver: d, slow: true} // every request waits until stopped
	h.Agents.Add(c)
	if _, err := h.CondenseKnowledgeBase(kb.ID, false); err != nil {
		t.Fatal(err)
	}
	var run string
	for i := 0; i < 300 && run == ""; i++ {
		st, _ := h.CondenseStatus(kb.ID)
		run = st.Run
		time.Sleep(10 * time.Millisecond)
	}
	if run == "" {
		t.Fatal("no run started")
	}
	if err := h.CancelRun(run); err != nil { // Ask AI's Stop
		t.Fatal(err)
	}
	var st CondenseState
	for i := 0; i < 300; i++ {
		if st, _ = h.CondenseStatus(kb.ID); !st.Running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st.Running || !strings.Contains(st.Error, "stopped") {
		t.Fatalf("%+v", st)
	}
	c.mu.Lock()
	n := len(c.reqs)
	c.mu.Unlock()
	if n > condenseParallel { // the ones running then, no more after
		t.Fatalf("%d requests after Stop", n)
	}
}

// a Condense request counts in Metrics under Knowledge bases, named by its
// knowledge base, and History knows the job it is part of
func TestSideAIRecordedAsItsJob(t *testing.T) {
	h, _ := newHub(t)
	_, id, _, err := h.sideAI(context.Background(), "x", sideCall{Title: "Condense the knowledge base Docs",
		Ledger: ledgerKnowledge, LedgerStep: "Docs", Job: "Condense Docs"})
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := h.Store.GetRun(id); r.Job != "Condense Docs" {
		t.Fatalf("job %q", r.Job)
	}
	rows, err := h.MetricsRows(MetricsRange{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rows {
		if r.RunID == id {
			found = true
			if r.Source != srcKnowledge || r.Name != "Condense Docs" {
				t.Fatalf("%+v", r)
			}
		}
	}
	if !found {
		t.Fatal("not in Metrics")
	}
}
