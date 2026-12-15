package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"workflowstudio/internal/store"
)

// Results folders older than the setting go, unless a run in them is still
// going; newer ones and History stay.
func TestPruneResults(t *testing.T) {
	h, ws := newHub(t)
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.Local)
	mk := func(day, id string) {
		if err := os.MkdirAll(filepath.Join(ws, ResultsDir, day, id), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mk("2026-10-01", "old-a")
	mk("2026-10-01", "old-b")
	mk("2026-10-02", "old-live")
	mk("2026-12-10", "new")
	mk("notes", "x") // not a day: kept
	if err := h.Store.SaveRun(store.Run{ID: "old-live", Workspace: ws, State: "running", Started: now.AddDate(0, -2, 0)}); err != nil {
		t.Fatal(err)
	}
	if n := h.pruneResults(ws, 0, now); n != 0 {
		t.Fatal("0 days deleted", n)
	}
	if n := h.pruneResults(ws, 30, now); n != 2 {
		t.Fatal(n)
	}
	for day, want := range map[string]bool{"2026-10-01": false, "2026-10-02": true, "2026-12-10": true, "notes": true} {
		if _, err := os.Stat(filepath.Join(ws, ResultsDir, day)); (err == nil) != want {
			t.Fatalf("%s: kept=%v", day, err == nil)
		}
	}
	if _, err := h.SaveHousekeeping(HousekeepingSettings{ResultsDays: -1}); err == nil {
		t.Fatal("negative days accepted")
	}
}
