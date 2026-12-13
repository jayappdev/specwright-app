package core

import (
	"testing"

	"flowwright/internal/agent"
	"flowwright/internal/workflow"
)

// Reading and slice steps run on their own models; with Auto on and none
// chosen, on the agent's everyday model; the other steps, and Copilot's
// own Auto, keep the workflow's model.
func TestStepModel(t *testing.T) {
	h, _ := newHub(t)
	h.Agents.Add(agent.NewClaude())
	h.mu.Lock()
	defer h.mu.Unlock()
	h.agentName = "claude"
	if h.wf == nil {
		h.wf = &workflow.Workflow{}
	}
	plan, read, slice := workflow.ChangePlanCmd, workflow.DiscoverCmd, workflow.SliceCmd
	cases := []struct {
		readM, sliceM string
		auto          bool
		cmd, model    string
		want          string
	}{
		{"", "", false, slice, "opus", "opus"},       // nothing chosen, Auto off: the workflow's
		{"", "haiku", false, slice, "opus", "haiku"}, // the slice steps' own
		{"haiku", "", false, read, "opus", "haiku"},  // the reading steps' own
		{"", "", true, slice, "opus", "sonnet"},      // Auto: the everyday model
		{"", "", true, read, "opus", "sonnet"},
		{"", "haiku", true, slice, "opus", "haiku"}, // a chosen model wins over Auto
		{"", "", true, plan, "opus", "opus"},        // planning keeps the workflow's
		{"", "", true, workflow.SliceCheckCmd, "", "sonnet"},
		{"", "", true, slice, "auto", "auto"}, // Copilot's own Auto
	}
	for _, c := range cases {
		h.wf.ReadModel, h.wf.SliceModel, h.wf.AutoModels = c.readM, c.sliceM, c.auto
		if got := h.stepModel(c.cmd, c.model); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
	h.agentName = "mock" // lists no everyday model: the workflow's
	h.wf.ReadModel, h.wf.SliceModel, h.wf.AutoModels = "", "", true
	if got := h.stepModel(slice, "mock-best"); got != "mock-best" {
		t.Fatal(got)
	}
}
