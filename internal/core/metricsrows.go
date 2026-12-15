package core

// MetricsRows: the usage ledger as rows to slice (Activity › Metrics'
// explorer filters them and groups them by source, model, project, …).

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/store"
)

// MetricsRow is one use of the AI (a ledger entry), its dimensions and
// measures.
type MetricsRow struct {
	At        string  `json:"at"` // RFC 3339
	RunID     string  `json:"runId,omitempty"`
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
	// HoursHow: how Hours was worked out, in words ("50 min × 12 items =
	// 10 h, set by the flow's owner"); HoursFrom: owner, estimate, step
	// (the spec workflow's table), or empty
	HoursHow  string `json:"hoursHow,omitempty"`
	HoursFrom string `json:"hoursFrom,omitempty"` // or self (an Ask AI answer)
	// ReviewHours: of Hours, the time people spend checking the output
	ReviewHours float64 `json:"reviewHours,omitempty"`
	MS          int64   `json:"ms"`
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
	cfg, selfSeen := h.hoursCfg(), map[string]bool{}
	out := []MetricsRow{}
	for _, e := range sorted {
		src := sourceOf(e)
		hours, review, how, hfrom := 0.0, 0.0, "", ""
		switch src {
		case srcFlows:
			hours, review = float64(e.MinutesSaved)/60, float64(e.ReviewMinutes)/60
			how, hfrom = flowHoursHow(e), e.MinutesFrom
		case srcWorkflow:
			k := e.Workspace + "\x00" + e.Workflow + "\x00" + e.Step
			switch {
			case e.State == "done" && !approved[k]:
				approved[k] = true
				hours = cfg.step[e.Step]
				how, hfrom = fmt.Sprintf("%s approved for the first time: %s h, from the spec workflow's table", stepTitle(e.Step), fmtHours(hours)), "step"
			case e.State == "done":
				how = stepTitle(e.Step) + " approved again: counted once, at its first approval"
			default:
				how = "not approved: 0 h"
			}
		case srcAsk:
			if hours = cfg.selfHours(e, selfSeen); hours > 0 {
				how, hfrom = fmt.Sprintf("%d min = %s h, as the person who asked reported it", cfg.self[e.RunID].Minutes, fmtHours(hours)), "self"
			} else {
				how = "0 h: not reported as saving time"
			}
		default:
			how = "0 h: only flows, approved spec workflow steps and reported Ask AI answers count"
		}
		if (!from.IsZero() && e.At.Before(from)) || (!to.IsZero() && !e.At.Before(to)) {
			continue
		}
		out = append(out, MetricsRow{At: e.At.Format("2006-01-02T15:04:05Z07:00"), RunID: e.RunID, Source: src, Name: rowName(e, src), Step: e.Step,
			Project: filepath.Base(e.Workspace), Workspace: e.Workspace, Agent: e.Agent, Model: e.Model, State: e.State,
			In: e.InputTokens, Out: e.OutputTokens, Cached: e.CachedTokens, Cost: e.CostUSD, Premium: e.PremiumRequests,
			Calls: e.ModelCalls, Tools: e.ToolCalls, Files: e.FilesCreated, Hours: hours, ReviewHours: review, HoursHow: how, HoursFrom: hfrom, MS: e.DurationMS})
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
	case srcKnowledge:
		if e.Step != "" {
			return "Condense " + e.Step
		}
		return "Condense"
	}
	return e.Workflow
}

// flowHoursHow says how a flow run's hours were worked out.
func flowHoursHow(e store.LedgerEntry) string {
	if e.State != "done" {
		return "the run did not finish (" + e.State + "): 0 h"
	}
	if e.MinutesEach == 0 { // recorded before the parts were kept
		return fmt.Sprintf("%d min = %s h", e.MinutesSaved, fmtHours(float64(e.MinutesSaved)/60))
	}
	src := "estimated from the flow's steps"
	if e.MinutesFrom == "owner" {
		src = "set by the flow's owner"
	}
	how := fmt.Sprintf("%d min = %s h, %s", e.MinutesSaved, fmtHours(float64(e.MinutesSaved)/60), src)
	if e.Units > 1 {
		how = fmt.Sprintf("%d min × %d items = %d min = %s h, %s", e.MinutesEach, e.Units, e.MinutesSaved, fmtHours(float64(e.MinutesSaved)/60), src)
	}
	if e.ReviewMinutes > 0 {
		how += fmt.Sprintf("; less %d min of review: %s h net", e.ReviewMinutes, fmtHours(float64(e.MinutesSaved-e.ReviewMinutes)/60))
	}
	return how
}

// fmtHours: 10, 1.5, 0.75 (no trailing zeros)
func fmtHours(h float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", h), "0"), ".")
}

// RunHours is how much a run added to hours saved, and how (History). Found
// is false for a run with no usage recorded (still running, or never used
// the AI).
type RunHours struct {
	Found  bool    `json:"found"`
	Ask    bool    `json:"ask,omitempty"` // an Ask AI answer: its asker can report time saved
	Hours  float64 `json:"hours"`
	Review float64 `json:"review,omitempty"`
	How    string  `json:"how"`
	From   string  `json:"from,omitempty"` // owner, estimate, step
}

// RunHoursSaved returns a run's hours saved and how they were worked out.
func (h *Hub) RunHoursSaved(runID string) (RunHours, error) {
	rows, err := h.MetricsRows(MetricsRange{})
	if err != nil {
		return RunHours{}, err
	}
	for i := len(rows) - 1; i >= 0; i-- {
		if r := rows[i]; r.RunID == runID && runID != "" {
			return RunHours{Found: true, Ask: r.Source == srcAsk, Hours: r.Hours, Review: r.ReviewHours, How: r.HoursHow, From: r.HoursFrom}, nil
		}
	}
	return RunHours{}, nil
}

// stepTitle: "specify" → "Specify"
func stepTitle(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// PackedRows is MetricsRows in a compact form for the Metrics screen: a row
// is a list of values in Cols order; a text column holds the index of its
// value in Dict (a project, model or state repeats on most rows); "at" is
// seconds after the row before (the first: after Base, Unix seconds).
// Left out: what only the CSV export uses (it reads MetricsRows): the run
// id, the workspace path and HoursHow, a sentence per row. 20,000 rows:
// 9.6 MB as MetricsRows, which sent whole stalls the desktop window.
type PackedRows struct {
	Cols []string `json:"cols"`
	Text []string `json:"text"` // the columns whose values are Dict indexes
	Dict []string `json:"dict"`
	Base int64    `json:"base"`
	Rows [][]any  `json:"rows"`
}

var packedCols = []string{"at", "source", "name", "step", "project", "agent", "model", "state",
	"in", "out", "cached", "cost", "premium", "calls", "tools", "files", "hours", "reviewHours", "hoursFrom", "ms"}

// MetricsRowsPacked is MetricsRows, packed (PackedRows).
func (h *Hub) MetricsRowsPacked(r MetricsRange) (PackedRows, error) {
	rows, err := h.MetricsRows(r)
	if err != nil {
		return PackedRows{}, err
	}
	return packRows(rows), nil
}

func packRows(rows []MetricsRow) PackedRows {
	p := PackedRows{Cols: packedCols, Text: []string{"source", "name", "step", "project", "agent", "model", "state", "hoursFrom"},
		Dict: []string{}, Rows: make([][]any, 0, len(rows))}
	idx := map[string]int{}
	d := func(s string) int {
		if i, ok := idx[s]; ok {
			return i
		}
		idx[s] = len(p.Dict)
		p.Dict = append(p.Dict, s)
		return idx[s]
	}
	var prev int64
	for i, x := range rows {
		at := int64(0)
		if t, err := time.Parse(time.RFC3339, x.At); err == nil {
			at = t.Unix()
		}
		if i == 0 {
			p.Base, prev = at, at
		}
		p.Rows = append(p.Rows, []any{at - prev, d(x.Source), d(x.Name), d(x.Step), d(x.Project), d(x.Agent), d(x.Model), d(x.State),
			x.In, x.Out, x.Cached, x.Cost, x.Premium, x.Calls, x.Tools, x.Files, x.Hours, x.ReviewHours, d(x.HoursFrom), x.MS})
		prev = at
	}
	return p
}
