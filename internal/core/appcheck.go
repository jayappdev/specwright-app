package core

// Verify slice without AI first. Most slices pass their check, and the
// check of a passing slice is mechanical: build, run the tests, write the
// verdict, commit the capability once its last slice passes. The app does
// that itself with the build check's commands (buildcheck.go), in a
// fraction of an agent's time, and asks the agent only when something
// fails (told what failed, so it starts from there), or for the work's
// last slice, whose check also writes verify.md and brings the baseline
// up to date.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"codegen/internal/agent"
	"codegen/internal/workflow"
)

// appCheck stands in front of the agent for one run of Verify slice.
type appCheck struct {
	agent.Driver
	dir    string // where the commands run (the project)
	folder string // the work's folder
	slice  Slice
	all    []Slice
	cmds   []CheckCommand
	redact func(string) string
	failed string // what failed, for the agent (and its retries)
	ran    bool
}

// "S3", "## S3 Orders module", "- S3: …": the slice a slices-log.md entry
// is about
var logSliceRE = regexp.MustCompile(`(?m)^\W*S(\d+)\b`)

// lastLoggedSlice: the slice of slices-log.md's last entry (0: none).
func lastLoggedSlice(folder string) int {
	b, err := os.ReadFile(filepath.Join(folder, "slices-log.md"))
	if err != nil {
		return 0
	}
	m := logSliceRE.FindAllStringSubmatch(string(b), -1)
	if len(m) == 0 {
		return 0
	}
	n, _ := strconv.Atoi(m[len(m)-1][1])
	return n
}

// appCheckFor: the app's check for this run of Verify slice, or nil when
// the agent does it all: no build commands, missing tools, the slice not
// ticked (Next slice could not finish it: the agent says what to fix), or
// the work's last slice.
func (h *Hub) appCheckFor() func(agent.Driver) agent.Driver {
	p, err := h.SliceProgress()
	if err != nil || p.Folder == "" {
		return nil
	}
	root := h.Root()
	dir, _ := h.trackProjectDir(root)
	folder := filepath.Join(dir, filepath.FromSlash(p.Folder))
	n := lastLoggedSlice(folder)
	var s *Slice
	for i := range p.Slices {
		if p.Slices[i].N == n {
			s = &p.Slices[i]
		}
	}
	if s == nil || !s.Done {
		return nil
	}
	last := true
	for _, o := range p.Slices {
		if o.N != n && !(o.Done && o.Passed) {
			last = false
		}
	}
	if last {
		return nil
	}
	c, err := h.BuildCheck()
	if err != nil || !c.Ready {
		return nil
	}
	var cmds []CheckCommand
	for _, cmd := range c.Commands {
		if cmd.ID != "deps" { // installed by the build check; a new dependency comes with the build
			cmds = append(cmds, cmd)
		}
	}
	if len(cmds) == 0 {
		return nil
	}
	redact := h.Store.Redactor().String
	return func(d agent.Driver) agent.Driver {
		return &appCheck{Driver: d, dir: dir, folder: folder, slice: *s, all: p.Slices, cmds: cmds, redact: redact}
	}
}

func (c *appCheck) Run(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	if req.Resume || c.ran { // a person's changes, or a retry: the agent
		return c.agent(ctx, req, emit)
	}
	c.ran = true
	emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("The app checks S%d itself first, without AI: it builds and runs the tests; the agent is asked only if something fails", c.slice.N)})
	var done []CheckResult
	for i, cmd := range c.cmds {
		id := fmt.Sprintf("app-check-%d", i)
		emit(agent.Event{Type: "tool.call", Summary: "run_command " + cmd.Command,
			Data: map[string]any{"tool": "run_command", "id": id, "args": map[string]any{"command": cmd.Command}, "by": "app"}})
		r := runCheckCommand(ctx, c.dir, cmd, c.redact)
		state := map[bool]string{true: "ok", false: "failed"}[r.OK]
		emit(agent.Event{Type: "tool.result", Summary: fmt.Sprintf("run_command %s · %dms", state, int(r.Seconds*1000)),
			Data: map[string]any{"tool": "run_command", "id": id, "ok": r.OK, "duration_ms": int(r.Seconds * 1000), "output": r.Output, "by": "app"}})
		done = append(done, r)
		if ctx.Err() != nil {
			return agent.Result{}, ctx.Err()
		}
		if !r.OK {
			c.failed = failedNote(done)
			emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("%s failed (exit %d): the agent checks S%d, starting from that failure", cmd.Label, r.Exit, c.slice.N)})
			return c.agent(ctx, req, emit)
		}
	}
	text, err := c.verified(done)
	if err != nil {
		c.failed = "The app's checks passed, but it could not write the verdict: " + err.Error()
		return c.agent(ctx, req, emit)
	}
	emit(agent.Event{Type: "app.check", Summary: text})
	return agent.Result{Text: text}, nil
}

// agent: the agent's check, told what the app found.
func (c *appCheck) agent(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	if c.failed != "" && !req.Resume {
		req.Prompt += "\n\n" + c.failed
	}
	return c.Driver.Run(ctx, req, emit)
}

// failedNote: what the app ran, for the agent.
func failedNote(rs []CheckResult) string {
	var b strings.Builder
	b.WriteString("WHAT THE APP RAN FIRST (without AI, in the project folder):\n")
	for _, r := range rs {
		if r.OK {
			fmt.Fprintf(&b, "- `%s` passed (%.0fs)\n", r.Command, r.Seconds)
		} else {
			fmt.Fprintf(&b, "- `%s` FAILED (exit %d) after %.0fs; its last lines:\n```\n%s\n```\n", r.Command, r.Exit, r.Seconds, r.Output)
		}
	}
	b.WriteString("Start from that failure: confirm it (rerun only what failed), find whether the slice caused it, and write the verdict as below. Do not rerun what passed.")
	return b.String()
}

// verified writes the slice's check (VERIFIED), commits its capability
// when it was the capability's last slice to pass, and says how many
// slices are left.
func (c *appCheck) verified(rs []CheckResult) (string, error) {
	s := c.slice
	var b strings.Builder
	fmt.Fprintf(&b, "# Verify S%d %s\n\nChecked by the app, without AI, on %s: the build and the tests pass.\n\n", s.N, s.Name, time.Now().Format("2006-01-02 15:04"))
	for _, r := range rs {
		fmt.Fprintf(&b, "- `%s`: passed (%.1fs)\n", r.Command, r.Seconds)
	}
	b.WriteString("\nVERIFIED\n")
	path := filepath.Join(c.folder, fmt.Sprintf("verify-S%d.md", s.N))
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return "", err
	}
	text := fmt.Sprintf("S%d %s: VERIFIED by the app, without AI (the build and the tests pass).", s.N, s.Name)
	if hash := c.commitCapability(); hash != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "\nCommit: %s\n", hash)
			_ = f.Close()
		}
		text += fmt.Sprintf(" Its capability %s is complete: committed as %s.", s.Capability, hash)
	}
	left := 0
	for _, o := range c.all {
		if o.N != s.N && !(o.Done && o.Passed) {
			left++
		}
	}
	return text + fmt.Sprintf(" %d slice%s left.", left, map[bool]string{true: "", false: "s"}[left == 1]), nil
}

// commitCapability commits the slice's capability when every other slice
// of it is ticked and passed ("" when it is not complete, outside git, or
// with nothing to commit). Never pushes.
func (c *appCheck) commitCapability() string {
	s := c.slice
	if s.Capability == "" {
		return ""
	}
	var ns []string
	for _, o := range c.all {
		if o.Capability != s.Capability {
			continue
		}
		if o.N != s.N && !(o.Done && o.Passed) {
			return ""
		}
		ns = append(ns, fmt.Sprintf("S%d", o.N))
	}
	if _, err := git(c.dir, "rev-parse", "--is-inside-work-tree"); err != nil {
		return ""
	}
	// everything the slices changed, not the app's own state
	if _, err := git(c.dir, "add", "-A", "--", ".", ":(exclude).codegen", ":(exclude).fetch"); err != nil {
		return ""
	}
	if out, _ := git(c.dir, "diff", "--cached", "--name-only"); strings.TrimSpace(string(out)) == "" {
		return ""
	}
	msg := s.Capability + ": done\n\nSlices " + strings.Join(ns, ", ") + "; each built and passed the tests (checked by FlowWright)."
	if _, err := git(c.dir, "commit", "-q", "-m", msg); err != nil {
		return ""
	}
	out, err := git(c.dir, "rev-parse", "--short", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// checksItself: the steps the app checks itself first.
func checksItself(cmd string) bool { return cmd == workflow.SliceCheckCmd }
