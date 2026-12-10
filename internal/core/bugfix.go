package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"

	"codegen/internal/bus"
	"codegen/internal/workflow"
)

// The Bugfix track (workflow/bugfix.go): each bug has a folder in the
// project, bugs/NNN-<slug>/, where its steps write what they find:
//
//	report.md   the bug as reported, and the expected behaviour (Reproduce)
//	repro.md    the failing test, how to run it, its failing output (Reproduce)
//	cause.md    the root cause, its evidence, the smallest fix (Root cause)
//	fix.md      what changed and why, the test results (Fix)
//	verify.md   the whole suite's results, the verdict, a release note (Verify)

const bugsDir = "bugs"

var bugFolderRE = regexp.MustCompile(`^(\d{3,})-[a-z0-9][a-z0-9-]*$`)

// bugFolders are the project's bug folders, oldest first.
func bugFolders(dir string) []string {
	ents, _ := os.ReadDir(filepath.Join(dir, bugsDir))
	var out []string
	for _, e := range ents {
		if e.IsDir() && bugFolderRE.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := strconv.Atoi(bugFolderRE.FindStringSubmatch(out[i])[1])
		b, _ := strconv.Atoi(bugFolderRE.FindStringSubmatch(out[j])[1])
		return a < b
	})
	return out
}

// currentBug is the folder of the bug being worked on: the newest one not
// verified yet ("" when there is none: Reproduce starts one).
func currentBug(dir string) string {
	l := bugFolders(dir)
	if len(l) == 0 {
		return ""
	}
	last := l[len(l)-1]
	if fileExists(filepath.Join(dir, bugsDir, last, "verify.md")) {
		return ""
	}
	return last
}

// nextBugNumber is the number a new bug folder takes.
func nextBugNumber(dir string) int {
	n := 0
	for _, f := range bugFolders(dir) {
		v, _ := strconv.Atoi(bugFolderRE.FindStringSubmatch(f)[1])
		n = max(n, v)
	}
	return n + 1
}

// bugfixGuide is how to run a Bugfix step in this project.
func bugfixGuide(dir, project, cmd string) string {
	at := bugsDir + "/"
	if project != "" {
		at = project + "/" + bugsDir + "/"
	}
	cur := currentBug(dir)
	folder := at + cur + "/"
	common := "This is a bug in an existing project: change only what the bug needs, keep the project's style, structure and test framework, and never weaken or delete a test to make it pass. "
	switch cmd {
	case workflow.ReproduceCmd:
		where := fmt.Sprintf("Start the bug's folder %s%03d-<short-slug>/ (a few words of the bug in kebab-case, e.g. %03d-discount-500-error).", at, nextBugNumber(dir), nextBugNumber(dir))
		if cur != "" {
			where = "The bug's folder is " + folder + " (started earlier): keep working in it."
		}
		return common + where + `

1. Write report.md there: the bug as reported (keep the reporter's words, the ticket link, logs and stack traces), then the expected behaviour as one EARS requirement ("When <trigger>, the system shall <expected behaviour>.").
2. Find the code involved: read it, and the existing tests around it. Run the existing tests once to know which pass before anything changes.
3. Write ONE automated test, in the project's own test framework and next to the related tests, that fails because of this bug and will pass once it is fixed. Name it after the behaviour, e.g. discountOf100PercentGivesAFreeOrder.
4. Run it and show it fails for the reported reason (not a compile error or a missing fixture).
5. Write repro.md: the test's path and name, the command that runs it, its failing output (trimmed), and which existing tests passed or failed before any change.

Change no production code in this step. If you cannot reproduce it, say so plainly in repro.md: what you tried, and what is missing (data, a version, steps); do not guess a fix.`
	case workflow.CauseCmd:
		return common + "The bug's folder is " + folder + `: read report.md and repro.md first.

Read-only: change no file except cause.md.
1. Trace from the failing test to the cause: read the code it runs, the data it uses; use git log or blame on the code involved when it helps to know when and why it changed.
2. Write cause.md: the root cause (file and line), the evidence (what in the code, the test's output or the history shows it), why it happens, and other places with the same flaw.
3. End with the smallest fix: which lines change and how, its risks, and what else could be affected. When there are several ways, name them and the one you recommend.`
	case workflow.FixCmd:
		return common + "The bug's folder is " + folder + `: read report.md, repro.md and cause.md first.

1. Make the smallest change that fixes the cause, as cause.md recommends. No unrelated refactoring, renames or formatting.
2. When cause.md names other places with the same flaw, fix them too, each with a test.
3. Run the reproduction test (repro.md says how): it must pass now. Then run the tests around the change.
4. Write fix.md: what changed and why (file by file), and the tests' results.`
	case workflow.BugCheckCmd:
		return common + "The bug's folder is " + folder + `: read report.md, repro.md, cause.md and fix.md first.

1. Run the reproduction test, then the whole test suite (and the build and lint when the project has them).
2. Compare with the tests that passed before the change (repro.md): a test that passed before and fails now is a regression; name it.
3. Write verify.md: each command and its result, any regression, then the verdict on its own line, FIXED or NOT FIXED. FIXED only when the reproduction test and the whole suite pass. End with a one-line release note for users ("Fixed: …").`
	}
	return ""
}

// SwitchTrack opens the current project's other workflow: "feature" (the
// Spec workflow) or "bugfix". The one being left keeps its progress.
func (h *Hub) SwitchTrack(track string) (*workflow.Workflow, error) {
	if track != workflow.TrackFeature && track != workflow.TrackBugfix {
		return nil, fmt.Errorf("no track %q", track)
	}
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	if a := h.activeRun(); a != nil && a.Session.Step != PlaygroundStep {
		return nil, errors.New("finish or cancel the running step before switching")
	}
	h.mu.Lock()
	if workflow.TrackOf(h.wf.ID) != track {
		_ = workflow.Save(root, h.wf) // the one being left keeps its progress
		w, err := workflow.LoadTrack(root, h.profile.SpecProject, track, h.wf)
		if err != nil {
			h.mu.Unlock()
			return nil, err
		}
		interrupt(w)
		h.wf = w
		h.profile.Track = track
		if err := workflow.SaveProfile(root, h.profile); err != nil {
			h.mu.Unlock()
			return nil, err
		}
		if err := workflow.Save(root, h.wf); err != nil {
			h.mu.Unlock()
			return nil, err
		}
	}
	h.mu.Unlock()
	h.Bus.Publish(bus.Event{Type: "workflow.changed"})
	return h.Workflow()
}
