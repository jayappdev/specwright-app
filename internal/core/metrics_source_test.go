package core

import (
	"testing"
	"time"

	"workflowstudio/internal/store"
)

// Every use of the AI counts, each under its own source; only spec
// workflow steps count as workflow progress.
func TestMetricsBySource(t *testing.T) {
	h, root := newHub(t)
	now := time.Now().UTC()
	add := func(wf, step, state string, premium int) {
		e := store.LedgerEntry{At: now, Workspace: root, Workflow: wf, Step: step, State: state}
		e.PremiumRequests, e.InputTokens = premium, 100*premium
		if err := h.Store.Ledger(e); err != nil {
			t.Fatal(err)
		}
	}
	add("default", "specify", "done", 1)
	add("default", "specify", "done", 1) // approved again: its hours once
	add(PlaygroundStep, PlaygroundStep, "done", 2)
	add("flow:nightly", "flow", "failed", 3)
	add(ledgerChat+"shop", "answer", "done", 4)
	add(ledgerDesigner, "design", "done", 5)
	add(ledgerMemory, "compact", "done", 6)
	add(ledgerTools, "generate", "done", 7)
	add(ledgerToolAI, "beautify", "done", 8)
	m, err := h.Metrics()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]int{srcWorkflow: {2, 2}, srcAsk: {1, 2}, srcFlows: {1, 3}, srcChats: {1, 4}, srcDesigner: {1, 5}, srcMemory: {1, 6}, srcTools: {2, 15}}
	if len(m.BySource) != len(sourceOrder) {
		t.Fatal(m.BySource)
	}
	for i, st := range m.BySource {
		w := want[st.Source]
		if st.Source != sourceOrder[i] || st.Label == "" || st.Uses != w[0] || st.Usage.PremiumRequests != w[1] || st.Project.PremiumRequests != w[1] {
			t.Fatalf("%s: %+v, want %v", st.Source, st, w)
		}
	}
	if st := m.BySource[2]; st.Failed != 1 {
		t.Fatalf("flows failed: %+v", st)
	}
	if m.AllTime.Usage.PremiumRequests != 37 || m.Project.Usage.PremiumRequests != 37 {
		t.Fatalf("totals: %d %d", m.AllTime.Usage.PremiumRequests, m.Project.Usage.PremiumRequests)
	}
	// the designer, memory, chats and tools are not spec workflows
	if len(m.Recent) != 1 || m.Recent[0].Approved != 1 || m.AllTime.HoursSaved != HoursSaved["specify"] {
		t.Fatalf("recent %+v, hours %v", m.Recent, m.AllTime.HoursSaved)
	}
	steps, uses, hours := 0, 0, 0.0
	for _, p := range m.Over {
		steps += p.Steps
		uses += p.AIUses
		hours += p.HoursSaved
	}
	if steps != 3 || uses != 8 || hours != HoursSaved["specify"] {
		t.Fatalf("over time: steps %d, AI uses %d, hours %v", steps, uses, hours)
	}
}
