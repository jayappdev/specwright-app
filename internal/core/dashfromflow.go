package core

// "Make a dashboard from this flow": a dashboard drafted, without AI, from
// the datasets a flow's steps publish. Each rows dataset gets a count, a
// chart by its first column that names a few groups (once the flow has run
// and the columns are known) and a table; a value dataset a stat with its
// trend; a text dataset a text tile; and a status tile says how the flow's
// runs went.

import (
	"errors"
	"fmt"
	"strings"

	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// DashboardFromFlow makes and saves a dashboard for a flow's published
// datasets and returns it.
func (h *Hub) DashboardFromFlow(flowID string) (*dashboard.Dashboard, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	f, err := flow.Load(root, flowID)
	if err != nil {
		return nil, err
	}
	pub := f.Published()
	if len(pub) == 0 {
		return nil, errors.New("no step of this flow publishes a dataset yet: in a step's Advanced settings, choose Publish as a dataset")
	}
	d, err := dashboard.New(root, f.Name)
	if err != nil {
		return nil, err
	}
	d.Description = "Made from the flow " + f.Name + "."
	d.Pages[0].Tiles = flowTiles(root, f.ID, pub)
	if err := dashboard.Save(root, d); err != nil {
		_ = dashboard.Delete(root, d.ID)
		return nil, err
	}
	h.keepVersion(root, nil, d, "Made from the flow "+f.Name+".")
	return d, nil
}

func flowTiles(root, flowID string, pub []flow.Node) []dashboard.Tile {
	var tiles []dashboard.Tile
	n := 0
	add := func(t dashboard.Tile) {
		n++
		t.ID = fmt.Sprintf("t%d", n)
		tiles = append(tiles, t)
	}
	var stats, rest []dashboard.Tile
	for _, s := range pub {
		name := strings.TrimSpace(s.Publish.Name)
		title := strings.TrimSpace(s.Publish.Label)
		if title == "" {
			title = strings.TrimSpace(s.Title)
		}
		// A dataset's name is an id ("account-restriction-total"): in words
		// it reads as a title.
		title = textutil.Words(textutil.FirstNonEmpty(title, name))
		b := &dashboard.Binding{Flow: flowID, Dataset: name}
		switch s.Publish.FormatOr() {
		case "value":
			stats = append(stats, dashboard.Tile{Type: "stat", Title: title, Data: b, W: 3, H: 2})
		case "text":
			rest = append(rest, dashboard.Tile{Type: "text", Title: title, Data: b, W: 12, H: 3})
		default:
			stats = append(stats, dashboard.Tile{Type: "stat", Title: "Number of " + textutil.LowerFirst(title), Data: b, Value: "count()", W: 3, H: 2})
			if by := groupColumn(dashboard.Latest(root, flowID, name)); by != "" {
				rest = append(rest, dashboard.Tile{Type: "chart", Chart: "bar", Title: title + " by " + strings.ToLower(textutil.Words(by)), Data: b, By: by, W: 6, H: 4})
			}
			rest = append(rest, dashboard.Tile{Type: "table", Title: title, Data: b, W: 12, H: 4})
		}
	}
	for _, t := range stats {
		add(t)
	}
	add(dashboard.Tile{Type: "status", Title: "How the runs went", W: 3, H: 2})
	for _, t := range rest {
		add(t)
	}
	return tiles
}

// groupColumn is the first column of a rows result that names a few
// groups: text in every row, 2 to 12 different values, fewer than the
// rows. "": none, or no result yet.
func groupColumn(r *dashboard.Record) string {
	if r == nil || r.Format != "rows" || len(r.Rows) < 2 {
		return ""
	}
	for _, c := range r.Columns {
		seen := map[string]bool{}
		ok := true
		for _, row := range r.Rows {
			v, isText := row[c].(string)
			if !isText || v == "" {
				ok = false
				break
			}
			seen[v] = true
		}
		if ok && len(seen) >= 2 && len(seen) <= 12 && len(seen) < len(r.Rows) {
			return c
		}
	}
	return ""
}
