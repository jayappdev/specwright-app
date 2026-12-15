package core

import (
	"context"
	"strings"
	"testing"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/workflow"
)

// With Auto models on, each step's tier picks its model: the most capable
// for requirements, design, root cause, inventory, mapping and the slice
// plan; the everyday one for the rest and for reviews. Off, and for
// Copilot's own Auto, the workflow's model.
func TestStepModel(t *testing.T) {
	h, _ := newHub(t)
	h.Agents.Add(agent.NewClaude())
	h.mu.Lock()
	defer h.mu.Unlock()
	h.agentName = "claude"
	if h.wf == nil {
		h.wf = &workflow.Workflow{}
	}
	cases := []struct {
		auto       bool
		cmd, model string
		want       string
	}{
		{false, workflow.SliceCmd, "opus", "opus"},
		{false, workflow.CauseCmd, "sonnet", "sonnet"},
		{true, workflow.SliceCmd, "opus", "sonnet"},
		{true, workflow.DiscoverCmd, "opus", "sonnet"},
		{true, "/speckit.implement", "", "sonnet"},
		{true, "/speckit.tasks", "", "sonnet"},
		{true, workflow.FixCmd, "", "sonnet"},
		{true, "/speckit.specify", "", "opus"},
		{true, "/speckit.plan", "sonnet", "opus"},
		{true, workflow.CauseCmd, "", "opus"},
		{true, workflow.ChangePlanCmd, "", "opus"},
		{true, workflow.InventoryCmd, "", "opus"},
		{true, workflow.MapCmd, "", "opus"},
		{true, workflow.SlicesCmd, "", "opus"},
		{true, workflow.SliceCmd, "auto", "auto"}, // Copilot's own Auto
	}
	for _, c := range cases {
		h.wf.AutoModels = c.auto
		if got := h.stepModel(c.cmd, c.model); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
	h.wf.AutoModels = true
	if got := h.reviewModel("opus"); got != "sonnet" {
		t.Fatal("review:", got)
	}
	h.wf.AutoModels = false
	if got := h.reviewModel("opus"); got != "opus" {
		t.Fatal("review off:", got)
	}
	h.agentName = "mock" // lists no everyday model: the workflow's
	h.wf.AutoModels = true
	if got := h.stepModel(workflow.SliceCmd, "mock-best"); got != "mock-best" {
		t.Fatal(got)
	}
}

// Auto models checks the steps that change code, unless they already run
// on the most capable model.
func TestAutoCheckFor(t *testing.T) {
	h, _ := newHub(t)
	h.Agents.Add(agent.NewClaude())
	h.mu.Lock()
	defer h.mu.Unlock()
	h.agentName = "claude"
	if h.wf == nil {
		h.wf = &workflow.Workflow{}
	}
	h.wf.AutoModels = true
	if h.autoCheckFor(workflow.ChangeDoCmd, "sonnet") == nil {
		t.Fatal("Implement on the everyday model is checked")
	}
	if h.autoCheckFor(workflow.ChangeDoCmd, "opus") != nil {
		t.Fatal("already the most capable model")
	}
	if h.autoCheckFor(workflow.DiscoverCmd, "sonnet") != nil {
		t.Fatal("Discover changes no code")
	}
	h.wf.AutoModels = false
	if h.autoCheckFor(workflow.ChangeDoCmd, "sonnet") != nil {
		t.Fatal("Auto off")
	}
}

// recDriver records the requests it is sent.
type recDriver struct {
	agent.Driver
	reqs []agent.Request
}

func (d *recDriver) Run(_ context.Context, req agent.Request, _ func(agent.Event)) (agent.Result, error) {
	d.reqs = append(d.reqs, req)
	return agent.Result{SessionID: "s1"}, nil
}

// A failing check gets one more pass by the most capable model, in the
// same conversation; a passing one none.
func TestAutoCheckRun(t *testing.T) {
	emit := func(agent.Event) {}
	for _, c := range []struct {
		cmd   string
		calls int
	}{{"true", 1}, {"false", 2}} {
		d := &recDriver{Driver: agent.NewMock()}
		ac := &autoCheck{Driver: d, dir: t.TempDir(), cmds: []CheckCommand{{ID: "test", Label: "Tests", Command: c.cmd}},
			strong: "opus", label: "Opus", redact: func(s string) string { return s }}
		if _, err := ac.Run(context.Background(), agent.Request{Model: "sonnet", Prompt: "do it"}, emit); err != nil {
			t.Fatal(err)
		}
		if len(d.reqs) != c.calls {
			t.Fatalf("%s: %d calls", c.cmd, len(d.reqs))
		}
		if c.calls == 2 {
			fix := d.reqs[1]
			if fix.Model != "opus" || !fix.Resume || fix.SessionID != "s1" || !strings.Contains(fix.Prompt, "FAILED") {
				t.Fatalf("%+v", fix)
			}
		}
	}
}
