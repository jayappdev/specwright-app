package core

import (
	"os"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/store"
)

// A run that shows running but that nothing runs (the app crashed during
// it) is ended when the history is listed, with a run.end so its views stop
// showing it running; one that just started is left alone.
func TestStuckRunsEnded(t *testing.T) {
	h, _ := newHub(t)
	old := store.Run{ID: "stuck-1", Workspace: h.root, Step: PlaygroundStep, State: "running", Started: time.Now().Add(-time.Hour), Owner: os.Getpid()}
	young := store.Run{ID: "young-1", Workspace: h.root, Step: PlaygroundStep, State: "running", Started: time.Now(), Owner: os.Getpid()}
	for _, r := range []store.Run{old, young} {
		if err := h.Store.SaveRun(r); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.Runs(0); err != nil {
		t.Fatal(err)
	}
	r, _ := h.Store.GetRun("stuck-1")
	if r.State != "interrupted" || !strings.Contains(r.Reason, "stopped without finishing") {
		t.Fatalf("%+v", r)
	}
	evs, _ := h.Store.Events("stuck-1")
	if len(evs) != 1 || evs[0].Type != "run.end" || evs[0].Data["state"] != "interrupted" {
		t.Fatalf("%+v", evs)
	}
	if r, _ := h.Store.GetRun("young-1"); r.State != "running" {
		t.Fatalf("a run that is starting: %+v", r)
	}
	// Stop on it ends it at once ("run … is not live" before)
	if err := h.CancelRun("young-1"); err != nil {
		t.Fatal(err)
	}
	if r, _ := h.Store.GetRun("young-1"); r.State != "interrupted" || !strings.HasPrefix(r.Reason, "stopped") {
		t.Fatalf("%+v", r)
	}
	if err := h.StopFlowRun("stuck-1"); err != nil { // ended already: nothing to do
		t.Fatal(err)
	}
	if evs, _ := h.Store.Events("stuck-1"); len(evs) != 1 {
		t.Fatalf("one run.end: %+v", evs)
	}
}

// A run another live Workflow Studio window runs is not ended here.
func TestRunOfAnotherWindowKept(t *testing.T) {
	h, _ := newHub(t)
	r := store.Run{ID: "other-1", Step: PlaygroundStep, State: "running", Started: time.Now().Add(-time.Hour), Owner: os.Getpid()}
	if err := h.Store.SaveRun(r); err != nil {
		t.Fatal(err)
	}
	// as another window: our own process stands in for it
	if !store.Orphaned(r, func(string) bool { return false }, 0) {
		t.Fatal("this process, not live: orphaned")
	}
	r.Owner = os.Getppid() // the go tool: alive, but not Workflow Studio
	if !store.Orphaned(r, func(string) bool { return true }, 0) {
		t.Fatal("a live process that is not Workflow Studio (a reused id): orphaned")
	}
	r.Owner = 999999 // no such process
	if !store.Orphaned(r, func(string) bool { return true }, 0) {
		t.Fatal("a gone process: orphaned")
	}
}
