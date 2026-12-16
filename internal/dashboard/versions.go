package dashboard

// Versions: every save keeps the design as it was saved, with a line
// saying what changed ("Chart: bar → line", "New page Building"). The
// last maxVersions are kept. Restoring one saves it again, as a new
// version, so nothing is lost.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/fsutil"
)

// Version is one saved design of a dashboard.
type Version struct {
	ID     string    `json:"id"` // its time, as 20061231-150405.000
	At     time.Time `json:"at"`
	Change string    `json:"change"`
	Author string    `json:"author,omitempty"`
}

type versionFile struct {
	Version
	Dashboard Dashboard `json:"dashboard"`
}

const maxVersions = 20

var versionIDRE = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}\.[0-9]{3}$`)

func versionsDir(root, id string) string {
	return apphome.ProjectDir(root, "dashboards", "versions", id)
}

// KeepVersion records d as saved, with what changed since before (nil:
// it is new).
func KeepVersion(root string, before, d *Dashboard, author, change string, now time.Time) error {
	if change == "" {
		change = Changes(before, d)
	}
	dir := versionsDir(root, d.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// two saves in one millisecond: the later one takes the next free id
	var id string
	for t := now; ; t = t.Add(time.Millisecond) {
		id = t.UTC().Format("20060102-150405.000")
		if _, err := os.Stat(filepath.Join(dir, id+".json")); os.IsNotExist(err) {
			break
		}
	}
	v := versionFile{Version: Version{ID: id, At: now, Change: change, Author: author}, Dashboard: *d}
	if err := fsutil.WriteJSON(filepath.Join(dir, v.ID+".json"), v, 0o644); err != nil {
		return err
	}
	// keep the newest maxVersions
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for len(names) > maxVersions {
		_ = os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
	return nil
}

// Versions lists a dashboard's kept versions, newest first.
func Versions(root, id string) []Version {
	if !dashboardIDRE.MatchString(id) {
		return nil
	}
	ents, _ := os.ReadDir(versionsDir(root, id))
	out := []Version{}
	for _, e := range ents {
		if v, err := readVersion(root, id, strings.TrimSuffix(e.Name(), ".json")); err == nil {
			out = append(out, v.Version)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out
}

// VersionDesign reads one kept version's design.
func VersionDesign(root, id, version string) (*Dashboard, error) {
	v, err := readVersion(root, id, version)
	if err != nil {
		return nil, err
	}
	d := v.Dashboard
	d.ID = id
	return &d, nil
}

func readVersion(root, id, version string) (versionFile, error) {
	var v versionFile
	if !dashboardIDRE.MatchString(id) || !versionIDRE.MatchString(version) {
		return v, fmt.Errorf("no version %q", version)
	}
	b, err := os.ReadFile(filepath.Join(versionsDir(root, id), version+".json"))
	if err != nil {
		return v, fmt.Errorf("no version %q", version)
	}
	return v, json.Unmarshal(b, &v)
}

// Changes says in a line what changed between two designs.
func Changes(a, b *Dashboard) string {
	if a == nil {
		return "Made the dashboard."
	}
	var out []string
	add := func(f string, args ...any) { out = append(out, fmt.Sprintf(f, args...)) }
	if a.Name != b.Name {
		add("Renamed to %s", b.Name)
	}
	pages := func(d *Dashboard) map[string]Page {
		m := map[string]Page{}
		for _, p := range d.Pages {
			m[p.ID] = p
		}
		return m
	}
	pa, pb := pages(a), pages(b)
	for _, p := range b.Pages {
		old, ok := pa[p.ID]
		switch {
		case !ok:
			add("New page %s", p.Title)
		case old.Title != p.Title:
			add("Page %s renamed to %s", old.Title, p.Title)
		}
	}
	for _, p := range a.Pages {
		if _, ok := pb[p.ID]; !ok {
			add("Removed the page %s", p.Title)
		}
	}
	tiles := func(d *Dashboard) map[string]Tile {
		m := map[string]Tile{}
		for _, p := range d.Pages {
			for _, t := range p.Tiles {
				m[t.ID] = t
			}
		}
		return m
	}
	ta, tb := tiles(a), tiles(b)
	name := func(t Tile) string { return textOr(t.Title, t.Type+" tile") }
	var changed []string
	for _, p := range b.Pages {
		for _, t := range p.Tiles {
			old, ok := ta[t.ID]
			switch {
			case !ok:
				add("New %s tile %s", t.Type, strings.TrimSpace(t.Title))
			case old.Type != t.Type:
				add("%s: %s → %s", name(t), old.Type, t.Type)
			case old.Chart != t.Chart:
				add("%s: %s → %s", textOr(t.Title, "Chart"), textOr(old.Chart, "bar"), textOr(t.Chart, "bar"))
			case old.Title != t.Title:
				add("Tile %s renamed to %s", name(old), name(t))
			default:
				x, _ := json.Marshal(old)
				y, _ := json.Marshal(t)
				if string(x) != string(y) {
					changed = append(changed, name(t))
				}
			}
		}
	}
	for _, p := range a.Pages {
		for _, t := range p.Tiles {
			if _, ok := tb[t.ID]; !ok {
				add("Removed the tile %s", name(t))
			}
		}
	}
	if len(changed) > 0 {
		add("Changed %s", strings.Join(changed, ", "))
	}
	count := func(what string, x, y int) {
		switch {
		case y > x:
			add("%s added", what)
		case y < x:
			add("%s removed", what)
		}
	}
	count("Filters", len(a.Filters), len(b.Filters))
	count("Alerts", len(a.Alerts), len(b.Alerts))
	if a.Style != b.Style {
		add("Style: %s → %s", textOr(a.Style, "the app's theme"), textOr(b.Style, "the app's theme"))
	}
	if len(out) == 0 {
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		if string(x) == string(y) {
			return "Saved with no changes."
		}
		return "Changed the dashboard's settings."
	}
	if len(out) > 4 {
		out = append(out[:4], fmt.Sprintf("%d more changes", len(out)-4))
	}
	return strings.Join(slices.Clip(out), "; ") + "."
}

// RemoveExtras deletes a dashboard's notes and versions (with the
// dashboard).
func RemoveExtras(root, id string) {
	if !dashboardIDRE.MatchString(id) {
		return
	}
	_ = os.Remove(notesPath(root, id))
	_ = os.RemoveAll(versionsDir(root, id))
	_ = os.RemoveAll(runsDir(root, id))
}
