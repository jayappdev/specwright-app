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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/workflow"
)

// sideTimeout: a call that takes longer is stopped (a variable for tests)
var sideTimeout = 6 * time.Minute

// bareNote opens every side prompt: an agent is used to doing tasks in a
// project, so it is told this one is only text in, text out. Without it,
// Copilot went looking through the project for the file it thought it was
// to write, and tried again and again when it could not.
const bareNote = "Everything you need is in this message. Do not use any tools: do not read, search or write files, and do not run commands. Reply with the text asked for below, and nothing else.\n\n"

// errSideStopped: the run was stopped by the person, in Ask AI; the job it
// is part of stops too
var errSideStopped = errors.New("stopped in Ask AI")

// sideCall describes one background AI call in Ask AI.
type sideCall struct {
	Title  string // the conversation's title
	Ask    string // the question shown in Ask AI (the prompt itself is long)
	Parent string // the job's conversation (its first run)
	Model  string // "" = the model in Settings
	// Started is told the run's id as soon as it starts
	Started func(id string)
	// Ledger and LedgerStep: what Metrics counts it as (else Ask AI); Job:
	// the job it is part of, one entry in History
	Ledger, LedgerStep, Job string
	// Files: pictures (absolute paths) the AI is to look at. Each is copied
	// into the call's own empty folder, and the prompt names them, so the
	// agent opens them with its own file reader (read-only, as every side
	// call is) and nothing else of the project.
	Files []string
}

// filesNote opens a side prompt that comes with pictures: like bareNote,
// but the agent is to open the files named, which it can see.
const filesNote = "Everything you need is in this message and in the files named below, which are in your working folder. Open each of them with your own file-reading tool (it shows pictures) and look at it closely. Do not use any other tool: do not search or write files, and do not run commands. Reply with the text asked for below, and nothing else.\n\nFiles: %s\n\n"

func (h *Hub) sideAI(ctx context.Context, prompt string, c sideCall) (answer, runID string, u store.Usage, err error) {
	// an empty folder of its own to work in: nothing of the project to
	// look through or change
	dir, err := os.MkdirTemp(filepath.Join(h.Store.Dir(), "tmp"), "side-")
	if err != nil {
		if err = os.MkdirAll(filepath.Join(h.Store.Dir(), "tmp"), 0o755); err == nil {
			dir, err = os.MkdirTemp(filepath.Join(h.Store.Dir(), "tmp"), "side-")
		}
		if err != nil {
			return "", "", u, err
		}
	}
	defer os.RemoveAll(dir)
	note := bareNote
	if len(c.Files) > 0 {
		var names []string
		for i, f := range c.Files {
			data, err := os.ReadFile(f)
			if err != nil {
				return "", "", u, err
			}
			name := fmt.Sprintf("picture-%d%s", i+1, strings.ToLower(filepath.Ext(f)))
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
				return "", "", u, err
			}
			names = append(names, name)
		}
		note = fmt.Sprintf(filesNote, strings.Join(names, ", "))
	}
	h.mu.RLock()
	rn := h.side
	so := workflow.StartOptions{Agent: h.agentName, Model: textutil.FirstNonEmpty(c.Model, h.model, h.wf.Model), Budget: h.wf.Budget, Prompt: note + prompt, NoTools: true, Bare: true, Dir: dir,
		Parallel: true, // beside the job's other calls
		Title:    c.Title, Ask: textutil.FirstNonEmpty(c.Ask, c.Title), Ledger: c.Ledger, LedgerStep: c.LedgerStep, Job: c.Job}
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
	timer := time.NewTimer(sideTimeout)
	defer timer.Stop()
	select {
	case <-run.Done():
	case <-ctx.Done():
		run.Cancel()
		<-run.Done()
		return "", id, run.Usage(), ctx.Err()
	case <-timer.C:
		run.Cancel()
		<-run.Done()
		return "", id, run.Usage(), fmt.Errorf("the AI took longer than %s and was stopped (see it in Ask AI)", sideTimeout)
	}
	u = run.Usage()
	d, err := h.Digest(id)
	if err != nil {
		return "", id, u, err
	}
	answer = strings.TrimSpace(d.Answer)
	switch d.State {
	case "cancelled", "stopped":
		return "", id, u, errSideStopped
	case "failed", "error":
		if answer == "" || d.State != "failed" {
			return "", id, u, errors.New("the AI run " + d.State + " (see it in Ask AI)")
		}
	}
	if answer == "" {
		return "", id, u, errors.New("the AI gave no answer (see it in Ask AI)")
	}
	return answer, id, u, nil
}
