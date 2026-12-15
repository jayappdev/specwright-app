package core

import (
	"testing"

	"workflowstudio/internal/workflow"
)

// Only New feature's steps track a feature's items: the other tracks reuse
// ids such as plan, implement and verify for their own work.
func TestTrackedOnlyInFeature(t *testing.T) {
	h, _ := newHub(t)
	for _, s := range []string{"plan", "tasks", "implement", "verify"} {
		if !h.isTracked(s) {
			t.Fatalf("New feature's %s tracks its items", s)
		}
	}
	if _, err := h.SwitchTrack(workflow.TrackChange); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"plan", "implement", "verify"} {
		if h.isTracked(s) {
			t.Fatalf("the Change track's %s has no feature items", s)
		}
		if n := h.phaseOpen(s); n != 0 {
			t.Fatalf("%s's approval waits for %d feature items", s, n)
		}
		if v, err := h.StepQueue(s); err != nil || v.Tracked {
			t.Fatalf("%s: %+v %v", s, v, err)
		}
	}
	if err := h.RunQueue("verify"); err == nil {
		t.Fatal("no open items to run on a track")
	}
}
