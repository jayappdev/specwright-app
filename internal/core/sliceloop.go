package core

// Run all slices (Modernize, Migrate): Next slice and Verify slice run
// one after the other without a gate, slice after slice, until every slice
// in slices.md passed its check. A slice whose check fails is fixed by the
// next Next slice (sliceToWork), at most sliceFixTries times; then the
// loop stops for a person. It also stops when a run fails, is cancelled,
// goes over budget or leaves open questions, and when it is turned off
// (the run under way finishes first).

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"codegen/internal/bus"
	"codegen/internal/workflow"
)

// sliceFixTries: how many times the loop fixes one slice before it stops.
const sliceFixTries = 2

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
	h.sliceFixes = map[int]int{}
	err = workflow.Save(root, h.wf)
	h.mu.Unlock()
	if err != nil {
		return nil, err
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed"})
	if first == "" {
		err = h.nextSliceRun()
	} else {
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
	switch {
	case p.Work == nil:
		h.stopSliceLoop("", "")
		msg := fmt.Sprintf("All %d slices in %s/slices.md are done and verified.", len(p.Slices), p.Folder)
		h.Bus.Publish(bus.Event{Type: "sliceloop.done", Step: stepID, Summary: msg})
		_ = h.desktopNotify("All slices done", msg, "")
	case p.Why == "finish":
		h.stopSliceLoop(stepID, fmt.Sprintf("%s wrote no verdict for S%d.", st.Title, p.Work.N))
	case p.Why == "fix":
		h.mu.Lock()
		if h.sliceFixes == nil {
			h.sliceFixes = map[int]int{}
		}
		h.sliceFixes[p.Work.N]++
		n := h.sliceFixes[p.Work.N]
		h.mu.Unlock()
		if n > sliceFixTries {
			h.stopSliceLoop(stepID, fmt.Sprintf("S%d %s still fails its check after %d fixes: see %s.", p.Work.N, p.Work.Name, sliceFixTries, p.Work.Check))
			return true
		}
		h.startWhenFree("slice", h.nextSliceRun)
	default:
		h.startWhenFree("slice", h.nextSliceRun)
	}
	return true
}

// nextSliceRun puts Next slice and Verify slice back to pending and starts
// Next slice.
func (h *Hub) nextSliceRun() error {
	if err := h.NextSlice(); err != nil {
		return err
	}
	_, err := h.RunStep("slice")
	return err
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
