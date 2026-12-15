package core

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/store"
)

// Housekeeping: runs can be archived (hidden from the Playground and
// History lists, restorable) and grouped; the Playground's and History's
// runs can be archived automatically some days after they ended. Tools can
// be tagged. These are the user's settings, kept in the app's data folder.

// HousekeepingSettings says after how many days finished runs are archived
// automatically (0: never). Playground: prompts from the Prompt playground;
// History: workflow steps and flow runs.
type HousekeepingSettings struct {
	PlaygroundDays int `json:"playgroundDays"`
	HistoryDays    int `json:"historyDays"`
	// ResultsDays: the open project's run results folders
	// (.codegen/runs/<date>/) are deleted this many days after their day
	// (0: never). The runs stay in History; only their saved files go.
	ResultsDays int `json:"resultsDays"`
	// DeleteArchivedDays: archived runs are deleted for good this many days
	// after they were archived, with their results folders (0: never). The
	// usage ledger keeps what they cost.
	DeleteArchivedDays int `json:"deleteArchivedDays"`
	// ArchiveFolderDays: the open project's archived tools
	// (.codegen/archive/<date-time>/, with their installed packages) are
	// deleted this many days after they were archived (0: never).
	ArchiveFolderDays int       `json:"archiveFolderDays"`
	LastRun           time.Time `json:"lastRun,omitzero"`
	LastArchived      int       `json:"lastArchived,omitempty"`
	LastPruned        int       `json:"lastPruned,omitempty"`  // results folders deleted at LastRun
	LastDeleted       int       `json:"lastDeleted,omitempty"` // archived runs and archive folders deleted at LastRun
	LastFreed         int64     `json:"lastFreed,omitempty"`   // bytes those deletions released
}

func (h *Hub) housekeepingPath() string { return filepath.Join(h.Store.Dir(), "housekeeping.json") }

// Housekeeping returns the auto-archive settings.
func (h *Hub) Housekeeping() HousekeepingSettings {
	var s HousekeepingSettings
	if b, err := os.ReadFile(h.housekeepingPath()); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

// SaveHousekeeping stores the auto-archive settings and applies them now.
func (h *Hub) SaveHousekeeping(s HousekeepingSettings) (HousekeepingSettings, error) {
	for _, d := range []int{s.PlaygroundDays, s.HistoryDays, s.ResultsDays, s.DeleteArchivedDays, s.ArchiveFolderDays} {
		if d < 0 || d > 3650 {
			return s, errors.New("days must be between 0 (never) and 3650")
		}
	}
	if err := h.writeHousekeeping(s); err != nil {
		return s, err
	}
	h.AutoArchive()
	return h.Housekeeping(), nil
}

func (h *Hub) writeHousekeeping(s HousekeepingSettings) error {
	b, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(h.housekeepingPath(), b, 0o600)
}

// runArea is where a run is listed: playground or history.
func runArea(r store.Run) string {
	if r.Kind == "playground" || r.Step == PlaygroundStep || r.Workflow == "playground" {
		return "playground"
	}
	return "history"
}

// AutoArchive archives finished runs older than the settings allow (in
// every workspace), then deletes what was archived long enough ago. It
// returns how many runs it archived.
func (h *Hub) AutoArchive() int {
	s := h.Housekeeping()
	if s.PlaygroundDays == 0 && s.HistoryDays == 0 && s.ResultsDays == 0 && s.DeleteArchivedDays == 0 && s.ArchiveFolderDays == 0 {
		return 0
	}
	now, n := time.Now(), 0
	s.LastPruned = h.pruneResults(h.Root(), s.ResultsDays, now)
	runs, err := h.Store.Runs("", 0)
	if err != nil {
		runs = nil
	}
	for _, r := range runs {
		if r.Archived || unfinished(r.State) {
			continue
		}
		days := s.HistoryDays
		if runArea(r) == "playground" {
			days = s.PlaygroundDays
		}
		if days <= 0 {
			continue
		}
		at := r.Ended
		if at.IsZero() {
			at = r.Started
		}
		if now.Sub(at) >= time.Duration(days)*24*time.Hour {
			yes := true
			if h.Store.SetRunMeta(r.ID, &yes, nil) == nil {
				n++
			}
		}
	}
	s.LastDeleted, s.LastFreed = 0, 0
	d, freed := h.deleteArchivedRuns(h.Root(), s.DeleteArchivedDays, now)
	s.LastDeleted, s.LastFreed = s.LastDeleted+d, s.LastFreed+freed
	d, freed = pruneArchiveFolders(h.Root(), s.ArchiveFolderDays, now)
	s.LastDeleted, s.LastFreed = s.LastDeleted+d, s.LastFreed+freed
	s.LastRun, s.LastArchived = now.UTC(), n
	_ = h.writeHousekeeping(s)
	return n
}

// deleteArchivedRuns deletes, for good, the runs archived more than days
// ago (0: none), with their results folders in the project at root. A run
// archived before the time was recorded starts counting now.
func (h *Hub) deleteArchivedRuns(root string, days int, now time.Time) (int, int64) {
	if days <= 0 {
		return 0, 0
	}
	runs, err := h.Store.Runs("", 0)
	if err != nil {
		return 0, 0
	}
	n, freed := 0, int64(0)
	for _, r := range runs {
		if !r.Archived || unfinished(r.State) {
			continue
		}
		if r.ArchivedAt.IsZero() {
			yes := true
			_ = h.Store.SetRunMeta(r.ID, &yes, nil) // stamps when
			continue
		}
		if now.Sub(r.ArchivedAt) < time.Duration(days)*24*time.Hour {
			continue
		}
		if a := h.activeRun(); a != nil && a.Session != nil && a.Session.ID == r.ID {
			continue
		}
		var dirs []string
		if root != "" {
			dirs, _ = filepath.Glob(filepath.Join(root, filepath.FromSlash(ResultsDir), "*", safeRunDir(r.ID)))
		}
		if h.Store.DeleteRun(r.ID) != nil {
			continue
		}
		n++
		for _, d := range dirs {
			sz := dirSize(d)
			if os.RemoveAll(d) == nil {
				freed += sz
			}
		}
	}
	return n, freed
}

// safeRunDir is a run id as a folder name (never a path).
func safeRunDir(id string) string {
	if id == "" || strings.ContainsAny(id, `/\*?[`) || id == "." || id == ".." {
		return "-"
	}
	return id
}

// pruneArchiveFolders deletes the project's archive folders
// (.codegen/archive/<YYYYMMDD-HHMMSS>[-n]) made more than days ago (0:
// none). It returns how many went and the bytes they took.
func pruneArchiveFolders(root string, days int, now time.Time) (int, int64) {
	if root == "" || days <= 0 {
		return 0, 0
	}
	base := filepath.Join(root, filepath.FromSlash(ArchiveDir))
	ents, err := os.ReadDir(base)
	if err != nil {
		return 0, 0
	}
	cut := now.AddDate(0, 0, -days)
	n, freed := 0, int64(0)
	for _, e := range ents {
		name := e.Name()
		if !e.IsDir() || len(name) < 15 {
			continue
		}
		at, err := time.ParseInLocation("20060102-150405", name[:15], time.Local)
		if err != nil || !at.Before(cut) {
			continue
		}
		dir := filepath.Join(base, name)
		sz := dirSize(dir)
		if os.RemoveAll(dir) == nil {
			n++
			freed += sz
		}
	}
	return n, freed
}

// dirSize is the bytes of the files under dir (links not followed).
func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

// SpaceUse is how much one folder takes.
type SpaceUse struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

// WorkAreaSpace: what Workflow Studio's folders take on disk, the open
// project's .codegen folder by folder, and Workflow Studio's own data folder.
type WorkAreaSpace struct {
	Project []SpaceUse `json:"project"`
	Data    SpaceUse   `json:"data"`
	Total   int64      `json:"total"`
}

// WorkAreaSpace measures the work area, largest folders first.
func (h *Hub) WorkAreaSpace() WorkAreaSpace {
	var out WorkAreaSpace
	if root := h.Root(); root != "" {
		cg := apphome.ProjectDir(root)
		if real, err := filepath.EvalSymlinks(cg); err == nil { // kept on this computer
			cg = real
		}
		ents, _ := os.ReadDir(cg)
		var files int64
		for _, e := range ents {
			p := filepath.Join(cg, e.Name())
			if e.IsDir() {
				out.Project = append(out.Project, SpaceUse{Name: apphome.ProjectDirName + "/" + e.Name(), Path: p, Bytes: dirSize(p)})
			} else if fi, err := e.Info(); err == nil && e.Type().IsRegular() {
				files += fi.Size()
			}
		}
		if files > 0 {
			out.Project = append(out.Project, SpaceUse{Name: apphome.ProjectDirName + " (files)", Path: cg, Bytes: files})
		}
		sort.SliceStable(out.Project, func(i, j int) bool { return out.Project[i].Bytes > out.Project[j].Bytes })
		for _, u := range out.Project {
			out.Total += u.Bytes
		}
	}
	dir := h.Store.Dir()
	out.Data = SpaceUse{Name: "Workflow Studio data", Path: dir, Bytes: dirSize(dir)}
	out.Total += out.Data.Bytes
	return out
}

// CleanUpNow applies the housekeeping settings now and reports them, with
// what the last pass deleted.
func (h *Hub) CleanUpNow() HousekeepingSettings {
	h.AutoArchive()
	return h.Housekeeping()
}

// pruneResults deletes a project's run results folders for days more than
// days ago (0: none), except a day with a run that has not finished. It
// returns how many run folders went.
func (h *Hub) pruneResults(root string, days int, now time.Time) int {
	if root == "" || days <= 0 {
		return 0
	}
	base := filepath.Join(root, filepath.FromSlash(ResultsDir))
	dates, err := os.ReadDir(base)
	if err != nil {
		return 0
	}
	cut := now.AddDate(0, 0, -days)
	n := 0
	for _, d := range dates {
		day, err := time.ParseInLocation("2006-01-02", d.Name(), time.Local)
		if err != nil || !d.IsDir() || !day.AddDate(0, 0, 1).Before(cut) {
			continue
		}
		dir := filepath.Join(base, d.Name())
		ids, _ := os.ReadDir(dir)
		live := false
		for _, id := range ids {
			if r, err := h.Store.GetRun(id.Name()); err == nil && unfinished(r.State) {
				live = true
				break
			}
		}
		if live {
			continue
		}
		if os.RemoveAll(dir) == nil {
			n += len(ids)
		}
	}
	return n
}

func unfinished(state string) bool {
	return state == "running" || state == "paused" || state == "review" || state == "scheduled"
}

// autoArchiveLoop applies the settings at start and every six hours.
func (h *Hub) autoArchiveLoop() {
	if h.housekeeper() { // one window archives for all (windows.go)
		h.AutoArchive()
	}
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-t.C:
			if h.housekeeper() {
				h.AutoArchive()
			}
		}
	}
}

// ArchiveRuns archives (or, with archived false, restores) runs.
func (h *Hub) ArchiveRuns(ids []string, archived bool) (int, error) {
	n := 0
	for _, id := range ids {
		if a := h.activeRun(); a != nil && a.Session != nil && a.Session.ID == id && archived {
			continue // a live run stays
		}
		if err := h.Store.SetRunMeta(id, &archived, nil); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// GroupRuns puts runs in a group ("" takes them out of their group).
func (h *Hub) GroupRuns(ids []string, group string) error {
	group = strings.TrimSpace(group)
	if len(group) > 80 {
		return errors.New("a group name is at most 80 characters")
	}
	for _, id := range ids {
		if err := h.Store.SetRunMeta(id, nil, &group); err != nil {
			return err
		}
	}
	return nil
}

// RunGroups lists the groups the runs of every folder use, by name (History lists them all).
func (h *Hub) RunGroups() []string {
	runs, _ := h.AllRuns(0)
	var out []string
	for _, r := range runs {
		if r.Group != "" && !slices.Contains(out, r.Group) {
			out = append(out, r.Group)
		}
	}
	sort.Strings(out)
	return out
}

// --- tool tags ------------------------------------------------------------------------

func (h *Hub) toolTagsPath() string { return filepath.Join(h.Store.Dir(), "tool-tags.json") }

// ToolTags returns every tool's tags (tool name → tags), for tools of any
// kind: built-in, managed, global, project and Copilot extension tools.
func (h *Hub) ToolTags() map[string][]string {
	out := map[string][]string{}
	if b, err := os.ReadFile(h.toolTagsPath()); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

// SetToolTags replaces one tool's tags and returns them all.
func (h *Hub) SetToolTags(tool string, tags []string) (map[string][]string, error) {
	tool = strings.TrimSpace(tool)
	if tool == "" {
		return nil, errors.New("which tool?")
	}
	all := h.ToolTags()
	var clean []string
	for _, t := range tags {
		t = strings.ToLower(strings.Join(strings.Fields(t), "-"))
		if t != "" && len(t) <= 40 && !slices.Contains(clean, t) {
			clean = append(clean, t)
		}
	}
	if len(clean) > 20 {
		return nil, errors.New("at most 20 tags per tool")
	}
	if len(clean) == 0 {
		delete(all, tool)
	} else {
		all[tool] = clean
	}
	b, _ := json.MarshalIndent(all, "", "  ")
	if err := os.WriteFile(h.toolTagsPath(), b, 0o600); err != nil {
		return nil, err
	}
	return all, nil
}
