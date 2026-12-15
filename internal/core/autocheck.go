package core

// Auto models runs the steps that change code (Implement, Fix, Reproduce,
// Characterize) on the agent's everyday model. Their safety net: when
// the agent is done, the app builds the project and runs the tests
// itself (only the build for Reproduce, whose new test fails on purpose).
// If that fails, the most capable model makes one more pass in the same
// conversation, told what failed. Next slice has a check of its own
// (slicetest.go).

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/workflow"
)

// autoCheck stands in front of the agent for one run of such a step.
type autoCheck struct {
	agent.Driver
	dir    string // the project, where the commands run
	cmds   []CheckCommand
	strong string // the most capable model
	label  string // its name, for the run's events
	redact func(string) string
	ran    bool
}

// autoCheckFor: the check for a run of cmd on model, or nil when Auto
// models is off, the step is not one it checks, the build check is not
// ready, or model is already the most capable one. Callers hold h.mu.
func (h *Hub) autoCheckFor(cmd, model string) func(agent.Driver) agent.Driver {
	check, buildOnly := workflow.CheckedCmd(cmd)
	if h.wf == nil || !h.wf.AutoModels || !check {
		return nil
	}
	strong := h.tierModel(workflow.TierStrong)
	if strong == "" || strong == model {
		return nil
	}
	label := strong
	if drv, err := h.Agents.Get(h.agentName); err == nil {
		if ml, ok := drv.(agent.ModelLister); ok {
			for _, m := range ml.Models(h.ctx) {
				if m.ID == strong && m.Label != "" {
					label = m.Label
				}
			}
		}
	}
	root := h.root
	project := h.profile.SpecProject
	redact := h.Store.Redactor().String
	return func(d agent.Driver) agent.Driver {
		cmds := h.appCommands() // slicetest.go
		if buildOnly {
			var b []CheckCommand
			for _, c := range cmds {
				if c.ID == "build" {
					b = append(b, c)
				}
			}
			cmds = b
		}
		if len(cmds) == 0 {
			return d
		}
		dir := filepath.Join(root, filepath.FromSlash(project))
		return &autoCheck{Driver: d, dir: dir, cmds: cmds, strong: strong, label: label, redact: redact}
	}
}

func (c *autoCheck) Run(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	res, err := c.Driver.Run(ctx, req, emit)
	if err != nil || ctx.Err() != nil || c.ran || req.Resume { // a person's follow-up: as it is
		return res, err
	}
	c.ran = true
	emit(agent.Event{Type: "app.check", Summary: "The app checks the step's work itself, without AI: it builds the project and runs the tests"})
	rs, ok := runAppCommands(ctx, c.dir, c.cmds, c.redact, emit, "auto-check")
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	if ok {
		emit(agent.Event{Type: "app.check", Summary: "They pass"})
		return res, nil
	}
	bad := rs[len(rs)-1]
	emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("%s failed (exit %d): one more pass by %s, the most capable model", c.cmds[len(rs)-1].Label, bad.Exit, c.label),
		Data: map[string]any{"model": c.strong}})
	fix := req
	fix.Model = c.strong
	fix.Prompt = autoFixNote(rs)
	if sid := textutil.FirstNonEmpty(res.SessionID, req.SessionID); sid != "" { // the same conversation: it knows what it changed
		fix.SessionID, fix.Resume = sid, true
	} else {
		fix.Prompt = req.Prompt + "\n\n" + fix.Prompt
	}
	r2, err := c.Driver.Run(ctx, fix, emit)
	return addRun(res, r2), err
}

// autoFixNote: what the app ran, for the most capable model to fix.
func autoFixNote(rs []CheckResult) string {
	var b strings.Builder
	b.WriteString("When you were done, the app built the project and ran the tests, without AI:\n")
	for _, r := range rs {
		if r.OK {
			fmt.Fprintf(&b, "- `%s` passed (%.0fs)\n", r.Command, r.Seconds)
		} else {
			fmt.Fprintf(&b, "- `%s` FAILED (exit %d) after %.0fs; its last lines:\n```\n%s\n```\n", r.Command, r.Exit, r.Seconds, r.Output)
		}
	}
	b.WriteString("Fix that failure on top of the changes made so far (never roll them back), then finish the step as its instructions say.")
	return b.String()
}
