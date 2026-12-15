package core

import (
	"testing"
	"time"

	"workflowstudio/internal/store"
)

func TestMetricsRows(t *testing.T) {
	h, root := newHub(t)
	now := time.Now().UTC().Truncate(time.Second)
	add := func(ago time.Duration, wf, step, state string, minutes int) {
		e := store.LedgerEntry{At: now.Add(-ago), Workspace: root, Workflow: wf, Step: step, State: state, Agent: "claude", Model: "sonnet", MinutesSaved: minutes}
		e.InputTokens, e.CostUSD = 10, 0.5
		if err := h.Store.Ledger(e); err != nil {
			t.Fatal(err)
		}
	}
	add(5*time.Hour, "default", "plan", "done", 0)
	add(3*time.Hour, "default", "plan", "done", 0) // approved again: no more hours
	add(2*time.Hour, "flow:nightly", "flow", "done", 90)
	add(time.Hour, ledgerChat+"shop", "answer", "done", 0)
	rows, err := h.MetricsRows(MetricsRange{})
	if err != nil || len(rows) != 4 {
		t.Fatal(err, rows)
	}
	if rows[0].Source != srcWorkflow || rows[0].Hours != HoursSaved["plan"] || rows[1].Hours != 0 {
		t.Fatalf("%+v %+v", rows[0], rows[1])
	}
	if f := rows[2]; f.Source != srcFlows || f.Name != "nightly" || f.Hours != 1.5 || f.Model != "sonnet" || f.In != 10 || f.Cost != 0.5 {
		t.Fatalf("%+v", f)
	}
	if c := rows[3]; c.Source != srcChats || c.Name != "shop" || c.Project == "" {
		t.Fatalf("%+v", c)
	}
	// a window: the second approval alone keeps its (zero) hours
	rows, _ = h.MetricsRows(MetricsRange{From: now.Add(-4 * time.Hour).Format(time.RFC3339), To: now.Add(-150 * time.Minute).Format(time.RFC3339)})
	if len(rows) != 1 || rows[0].Hours != 0 {
		t.Fatal(rows)
	}
}
