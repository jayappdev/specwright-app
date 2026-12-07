package core

// MetricsRows: the usage ledger as rows to slice (Activity › Metrics'
// explorer filters them and groups them by source, model, project, …).

import (
	"path/filepath"
	"sort"
	"strings"

	"codegen/internal/store"
)

// MetricsRow is one use of the AI (a ledger entry), its dimensions and
// measures.
type MetricsRow struct {
	At        string  `json:"at"` // RFC 3339
	Source    string  `json:"source"`
	Name      string  `json:"name"`    // the flow, Chatflow, workflow or tool
	Step      string  `json:"step"`    // the spec step, "answer", "design", …
	Project   string  `json:"project"` // the workspace folder's name
	Workspace string  `json:"workspace"`
	Agent     string  `json:"agent"`
	Model     string  `json:"model"`
	State     string  `json:"state"`
	In        int     `json:"in"`
	Out       int     `json:"out"`
	Cached    int     `json:"cached"`
	Cost      float64 `json:"cost"`
	Premium   int     `json:"premium"`
	Calls     int     `json:"calls"`
	Tools     int     `json:"tools"`
	Files     int     `json:"files"`
	Hours     float64 `json:"hours"` // saved: a done flow's, a spec step's first approval
	MS        int64   `json:"ms"`
}

const metricsMaxRows = 100000

// MetricsRows lists the ledger entries inside r, oldest first (at most the
// newest 100,000).
func (h *Hub) MetricsRows(r MetricsRange) ([]MetricsRow, error) {
	from, to, err := r.window()
	if err != nil {
		return nil, err
	}
	all, err := h.Store.LedgerEntries()
	if err != nil {
		return nil, err
	}
	sorted := append([]store.LedgerEntry(nil), all...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].At.Before(sorted[j].At) })
	approved := map[string]bool{} // a step's hours on its first approval, over the whole ledger
	out := []MetricsRow{}
	for _, e := range sorted {
		src := sourceOf(e)
		hours := 0.0
		switch src {
		case srcFlows:
			hours = float64(e.MinutesSaved) / 60
		case srcWorkflow:
			k := e.Workspace + "\x00" + e.Workflow + "\x00" + e.Step
			if e.State == "done" && !approved[k] {
				approved[k] = true
				hours = HoursSaved[e.Step]
			}
		}
		if (!from.IsZero() && e.At.Before(from)) || (!to.IsZero() && !e.At.Before(to)) {
			continue
		}
		out = append(out, MetricsRow{At: e.At.Format("2006-01-02T15:04:05Z07:00"), Source: src, Name: rowName(e, src), Step: e.Step,
			Project: filepath.Base(e.Workspace), Workspace: e.Workspace, Agent: e.Agent, Model: e.Model, State: e.State,
			In: e.InputTokens, Out: e.OutputTokens, Cached: e.CachedTokens, Cost: e.CostUSD, Premium: e.PremiumRequests,
			Calls: e.ModelCalls, Tools: e.ToolCalls, Files: e.FilesCreated, Hours: hours, MS: e.DurationMS})
	}
	if len(out) > metricsMaxRows {
		out = out[len(out)-metricsMaxRows:]
	}
	return out, nil
}

// rowName: what the row is about, by its source
func rowName(e store.LedgerEntry, src string) string {
	switch src {
	case srcFlows:
		return strings.TrimPrefix(e.Workflow, "flow:")
	case srcChats:
		return strings.TrimPrefix(e.Workflow, ledgerChat)
	case srcTools:
		if e.Workflow == ledgerToolAI {
			return e.Step
		}
		return "tool " + e.Step
	case srcAsk:
		return "Ask AI"
	case srcDesigner:
		return "Flow designer"
	case srcMemory:
		return "Chat memory"
	}
	return e.Workflow
}
