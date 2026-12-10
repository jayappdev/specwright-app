package core

// sideAI runs one prompt of the app's own background work (condensing a
// knowledge base) as an Ask AI run, so the person can watch it there as it
// goes: what the AI writes, how long it takes, what it costs. It runs on
// its own runner, beside the person's Ask AI runs and Spec workflow steps.
// It is bare (workflow.StartOptions.Bare): the prompt holds all it needs,
// so no tools are listed and it may not edit files or run commands. The
// person's own Ask AI runs keep their tools.
// parent chains a job's calls into one Ask AI conversation (no context is
// added from it: each prompt says all the AI needs).

import (
	"context"
	"errors"
	"strings"

	"codegen/internal/store"
	"codegen/internal/workflow"
)

// sideCall describes one background AI call in Ask AI.
type sideCall struct {
	Title  string // the conversation's title
	Ask    string // the question shown in Ask AI (the prompt itself is long)
	Parent string // the job's conversation (its first run)
	Model  string // "" = the model in Settings
	// Started is told the run's id as soon as it starts
	Started func(id string)
}

func (h *Hub) sideAI(ctx context.Context, prompt string, c sideCall) (answer, runID string, u store.Usage, err error) {
	h.mu.RLock()
	rn := h.side
	so := workflow.StartOptions{Agent: h.agentName, Model: firstNonEmpty(c.Model, h.model, h.wf.Model), Budget: h.wf.Budget, Prompt: prompt, NoTools: true, Bare: true,
		Parallel: true, // beside the job's other calls
		Title:    c.Title, Ask: firstNonEmpty(c.Ask, c.Title)}
	h.mu.RUnlock()
	if c.Parent != "" {
		so.Parents = []string{c.Parent}
	}
	if rn == nil {
		return "", "", u, errors.New("open a project first")
	}
	run, err := rn.Start(h.ctx, PlaygroundStep, PlaygroundStep, so)
	if err != nil {
		return "", "", u, err
	}
	id := run.Session.ID
	if c.Started != nil {
		c.Started(id)
	}
	h.mu.Lock()
	h.runs[id] = run // so Stop in Ask AI stops it
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.runs, id)
		h.mu.Unlock()
	}()
	select {
	case <-run.Done():
	case <-ctx.Done():
		run.Cancel()
		<-run.Done()
		return "", id, run.Usage(), ctx.Err()
	}
	u = run.Usage()
	d, err := h.Digest(id)
	if err != nil {
		return "", id, u, err
	}
	answer = strings.TrimSpace(d.Answer)
	switch d.State {
	case "failed", "cancelled", "stopped", "error":
		if answer == "" || d.State != "failed" {
			return "", id, u, errors.New("the AI run " + d.State + " (see it in Ask AI)")
		}
	}
	if answer == "" {
		return "", id, u, errors.New("the AI gave no answer (see it in Ask AI)")
	}
	return answer, id, u, nil
}
