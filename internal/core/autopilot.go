package core

import (
	"strings"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/workflow"
)

// Autopilot runs a workflow on its own as far as it safely can: steps that
// only read the code and write documents (Discover, Root cause, Inventory,
// Map: workflow.ReadOnlyCmd) run without a gate, and once a step is done
// the next one starts. It still stops at every step that changes code or
// tests, and at the last check, for a person to approve; and after a step
// whose document still has open questions (openquestions.go).

// SetAutopilot turns Autopilot on or off for the open workflow.
func (h *Hub) SetAutopilot(on bool) (*workflow.Workflow, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.wf.Autopilot = on
	err = workflow.Save(root, h.wf)
	h.mu.Unlock()
	if err != nil {
		return nil, err
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed"})
	return h.Workflow()
}

// autopilotNext starts the step after stepID when Autopilot is on and
// stepID's run ended approved. A failed, cancelled or rejected run stops
// it.
func (h *Hub) autopilotNext(stepID string) {
	if h.sliceLoopNext(stepID) {
		return
	}
	h.mu.RLock()
	on := h.wf != nil && h.wf.Autopilot
	next := ""
	if i := h.wf.Index(stepID); on && i >= 0 && h.wf.Steps[i].Status == "done" {
		for j := i + 1; j < len(h.wf.Steps); j++ {
			if s := h.wf.Steps[j]; s.Status != "done" && !s.Optional {
				next = s.ID
				break
			}
		}
	}
	h.mu.RUnlock()
	if next == "" || h.autopilotHeld(stepID) {
		return
	}
	// the runner may still hold the ended run for a moment
	for try := 0; try < 20; try++ {
		_, err := h.RunStep(next)
		if err == nil || !strings.Contains(err.Error(), "still running") {
			if err != nil {
				h.Bus.Publish(bus.Event{Type: "autopilot.stopped", Step: next, Summary: err.Error()})
			}
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}
