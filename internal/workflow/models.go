package workflow

// The model each step needs when the app picks (Workflow.AutoModels).
// Most steps run on the agent's everyday model; the ones whose reasoning
// the steps after them build on (requirements, design, the root cause,
// the upgrade inventory, the data mapping, the slice plan) on its most
// capable one. frontend/src/views/workflow/models.js lists the same
// commands, for the step header.

const (
	TierStrong   = "strong"   // the agent's most capable model
	TierEveryday = "everyday" // the agent's everyday ("balanced") model
)

var strongCmds = map[string]bool{
	"/speckit.specify": true, "/speckit.plan": true,
	CauseCmd: true, ChangeSpecCmd: true, ChangePlanCmd: true,
	InventoryCmd: true, MapCmd: true, SlicesCmd: true,
}

// StepTier: the model a step runs on when the app picks.
func StepTier(cmd string) string {
	if strongCmds[cmd] {
		return TierStrong
	}
	return TierEveryday
}

// CheckedCmd reports a step that changes code on the everyday model and
// that the app checks when it is done: the build and the tests (only the
// build for Reproduce, whose new test fails on purpose). If the check
// fails, the most capable model makes one more pass. Next slice has a
// check of its own (core/slicetest.go).
func CheckedCmd(cmd string) (check, buildOnly bool) {
	switch cmd {
	case "/speckit.implement", ChangeDoCmd, FixCmd, CharacterizeCmd:
		return true, false
	case ReproduceCmd:
		return true, true
	}
	return false, false
}
