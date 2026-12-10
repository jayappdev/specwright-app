package workflow

import (
	"os"
	"strings"
)

// The Bugfix track: a short workflow for a bug in an existing project,
// beside the Spec workflow (the Feature track) of the same project. A
// failing test first, then the cause, the smallest fix, and a check that
// nothing else broke. Each bug gets a folder, bugs/NNN-<slug>/, with what
// each step found (core/bugfix.go writes the steps' guides).

// Tracks: which workflow of a project is open.
const (
	TrackFeature = "feature"
	TrackBugfix  = "bugfix"
)

// The Bugfix steps' commands: FlowWright's own, not Spec Kit's.
const (
	ReproduceCmd = "/flowwright.reproduce"
	CauseCmd     = "/flowwright.cause"
	FixCmd       = "/flowwright.fix"
	BugCheckCmd  = "/flowwright.bugcheck"
)

// BugfixName is what the Bugfix workflow is called in the UI.
const BugfixName = "Bugfix"

// IsBugfixCmd reports whether cmd is one of the Bugfix steps' commands.
func IsBugfixCmd(cmd string) bool {
	switch cmd {
	case ReproduceCmd, CauseCmd, FixCmd, BugCheckCmd:
		return true
	}
	return false
}

// BugfixID is the Bugfix workflow id of a project folder ("" = the workspace).
func BugfixID(project string) string {
	if project == "" {
		return "bugfix"
	}
	return "bugfix@" + project
}

// IsBugfix reports whether id is a Bugfix workflow (of any project).
func IsBugfix(id string) bool { return id == "bugfix" || strings.HasPrefix(id, "bugfix@") }

// TrackOf is the track of workflow id.
func TrackOf(id string) string {
	if IsBugfix(id) {
		return TrackBugfix
	}
	return TrackFeature
}

// Bugfix returns the default Bugfix workflow.
func Bugfix() *Workflow {
	o := Options{Rules: true, Global: true, Project: true, Diagrams: true}
	mk := func(id, title, cmd, ask, ph, tpl, input string) Step {
		return Step{ID: id, Title: title, Cmd: cmd, Ask: ask, Placeholder: ph, Template: tpl, Input: input,
			Options: o, Gate: true, Retries: 1, Status: "pending"}
	}
	return &Workflow{Version: 1, ID: "bugfix", Name: BugfixName,
		Budget: Budget{MaxTokens: 1_000_000, MaxUSD: 5, MaxPremiumRequests: 15},
		Steps: []Step{
			mk("reproduce", "Reproduce", ReproduceCmd,
				"The bug: what happens, what should happen, how to make it happen",
				"e.g. Placing an order with a 100% discount code fails with HTTP 500 instead of a free order. Ticket ORD-412; stack trace below.",
				"Reproduce it with a failing automated test before anything is changed. Change no production code.", ""),
			mk("cause", "Root cause", CauseCmd,
				"Where to look, or what you suspect",
				"e.g. Probably the price calculation in OrderPricing; it started after the discount release.",
				"Read-only: trace the failing test to the cause, with evidence. Name the smallest fix.",
				"Find the root cause of the reproduced bug, with evidence, and the smallest fix."),
			mk("fix", "Fix", FixCmd,
				"Constraints for the fix",
				"e.g. Keep the public API; no new dependencies.",
				"The smallest change that makes the reproduction test pass. No unrelated refactoring.",
				"Fix the bug as the root cause says, with the smallest change, and run the tests."),
			mk("check", "Verify", BugCheckCmd,
				"What else to check",
				"e.g. Run the integration tests against the test database too.",
				"Run the reproduction test and the whole test suite; report it fixed only when both pass.",
				"Check the bug is fixed and nothing else broke, and write the release note."),
		}}
}

// LoadBugfix reads project's Bugfix workflow, or a new one with like's
// model and budget.
func LoadBugfix(root, project string, like *Workflow) (*Workflow, error) {
	id := BugfixID(project)
	if _, err := os.Stat(Path(root, id)); err == nil {
		return Load(root, id)
	}
	w := Bugfix()
	w.ID = id
	if like != nil {
		w.Model = like.Model
	}
	return w, nil
}

// LoadTrack reads project's workflow of track.
func LoadTrack(root, project, track string, like *Workflow) (*Workflow, error) {
	if track == TrackBugfix {
		return LoadBugfix(root, project, like)
	}
	if like != nil && !IsSpecKit(like.ID) {
		like = nil // a Bugfix workflow's budget and steps are not a Spec workflow's
	}
	return LoadProject(root, project, like, false)
}
