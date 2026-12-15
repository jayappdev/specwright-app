package workflow

import (
	"os"
	"strings"
)

// Tracks: what a project's work is. Feature is the Spec workflow (GitHub
// Spec Kit: a new feature, spec first). The others change an existing
// project, and understand what exists before changing it: they start from
// the project's baseline (Discover: what it does now, as requirements,
// and its conventions), and each change keeps what must still hold.
//
//	bugfix     reproduce with a failing test, root cause, fix, verify
//	change     an enhancement: the change against the baseline, plan, implement, verify
//	refactor   pin today's behaviour with tests, plan, refactor, verify it is unchanged
//	modernize  inventory, pin behaviour, plan slices, then a slice at a time
//	migrate    map data and contracts, pin behaviour, plan slices and cutover,
//	           then a slice at a time, comparing old and new
//
// Each project has one workflow per track (<track>@<project>), with its own
// progress; the steps' guides are Workflow Studio's own (core/tracks.go).

// The track ids.
const (
	TrackFeature   = "feature"
	TrackBugfix    = "bugfix"
	TrackChange    = "change"
	TrackRefactor  = "refactor"
	TrackModernize = "modernize"
	TrackMigrate   = "migrate"
)

// The steps' commands: Workflow Studio's own, not Spec Kit's.
const (
	DiscoverCmd     = "/flowwright.discover"
	ReproduceCmd    = "/flowwright.reproduce"
	CauseCmd        = "/flowwright.cause"
	FixCmd          = "/flowwright.fix"
	BugCheckCmd     = "/flowwright.bugcheck"
	ChangeSpecCmd   = "/flowwright.change"
	ChangePlanCmd   = "/flowwright.plan-change"
	ChangeDoCmd     = "/flowwright.implement-change"
	ChangeCheckCmd  = "/flowwright.verify-change"
	CharacterizeCmd = "/flowwright.characterize"
	InventoryCmd    = "/flowwright.inventory"
	MapCmd          = "/flowwright.map"
	SlicesCmd       = "/flowwright.slices"
	SliceCmd        = "/flowwright.slice"
	SliceCheckCmd   = "/flowwright.verify-slice"
	CompareCmd      = "/flowwright.compare"
)

// TrackDef is one track.
type TrackDef struct {
	ID     string
	Name   string
	Folder string // where each piece of work keeps its documents: bugs | changes
	// Slices: the work is done a slice at a time; SliceFrom is the first
	// step of the loop
	SliceFrom string
	Budget    Budget
	Steps     []Step
}

func trackStep(id, title, cmd, ask, ph, tpl, input string) Step {
	return Step{ID: id, Title: title, Cmd: cmd, Ask: ask, Placeholder: ph, Template: tpl, Input: input,
		Options: Options{Rules: true, Global: true, Project: true, Diagrams: true}, Gate: true, Retries: 1, Status: "pending"}
}

func discoverStep() Step {
	return trackStep("discover", "Discover", DiscoverCmd, "Where to look closer (optional)",
		"e.g. The pricing module and its batch jobs matter most.",
		"Document the project as it is now: what it does, as requirements with their code and tests, each code unit (its purpose and what is special), a global index of the code, and its conventions. Change no code.",
		"Document the project as it is now (its baseline), or bring the baseline up to date.")
}

func verifyChangeStep() Step {
	return trackStep("verify", "Verify", ChangeCheckCmd, "What else to check",
		"e.g. Run the integration tests against the test database too.",
		"Run the whole suite; every requirement verified, every KEEP requirement still holding. Update the baseline.",
		"Verify every requirement of the change and that nothing that must hold broke; update the baseline.")
}

func characterizeStep(input string) Step {
	return trackStep("characterize", "Pin behaviour", CharacterizeCmd, "What to refactor and why (its behaviour stays the same)",
		"e.g. Split OrderService (2,000 lines) into pricing, stock and payment services; it is hard to change.",
		"Pin today's behaviour of the code in scope with tests that pass now. Change no production code.", input)
}

func slicesStep(cutover bool) Step {
	tpl := "Cut the work into small slices, each shippable on its own with the tests green."
	if cutover {
		tpl += " Add the cutover and rollback plan."
	}
	return trackStep("slices", "Plan slices", SlicesCmd, "Constraints for the slices",
		"e.g. One module per slice; the web layer last.", tpl,
		"Cut the work into small slices, in order, each shippable on its own.")
}

func sliceStep() Step {
	return trackStep("slice", "Next slice", SliceCmd, "Notes for this slice",
		"e.g. Keep the old endpoint working until the last slice.",
		"Do the next slice only; tick it off when its tests pass, and keep its changes even when they do not build yet.",
		"Do the next slice in slices.md.")
}

// Tracks are the tracks besides Feature, in the order the UI lists them.
var Tracks = []TrackDef{
	{ID: TrackBugfix, Name: "Bugfix", Folder: "bugs", Budget: Budget{MaxTokens: 1_000_000, MaxUSD: 5, MaxPremiumRequests: 15}, Steps: []Step{
		trackStep("reproduce", "Reproduce", ReproduceCmd,
			"The bug: what happens, what should happen, how to make it happen",
			"e.g. Placing an order with a 100% discount code fails with HTTP 500 instead of a free order. Ticket ORD-412; stack trace below.",
			"Reproduce it with a failing automated test before anything is changed. Change no production code.", ""),
		trackStep("cause", "Root cause", CauseCmd, "Where to look, or what you suspect",
			"e.g. Probably the price calculation in OrderPricing; it started after the discount release.",
			"Read-only: trace the failing test to the cause, with evidence. Name the smallest fix.",
			"Find the root cause of the reproduced bug, with evidence, and the smallest fix."),
		trackStep("fix", "Fix", FixCmd, "Constraints for the fix", "e.g. Keep the public API; no new dependencies.",
			"The smallest change that makes the reproduction test pass. No unrelated refactoring.",
			"Fix the bug as the root cause says, with the smallest change, and run the tests."),
		trackStep("check", "Verify", BugCheckCmd, "What else to check",
			"e.g. Run the integration tests against the test database too.",
			"Run the reproduction test and the whole test suite; report it fixed only when both pass.",
			"Check the bug is fixed and nothing else broke, and write the release note."),
	}},
	{ID: TrackChange, Name: "Change existing code", Folder: "changes", Budget: Budget{MaxTokens: 1_500_000, MaxUSD: 8, MaxPremiumRequests: 25}, Steps: []Step{
		discoverStep(),
		trackStep("specify", "Specify the change", ChangeSpecCmd, "The change: what should be different, and why",
			"e.g. Customers can pay part of an order with store credit; today it is card only.",
			"The change against the baseline: each requirement ADD, CHANGE, REMOVE or KEEP. At most 5 open questions.", ""),
		trackStep("plan", "Plan", ChangePlanCmd, "Constraints for the plan",
			"e.g. No database schema change in this release.",
			"The stack is fixed: follow the project's conventions. Files touched, impact, rollout and rollback, tasks tests first.",
			"Plan the change within the existing code: files, impact, rollout and rollback, and the tasks."),
		trackStep("implement", "Implement", ChangeDoCmd, "Scope for this pass",
			"e.g. Tasks T1 to T4 only.",
			"Task by task, tests first, running the related tests after each; tick each task.",
			"Implement the tasks in order, tests first."),
		verifyChangeStep(),
	}},
	{ID: TrackRefactor, Name: "Refactor", Folder: "changes", Budget: Budget{MaxTokens: 1_500_000, MaxUSD: 8, MaxPremiumRequests: 25}, Steps: []Step{
		discoverStep(),
		characterizeStep(""),
		trackStep("plan", "Plan", ChangePlanCmd, "Constraints for the plan",
			"e.g. Keep the public API; one package at a time.",
			"The target structure, in steps that each leave the tests green. Behaviour stays the same.",
			"Plan the refactoring in small steps that each leave the tests green; behaviour stays the same."),
		trackStep("implement", "Refactor", ChangeDoCmd, "Scope for this pass", "e.g. Steps T1 to T3 only.",
			"Step by step, running the pinning tests after each; no behaviour change.",
			"Refactor step by step as planned, the pinning tests passing after each."),
		verifyChangeStep(),
	}},
	{ID: TrackModernize, Name: "Modernize", Folder: "changes", SliceFrom: "slice", Budget: Budget{MaxTokens: 3_000_000, MaxUSD: 15, MaxPremiumRequests: 40}, Steps: []Step{
		discoverStep(),
		trackStep("inventory", "Inventory", InventoryCmd, "The target: what to modernize to",
			"e.g. Java 8 and Spring Boot 2.3 to Java 21 and Spring Boot 3.4; javax to jakarta.",
			"Current and target versions, upgrade paths, deprecated APIs in use, patterns to replace, risky areas.", ""),
		characterizeStep("Pin the behaviour of the code the inventory says will change."),
		slicesStep(false),
		sliceStep(),
		trackStep("check", "Verify slice", SliceCheckCmd, "What else to check",
			"e.g. Start the app and call the health endpoint.",
			"The whole suite and every pinning test pass after the slice.",
			"Verify the slice: the build, the whole suite and the pinning tests."),
	}},
	{ID: TrackMigrate, Name: "Migrate", Folder: "changes", SliceFrom: "slice", Budget: Budget{MaxTokens: 3_000_000, MaxUSD: 15, MaxPremiumRequests: 40}, Steps: []Step{
		discoverStep(),
		trackStep("map", "Map data and contracts", MapCmd, "From what to what",
			"e.g. Oracle 12 to PostgreSQL 16; the SOAP order API to REST v2, with the old one kept until cutover.",
			"Both sides' schemas and contracts, a mapping table old to new, what has no equivalent, how to compare.", ""),
		characterizeStep("Pin the behaviour of the code the mapping says will change."),
		slicesStep(true),
		sliceStep(),
		trackStep("compare", "Compare old and new", CompareCmd, "Inputs to compare on",
			"e.g. Last month's 200 orders from the staging export.",
			"Run old and new on the same inputs and diff the outputs; the whole suite passes.",
			"Compare old and new on the same inputs, and run the whole suite."),
	}},
}

// ReadOnlyCmd reports a track step that only reads the code and writes
// documents (no production code, no tests): Autopilot runs it without a
// gate.
func ReadOnlyCmd(cmd string) bool {
	switch cmd {
	case DiscoverCmd, CauseCmd, InventoryCmd, MapCmd:
		return true
	}
	return false
}

// TrackByID finds a track (nil for Feature or an unknown id).
func TrackByID(id string) *TrackDef {
	for i := range Tracks {
		if Tracks[i].ID == id {
			return &Tracks[i]
		}
	}
	return nil
}

// TrackWorkflowID is the workflow id of track for a project folder.
func TrackWorkflowID(track, project string) string {
	if track == "" || track == TrackFeature {
		return ProjectID(project)
	}
	if project == "" {
		return track
	}
	return track + "@" + project
}

// TrackOf is the track of workflow id.
func TrackOf(id string) string {
	t, _, _ := strings.Cut(id, "@")
	if TrackByID(t) != nil {
		return t
	}
	return TrackFeature
}

// IsTrack reports whether id is a workflow of a track besides Feature.
func IsTrack(id string) bool { return TrackOf(id) != TrackFeature }

// IsTrackCmd reports whether cmd is a track step's command.
func IsTrackCmd(cmd string) bool {
	for _, t := range Tracks {
		for _, s := range t.Steps {
			if s.Cmd == cmd {
				return true
			}
		}
	}
	return false
}

// NewTrack returns track's default workflow (nil for an unknown track).
func NewTrack(track string) *Workflow {
	t := TrackByID(track)
	if t == nil {
		return nil
	}
	w := &Workflow{Version: 1, ID: t.ID, Name: t.Name, Budget: t.Budget, Steps: make([]Step, len(t.Steps))}
	copy(w.Steps, t.Steps)
	return w
}

// The Bugfix track's names, kept for callers that need only it.
const BugfixName = "Bugfix"

// Bugfix returns the default Bugfix workflow.
func Bugfix() *Workflow { return NewTrack(TrackBugfix) }

// BugfixID is the Bugfix workflow id of a project folder.
func BugfixID(project string) string { return TrackWorkflowID(TrackBugfix, project) }

// IsBugfix reports whether id is a Bugfix workflow.
func IsBugfix(id string) bool { return TrackOf(id) == TrackBugfix }

// LoadTrack reads project's workflow of track: saved, or a new one (with
// like's model for a new track workflow; like's budget and steps only
// between Spec workflows).
func LoadTrack(root, project, track string, like *Workflow) (*Workflow, error) {
	if TrackByID(track) == nil {
		if like != nil && !IsSpecKit(like.ID) {
			like = nil
		}
		return LoadProject(root, project, like, false)
	}
	id := TrackWorkflowID(track, project)
	if _, err := os.Stat(Path(root, id)); err == nil {
		return Load(root, id)
	}
	w := NewTrack(track)
	w.ID = id
	if like != nil {
		w.Model = like.Model
	}
	return w, nil
}
