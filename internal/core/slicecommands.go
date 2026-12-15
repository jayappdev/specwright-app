package core

import (
	"context"
	"errors"
	"slices"
	"strings"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/workflow"
)

// SetSliceCommands turns on or off, for the open work, that Run all
// slices' steps run the build check's own commands and read-only git
// commands without asking. Anything else they run still asks. Off unless
// the person turns it on: it is theirs to decide.
func (h *Hub) SetSliceCommands(on bool) (*workflow.Workflow, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	if h.wf == nil {
		h.mu.Unlock()
		return nil, errors.New("no workflow is open")
	}
	h.wf.SliceCommands = on
	err = workflow.Save(root, h.wf)
	h.mu.Unlock()
	if err != nil {
		return nil, err
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed"})
	return h.Workflow()
}

// sliceLoopAllows: the command in a permission request is one Run all
// slices may run without asking: the switch is on, the loop is running,
// the run asking is one of its steps, and the command is exactly one of
// the build check's or a read-only git command.
func (h *Hub) sliceLoopAllows(ctx context.Context, in map[string]any) bool {
	run := h.runOf(ctx)
	return run != nil && h.sliceStepMayRun(run.Session.Step, strings.TrimSpace(permTarget(in)))
}

// sliceStepMayRun: step, in Run all slices with the switch on, may run
// cmd without asking.
func (h *Hub) sliceStepMayRun(step, cmd string) bool {
	h.mu.RLock()
	on := h.wf != nil && h.wf.SliceLoop && h.wf.SliceCommands
	h.mu.RUnlock()
	if !on || !slices.Contains(sliceLoop, h.stepCmd(step)) {
		return false
	}
	if readOnlyGit(cmd) {
		return true
	}
	c, err := h.BuildCheck()
	if err != nil || !c.Ready {
		return false
	}
	for _, x := range c.Commands {
		if x.ID != "deps" && x.ID != formatID && cmd == strings.TrimSpace(x.Command) {
			return true
		}
	}
	return false
}

// git commands that only read; and per command, the options that would
// write a file or run another program
var (
	readGit = map[string]bool{"status": true, "log": true, "diff": true, "show": true, "blame": true,
		"rev-parse": true, "ls-files": true, "grep": true, "describe": true, "shortlog": true}
	gitWrites = []string{"--output", "-O", "--open-files-in-pager", "--ext-diff", "--exec"}
)

// readOnlyGit: cmd is a single git command that only reads: no shell
// operators, no options before the subcommand (-c, -C), and none of the
// options that write a file or run a program.
func readOnlyGit(cmd string) bool {
	if cmd == "" || strings.ContainsAny(cmd, ";&|`$<>()\\\n\r") {
		return false
	}
	f := strings.Fields(cmd)
	if len(f) < 2 || f[0] != "git" {
		return false
	}
	if f[1] == "branch" {
		return len(f) == 3 && f[2] == "--show-current"
	}
	if !readGit[f[1]] {
		return false
	}
	for _, a := range f[2:] {
		for _, w := range gitWrites {
			if a == w || strings.HasPrefix(a, w+"=") || w == "-O" && strings.HasPrefix(a, "-O") {
				return false
			}
		}
	}
	return true
}
