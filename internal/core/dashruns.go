package core

// Dashboards that run their flows: Run again (all the flows behind a
// dashboard, a page or a tile, in the background, after the person has
// seen what the AI steps will cost), a dashboard's own schedule, and how a
// background run tells the person it ended.

import (
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// DashRunFlow is one flow that Run again would start.
type DashRunFlow struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	AISteps int    `json:"aiSteps"`
	// Skip: why it will not start ("" when it will): it is running, it is
	// gone, or it needs a file that has no default
	Skip string `json:"skip,omitempty"`
	// Inputs: the flow's inputs the run form asks for, those the filters
	// fill (Locked) with their values
	Inputs []DashRunInput `json:"inputs,omitempty"`
}

// DashRunInput is one flow input in the Run again form.
type DashRunInput struct {
	Name     string   `json:"name"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Value    string   `json:"value"` // the filter's value, or the default
	Options  []string `json:"options,omitempty"`
	Required bool     `json:"required,omitempty"`
	// Locked: a filter gives it (change the filter to change it)
	Locked bool `json:"locked,omitempty"`
}

// askable says whether the Run again form can ask for an input: files,
// the clipboard and secrets are given where the flow is run from Flows.
func askable(in flow.Input) bool {
	switch in.Type {
	case "file", "files", "clipboard", "secret":
		return false
	}
	return true
}

// DashRunPlan is what Run again would do and what it may cost.
type DashRunPlan struct {
	Flows []DashRunFlow `json:"flows"`
	// Cost: the AI steps' estimate, as the workflow steps give it (Unit
	// premium | usd | "" when not known), for all the flows that start
	Unit  string  `json:"unit"`
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
	Basis string  `json:"basis,omitempty"`
	// Say: the plan in one line ("Runs 2 flows with 3 AI steps: about 3
	// premium requests.")
	Say string `json:"say"`
}

// flowAISteps counts the steps of f that always ask an AI once a run (a
// tool step's AI only fills in arguments now and then: not counted).
func flowAISteps(f *flow.Flow) int {
	n := 0
	for _, s := range f.Nodes {
		switch {
		case s.Type == "ai", s.Type == "improve", s.Type == "transform" && s.Op == "ai":
			n++
		}
	}
	return n
}

// DashboardRunPlan says what Run again on a dashboard (page and tile ""),
// a page or a tile would start, with the inputs the filters in scope fill,
// and what its AI steps may cost.
func (h *Hub) DashboardRunPlan(id, page, tile string, s dashboard.Scope) (DashRunPlan, error) {
	root, err := h.need()
	if err != nil {
		return DashRunPlan{}, err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return DashRunPlan{}, err
	}
	return h.runPlan(root, d.Flows(page, tile), func(f string) map[string]string { return s.Wants(d.Filters, f) }), nil
}

func (h *Hub) runPlan(root string, ids []string, wants func(flowID string) map[string]string) DashRunPlan {
	p := DashRunPlan{Flows: []DashRunFlow{}}
	steps := 0
	for _, id := range ids {
		rf := DashRunFlow{ID: id, Name: id}
		f, err := flow.Load(root, id)
		switch {
		case err != nil:
			rf.Skip = "the flow is gone"
		case h.flowRunning(id):
			rf.Name, rf.Skip = f.Name, "it is running now"
		default:
			rf.Name, rf.AISteps = f.Name, flowAISteps(f)
			var want map[string]string
			if wants != nil {
				want = wants(id)
			}
			for _, in := range f.Inputs {
				if !askable(in) {
					if in.Required && strings.TrimSpace(in.Default) == "" && len(in.Files) == 0 && in.Type != "secret" {
						rf.Skip = "it needs " + textutil.FirstNonEmpty(in.Label, in.Name) + ", which has no default: run it from Flows"
						break
					}
					continue
				}
				ri := DashRunInput{Name: in.Name, Label: textutil.FirstNonEmpty(in.Label, in.Name), Type: in.Type, Value: in.Default, Options: in.Options, Required: in.Required}
				if v, ok := want[in.Name]; ok {
					ri.Value, ri.Locked = v, true
				}
				rf.Inputs = append(rf.Inputs, ri)
			}
			if rf.Skip == "" {
				steps += rf.AISteps
			}
		}
		p.Flows = append(p.Flows, rf)
	}
	starting := 0
	for _, f := range p.Flows {
		if f.Skip == "" {
			starting++
		}
	}
	h.mu.RLock()
	agentName, model := h.agentName, h.model
	h.mu.RUnlock()
	if steps > 0 {
		c := h.costOf(agentName, model, h.usageHistory(), h.multipliers())
		if c.unit != "" {
			p.Unit, p.Basis = c.unit, c.basis
			p.Low, p.High = float64(steps)*c.each, float64(steps)*c.each
		}
	}
	switch {
	case starting == 0:
		p.Say = "No flow to run."
		if len(p.Flows) > 0 {
			p.Say = "No flow can start now."
		}
	case steps == 0:
		p.Say = fmt.Sprintf("Runs %s with no AI steps: no AI cost.", countWord(starting, "1 flow", fmt.Sprintf("%d flows", starting)))
	default:
		p.Say = fmt.Sprintf("Runs %s with %s", countWord(starting, "1 flow", fmt.Sprintf("%d flows", starting)), countWord(steps, "1 AI step", fmt.Sprintf("%d AI steps", steps)))
		switch p.Unit {
		case "premium":
			p.Say += fmt.Sprintf(": about %s.", countWord(int(math.Round(p.High)), "1 premium request", fmt.Sprintf("%g premium requests", math.Round(p.High*10)/10)))
		case "usd":
			p.Say += fmt.Sprintf(": about $%.2f.", p.High)
		default:
			p.Say += ": the cost is not known yet."
		}
	}
	return p
}

// DashboardRunAgain starts, in the background, the flows behind a
// dashboard (page and tile ""), a page or a tile, and returns the runs it
// started. A flow that is running already, or that needs an input with no
// default, does not start (DashboardRunPlan says which).
//
// inputs: each flow's input values from the Run again form ({flow:
// {input: value}}); a flow with none runs with its defaults.
func (h *Hub) DashboardRunAgain(id, page, tile string, inputs map[string]map[string]string) ([]string, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return nil, err
	}
	return h.runDashboardFlows(root, d, d.Flows(page, tile), "Run again", func(f string) map[string]string { return inputs[f] })
}

// DashboardRunFlow runs one flow a dashboard's click names (a drill-down
// that runs a flow with values from the clicked row), in the background.
func (h *Hub) DashboardRunFlow(id, flowID string, inputs map[string]string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return "", err
	}
	if !slices.Contains(d.ClickFlows(), flowID) {
		return "", fmt.Errorf("no click on this dashboard runs %q", flowID)
	}
	runs, err := h.runDashboardFlows(root, d, []string{flowID}, "a click", func(string) map[string]string { return inputs })
	if err != nil {
		return "", err
	}
	if len(runs) == 0 {
		plan := h.runPlan(root, []string{flowID}, nil)
		return "", fmt.Errorf("%s did not start: %s", plan.Flows[0].Name, plan.Flows[0].Skip)
	}
	return runs[0], nil
}

// runDashboardFlows starts the flows that can start, each with its inputs
// (given, else the defaults): a required input left empty stops that
// flow only.
func (h *Hub) runDashboardFlows(root string, d *dashboard.Dashboard, ids []string, why string, inputs func(flowID string) map[string]string) ([]string, error) {
	return h.startPlanned(d, h.runPlan(root, ids, nil), why, inputs)
}

// startPlanned starts the flows of a plan that can start.
func (h *Hub) startPlanned(d *dashboard.Dashboard, plan DashRunPlan, why string, inputs func(flowID string) map[string]string) ([]string, error) {
	runs := []string{}
	var errs []string
	for _, f := range plan.Flows {
		if f.Skip != "" {
			continue
		}
		vals := map[string]string{}
		var given map[string]string
		if inputs != nil {
			given = inputs(f.ID)
		}
		missing := ""
		for _, in := range f.Inputs {
			v, ok := given[in.Name]
			if !ok {
				v = in.Value
			}
			v = strings.TrimSpace(v)
			if v == "" && in.Required && missing == "" {
				missing = in.Label
			}
			if v != "" {
				vals[in.Name] = v
			}
		}
		if missing != "" {
			errs = append(errs, f.Name+": "+missing+" is needed")
			continue
		}
		st, err := h.RunFlow(f.ID, FlowRunOptions{Inputs: vals, Background: true,
			Trigger: &RunTrigger{Kind: "dashboard", ID: "dashboard:" + d.ID, Name: d.Name + " (" + why + ")"}})
		if err != nil {
			errs = append(errs, f.Name+": "+err.Error())
			continue
		}
		runs = append(runs, st.ID)
	}
	if len(runs) == 0 && len(errs) > 0 {
		return runs, fmt.Errorf("no flow started: %s", strings.Join(errs, "; "))
	}
	if len(errs) > 0 {
		slog.Warn("dashboard: some flows did not start", "dashboard", d.ID, "errors", errs)
	}
	return runs, nil
}

// DashboardRunStale runs, in the background, the flows of tiles whose data
// is older than the tile's "say how old after" (a dashboard with Run when
// stale, as it opens). It returns the runs it started.
func (h *Hub) DashboardRunStale(id string) ([]string, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return nil, err
	}
	if d.Refresh == nil || !d.Refresh.RunWhenStale {
		return []string{}, nil
	}
	now := time.Now()
	var stale []string
	for _, p := range d.Pages {
		for _, t := range p.Tiles {
			if t.Data == nil || t.FreshHours <= 0 || slices.Contains(stale, t.Data.Flow) {
				continue
			}
			r := dashboard.Latest(root, t.Data.Flow, t.Data.Dataset)
			if r == nil || now.Sub(r.At) > time.Duration(t.FreshHours)*time.Hour {
				stale = append(stale, t.Data.Flow)
			}
		}
	}
	if len(stale) == 0 {
		return []string{}, nil
	}
	return h.runDashboardFlows(root, d, stale, "its data was old", nil)
}

// backgroundDone tells the person how a run they did not watch ended: a
// quiet note when it worked, a louder one when it failed.
func (h *Hub) backgroundDone(st FlowRunState, final, reason string) {
	if !st.Options.Background || st.Trial != nil {
		return
	}
	name := textutil.FirstNonEmpty(st.FlowName, st.FlowID)
	link := "flowrun:" + st.ID
	switch final {
	case "done":
		_ = h.desktopNotify(name+" finished", "", link)
	case "failed", "interrupted":
		_ = h.desktopNotify(name+" failed", textutil.Clip(textutil.FirstNonEmpty(reason, st.Error, "open the run to see why"), 200), link)
	}
}

// --- a dashboard's own schedule ----------------------------------------------------

// dashTrigKey is a dashboard schedule's key in the trigger store.
func dashTrigKey(id string) string { return "dashboard:" + id + "/schedule" }

// checkDashboardSchedules starts the flows of dashboards whose schedule is
// due (one pass of the scheduler, triggers.go). The state (next time, last
// run, missed times) is kept with the flows' triggers' state.
func (h *Hub) checkDashboardSchedules(root string) {
	list, err := dashboard.List(root)
	if err != nil {
		return
	}
	ts := h.triggers(root)
	now := triggerNow()
	var due []*dashboard.Dashboard
	ts.mu.Lock()
	changed := false
	for _, s := range list {
		d, err := dashboard.Load(root, s.ID)
		if err != nil || d.Schedule == nil || !d.Schedule.Enabled || d.Schedule.Schedule.Check() != "" {
			continue
		}
		t := d.Schedule.Trigger()
		st := ts.get(dashTrigKey(d.ID))
		if st.Hash != t.Hash() {
			*st = TriggerState{Hash: t.Hash(), Since: now}
			st.NextRun, _ = t.Schedule.Next(now, now)
			st.Done = st.NextRun.IsZero()
			changed = true
		}
		if st.Done || st.NextRun.IsZero() || now.Before(st.NextRun) {
			continue
		}
		late := now.Sub(st.NextRun)
		if late > triggerGrace && !t.CatchUp {
			st.Missed++
			st.LastError = fmt.Sprintf("missed the run at %s (the app was closed or the computer asleep)", st.NextRun.Format("Jan 2 15:04"))
		} else {
			st.Runs++
			st.LastRun = now
			due = append(due, d)
		}
		nx, ok := t.Schedule.Next(now, st.Since)
		st.NextRun = nx
		if !ok || (t.Schedule.Count > 0 && st.Runs >= t.Schedule.Count) {
			st.Done, st.NextRun = true, time.Time{}
		}
		changed = true
	}
	if changed {
		_ = ts.save()
	}
	ts.mu.Unlock()
	for _, d := range due {
		runs, err := h.scheduledRuns(root, d)
		ts.mu.Lock()
		st := ts.get(dashTrigKey(d.ID))
		st.LastStatus, st.LastError = "running", ""
		if err != nil {
			st.LastStatus, st.LastError = "failed", err.Error()
		} else if len(runs) > 0 {
			st.LastRunID = runs[0]
		}
		_ = ts.save()
		ts.mu.Unlock()
	}
}

// DashSchedule is a dashboard schedule's state, for its settings.
type DashSchedule struct {
	Describe  string      `json:"describe"`
	NextRun   time.Time   `json:"nextRun,omitzero"`
	LastRun   time.Time   `json:"lastRun,omitzero"`
	LastError string      `json:"lastError,omitempty"`
	Runs      int         `json:"runs"`
	Missed    int         `json:"missed"`
	Upcoming  []time.Time `json:"upcoming"`
}

// dashScheduleState is what the scheduler knows of a dashboard's schedule
// (nil: it has none).
func (h *Hub) dashScheduleState(root string, d *dashboard.Dashboard) *DashSchedule {
	if d.Schedule == nil {
		return nil
	}
	now := time.Now()
	out := &DashSchedule{Describe: d.Schedule.Schedule.Describe(), Upcoming: []time.Time{}}
	if !d.Schedule.Enabled {
		out.Describe = "Off: " + out.Describe
	}
	ts := h.triggers(root)
	ts.mu.Lock()
	if st, ok := ts.data[dashTrigKey(d.ID)]; ok && st.Hash == d.Schedule.Trigger().Hash() {
		out.NextRun, out.LastRun, out.LastError, out.Runs, out.Missed = st.NextRun, st.LastRun, st.LastError, st.Runs, st.Missed
	}
	ts.mu.Unlock()
	if d.Schedule.Enabled && d.Schedule.Schedule.Check() == "" {
		out.Upcoming = d.Schedule.Schedule.Upcoming(now, now, 3)
	}
	return out
}

// scheduledRuns starts a dashboard's flows for its schedule: once with
// their defaults, or once for each of a filter's choices, each run with
// the inputs that filter fills ("every Monday, for each team").
func (h *Hub) scheduledRuns(root string, d *dashboard.Dashboard) ([]string, error) {
	ids := d.Flows("", "")
	var each *dashboard.Filter
	if d.Schedule != nil && d.Schedule.ForEach != "" {
		for i := range d.Filters {
			if d.Filters[i].ID == d.Schedule.ForEach {
				each = &d.Filters[i]
			}
		}
	}
	if each == nil {
		return h.runDashboardFlows(root, d, ids, "scheduled", nil)
	}
	// planned once: the runs for the first choice must not stop the others
	plan := h.runPlan(root, ids, nil)
	var runs []string
	var errs []string
	for _, choice := range each.Choices {
		s := dashboard.Scope{Values: map[string]dashboard.FilterValue{each.ID: {One: choice}}}
		got, err := h.startPlanned(d, plan, "scheduled, "+textutil.FirstNonEmpty(each.Label, each.ID)+" = "+choice,
			func(f string) map[string]string { return s.Wants([]dashboard.Filter{*each}, f) })
		runs = append(runs, got...)
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(runs) == 0 && len(errs) > 0 {
		return runs, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return runs, nil
}
