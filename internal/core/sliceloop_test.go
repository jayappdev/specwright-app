package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codegen/internal/workflow"
)

// startSliced opens Modernize with every step before Next slice approved
// and slices.md written.
func startSliced(t *testing.T, slicesMD string) (*Hub, string) {
	t.Helper()
	h, ws := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackModernize); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(ws, "changes", "001-java25")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "slices.md"), []byte(slicesMD), 0o644)
	h.mu.Lock()
	for i := range h.wf.Steps {
		if h.wf.Steps[i].ID == "slice" {
			break
		}
		h.wf.Steps[i].Status = "done"
	}
	h.mu.Unlock()
	return h, dir
}

// Run all slices runs Next slice and Verify slice slice after slice, fixes
// a slice whose check failed, and stops when every slice passed.
func TestRunAllSlices(t *testing.T) {
	h, dir := startSliced(t, "## C1 Build\n- [ ] S1 Plugins: a\n- [ ] S2 Java 25: b [mock:failcheck]\n\n## C2 Spring\n- [ ] S3 Boot 3: c\n")
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	if wf, err := h.RunAllSlices(); err != nil || !wf.SliceLoop {
		t.Fatal(err)
	}
	to := time.After(60 * time.Second)
	for done := false; !done; {
		select {
		case e := <-ch:
			switch e.Type {
			case "gate.wait":
				t.Fatal("stopped for approval at", e.Step)
			case "sliceloop.stopped":
				t.Fatal(e.Summary)
			case "sliceloop.done":
				done = true
			}
		case <-to:
			t.Fatal("the loop did not finish")
		}
	}
	p, _ := h.SliceProgress()
	if p.Passed != 3 || p.Left != 0 || p.Work != nil {
		t.Fatalf("%+v", p)
	}
	log, _ := os.ReadFile(filepath.Join(dir, "slices-log.md"))
	if got := strings.Fields(string(log)); strings.Join(got, " ") != "S1 S2 S2 S3" {
		t.Fatal("S2 fixed once, after its failed check:", got)
	}
	if wf, _ := h.Workflow(); wf.SliceLoop {
		t.Fatal("off once done")
	}
}

// A slice that keeps failing its check stops the loop after the fixes.
func TestRunAllSlicesStopsOnAStubbornSlice(t *testing.T) {
	h, _ := startSliced(t, "## C1 Build\n- [ ] S1 Plugins: a [mock:failcheck]\n")
	h.mu.Lock()
	h.sliceFixes = nil
	h.mu.Unlock()
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	if _, err := h.RunAllSlices(); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	h.sliceFixes = map[int]int{1: sliceFixTries} // its fixes used up: the next failure stops it
	h.mu.Unlock()
	to := time.After(60 * time.Second)
	for {
		select {
		case e := <-ch:
			if e.Type == "sliceloop.stopped" {
				if !strings.Contains(e.Summary, "S1 Plugins still fails its check") {
					t.Fatal(e.Summary)
				}
				if wf, _ := h.Workflow(); wf.SliceLoop {
					t.Fatal("off once stopped")
				}
				return
			}
			if e.Type == "sliceloop.done" {
				t.Fatal("a failing slice is not done")
			}
		case <-to:
			t.Fatal("the loop did not stop")
		}
	}
}

// Run all slices starts only after Plan slices is approved.
func TestRunAllSlicesNeedsThePlan(t *testing.T) {
	h, _ := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackModernize); err != nil {
		t.Fatal(err)
	}
	if _, err := h.RunAllSlices(); err == nil || !strings.Contains(err.Error(), "not approved yet") {
		t.Fatal(err)
	}
}
