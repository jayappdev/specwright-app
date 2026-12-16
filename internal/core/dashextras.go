package core

// Dashboards, stage 7: notes on tiles, versions of the design, and tiles
// or pages pinned to Home.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/textutil"
)

// authorName is who writes a note or saves a version: git's user.name.
func (h *Hub) authorName() string {
	ctx, cancel := context.WithTimeout(h.ctx, 3*time.Second)
	defer cancel()
	return gitUserName(ctx, h.cliEnv())
}

func (h *Hub) keepVersion(root string, before, d *dashboard.Dashboard, change string) {
	if err := dashboard.KeepVersion(root, before, d, h.authorName(), change, time.Now()); err != nil {
		slog.Warn("dashboard version not kept", "dashboard", d.ID, "err", err)
	}
}

// DashboardVersions lists a dashboard's kept versions, newest first.
func (h *Hub) DashboardVersions(id string) ([]dashboard.Version, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	if _, err := dashboard.Load(root, id); err != nil {
		return nil, err
	}
	return dashboard.Versions(root, id), nil
}

// RestoreDashboardVersion saves a kept version again as the dashboard's
// design (a new version, so the one it replaces is kept too).
func (h *Hub) RestoreDashboardVersion(id, version string) (*dashboard.Dashboard, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	before, err := dashboard.Load(root, id)
	if err != nil {
		return nil, err
	}
	d, err := dashboard.VersionDesign(root, id, version)
	if err != nil {
		return nil, err
	}
	if err := dashboard.Save(root, d); err != nil {
		return nil, err
	}
	at := ""
	for _, v := range dashboard.Versions(root, id) {
		if v.ID == version {
			at = v.At.Local().Format("Mon Jan 2 15:04")
		}
	}
	change := "Restored the version of " + textutil.FirstNonEmpty(at, version) + "."
	h.keepVersion(root, before, d, change)
	h.publishDashboard(id)
	return d, nil
}

// DashboardNotes lists every note on a dashboard, ended ones too.
func (h *Hub) DashboardNotes(id string) ([]dashboard.Note, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	if _, err := dashboard.Load(root, id); err != nil {
		return nil, err
	}
	notes := dashboard.LoadNotes(root, id)
	if notes == nil {
		notes = []dashboard.Note{}
	}
	return notes, nil
}

// AddDashboardNote leaves a note on a tile (or one point of a chart).
func (h *Hub) AddDashboardNote(id string, n dashboard.Note) (dashboard.Note, error) {
	root, err := h.need()
	if err != nil {
		return n, err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return n, err
	}
	n.Author = h.authorName()
	n, err = dashboard.AddNote(root, d, n, time.Now())
	if err == nil {
		h.publishDashboard(id)
	}
	return n, err
}

// RemoveDashboardNote takes a note away.
func (h *Hub) RemoveDashboardNote(id, noteID string) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	if err := dashboard.RemoveNote(root, id, noteID); err != nil {
		return err
	}
	h.publishDashboard(id)
	return nil
}

// Pin is a tile, or a whole page, of a dashboard shown on Home.
type Pin struct {
	Dashboard string `json:"dashboard"`
	Page      string `json:"page"`
	Tile      string `json:"tile,omitempty"` // "": the whole page
}

// PinView is a pin as Home shows it: the tile with its data now, or a
// card for the page.
type PinView struct {
	Pin           Pin                 `json:"pin"`
	DashboardName string              `json:"dashboardName"`
	PageTitle     string              `json:"pageTitle"`
	Tile          *dashboard.TileView `json:"tile,omitempty"`
	// a page: how many tiles, and the page's one line about its data
	Tiles   int    `json:"tiles,omitempty"`
	Summary string `json:"summary,omitempty"`
	Alerts  int    `json:"alerts,omitempty"` // firing alerts on the page
	// Missing: the dashboard, page or tile is not there any more
	Missing bool `json:"missing,omitempty"`
}

var pinMu sync.Mutex

const maxPins = 24

func pinsPath(root string) string { return apphome.ProjectDir(root, "dashboards", "home", "pins.json") }

func loadPins(root string) []Pin {
	var out []Pin
	if b, err := os.ReadFile(pinsPath(root)); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func savePins(root string, pins []Pin) error {
	if err := os.MkdirAll(filepath.Dir(pinsPath(root)), 0o755); err != nil {
		return err
	}
	return fsutil.WriteJSON(pinsPath(root), pins, 0o644)
}

// PinDashboard pins a tile or a page to Home.
func (h *Hub) PinDashboard(p Pin) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	d, err := dashboard.Load(root, p.Dashboard)
	if err != nil {
		return err
	}
	pg := slices.IndexFunc(d.Pages, func(x dashboard.Page) bool { return x.ID == p.Page })
	if pg < 0 {
		return errors.New("the dashboard has no such page")
	}
	if p.Tile != "" && !slices.ContainsFunc(d.Pages[pg].Tiles, func(t dashboard.Tile) bool { return t.ID == p.Tile }) {
		return errors.New("the page has no such tile")
	}
	pinMu.Lock()
	defer pinMu.Unlock()
	pins := loadPins(root)
	if slices.Contains(pins, p) {
		return nil
	}
	if len(pins) >= maxPins {
		return errors.New("Home holds at most 24 pins; unpin one first")
	}
	return savePins(root, append(pins, p))
}

// UnpinDashboard takes a pin off Home.
func (h *Hub) UnpinDashboard(p Pin) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	pinMu.Lock()
	defer pinMu.Unlock()
	pins := loadPins(root)
	i := slices.Index(pins, p)
	if i < 0 {
		return nil
	}
	return savePins(root, slices.Delete(pins, i, i+1))
}

// unpinDashboard takes a deleted dashboard's pins off Home.
func (h *Hub) unpinDashboard(root, id string) {
	pinMu.Lock()
	defer pinMu.Unlock()
	pins := loadPins(root)
	keep := slices.DeleteFunc(slices.Clone(pins), func(p Pin) bool { return p.Dashboard == id })
	if len(keep) != len(pins) {
		_ = savePins(root, keep)
	}
}

// DashboardPins is what Home shows: each pin with its data now. A pin
// whose dashboard, page or tile is gone stays, marked Missing, so you can
// see why and unpin it.
func (h *Hub) DashboardPins() ([]PinView, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	pinMu.Lock()
	pins := loadPins(root)
	pinMu.Unlock()
	out := []PinView{}
	boards := map[string]*dashboard.Dashboard{}
	pages := map[string]dashboard.PageView{}
	fc := newFlowCache(h, root)
	for _, p := range pins {
		v := PinView{Pin: p, DashboardName: p.Dashboard}
		d, ok := boards[p.Dashboard]
		if !ok {
			d, _ = dashboard.Load(root, p.Dashboard)
			boards[p.Dashboard] = d
		}
		var pg *dashboard.Page
		if d != nil {
			v.DashboardName = d.Name
			if i := slices.IndexFunc(d.Pages, func(x dashboard.Page) bool { return x.ID == p.Page }); i >= 0 {
				pg = &d.Pages[i]
			}
		}
		if pg == nil {
			v.Missing = true
			out = append(out, v)
			continue
		}
		v.PageTitle = pg.Title
		key := p.Dashboard + "/" + p.Page
		pv, ok := pages[key]
		if !ok {
			pv = h.pageView(root, d, pg, fc, dashboard.Scope{})
			pages[key] = pv
		}
		if p.Tile == "" {
			v.Tiles, v.Summary = len(pv.Tiles), pageSummary(pv)
			for _, t := range pv.Tiles {
				if t.Alert != nil && !t.Alert.Acked && !t.Alert.Snoozed {
					v.Alerts++
				}
			}
		} else if i := slices.IndexFunc(pv.Tiles, func(t dashboard.TileView) bool { return t.ID == p.Tile }); i >= 0 {
			t := pv.Tiles[i]
			v.Tile = &t
		} else {
			v.Missing = true
		}
		out = append(out, v)
	}
	return out, nil
}
