package core

import (
	"context"
	"errors"
	"strings"
	"testing"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/store"
	"workflowstudio/internal/workflow"
)

// refuseDriver refuses one model, as Copilot does a model the account
// does not have.
type refuseDriver struct {
	agent.Driver
	refuse string
	models []string
}

func (d *refuseDriver) Run(_ context.Context, req agent.Request, _ func(agent.Event)) (agent.Result, error) {
	d.models = append(d.models, req.Model)
	if req.Model == d.refuse {
		return agent.Result{}, &agent.ModelUnavailableError{Model: req.Model, Err: errors.New(`exited with code 1: Model "` + req.Model + `" is not available.`)}
	}
	return agent.Result{}, nil
}

// A refused model is skipped by Auto from then on, and an Auto run goes
// on with the tier's next model; with Auto off the run fails and says so.
func TestModelFallback(t *testing.T) {
	h, _ := newHub(t)
	h.Agents.Add(agent.NewClaude())
	h.mu.Lock()
	h.agentName = "claude"
	h.wf.AutoModels = true
	first := h.stepModel("/speckit.specify", "")
	h.mu.Unlock()
	if first == "" {
		t.Fatal("no strong model")
	}
	d := &refuseDriver{Driver: agent.NewMock(), refuse: first}
	var notes []string
	run := h.modelFallbackFor("/speckit.specify")(d)
	if _, err := run.Run(context.Background(), agent.Request{Model: first}, func(e agent.Event) { notes = append(notes, e.Summary) }); err != nil {
		t.Fatal(err)
	}
	if len(d.models) != 2 || d.models[1] == first || d.models[1] == "" {
		t.Fatalf("runs: %v", d.models)
	}
	if !strings.Contains(strings.Join(notes, "\n"), "is not available on this account") {
		t.Fatalf("notes: %v", notes)
	}
	h.mu.RLock()
	again := h.stepModel("/speckit.specify", "")
	h.mu.RUnlock()
	if again == first {
		t.Fatal("Auto picked the refused model again")
	}
	if !h.unavailableModels("claude")[first] {
		t.Fatal("not remembered")
	}

	h.mu.Lock()
	h.wf.AutoModels = false
	h.mu.Unlock()
	d = &refuseDriver{Driver: agent.NewMock(), refuse: "opus-x"}
	_, err := h.modelFallbackFor(workflow.ChangeSpecCmd)(d).Run(context.Background(), agent.Request{Model: "opus-x"}, func(agent.Event) {})
	if err == nil || !strings.Contains(err.Error(), "cannot use opus-x") || len(d.models) != 1 {
		t.Fatalf("Auto off: %v %v", err, d.models)
	}
}

// A step whose run a person rejected says so; one whose run failed does not.
func TestStepRejected(t *testing.T) {
	h, _ := newHub(t)
	h.mu.RLock()
	step := h.wf.Steps[0].ID
	h.mu.RUnlock()
	for _, c := range []struct {
		reason string
		want   bool
	}{{"rejected", true}, {"exited with code 1: Model \"x\" is not available.", false}} {
		id := "run-" + map[bool]string{true: "r", false: "e"}[c.want]
		if err := h.Store.SaveRun(store.Run{ID: id, Step: step, State: "failed", Reason: c.reason}); err != nil {
			t.Fatal(err)
		}
		h.onStepStatus(step, "failed", id)
		h.mu.RLock()
		got := h.wf.Steps[0].Rejected
		h.mu.RUnlock()
		if got != c.want {
			t.Fatalf("%q: rejected %v", c.reason, got)
		}
	}
}
