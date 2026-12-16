package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/browser"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// SnapshotOptions say what a snapshot holds and in which form.
type SnapshotOptions struct {
	// Format is html (default), pdf or png. A PDF or a picture is made by
	// the browser from the same page the HTML snapshot is.
	Format string `json:"format,omitempty"`
	// Pages are the ids of the pages to include; none: every page a person
	// can open from the bar (hidden pages need values from a click).
	Pages []string `json:"pages,omitempty"`
	// Scope is the filters to apply, e.g. the ones on screen now.
	Scope dashboard.Scope `json:"scope"`
	// Dark asks a PDF or picture for the dark colours.
	Dark bool `json:"dark,omitempty"`
	// NoNotes leaves the notes on tiles out.
	NoNotes bool `json:"noNotes,omitempty"`
}

// SnapshotFormats are the forms a snapshot can be saved in.
var SnapshotFormats = []string{"html", "pdf", "png"}

func (o SnapshotOptions) format() (string, error) {
	f := strings.ToLower(strings.TrimSpace(o.Format))
	if f == "" {
		f = "html"
	}
	if !slices.Contains(SnapshotFormats, f) {
		return "", fmt.Errorf("a snapshot is html, pdf or png, not %q", o.Format)
	}
	return f, nil
}

// DashboardSnapshot saves the dashboard as one file in the project's
// dashboards/snapshots folder and returns its project-relative path.
func (h *Hub) DashboardSnapshot(id string, o SnapshotOptions) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	b, ext, err := h.SnapshotBytes(context.Background(), id, o)
	if err != nil {
		return "", err
	}
	name := id + "-" + time.Now().Format("2006-01-02-150405") + "." + ext
	rel := apphome.ProjectRel("dashboards", "snapshots", name)
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	return rel, os.WriteFile(abs, b, 0o644)
}

// SnapshotBytes makes a snapshot in the asked form and returns it with its
// file extension.
func (h *Hub) SnapshotBytes(ctx context.Context, id string, o SnapshotOptions) ([]byte, string, error) {
	f, err := o.format()
	if err != nil {
		return nil, "", err
	}
	html, err := h.SnapshotHTML(id, o)
	if err != nil {
		return nil, "", err
	}
	if f == "html" {
		return []byte(html), f, nil
	}
	if h.Browser == nil {
		return nil, "", errors.New("a PDF or a picture needs the browser, which is not available here")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := h.Browser.Render(ctx, html, browser.RenderOptions{Format: f, Width: 1200, Dark: o.Dark})
	if err != nil {
		return nil, "", fmt.Errorf("could not make the %s: %w", strings.ToUpper(f), err)
	}
	return out, f, nil
}

// SnapshotHTML is a dashboard as one static HTML page: the asked pages (or
// every page) with the asked filters.
func (h *Hub) SnapshotHTML(id string, o SnapshotOptions) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	d, err := loadDashboardForReading(root, id)
	if err != nil {
		return "", err
	}
	for _, pid := range o.Pages {
		if !slices.ContainsFunc(d.Pages, func(p dashboard.Page) bool { return p.ID == pid }) {
			return "", fmt.Errorf("the dashboard has no page %q", pid)
		}
	}
	now := time.Now()
	fc := newFlowCache(h, root)
	var pages []dashboard.PageView
	for i := range d.Pages {
		p := &d.Pages[i]
		if len(o.Pages) > 0 {
			if !slices.Contains(o.Pages, p.ID) {
				continue
			}
		} else if p.Hidden {
			continue // opened only by a click, with values a snapshot does not have
		}
		pv := h.pageView(root, d, p, fc, o.Scope)
		for j := range pv.Tiles {
			if o.NoNotes {
				pv.Tiles[j].Notes = nil
			}
		}
		for j, t := range pv.Tiles { // a snapshot shows more of each table than one screen
			if t.Table != nil {
				hist, _ := tileData(root, d, p.Tiles[j], o.Scope, now)
				var last *dashboard.Record // History is newest first
				if len(hist) > 0 {
					last = &hist[0]
				}
				rows := dashboard.Rows(last, p.Tiles[j].Columns, dashboard.RowQuery{Page: 1, Size: 200})
				pv.Tiles[j].Table = &rows
			}
		}
		pages = append(pages, pv)
	}
	if len(pages) == 0 {
		return "", errors.New("the snapshot has no pages")
	}
	return dashboard.SnapshotLook(d, pages, now, dashboardLook(root, d).CSS)
}

// findDashboard is the id of the dashboard with this id or name.
func (h *Hub) findDashboard(ref string) (string, error) {
	list, err := h.Dashboards()
	if err != nil {
		return "", err
	}
	for _, s := range list {
		if s.ID == ref {
			return s.ID, nil
		}
	}
	for _, s := range list {
		if strings.EqualFold(s.Name, ref) {
			return s.ID, nil
		}
	}
	return "", fmt.Errorf("the project has no dashboard %q", ref)
}

// toolSnapshot answers the dashboard_snapshot tool: pages and filters may
// be named by their titles and labels, as a person would write them.
func (h *Hub) toolSnapshot(ctx context.Context, a builtin.SnapshotArgs) (builtin.SnapshotResult, error) {
	root, err := h.need()
	if err != nil {
		return builtin.SnapshotResult{}, err
	}
	id, err := h.findDashboard(a.Dashboard)
	if err != nil {
		return builtin.SnapshotResult{}, err
	}
	d, err := loadDashboardForReading(root, id)
	if err != nil {
		return builtin.SnapshotResult{}, err
	}
	o := SnapshotOptions{Format: a.Format, Dark: a.Dark, Scope: dashboard.Scope{Values: map[string]dashboard.FilterValue{}}}
	for _, ref := range a.Pages {
		i := slices.IndexFunc(d.Pages, func(p dashboard.Page) bool { return p.ID == ref || strings.EqualFold(p.Title, ref) })
		if i < 0 {
			return builtin.SnapshotResult{}, fmt.Errorf("%s has no page %q", d.Name, ref)
		}
		o.Pages = append(o.Pages, d.Pages[i].ID)
	}
	for ref, v := range a.Filters {
		i := slices.IndexFunc(d.Filters, func(f dashboard.Filter) bool { return f.ID == ref || strings.EqualFold(f.Label, ref) })
		if i < 0 {
			return builtin.SnapshotResult{}, fmt.Errorf("%s has no filter %q", d.Name, ref)
		}
		o.Scope.Values[d.Filters[i].ID] = toolFilterValue(v)
	}
	b, ext, err := h.SnapshotBytes(ctx, id, o)
	return builtin.SnapshotResult{Data: b, Ext: ext, Name: id}, err
}

// toolFilterValue reads a filter value the AI or a flow wrote: a word, a
// list, a number (at least), a yes or no, or the value's own fields.
func toolFilterValue(v any) dashboard.FilterValue {
	switch v := v.(type) {
	case []any:
		var many []string
		for _, x := range v {
			many = append(many, fmt.Sprint(x))
		}
		return dashboard.FilterValue{Many: many}
	case bool:
		return dashboard.FilterValue{On: &v}
	case float64:
		return dashboard.FilterValue{Lo: &v}
	case map[string]any:
		var fv dashboard.FilterValue
		if b, err := json.Marshal(v); err == nil {
			_ = json.Unmarshal(b, &fv)
		}
		return fv
	default:
		return dashboard.FilterValue{One: fmt.Sprint(v)}
	}
}

// SendPlan is what "Send it on a schedule" drafts: a flow that makes a
// snapshot and sends it on.
type SendPlan struct {
	Format  string   `json:"format"`            // pdf | png | html
	Pages   []string `json:"pages,omitempty"`   // page ids; none: every page
	Channel string   `json:"channel"`           // desktop | slack | teams | webhook
	Days    []string `json:"days,omitempty"`    // mon … sun (default mon)
	Time    string   `json:"time,omitempty"`    // HH:MM (default 08:00)
	Filters string   `json:"filters,omitempty"` // the filters, as dashboard_snapshot takes them (JSON)
}

// DraftSendFlow makes a flow that sends a dashboard's snapshot: a weekly
// schedule (off until you turn it on), the snapshot, then a message. It is
// a draft for you to check in Flows, never started by itself.
func (h *Hub) DraftSendFlow(id string, p SendPlan) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return "", err
	}
	if _, err := (SnapshotOptions{Format: p.Format}).format(); err != nil {
		return "", err
	}
	channel := textutil.FirstNonEmpty(p.Channel, "desktop")
	if !slices.Contains([]string{"desktop", "slack", "teams", "webhook"}, channel) {
		return "", fmt.Errorf("a message goes to desktop, slack, teams or webhook, not %q", channel)
	}
	days := p.Days
	if len(days) == 0 {
		days = []string{"mon"}
	}
	f, err := h.NewFlow("Send " + d.Name)
	if err != nil {
		return "", err
	}
	f.Description = "Sends a snapshot of the " + d.Name + " dashboard."
	args := map[string]string{"dashboard": d.ID, "format": textutil.FirstNonEmpty(p.Format, "pdf"), "output": "json"}
	if len(p.Pages) > 0 {
		args["pages"] = strings.Join(p.Pages, ", ")
	}
	if strings.TrimSpace(p.Filters) != "" {
		args["filters"] = p.Filters
	}
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "snapshot", Type: "tool", Tool: "builtin:dashboard_snapshot", Title: "Snapshot of " + d.Name, X: 300, Y: 120, Args: args},
		flow.Node{ID: "send", Type: "tool", Tool: "builtin:notify", Title: "Send it", X: 560, Y: 120, Args: map[string]string{
			"channel": channel,
			"title":   d.Name,
			"message": d.Name + " as of today: {{snapshot.buffer_output.json.path}}",
			"link":    "{{snapshot.buffer_output.json.path}}",
		}})
	f.Edges = append(f.Edges, flow.Edge{From: "start", To: "snapshot"}, flow.Edge{From: "snapshot", To: "send"})
	f.Triggers = []flow.Trigger{{ID: "weekly", Kind: "schedule", Name: "Every week", Enabled: false,
		Schedule: &flow.Schedule{Mode: "weekly", Days: days, Time: textutil.FirstNonEmpty(p.Time, "08:00")}}}
	if _, err := h.SaveFlow(*f); err != nil {
		return "", err
	}
	return f.ID, nil
}
