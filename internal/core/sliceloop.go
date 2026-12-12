package core

// Run all slices (Modernize, Migrate): Next slice and Verify slice run
// one after the other without a gate, slice after slice, until every slice
// in slices.md was done and checked. A slice whose check fails is set
// aside to revisit later (an upgrade's slices can fail in between, until
// a later slice lands) and the loop goes on; it stops when sliceFailStop
// slices fail in a row (the build is likely broken). Revisiting a slice
// (SetSliceAside) makes it the next one Next slice fixes, in or out of
// the loop. The loop also stops when a run fails, is cancelled,
// goes over budget or leaves open questions, and when it is turned off
// (the run under way finishes first).

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"codegen/internal/bus"
	"codegen/internal/workflow"
)

// sliceFailStop: this many slices failing their check in a row stop the
// loop.
const sliceFailStop = 3

// RunAllSlices turns Run all slices on and starts the next step of the
// loop: Next slice, or Verify slice when the slice is done but not
// checked.
func (h *Hub) RunAllSlices() (*workflow.Workflow, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	if h.activeRun() != nil {
		return nil, errors.New("a step is still running: run all slices once it ends")
	}
	// only slices set aside are left: this run solves them
	again := false
	if p, err := h.SliceProgress(); err == nil && p.Work == nil && len(p.Aside) > 0 {
		if _, err := h.SetSliceAside(0, false); err != nil {
			return nil, err
		}
		again = true
	}
	h.mu.Lock()
	t := workflow.TrackByID(workflow.TrackOf(h.wf.ID))
	if t == nil || t.SliceFrom == "" {
		h.mu.Unlock()
		return nil, errors.New("this workflow is not done in slices")
	}
	slice := h.wf.Index(t.SliceFrom)
	if slice < 0 || slice+1 >= len(h.wf.Steps) {
		h.mu.Unlock()
		return nil, errors.New("no Next slice step, or no check after it")
	}
	check := slice + 1 // Verify slice, or Compare old and new
	for j := 0; j < slice; j++ {
		if h.wf.Steps[j].Status != "done" {
			h.mu.Unlock()
			return nil, fmt.Errorf("%s is not approved yet: Run all slices starts after Plan slices", h.wf.Steps[j].Title)
		}
	}
	first := ""
	switch {
	case h.wf.Steps[slice].Status != "done":
		first = "slice"
	case h.wf.Steps[check].Status != "done":
		first = h.wf.Steps[check].ID
	}
	h.wf.SliceLoop = true
	h.sliceFails, h.sliceLast, h.sliceAgain = 0, 0, again
	err = workflow.Save(root, h.wf)
	h.mu.Unlock()
	if err != nil {
		return nil, err
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed"})
	if first == "" {
		err = h.nextSliceRun()
	} else {
		if first == "slice" {
			h.noteSliceRun()
		}
		_, err = h.RunStep(first)
	}
	if err != nil {
		h.stopSliceLoop("", err.Error())
		return nil, err
	}
	return h.Workflow()
}

// StopSliceLoop turns Run all slices off: the step under way finishes and
// stops at its gate, and nothing starts after it.
func (h *Hub) StopSliceLoop() (*workflow.Workflow, error) {
	if _, err := h.need(); err != nil {
		return nil, err
	}
	h.stopSliceLoop("", "")
	return h.Workflow()
}

// stopSliceLoop turns the loop off and says why (none when the person
// stopped it).
func (h *Hub) stopSliceLoop(step, why string) {
	h.mu.Lock()
	was := h.wf != nil && h.wf.SliceLoop
	if was {
		h.wf.SliceLoop = false
		_ = workflow.Save(h.root, h.wf)
	}
	h.mu.Unlock()
	if !was {
		return
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed"})
	if why != "" {
		h.Bus.Publish(bus.Event{Type: "sliceloop.stopped", Step: step, Summary: "Run all slices stopped: " + why})
		_ = h.desktopNotify("Run all slices stopped", why, "")
	}
}

// sliceLoopNext goes on with the loop after stepID's run ended; false when
// the loop is off or stepID is not in it (Autopilot goes on instead).
func (h *Hub) sliceLoopNext(stepID string) bool {
	h.mu.RLock()
	on := h.wf != nil && h.wf.SliceLoop
	var st workflow.Step
	if on {
		if i := h.wf.Index(stepID); i >= 0 {
			st = h.wf.Steps[i]
		}
	}
	h.mu.RUnlock()
	if !on || !slices.Contains(sliceLoop, st.Cmd) {
		return false
	}
	if st.Status != "done" {
		h.stopSliceLoop(stepID, st.Title+" did not finish (it failed, was stopped or went over budget). See its run, then Run all slices again.")
		return true
	}
	if h.autopilotHeld(stepID) { // open questions
		h.stopSliceLoop(stepID, st.Title+" has open questions: answer them, then Run all slices again.")
		return true
	}
	if st.Cmd == workflow.SliceCmd {
		h.mu.RLock()
		check := ""
		if i := h.wf.Index(stepID); i >= 0 && i+1 < len(h.wf.Steps) {
			check = h.wf.Steps[i+1].ID
		}
		h.mu.RUnlock()
		h.startWhenFree(check, func() error { _, err := h.RunStep(check); return err })
		return true
	}
	p, err := h.SliceProgress()
	if err != nil {
		h.stopSliceLoop(stepID, err.Error())
		return true
	}
	// the same slice again, not ticked, with no failed check (its check
	// looked at another slice): it is failed, not next
	h.mu.RLock()
	last := h.sliceLast
	h.mu.RUnlock()
	if p.Why == "next" && last != 0 && p.Work.N == last {
		if err := h.failUnfinished(p, last); err != nil {
			h.stopSliceLoop(stepID, err.Error())
			return true
		}
		if p, err = h.SliceProgress(); err != nil {
			h.stopSliceLoop(stepID, err.Error())
			return true
		}
	}
	// the slice just checked failed: set aside to revisit, and on
	h.mu.Lock()
	if p.Why == "fix" {
		h.sliceFails++
	} else {
		h.sliceFails = 0
	}
	fails := h.sliceFails
	h.mu.Unlock()
	if p.Why == "fix" {
		failed := *p.Work
		if p, err = h.SetSliceAside(failed.N, true); err != nil {
			h.stopSliceLoop(stepID, err.Error())
			return true
		}
		h.Bus.Publish(bus.Event{Type: "sliceloop.aside", Step: stepID,
			Summary: fmt.Sprintf("S%d %s failed its check (%s): set aside to revisit later.", failed.N, failed.Name, failed.Check)})
		if fails >= sliceFailStop {
			h.stopSliceLoop(stepID, fmt.Sprintf("%d slices in a row failed their check (the last S%d %s): the build may be broken. See %s, then revisit the slices set aside.", fails, failed.N, failed.Name, failed.Check))
			return true
		}
	}
	switch {
	case p.Work == nil && len(p.Aside) > 0 && !h.solvingAgain():
		// every slice done but those set aside: solve them now, at the end,
		// once each (a later slice may have fixed what broke them)
		var names []string
		for _, s := range p.Aside {
			names = append(names, fmt.Sprintf("S%d %s", s.N, s.Name))
		}
		h.mu.Lock()
		h.sliceAgain, h.sliceFails = true, 0
		h.mu.Unlock()
		if _, err := h.SetSliceAside(0, false); err != nil {
			h.stopSliceLoop(stepID, err.Error())
			return true
		}
		h.Bus.Publish(bus.Event{Type: "sliceloop.revisit", Step: stepID,
			Summary: fmt.Sprintf("Every other slice is done: now solving the %d set aside, once each: %s.", len(p.Aside), strings.Join(names, ", "))})
		h.startWhenFree("slice", h.nextSliceRun)
	case p.Work == nil:
		h.stopSliceLoop("", "")
		msg := fmt.Sprintf("All %d slices in %s/slices.md are done and verified.", len(p.Slices), p.Folder)
		if len(p.Aside) > 0 {
			var names []string
			for _, s := range p.Aside {
				names = append(names, fmt.Sprintf("S%d %s", s.N, s.Name))
			}
			msg = fmt.Sprintf("Every slice in %s/slices.md is done; %d of %d failed their check and are set aside to revisit: %s.", p.Folder, len(p.Aside), len(p.Slices), strings.Join(names, ", "))
			if h.solvingAgain() {
				msg = fmt.Sprintf("Every slice in %s/slices.md is done; %d of %d still fail after one more try at the end, set aside to revisit: %s.", p.Folder, len(p.Aside), len(p.Slices), strings.Join(names, ", "))
			}
		}
		h.Bus.Publish(bus.Event{Type: "sliceloop.done", Step: stepID, Summary: msg})
		_ = h.desktopNotify("Run all slices finished", msg, "")
	case p.Why == "finish":
		h.stopSliceLoop(stepID, fmt.Sprintf("%s wrote no verdict for S%d.", st.Title, p.Work.N))
	default:
		h.startWhenFree("slice", h.nextSliceRun)
	}
	return true
}

// solvingAgain: the loop is solving the slices set aside, at the end.
func (h *Hub) solvingAgain() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.sliceAgain
}

// nextSliceRun puts Next slice and Verify slice back to pending and starts
// Next slice.
func (h *Hub) nextSliceRun() error {
	if err := h.NextSlice(); err != nil {
		return err
	}
	h.noteSliceRun()
	_, err := h.RunStep("slice")
	return err
}

// noteSliceRun remembers the slice this Next slice works on, for the
// guard in sliceLoopNext.
func (h *Hub) noteSliceRun() {
	n := 0
	if p, err := h.SliceProgress(); err == nil && p.Work != nil {
		n = p.Work.N
	}
	h.mu.Lock()
	h.sliceLast = n
	h.mu.Unlock()
}

// failUnfinished records slice n as failed when Next slice left it
// unticked and its check gave it no verdict (it checked another slice):
// its check file says NOT VERIFIED, and why.
func (h *Hub) failUnfinished(p SliceProgress, n int) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	h.mu.RLock()
	dir := filepath.Join(root, filepath.FromSlash(h.profile.SpecProject), filepath.FromSlash(p.Folder))
	h.mu.RUnlock()
	path := filepath.Join(dir, fmt.Sprintf("verify-S%d.md", n))
	if _, err := os.Stat(path); err == nil {
		return markAside(path, false) // a verdict of its own: read again
	}
	return os.WriteFile(path, []byte(fmt.Sprintf("Next slice did not finish S%d: it is not ticked in slices.md, and the check gave it no verdict. See slices-log.md for what failed.\n\nNOT VERIFIED\n", n)), 0o644)
}

// startWhenFree runs start once the run that just ended has let go (the
// runner may hold it for a moment); any other error stops the loop.
func (h *Hub) startWhenFree(step string, start func() error) {
	for try := 0; try < 40; try++ {
		err := start()
		if err == nil {
			return
		}
		if !strings.Contains(err.Error(), "still running") {
			h.stopSliceLoop(step, err.Error())
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	h.stopSliceLoop(step, "the last step did not let go in time")
}
