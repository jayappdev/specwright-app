package core

// Next slice, tested by the app. An agent that runs the tests itself
// spends a model round trip on every build and test run, reads their
// output, and reruns them as it fixes things: most of a slice's time.
// When the project has build commands (buildcheck.go), the agent only
// edits and compiles; the app then builds and runs the tests itself,
// without AI, and when something fails gives the agent the failing
// command and its last lines in the same conversation, a few times at
// most. A slice that passes is ticked and logged by the app, and Verify
// slice does not run the same commands again on an unchanged tree.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"codegen/internal/agent"
)

// sliceFixRounds: how many times the agent is given a failure to fix in
// one run of Next slice before the slice is left NOT DONE: as many for the
// build (the agent does not compile itself) as for the tests.
const sliceFixRounds = 3

// sliceTested is a run of the app's commands that passed at the end of
// Next slice, on the project as it was then.
type sliceTested struct {
	N       int
	Tree    string // treeState after it passed
	Results []CheckResult
	At      time.Time
}

// sliceTest stands in front of the agent for one run of Next slice.
type sliceTest struct {
	agent.Driver
	h      *Hub
	dir    string // the project, where the commands run
	folder string // the work's folder
	slice  Slice
	cmds   []CheckCommand
	format *CheckCommand // formats the files it changed first (formatslice.go)
	redact func(string) string
}

// sliceTestFor: the app's testing for this run of Next slice, or nil when
// the agent tests the slice itself (no build commands, missing tools, or
// no slice left to work on).
func (h *Hub) sliceTestFor() func(agent.Driver) agent.Driver {
	p, err := h.SliceProgress()
	if err != nil || p.Folder == "" || p.Work == nil {
		return nil
	}
	dir, _ := h.trackProjectDir(h.Root())
	cmds := h.appCommands()
	if len(cmds) == 0 {
		return nil
	}
	folder := filepath.Join(dir, filepath.FromSlash(p.Folder))
	s := *p.Work
	redact := h.Store.Redactor().String
	return func(d agent.Driver) agent.Driver {
		return &sliceTest{Driver: d, h: h, dir: dir, folder: folder, slice: s, cmds: cmds, format: h.formatCommand(), redact: redact}
	}
}

// appCommands: the build check's build and test commands, when the
// project is ready to run them (not the dependency install: the build
// check did that, and a new dependency comes with the build).
func (h *Hub) appCommands() []CheckCommand {
	c, err := h.BuildCheck()
	if err != nil || !c.Ready {
		return nil
	}
	var cmds []CheckCommand
	for _, cmd := range c.Commands {
		if cmd.ID != "deps" && cmd.ID != formatID && strings.TrimSpace(cmd.Command) != "" {
			cmds = append(cmds, cmd)
		}
	}
	return cmds
}

// formatCommand: the build check's format command, when it has one and
// the project is ready.
func (h *Hub) formatCommand() *CheckCommand {
	c, err := h.BuildCheck()
	if err != nil || !c.Ready {
		return nil
	}
	for _, cmd := range c.Commands {
		if cmd.ID == formatID && strings.TrimSpace(cmd.Command) != "" {
			return &cmd
		}
	}
	return nil
}

func (t *sliceTest) Run(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	res, err := t.Driver.Run(ctx, req, emit)
	if err != nil || ctx.Err() != nil {
		return res, err
	}
	sid := res.SessionID
	if sid == "" {
		sid = req.SessionID
	}
	var failing []string      // the tests the last run named as failing
	fixes := map[string]int{} // fixes so far, by what failed: the build, or the tests
	model := req.Model        // a last fix may be the most capable model's
	stronger := true          // that last fix is still to come
	for round := 1; ; round++ {
		rs, ok := t.test(ctx, emit, round, failing)
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if ok {
			text := t.passed(rs)
			emit(agent.Event{Type: "app.check", Summary: text})
			res.Text = strings.TrimSpace(res.Text + "\n\n" + text)
			return res, nil
		}
		bad := rs[len(rs)-1]
		failing = bad.failing
		// a build that fails is the agent's compile: it no longer compiles
		// itself, so build failures have fixes of their own
		kind := "tests"
		if t.cmds[len(rs)-1].ID == "build" {
			kind = "build"
		}
		fixes[kind]++
		if fixes[kind] > sliceFixRounds && stronger {
			// before NOT DONE: one more fix by the most capable model, in
			// the same conversation, when the step's model is not it
			stronger = false
			if best, label := t.strongerModel(ctx, model); best != "" {
				model = best
				emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("%s still fails after %d fixes: one more fix by %s, the most capable model, before the slice is left NOT DONE", t.cmds[len(rs)-1].Label, sliceFixRounds, label),
					Data: map[string]any{"model": best}})
				fixes[kind] = sliceFixRounds
			}
		}
		if fixes[kind] > sliceFixRounds {
			fixed := sliceFixRounds
			if model != req.Model { // and the most capable model's
				fixed++
			}
			text := t.notDone(bad, t.cmds[len(rs)-1].Label, fixed)
			emit(agent.Event{Type: "app.check", Summary: text})
			res.Text = strings.TrimSpace(res.Text + "\n\n" + text)
			return res, nil
		}
		if model == req.Model {
			emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("%s failed (exit %d): the agent fixes it (%d of %d)", t.cmds[len(rs)-1].Label, bad.Exit, fixes[kind], sliceFixRounds)})
		}
		fix := req
		fix.Model = model
		fix.Prompt = slicesFixNote(rs)
		if sid != "" { // the same conversation: it knows what it changed
			fix.SessionID, fix.Resume = sid, true
		} else {
			fix.Prompt = req.Prompt + "\n\n" + fix.Prompt
		}
		r2, err := t.Driver.Run(ctx, fix, emit)
		res = addRun(res, r2)
		if err != nil || ctx.Err() != nil {
			return res, err
		}
		if r2.SessionID != "" {
			sid = r2.SessionID
		}
	}
}

// strongerModel: the agent's most capable model ("best" tier, an alias
// that follows the latest version first) and its label, or "" when the
// agent lists no models or model is already one of the best.
func (t *sliceTest) strongerModel(ctx context.Context, model string) (string, string) {
	drv, err := t.h.Agents.Get(t.Name())
	if err != nil {
		return "", ""
	}
	ml, ok := drv.(agent.ModelLister)
	if !ok {
		return "", ""
	}
	var best *agent.ModelInfo
	ms := ml.Models(ctx)
	for i, m := range ms {
		if m.ID == model && m.Tier == "best" {
			return "", ""
		}
		if m.Tier == "best" && (best == nil || m.Alias && !best.Alias) {
			best = &ms[i]
		}
	}
	if best == nil || best.ID == model {
		return "", ""
	}
	return best.ID, best.Label
}

// test runs the app's commands for one round. After a failure that named
// its tests, it runs the build and just those tests first, and the whole
// suite only once they pass (focusedtests.go). The results are always
// those of the full commands when they pass.
func (t *sliceTest) test(ctx context.Context, emit func(agent.Event), round int, failing []string) ([]CheckResult, bool) {
	t.formatChanged(ctx, emit, round)
	id := fmt.Sprintf("slice-test-%d", round)
	last := len(t.cmds) - 1
	if f, ok := focusedCommand(t.cmds[last], failing); ok && round > 1 {
		emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("The app builds S%d and reruns the %d failing test%s first, without AI", t.slice.N, len(failing), plural(len(failing)))})
		cmds := append(append([]CheckCommand{}, t.cmds[:last]...), f)
		rs, ok := runAppCommands(ctx, t.dir, cmds, t.redact, emit, id+"-failing")
		if !ok || ctx.Err() != nil {
			return rs, false
		}
		emit(agent.Event{Type: "app.check", Summary: "They pass: the app runs the whole suite once"})
		full, ok := runAppCommands(ctx, t.dir, t.cmds[last:], t.redact, emit, id)
		return append(rs[:last], full...), ok
	}
	emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("The app builds S%d and runs the tests itself, without AI", t.slice.N)})
	return runAppCommands(ctx, t.dir, t.cmds, t.redact, emit, id)
}

// addRun: the result of a run continued in the same conversation.
func addRun(a, b agent.Result) agent.Result {
	if !b.UsageSoFar { // b's usage is its own: add it
		b.CostUSD += a.CostUSD
		b.PremiumRequests += a.PremiumRequests
	}
	if b.Model == "" {
		b.Model = a.Model
	}
	return b
}

// slicesFixNote: what the app ran, for the agent to fix.
func slicesFixNote(rs []CheckResult) string {
	var b strings.Builder
	b.WriteString("The app built the project and ran the tests, without AI:\n")
	for _, r := range rs {
		if r.OK {
			fmt.Fprintf(&b, "- `%s` passed (%.0fs)\n", r.Command, r.Seconds)
		} else {
			fmt.Fprintf(&b, "- `%s` FAILED (exit %d) after %.0fs; its last lines:\n```\n%s\n```\n", r.Command, r.Exit, r.Seconds, r.Output)
		}
	}
	b.WriteString("Fix that failure, this slice only, on top of your changes (never roll them back). Do not build or run the tests yourself: stop when it is fixed, and the app builds the project and runs the tests again. Append to slices-log.md what you fixed.")
	return b.String()
}

// runAppCommands runs cmds in dir one after another, as tool calls the
// app made (by: app), and stops at the first that fails.
func runAppCommands(ctx context.Context, dir string, cmds []CheckCommand, redact func(string) string, emit func(agent.Event), idPrefix string) ([]CheckResult, bool) {
	var done []CheckResult
	for i, cmd := range cmds {
		id := fmt.Sprintf("%s-%d", idPrefix, i)
		emit(agent.Event{Type: "tool.call", Summary: "run_command " + cmd.Command,
			Data: map[string]any{"tool": "run_command", "id": id, "args": map[string]any{"command": cmd.Command}, "by": "app"}})
		r := runCheckCommand(ctx, dir, cmd, redact)
		state := map[bool]string{true: "ok", false: "failed"}[r.OK]
		emit(agent.Event{Type: "tool.result", Summary: fmt.Sprintf("run_command %s · %dms", state, int(r.Seconds*1000)),
			Data: map[string]any{"tool": "run_command", "id": id, "ok": r.OK, "duration_ms": int(r.Seconds * 1000), "output": r.Output, "by": "app"}})
		done = append(done, r)
		if ctx.Err() != nil || !r.OK {
			return done, false
		}
	}
	return done, true
}

// passed ticks the slice, logs the app's run and remembers it for Verify
// slice.
func (t *sliceTest) passed(rs []CheckResult) string {
	s := t.slice
	_ = setTick(filepath.Join(t.folder, "slices.md"), s.N, true)
	var b strings.Builder
	fmt.Fprintf(&b, "\nS%d %s: the build and the tests pass, run by the app without AI on %s:\n", s.N, s.Name, time.Now().Format("2006-01-02 15:04"))
	for _, r := range rs {
		fmt.Fprintf(&b, "- `%s` passed (%.1fs)\n", r.Command, r.Seconds)
	}
	appendLog(t.folder, b.String())
	if tree := treeState(t.dir, t.folder); tree != "" {
		t.h.mu.Lock()
		if t.h.sliceTested == nil {
			t.h.sliceTested = map[string]sliceTested{}
		}
		t.h.sliceTested[t.folder] = sliceTested{N: s.N, Tree: tree, Results: rs, At: time.Now()}
		t.h.mu.Unlock()
	}
	return fmt.Sprintf("S%d %s: the build and the tests pass (run by the app, without AI). Ticked; Verify slice checks it next.", s.N, s.Name)
}

// notDone leaves the slice unticked and logs what still fails.
func (t *sliceTest) notDone(bad CheckResult, label string, fixed int) string {
	s := t.slice
	_ = setTick(filepath.Join(t.folder, "slices.md"), s.N, false)
	last := ""
	for _, l := range strings.Split(bad.Output, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			last = l
		}
	}
	appendLog(t.folder, fmt.Sprintf("\nS%d %s: NOT DONE. After %d fixes, `%s` still fails (exit %d): %s\n", s.N, s.Name, fixed, bad.Command, bad.Exit, oneLine(last, 300)))
	return fmt.Sprintf("S%d %s: NOT DONE: %s still fails after %d fixes (exit %d). Its changes are kept; the run shows the failure.", s.N, s.Name, label, fixed, bad.Exit)
}

// oneLine: s on one line, at most n characters.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		s = s[:n] + "…"
	}
	return s
}

func appendLog(folder, text string) {
	f, err := os.OpenFile(filepath.Join(folder, "slices-log.md"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(text)
	_ = f.Close()
}

// setTick ticks ("- [x]") or unticks ("- [ ]") slice n in slices.md.
func setTick(path string, n int, done bool) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	re := regexp.MustCompile(fmt.Sprintf(`(?m)^(\s*[-*]\s*)\[[ xX]\](\s*S%d\b)`, n))
	mark := map[bool]string{true: "[x]", false: "[ ]"}[done]
	out := re.ReplaceAllString(string(b), "${1}"+mark+"${2}")
	if out == string(b) {
		return nil
	}
	return os.WriteFile(path, []byte(out), 0o644)
}

// treeState: the project's working tree as git sees it (what changed
// since HEAD, and the untracked files), or "" outside git. It leaves out
// what does not go into a build: the app's own files, Spec Kit's, and
// the work's folder (its documents and its record).
func treeState(dir, folder string) string {
	head, err := git(dir, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	spec := []string{"--", ".", ":(exclude).codegen", ":(exclude).fetch", ":(exclude).specify"}
	if rel, err := filepath.Rel(dir, folder); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
		spec = append(spec, ":(exclude)"+filepath.ToSlash(rel))
	}
	diff, err := git(dir, append([]string{"diff", "HEAD"}, spec...)...)
	if err != nil {
		return ""
	}
	untracked, _ := git(dir, append([]string{"ls-files", "--others", "--exclude-standard"}, spec...)...)
	h := sha256.New()
	h.Write(head)
	h.Write(diff)
	h.Write(untracked)
	for _, f := range strings.Fields(string(untracked)) { // their content too
		if b, err := os.ReadFile(filepath.Join(dir, f)); err == nil {
			h.Write(b)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// testedUnchanged: the results of Next slice's passing run of cmds on
// slice n, when the project has not changed since; nil otherwise.
func (h *Hub) testedUnchanged(folder, dir string, n int, cmds []CheckCommand) ([]CheckResult, time.Time) {
	h.mu.RLock()
	t, ok := h.sliceTested[folder]
	h.mu.RUnlock()
	if !ok || t.N != n || len(t.Results) != len(cmds) {
		return nil, time.Time{}
	}
	for i := range cmds {
		if t.Results[i].Command != cmds[i].Command {
			return nil, time.Time{}
		}
	}
	if tree := treeState(dir, folder); tree == "" || tree != t.Tree {
		return nil, time.Time{}
	}
	return t.Results, t.At
}
