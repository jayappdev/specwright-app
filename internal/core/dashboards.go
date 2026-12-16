package core

// Dashboards (internal/dashboard): saving the datasets flow steps publish
// when a run ends, and making each dashboard tile's view from them, with
// the note that says why its data is not newer.

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// saveDatasets keeps the datasets a finished run's steps publish: a record
// for each step that gave a usable result, and how the run went for every
// published step, so a dashboard can say why its data is not newer. It
// then tells the open dashboards (a "dashboard.data" event).
func (h *Hub) saveDatasets(root string, f *flow.Flow, st FlowRunState, final, reason string) {
	if f == nil || root == "" || st.Trial != nil {
		return // a trial (or a wizard draft) is not the flow's real result
	}
	pubs := f.Published()
	if len(pubs) == 0 {
		return
	}
	now := time.Now()
	var names []string
	for _, n := range pubs {
		p := *n.Publish
		a := dashboard.Attempt{Run: st.ID, At: now, StepTitle: textutil.FirstNonEmpty(n.Title, n.ID)}
		s := runStep(st, n.ID)
		switch {
		case s != nil && s.Status == "done":
			out, ok := h.stepOutput(root, *s) // flowstepfix.go
			if !ok {
				a.Status, a.Error = "failed", "its result could not be read"
				break
			}
			rec, err := dashboard.Build(out, p.FormatOr())
			if err != nil {
				a.Status, a.Error = "bad-shape", err.Error()
				break
			}
			rec.Flow, rec.Name, rec.Step, rec.Run, rec.At, rec.Inputs = f.ID, p.Name, n.ID, st.ID, now, publicInputs(f, st.Options.Inputs)
			if err := dashboard.SaveRecord(root, rec, p.KeepOr()); err != nil {
				slog.Warn("dataset not saved", "flow", f.ID, "dataset", p.Name, "err", err)
				a.Status, a.Error = "failed", "it could not be saved: "+err.Error()
				break
			}
			a.Status = "done"
		case s != nil && s.Status == "skipped":
			a.Status = "skipped"
		case s != nil && s.Status == "failed":
			a.Status, a.Error = "failed", s.Error
		case final == "stopped":
			a.Status = "stopped"
		case final == "done":
			a.Status = "skipped" // the run ended without reaching it (another branch)
		default:
			a.Status, a.Error = "failed", textutil.FirstNonEmpty(reason, "the run "+final+" before this step")
		}
		if err := dashboard.SaveAttempt(root, f.ID, p.Name, a); err != nil {
			slog.Warn("dataset attempt not saved", "flow", f.ID, "dataset", p.Name, "err", err)
		}
		names = append(names, p.Name)
	}
	h.Bus.Publish(bus.Event{Type: "dashboard.data", RunID: st.ID, Summary: "New data for dashboards from " + f.Name,
		Data: map[string]any{"flow": f.ID, "datasets": names}})
}

func runStep(st FlowRunState, id string) *FlowStepState {
	for i := range st.Steps {
		if st.Steps[i].ID == id {
			return &st.Steps[i]
		}
	}
	return nil
}

// publicInputs: the run's input values without the secret ones.
func publicInputs(f *flow.Flow, in map[string]string) map[string]string {
	out := map[string]string{}
	for _, i := range f.Inputs {
		if v, ok := in[i.Name]; ok && i.Type != "secret" {
			out[i.Name] = textutil.Clip(v, 200)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// DatasetInfo is a published dataset, for the tile designer's picker.
type DatasetInfo struct {
	Flow      string    `json:"flow"`
	FlowName  string    `json:"flowName"`
	Name      string    `json:"name"`
	Label     string    `json:"label,omitempty"`
	Step      string    `json:"step"`
	StepTitle string    `json:"stepTitle"`
	Format    string    `json:"format"`
	At        time.Time `json:"at,omitzero"` // its newest result (zero: none yet)
	Rows      int       `json:"rows,omitempty"`
	Columns   []string  `json:"columns,omitempty"`
	Numbers   []string  `json:"numbers,omitempty"` // the columns every row has a number in (what sum and avg suit)
	Value     string    `json:"value,omitempty"`
}

// Datasets lists every dataset the project's flows publish, with a taste of
// its newest result.
func (h *Hub) Datasets() ([]DatasetInfo, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	flows, err := flow.List(root)
	if err != nil {
		return nil, err
	}
	out := []DatasetInfo{}
	for _, s := range flows {
		f, err := flow.Load(root, s.ID)
		if err != nil {
			continue
		}
		for _, n := range f.Published() {
			d := DatasetInfo{Flow: f.ID, FlowName: f.Name, Name: n.Publish.Name, Label: n.Publish.Label, Step: n.ID,
				StepTitle: textutil.FirstNonEmpty(n.Title, n.ID), Format: n.Publish.FormatOr()}
			if r := dashboard.Latest(root, f.ID, n.Publish.Name); r != nil {
				d.At, d.Rows, d.Columns, d.Value = r.At, len(r.Rows), r.Columns, textutil.Clip(dashboard.Format(r.Value), 80)
				d.Numbers = dashboard.NumberColumns(r)
			}
			out = append(out, d)
		}
	}
	return out, nil
}

// Dashboards lists the project's dashboards.
func (h *Hub) Dashboards() ([]dashboard.Summary, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	return dashboard.List(root)
}

// LoadDashboard reads one dashboard's design.
func (h *Hub) LoadDashboard(id string) (*dashboard.Dashboard, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	return dashboard.Load(root, id)
}

// NewDashboard makes an empty dashboard.
func (h *Hub) NewDashboard(name string) (*dashboard.Dashboard, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	return dashboard.New(root, name)
}

// SaveDashboard checks and stores a dashboard's design.
func (h *Hub) SaveDashboard(d dashboard.Dashboard) (*dashboard.Dashboard, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	if err := dashboard.Save(root, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

// DeleteDashboard removes a dashboard (its datasets stay: flows own them).
func (h *Hub) DeleteDashboard(id string) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	return dashboard.Delete(root, id)
}

// DashboardView is one page of a dashboard as it is now.
type DashboardView struct {
	Dashboard *dashboard.Dashboard `json:"dashboard"`
	Page      dashboard.PageView   `json:"page"`
	// Read: when the data was read; Summary: one line about the page's
	// data ("2 tiles are from an earlier run")
	Read    time.Time `json:"read"`
	Summary string    `json:"summary,omitempty"`
	// Schedule: the dashboard's own schedule and how it went (nil: none)
	Schedule *DashSchedule `json:"schedule,omitempty"`
	// Look: the dashboard's style and own CSS as one stylesheet
	Look DashboardLook `json:"look"`
	// Filters: each filter's choices and ends as the data has them now
	Filters []dashboard.FilterView `json:"filters"`
}

// DashboardView reads one page's data (page "" is the first page),
// narrowed to the scope: the filters' values, the selection and the values
// a drill-down opened the page with.
func (h *Hub) DashboardView(id, page string, s dashboard.Scope) (DashboardView, error) {
	root, err := h.need()
	if err != nil {
		return DashboardView{}, err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return DashboardView{}, err
	}
	p := d.Page(page)
	if p == nil {
		return DashboardView{}, errors.New("the dashboard has no pages")
	}
	pv := h.pageView(root, d, p, newFlowCache(h, root), s)
	return DashboardView{Dashboard: d, Page: pv, Read: time.Now(), Summary: pageSummary(pv), Schedule: h.dashScheduleState(root, d), Look: dashboardLook(root, d), Filters: h.filterViews(root, d, s)}, nil
}

// DashboardPreview is one page of a dashboard not saved yet (the editor's
// draft) with its data now: the editor shows each change as it is made.
func (h *Hub) DashboardPreview(d dashboard.Dashboard, page string, s dashboard.Scope) (DashboardView, error) {
	root, err := h.need()
	if err != nil {
		return DashboardView{}, err
	}
	d.Normalize()
	p := d.Page(page)
	if p == nil {
		return DashboardView{}, errors.New("the dashboard has no pages")
	}
	pv := h.pageView(root, &d, p, newFlowCache(h, root), s)
	return DashboardView{Dashboard: &d, Page: pv, Read: time.Now(), Summary: pageSummary(pv), Look: dashboardLook(root, &d), Filters: h.filterViews(root, &d, s)}, nil
}

// filterViews works out each filter's choices from the newest results of
// the dashboard's datasets, or the flow inputs the filter fills.
func (h *Hub) filterViews(root string, d *dashboard.Dashboard, s dashboard.Scope) []dashboard.FilterView {
	if len(d.Filters) == 0 {
		return []dashboard.FilterView{}
	}
	var recs []*dashboard.Record
	for _, b := range d.Datasets() {
		recs = append(recs, dashboard.Latest(root, b.Flow, b.Dataset))
	}
	flows := map[string]*flow.Flow{}
	inputChoices := func(flowID, input string) []string {
		f, ok := flows[flowID]
		if !ok {
			f, _ = flow.Load(root, flowID)
			flows[flowID] = f
		}
		if f == nil {
			return nil
		}
		for _, in := range f.Inputs {
			if in.Name == input {
				return in.Options
			}
		}
		return nil
	}
	return dashboard.Choices(d.Filters, s, recs, inputChoices, time.Now())
}

// tileData reads a tile's results: the variant the scope's flow inputs
// ask for, each narrowed to the scope. want is what the scope asks of the
// flow's inputs (empty: any run's results).
func tileData(root string, d *dashboard.Dashboard, t dashboard.Tile, s dashboard.Scope, now time.Time) (hist []dashboard.Record, want map[string]string) {
	want = s.Wants(d.Filters, t.Data.Flow)
	hist = dashboard.Variant(dashboard.History(root, t.Data.Flow, t.Data.Dataset, 30), want)
	for i := range hist {
		hist[i] = *s.Narrow(d.Filters, t.Follow, &hist[i], now)
	}
	return hist, want
}

func pageSummary(pv dashboard.PageView) string {
	behind, updating := 0, 0
	for _, t := range pv.Tiles {
		switch {
		case t.Updating:
			updating++
		case t.Tone == "warn":
			behind++
		}
	}
	var parts []string
	if updating > 0 {
		parts = append(parts, tilesAre(updating)+" updating")
	}
	if behind > 0 {
		parts = append(parts, tilesAre(behind)+" not from the newest run")
	}
	return strings.Join(parts, " · ")
}

func tilesAre(n int) string {
	if n == 1 {
		return "1 tile is"
	}
	return strconv.Itoa(n) + " tiles are"
}

// pageView resolves each tile of a page.
func (h *Hub) pageView(root string, d *dashboard.Dashboard, p *dashboard.Page, fc *flowCache, s dashboard.Scope) dashboard.PageView {
	dashID := d.ID
	pv := dashboard.PageView{ID: p.ID, Title: p.Title, Tiles: []dashboard.TileView{}}
	now := time.Now()
	pictures := map[string][3]string{}
	picture := func(asset string) (string, string, error) {
		if c, ok := pictures[asset]; ok {
			if c[2] != "" {
				return "", "", errors.New(c[2])
			}
			return c[0], c[1], nil
		}
		svg, img, err := dashboard.Picture(root, dashID, asset)
		pictures[asset] = [3]string{svg, img, errText(err)}
		return svg, img, err
	}
	for _, t := range p.Tiles {
		if t.Type == "status" {
			v := dashboard.Resolve(t, dashboard.Inputs{Now: now})
			ids := t.Flows
			if len(ids) == 0 {
				for _, o := range p.Tiles {
					if o.Data != nil && !slices.Contains(ids, o.Data.Flow) {
						ids = append(ids, o.Data.Flow)
					}
				}
			}
			for _, id := range ids {
				v.Flows = append(v.Flows, fc.info(id))
			}
			if len(v.Flows) == 0 {
				v.State, v.Note, v.Tone, v.Action = "waiting", "No flows to show yet: add tiles with data, or pick flows for this tile.", "info", "edit"
			}
			pv.Tiles = append(pv.Tiles, v)
			continue
		}
		in := dashboard.Inputs{Now: now, Picture: picture}
		if t.Data != nil {
			in.Flow = fc.info(t.Data.Flow)
			hist, want := tileData(root, d, t, s, now)
			in.Hist = hist
			if len(in.Hist) > 0 {
				in.Rec = &in.Hist[0]
			}
			in.Attempt = dashboard.LastAttempt(root, t.Data.Flow, t.Data.Dataset)
			if len(want) > 0 && in.Rec == nil && in.Flow.Exists && in.Flow.Live == nil {
				// another value's numbers would mislead: say what is missing
				pv.Tiles = append(pv.Tiles, dashboard.TileView{ID: t.ID, Type: t.Type, Title: t.Title, W: t.W, H: t.H,
					State: "waiting", Tone: "info", Action: "run", Flow: in.Flow.ID, FlowName: in.Flow.Name,
					Note: fmt.Sprintf("No data for %s yet: %s has not run for it.", dashboard.WantsText(d.Filters, t.Data.Flow, want), in.Flow.Name)})
				continue
			}
		}
		pv.Tiles = append(pv.Tiles, dashboard.Resolve(t, in))
	}
	return pv
}

// DashboardRows is one page of a table tile's rows.
func (h *Hub) DashboardRows(id, tile string, q dashboard.RowQuery, s dashboard.Scope) (dashboard.RowPage, error) {
	root, err := h.need()
	if err != nil {
		return dashboard.RowPage{}, err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return dashboard.RowPage{}, err
	}
	t := d.Tile(tile)
	if t == nil || t.Data == nil {
		return dashboard.RowPage{}, errors.New("no such table on this dashboard")
	}
	hist, _ := tileData(root, d, *t, s, time.Now())
	if len(hist) == 0 {
		return dashboard.Rows(nil, t.Columns, q), nil
	}
	return dashboard.Rows(&hist[0], t.Columns, q), nil
}

// DashboardSnapshot writes the whole dashboard, every page, as one static
// HTML file in the project's Flow Studio folder (dashboards/snapshots) and returns its
// project path, to preview or send.
func (h *Hub) DashboardSnapshot(id string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	html, err := h.SnapshotHTML(id)
	if err != nil {
		return "", err
	}
	name := id + "-" + time.Now().Format("2006-01-02-1504") + ".html"
	rel := apphome.ProjectRel("dashboards", "snapshots", name)
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	return rel, os.WriteFile(abs, []byte(html), 0o644)
}

// SnapshotHTML is a dashboard, every page, as one static HTML page.
func (h *Hub) SnapshotHTML(id string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return "", err
	}
	fc := newFlowCache(h, root)
	var pages []dashboard.PageView
	for i := range d.Pages {
		if d.Pages[i].Hidden {
			continue // opened only by a click, with values a snapshot does not have
		}
		pv := h.pageView(root, d, &d.Pages[i], fc, dashboard.Scope{})
		for j, t := range pv.Tiles { // a snapshot shows more of each table than one page
			if t.Table != nil {
				p := dashboard.Rows(dashboard.Latest(root, d.Pages[i].Tiles[j].Data.Flow, d.Pages[i].Tiles[j].Data.Dataset), d.Pages[i].Tiles[j].Columns, dashboard.RowQuery{Page: 1, Size: 200})
				pv.Tiles[j].Table = &p
			}
		}
		pages = append(pages, pv)
	}
	return dashboard.SnapshotLook(d, pages, time.Now(), dashboardLook(root, d).CSS)
}

// flowCache looks each flow up once per view: its name, whether it
// exists, a live run, and its last finished run.
type flowCache struct {
	h     *Hub
	root  string
	infos map[string]dashboard.FlowInfo
	runs  []runSummary
	read  bool
}

type runSummary struct {
	id, flow, state, reason string
	at                      time.Time
}

func newFlowCache(h *Hub, root string) *flowCache {
	return &flowCache{h: h, root: root, infos: map[string]dashboard.FlowInfo{}}
}

func (c *flowCache) info(id string) dashboard.FlowInfo {
	if fi, ok := c.infos[id]; ok {
		return fi
	}
	fi := dashboard.FlowInfo{ID: id, Name: id}
	if f, err := flow.Load(c.root, id); err == nil {
		fi.Name, fi.Exists = f.Name, true
	}
	c.h.mu.RLock()
	for _, fr := range c.h.flowRuns {
		st := fr.Snapshot()
		if st.FlowID != id || st.Trial != nil {
			continue
		}
		if fi.Live == nil || st.Started.After(fi.Live.Started) {
			fi.Live = &dashboard.Live{Run: st.ID, Status: st.Status, Started: st.Started}
		}
	}
	c.h.mu.RUnlock()
	if fi.Live != nil && fi.Live.Status != "running" && fi.Live.Status != "review" && fi.Live.Status != "scheduled" {
		fi.Live = nil // ended a moment ago, not yet out of the list
	}
	if !c.read {
		c.read = true
		if runs, err := c.h.FlowRuns(300); err == nil {
			for _, r := range runs {
				c.runs = append(c.runs, runSummary{r.ID, r.Workflow, r.State, r.Reason, r.Ended})
			}
		}
	}
	for _, r := range c.runs { // newest first
		if r.flow == id {
			fi.LastRun, fi.LastState, fi.LastAt, fi.LastError = r.id, r.state, r.at, r.reason
			break
		}
	}
	c.infos[id] = fi
	return fi
}
