package core

import (
	"testing"
	"time"

	"workflowstudio/internal/store"
)

// Activity › History lists the runs of every folder: opening another
// folder does not hide the runs made in the others.
func TestHistoryListsEveryFoldersRuns(t *testing.T) {
	h, ws := newHub(t)
	other := t.TempDir()
	now := time.Now()
	_ = h.Store.SaveRun(store.Run{ID: "here", Workspace: ws, State: "done", Started: now.Add(-time.Minute)})
	_ = h.Store.SaveRun(store.Run{ID: "there", Workspace: other, State: "done", Started: now})
	all, err := h.AllRuns(0)
	if err != nil || len(all) != 2 || all[0].ID != "there" || all[1].ID != "here" {
		t.Fatalf("%v %+v", err, all)
	}
	if here, _ := h.Runs(0); len(here) != 1 || here[0].ID != "here" {
		t.Fatalf("the open folder's runs: %+v", here)
	}
}
