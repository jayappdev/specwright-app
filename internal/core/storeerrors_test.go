package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/workflow"
)

// A workflow that cannot be saved where no caller gets the error is told to
// the UI, not dropped.
func TestSaveWorkflowNoted(t *testing.T) {
	h, _ := newHub(t)
	ch, stop := h.Bus.Subscribe(4, func(e bus.Event) bool { return e.Type == "store.error" })
	defer stop()
	notDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.saveWorkflowNoted(notDir, workflow.NewTrack(workflow.TrackChange))
	select {
	case e := <-ch:
		if !strings.Contains(e.Summary, "progress could not be saved") {
			t.Fatal(e.Summary)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no store.error")
	}
}
