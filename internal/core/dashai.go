package core

// Dashboards, stage 7, with AI: "Ask about it" (a Chatflow over the
// dashboard's datasets, read through the read-only dashboard_data tool)
// and "Describe it" (the AI drafts a dashboard from the datasets that
// exist).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
)

// maxDataRows is the most rows dashboard_data gives a chat or a flow.
const maxDataRows = 5000

// toolDashboardData answers dashboard_data: a dataset a dashboard reads,
// its newest result narrowed by the dashboard's filters, as JSON.
func (h *Hub) toolDashboardData(_ context.Context, a builtin.DataArgs) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	id, err := h.findDashboard(a.Dashboard)
	if err != nil {
		return "", err
	}
	d, err := loadDashboardForReading(root, id)
	if err != nil {
		return "", err
	}
	var b *dashboard.Binding
	for _, ref := range dashBindings(d) {
		if ref.Flow+"/"+ref.Dataset == a.Dataset || ref.Dataset == a.Dataset {
			r := ref
			b = &r
			break
		}
	}
	if b == nil {
		return "", fmt.Errorf("%s reads no dataset %q (it reads %s)", d.Name, a.Dataset, strings.Join(bindingNames(d), ", "))
	}
	s := dashboard.Scope{Values: map[string]dashboard.FilterValue{}}
	for ref, v := range a.Filters {
		i := slices.IndexFunc(d.Filters, func(f dashboard.Filter) bool { return f.ID == ref || strings.EqualFold(f.Label, ref) })
		if i < 0 {
			return "", fmt.Errorf("%s has no filter %q", d.Name, ref)
		}
		s.Values[d.Filters[i].ID] = toolFilterValue(v)
	}
	hist, _ := tileData(root, d, dashboard.Tile{Data: b}, s, time.Now())
	if len(hist) == 0 {
		return "", fmt.Errorf("%s has no results yet for %s", b.Flow, b.Dataset)
	}
	rec := hist[0]
	if a.Run != "" { // as one of the dashboard's runs left it
		r, err := dashboard.LoadRun(root, d.ID, a.Run)
		if err != nil {
			return "", err
		}
		got := r.RunOf(hist)
		if got == nil {
			return "", fmt.Errorf("%s had no results for %s when the run %s started", b.Flow, b.Dataset, r.ID)
		}
		rec = *got
	}
	switch rec.Format {
	case "rows":
		rows := rec.Rows
		if len(rows) > maxDataRows {
			rows = rows[:maxDataRows]
		}
		if rows == nil {
			rows = []map[string]any{}
		}
		out, err := json.Marshal(rows)
		return string(out), err
	case "value":
		out, err := json.Marshal([]map[string]any{{"value": rec.Value, "at": rec.At}})
		return string(out), err
	default:
		return rec.Text, nil
	}
}

// dashBindings are the datasets a dashboard's tiles read, once each.
func dashBindings(d *dashboard.Dashboard) []dashboard.Binding {
	var out []dashboard.Binding
	for _, p := range d.Pages {
		for _, t := range p.Tiles {
			if t.Data != nil && !slices.Contains(out, *t.Data) {
				out = append(out, *t.Data)
			}
		}
	}
	return out
}

func bindingNames(d *dashboard.Dashboard) []string {
	var out []string
	for _, b := range dashBindings(d) {
		out = append(out, b.Flow+"/"+b.Dataset)
	}
	return out
}

// askTag marks the Chatflows "Ask about it" makes.
const askTag = "dashboard"

// DashboardChatflow makes, or brings up to date, the Chatflow behind a
// dashboard's "Ask about it": its setup reads each dataset the dashboard
// reads (with the filters given as the input filters), and its chat only
// reads. It returns the Chatflow's id; open it in Chats.
func (h *Hub) DashboardChatflow(id string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return "", err
	}
	binds := dashBindings(d)
	if len(binds) == 0 {
		return "", errors.New("the dashboard reads no data yet: add a tile with data first")
	}
	fid := "ask-" + d.ID
	if f, err := flow.Load(root, fid); err == nil && !slices.Contains(f.Tags, askTag) {
		fid = flow.UniqueID(root, fid) // a flow of yours has that id
	}
	f := flow.New(fid, "Ask about "+d.Name)
	if old, err := flow.Load(root, fid); err == nil {
		f = old // keep what you changed (instructions, model), redo the data
	}
	f.Description = "Answers questions from the data of the " + d.Name + " dashboard. Made by the dashboard's Ask about it; it is made again from the dashboard each time you ask."
	f.Tags = []string{askTag}
	f.Inputs = []flow.Input{{Name: "filters", Label: "Filters", Type: "multiline", Description: askFiltersHelp(d)}}
	var chat *flow.Node
	if c := f.ChatNode(); c != nil {
		cc := *c
		chat = &cc
	}
	if chat == nil {
		var cols []string
		for _, b := range binds {
			cols = append(cols, b.Dataset)
		}
		chat = &flow.Node{ID: "chat", Type: "chat", Title: "Ask about " + d.Name,
			Instructions: "You answer questions about the " + d.Name + " dashboard from its data only: the tables the setup gives you (" + strings.Join(cols, ", ") +
				"). Query them; say which tables you read; give numbers as the data has them, and say when the data cannot answer. Do not change files or run flows unless the person asks, and ask first.",
			Starters: []string{"What stands out this week?", "Which numbers changed the most since the run before?"}}
	}
	chat.X, chat.Y = 560, 120
	f.Nodes = []flow.Node{{ID: "start", Type: "start", Title: "Inputs", X: 40, Y: 120}}
	f.Edges = nil
	for i, b := range binds {
		sid := fmt.Sprintf("data_%d", i+1)
		f.Nodes = append(f.Nodes, flow.Node{ID: sid, Type: "tool", Tool: "builtin:dashboard_data", Title: b.Dataset,
			X: 300, Y: float64(40 + 110*i), Note: "From " + b.Flow,
			Args: map[string]string{"dashboard": d.ID, "dataset": b.Flow + "/" + b.Dataset, "filters": "{{inputs.filters}}"}})
		f.Edges = append(f.Edges, flow.Edge{From: "start", To: sid}, flow.Edge{From: sid, To: chat.ID})
	}
	f.Nodes = append(f.Nodes, *chat)
	if _, err := h.SaveFlow(*f); err != nil {
		return "", err
	}
	return f.ID, nil
}

// askFiltersHelp says how to write the chat's filters, naming the ones
// the dashboard has, so the person need not know the dashboard's ids.
func askFiltersHelp(d *dashboard.Dashboard) string {
	names := filterNames(d)
	if len(names) == 0 {
		return "The dashboard has no filters: leave this empty"
	}
	return "One a line, such as " + names[0] + ": a value (several: a value, another). Empty: all the data. This dashboard's filters: " + strings.Join(names, ", ")
}

func filterNames(d *dashboard.Dashboard) []string {
	var names []string
	for _, f := range d.Filters {
		names = append(names, textutil.FirstNonEmpty(f.Label, f.ID))
	}
	return names
}

// checkAskFilters checks the filters a dashboard's chat starts with
// before a session is made: a filter the dashboard does not have would
// otherwise fail the session's setup with a less helpful message.
func checkAskFilters(root string, f *flow.Flow, text string) error {
	vals, err := builtin.ParseFilters(text)
	if err != nil || len(vals) == 0 {
		if err != nil {
			return fmt.Errorf("Filters: %v", err)
		}
		return nil
	}
	var id string
	for _, n := range f.Nodes {
		if n.Tool == "builtin:dashboard_data" {
			id = n.Args["dashboard"]
			break
		}
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return nil // the setup says what is wrong with the dashboard
	}
	for ref := range vals {
		if !slices.ContainsFunc(d.Filters, func(x dashboard.Filter) bool { return x.ID == ref || strings.EqualFold(x.Label, ref) }) {
			if names := filterNames(d); len(names) > 0 {
				return fmt.Errorf("Filters: %s has no filter %q; its filters are %s", d.Name, ref, strings.Join(names, ", "))
			}
			return fmt.Errorf("Filters: %s has no filters, so leave Filters empty", d.Name)
		}
	}
	return nil
}

// DashboardDraft is what Describe it made: the new dashboard, and what
// the AI could not do (a dataset that is missing, a tile it dropped).
type DashboardDraft struct {
	Dashboard *dashboard.Dashboard `json:"dashboard"`
	Notes     []string             `json:"notes,omitempty"`
	Usage     store.Usage          `json:"usage"`
}

type rawDashTile struct {
	Type    string   `json:"type"`
	Title   string   `json:"title"`
	Dataset string   `json:"dataset"`
	Value   string   `json:"value"`
	Chart   string   `json:"chart"`
	By      string   `json:"by"`
	Columns []string `json:"columns"`
	Text    string   `json:"text"`
	W       int      `json:"w"`
	H       int      `json:"h"`
}

type rawDashboard struct {
	Name  string `json:"name"`
	Pages []struct {
		Title string        `json:"title"`
		Tiles []rawDashTile `json:"tiles"`
	} `json:"pages"`
	Missing []string `json:"missing"`
}

// DescribeDashboard asks the AI for a dashboard from a description ("this
// week's tickets by team, the oldest five, and the build status"), made
// from the datasets that exist, and saves it as a new dashboard.
func (h *Hub) DescribeDashboard(prompt string) (DashboardDraft, error) {
	root, err := h.need()
	if err != nil {
		return DashboardDraft{}, err
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return DashboardDraft{}, errors.New("describe what the dashboard should show")
	}
	sets, err := h.Datasets()
	if err != nil {
		return DashboardDraft{}, err
	}
	text, u, err := h.designAgent(root, describePrompt(prompt, sets), "")
	res := DashboardDraft{Usage: u}
	if err != nil {
		return res, err
	}
	var raw rawDashboard
	if err := json.Unmarshal([]byte(firstJSON(jsonReply(text))), &raw); err != nil || len(raw.Pages) == 0 {
		return res, fmt.Errorf("the AI did not return a dashboard (%v)", textutil.FirstNonEmpty(fmt.Sprint(err), "no pages"))
	}
	d, notes := draftFromRaw(raw, sets)
	res.Notes = notes
	nd, err := dashboard.New(root, textutil.FirstNonEmpty(strings.TrimSpace(raw.Name), "New dashboard"))
	if err != nil {
		return res, err
	}
	d.ID, d.Name, d.Version = nd.ID, nd.Name, 1
	if err := dashboard.Save(root, d); err != nil {
		_ = dashboard.Delete(root, nd.ID)
		return res, err
	}
	h.keepVersion(root, nil, d, "Drafted by the AI from: "+textutil.Clip(prompt, 120))
	res.Dashboard = d
	return res, nil
}

// draftFromRaw turns the AI's answer into a dashboard, keeping only the
// tiles that check (a tile on a dataset that is not there is dropped, and
// said).
func draftFromRaw(raw rawDashboard, sets []DatasetInfo) (*dashboard.Dashboard, []string) {
	notes := []string{}
	for _, m := range raw.Missing {
		if m = strings.TrimSpace(m); m != "" {
			notes = append(notes, m)
		}
	}
	d := &dashboard.Dashboard{Version: 1, ID: "draft", Name: "Draft"}
	n := 0
	for i, rp := range raw.Pages {
		p := dashboard.Page{ID: fmt.Sprintf("p%d", i+1), Title: textutil.FirstNonEmpty(strings.TrimSpace(rp.Title), fmt.Sprintf("Page %d", i+1)), Tiles: []dashboard.Tile{}}
		for _, rt := range rp.Tiles {
			n++
			t := dashboard.Tile{ID: fmt.Sprintf("t%d", n), Type: rt.Type, Title: strings.TrimSpace(rt.Title), W: rt.W, H: rt.H,
				Value: rt.Value, Chart: rt.Chart, By: rt.By, Columns: rt.Columns, Text: rt.Text}
			name := textutil.FirstNonEmpty(t.Title, t.Type+" tile")
			if rt.Dataset != "" {
				i := slices.IndexFunc(sets, func(s DatasetInfo) bool { return s.Flow+"/"+s.Name == rt.Dataset })
				if i < 0 {
					notes = append(notes, fmt.Sprintf("Left out %s: there is no dataset %s.", name, rt.Dataset))
					continue
				}
				t.Data = &dashboard.Binding{Flow: sets[i].Flow, Dataset: sets[i].Name}
			}
			one := &dashboard.Dashboard{Version: 1, ID: "draft", Name: "Draft", Pages: []dashboard.Page{{ID: "p1", Title: "P", Tiles: []dashboard.Tile{t}}}}
			one.Normalize()
			if issues := dashboard.Check(one); len(issues) > 0 {
				notes = append(notes, fmt.Sprintf("Left out %s: %s", name, issues[0]))
				continue
			}
			p.Tiles = append(p.Tiles, one.Pages[0].Tiles[0])
		}
		d.Pages = append(d.Pages, p)
	}
	return d, notes
}

func describePrompt(ask string, sets []DatasetInfo) string {
	var b strings.Builder
	b.WriteString(`You draft a dashboard for Flow Studio. A dashboard has pages of tiles; each tile reads one dataset, a result a flow step publishes.

What the person wants:
`)
	b.WriteString(ask)
	b.WriteString("\n\nThe datasets that exist (use only these, by their key flow/name):\n")
	if len(sets) == 0 {
		b.WriteString("(none yet)\n")
	}
	for _, s := range sets {
		fmt.Fprintf(&b, "- %s/%s: %s, from the step %q of the flow %q", s.Flow, s.Name, s.Format, s.StepTitle, s.FlowName)
		if len(s.Columns) > 0 {
			fmt.Fprintf(&b, "; columns %s", strings.Join(s.Columns, ", "))
		}
		if len(s.Numbers) > 0 {
			fmt.Fprintf(&b, " (numbers: %s)", strings.Join(s.Numbers, ", "))
		}
		if s.Rows > 0 {
			fmt.Fprintf(&b, "; %d rows now", s.Rows)
		}
		b.WriteString("\n")
	}
	b.WriteString(`
Tiles (type, and the fields it uses):
- stat: one number. value: count(), sum(column), avg(column), min(column), max(column), or a column. w 3, h 2.
- table: rows. columns: the columns to show (empty: all). w 6 to 12, h 4.
- chart: chart bar | column | line (one bar per value of the column by, measured by value), or trend (value over the last runs, no by). w 6, h 4.
- text: markdown in text, with {{value}}, {{count}}, {{at}}, {{row.column}}, {{sum.column}}. No dataset needed.
- status: which flows ran, when, and how. No dataset.
w is the width in twelfths of the page (3, 4, 6, 8 or 12).

Reply with only JSON, in this shape:
{"name": "A short name", "pages": [{"title": "Overview", "tiles": [{"type": "stat", "title": "Open tickets", "dataset": "weekly-tickets/open", "value": "count()", "w": 3, "h": 2}]}], "missing": ["What the person asked for that no dataset gives, and which flow step could publish it"]}
`)
	return b.String()
}
