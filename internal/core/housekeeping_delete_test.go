package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/store"
)

// Archived things are deleted for good a few days after they were archived,
// to release the space; anything newer, or still running, stays.
func TestDeleteWhatWasArchivedLongAgo(t *testing.T) {
	h, ws := newHub(t)
	now := time.Now()
	old, fresh := now.Add(-10*24*time.Hour), now.Add(-time.Hour)
	for _, r := range []store.Run{
		{ID: "gone", Workspace: ws, Step: "specify", Kind: "workflow", State: "done", Started: old, Ended: old, Archived: true, ArchivedAt: old},
		{ID: "recent", Workspace: ws, Step: "specify", Kind: "workflow", State: "done", Started: old, Ended: old, Archived: true, ArchivedAt: fresh},
		{ID: "unstamped", Workspace: ws, Step: "specify", Kind: "workflow", State: "done", Started: old, Ended: old, Archived: true},
		{ID: "kept", Workspace: ws, Step: "specify", Kind: "workflow", State: "done", Started: old, Ended: old},
	} {
		if err := h.Store.SaveRun(r); err != nil {
			t.Fatal(err)
		}
	}
	// SaveRun keeps an existing archive time; set the old one as the record has it
	_ = h.Store.SaveRun(store.Run{ID: "gone", Workspace: ws, State: "done", Started: old, Archived: true, ArchivedAt: old})
	res := filepath.Join(ws, filepath.FromSlash(ResultsDir), old.Format("2006-01-02"))
	for _, id := range []string{"gone", "kept"} {
		_ = os.MkdirAll(filepath.Join(res, id), 0o755)
		_ = os.WriteFile(filepath.Join(res, id, "out.txt"), []byte(strings.Repeat("x", 1000)), 0o644)
	}
	arch := filepath.Join(ws, filepath.FromSlash(ArchiveDir))
	oldArch := filepath.Join(arch, old.Format("20060102-150405"), "tools", "big", "node_modules")
	newArch := filepath.Join(arch, fresh.Format("20060102-150405")+"-1", "tools", "small")
	for _, d := range []string{oldArch, newArch} {
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "f"), []byte(strings.Repeat("y", 5000)), 0o644)
	}
	before := h.WorkAreaSpace()
	if before.Total <= 0 || before.Data.Bytes <= 0 || len(before.Project) == 0 {
		t.Fatalf("%+v", before)
	}

	if _, err := h.SaveHousekeeping(HousekeepingSettings{DeleteArchivedDays: 7, ArchiveFolderDays: 7}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Store.GetRun("gone"); err == nil {
		t.Fatal("a run archived 10 days ago was kept")
	}
	if _, err := os.Stat(filepath.Join(res, "gone")); err == nil {
		t.Fatal("its results folder was kept")
	}
	for _, id := range []string{"recent", "unstamped", "kept"} {
		if _, err := h.Store.GetRun(id); err != nil {
			t.Fatalf("%s was deleted", id)
		}
	}
	if r, _ := h.Store.GetRun("unstamped"); r.ArchivedAt.IsZero() {
		t.Fatal("a run archived before the time was kept starts counting now")
	}
	if _, err := os.Stat(filepath.Join(res, "kept")); err != nil {
		t.Fatal("a run that is not archived lost its results")
	}
	if _, err := os.Stat(filepath.Dir(filepath.Dir(filepath.Dir(oldArch)))); err == nil {
		t.Fatal("the old archive folder was kept")
	}
	if _, err := os.Stat(newArch); err != nil {
		t.Fatal("a recent archive folder was deleted")
	}
	s := h.Housekeeping()
	if s.LastDeleted != 2 || s.LastFreed < 6000 {
		t.Fatalf("%+v", s)
	}
	// a second pass finds nothing more to delete
	if s := h.CleanUpNow(); s.LastDeleted != 0 {
		t.Fatalf("%+v", s)
	}
}
