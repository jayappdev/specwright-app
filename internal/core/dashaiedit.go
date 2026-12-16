package core

// Ask AI and a dashboard: dashboard_design gives the AI a dashboard's
// design and its data, as it is now or as one of its runs left it, and
// dashboard_edit saves the design the AI changed, keeping the one it
// replaces as a version (the person restores it from ⋯ › Versions).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/textutil"
)

// designData is one dataset a dashboard reads, as dashboard_design shows it.
type designData struct {
	Dataset string    `json:"dataset"` // flow/name
	Format  string    `json:"format,omitempty"`
	At      time.Time `json:"at,omitzero"`
	Run     string    `json:"run,omitempty"` // the flow run that saved it
	// FromThisRun: a flow run of the dashboard run saved it (else it is
	// what the dashboard showed when the run started)
	FromThisRun bool             `json:"fromThisRun,omitempty"`
	Columns     []string         `json:"columns,omitempty"`
	Rows        int              `json:"rows,omitempty"`
	First       []map[string]any `json:"firstRows,omitempty"`
	Value       any              `json:"value,omitempty"`
	Text        string           `json:"text,omitempty"`
	Missing     string           `json:"missing,omitempty"` // why there is nothing
}

// dashEditHow tells the AI how a dashboard's design is made, for
// dashboard_edit.
const dashEditHow = `To change it, call dashboard_edit with the whole design, changed. Each page has tiles; each tile has an id (keep the ids of tiles you keep; a new tile gets a new id such as t12), a type and a size: w in twelfths of the page (3, 4, 6, 8 or 12) and h in rows (2 to 6). Tiles that show data have data {"flow", "dataset"} (one of the datasets listed here). Types: stat (one number: value is count(), sum(column), avg(column), min(column), max(column) or a column), table (columns: the columns to show; empty: all), chart (chart bar | column | line, one bar per value of the column by, measured by value; or chart trend: value over the last runs, no by), text (markdown in text, with {{value}}, {{count}}, {{at}}, {{row.column}}, {{sum.column}}; no data needed), status (which flows ran and how; no data). Keep filters, alerts and the look unless asked to change them.`

// toolDashboardDesign answers dashboard_design.
func (h *Hub) toolDashboardDesign(_ context.Context, a builtin.DesignArgs) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	id, err := h.findDashboard(a.Dashboard)
	if err != nil {
		return "", err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return "", err
	}
	var run *dashboard.Run
	out := map[string]any{"dashboard": d}
	if a.Run != "" {
		if run, err = dashboard.LoadRun(root, id, a.Run); err != nil {
			return "", err
		}
		out["run"] = h.runView(*run)
	}
	var data []designData
	for _, b := range dashBindings(d) {
		dd := designData{Dataset: b.Flow + "/" + b.Dataset}
		hist := dashboard.History(root, b.Flow, b.Dataset, 30)
		var rec *dashboard.Record
		switch {
		case len(hist) == 0:
			dd.Missing = "no results yet: the flow has not published this dataset"
		case run != nil:
			if rec = run.RunOf(hist); rec == nil {
				dd.Missing = "no results from before or during this run"
			}
		default:
			rec = &hist[0]
		}
		if rec != nil {
			dd.Format, dd.At, dd.Run, dd.Columns = rec.Format, rec.At, rec.Run, rec.Columns
			if run != nil {
				for _, f := range run.Flows {
					dd.FromThisRun = dd.FromThisRun || f.Run == rec.Run
				}
			}
			switch rec.Format {
			case "rows":
				dd.Rows = len(rec.Rows)
				dd.First = rec.Rows[:min(len(rec.Rows), 5)]
			case "value":
				dd.Value = rec.Value
			default:
				dd.Text = textutil.Clip(rec.Text, 1500)
			}
		}
		data = append(data, dd)
	}
	out["data"] = data
	// its other recent runs, to compare with ("what changed since the run before?")
	type runLine struct {
		ID  string    `json:"id"`
		At  time.Time `json:"at"`
		Why string    `json:"why"`
	}
	var recent []runLine
	for _, r := range dashboard.Runs(root, id) {
		if len(recent) == 10 {
			break
		}
		recent = append(recent, runLine{r.ID, r.At, r.Why})
	}
	if len(recent) > 0 {
		out["recentRuns"] = recent
	}
	out["read"] = "The first rows only: read a dataset whole with dashboard_data (dashboard, dataset" + map[bool]string{true: `, run "` + a.Run + `"`, false: ""}[run != nil] + ")."
	out["howToChange"] = dashEditHow
	b, err := json.MarshalIndent(out, "", " ")
	return string(b), err
}

// toolDashboardEdit answers dashboard_edit: the AI's design is checked
// like any save, saved, and the design it replaces is kept as a version.
func (h *Hub) toolDashboardEdit(_ context.Context, a builtin.EditArgs) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	id, err := h.findDashboard(a.Dashboard)
	if err != nil {
		return "", err
	}
	before, err := dashboard.Load(root, id)
	if err != nil {
		return "", err
	}
	var d dashboard.Dashboard
	if err := json.Unmarshal(a.Design, &d); err != nil {
		return "", fmt.Errorf("the design is not a dashboard: %v", err)
	}
	if len(d.Pages) == 0 {
		return "", errors.New("the design has no pages: give the whole dashboard, as dashboard_design gave it")
	}
	// the AI changes the design, not which dashboard it is
	d.ID = before.ID
	d.Name = textutil.FirstNonEmpty(strings.TrimSpace(d.Name), before.Name)
	if err := dashboard.Save(root, &d); err != nil {
		return "", fmt.Errorf("not saved, the design does not check: %v", err)
	}
	changes := dashboard.Changes(before, &d)
	change := "Changed by the AI in Ask AI: " + textutil.Clip(a.Change, 200)
	if changes != "" {
		change += " (" + strings.TrimSuffix(changes, ".") + ")"
	}
	h.keepVersion(root, before, &d, change)
	h.Bus.Publish(bus.Event{Type: "dashboard.saved", Summary: d.Name + ": " + change, Data: map[string]any{"dashboard": d.ID, "by": "ai"}})
	return fmt.Sprintf("Saved %s. %s. The design it replaced is kept as a version: the person can restore it from the dashboard's ⋯ › Versions.", d.Name, change), nil
}
