package core

import "workflowstudio/internal/flowrun"

// The run's state and the run itself live in internal/flowrun; these names
// keep the rest of core (and the app's API) unchanged.
type (
	FlowRunOptions  = flowrun.FlowRunOptions
	FlowRunChat     = flowrun.FlowRunChat
	ReusedStep      = flowrun.ReusedStep
	ForEach         = flowrun.ForEach
	FlowStepState   = flowrun.FlowStepState
	FlowOutputState = flowrun.FlowOutputState
	FlowReview      = flowrun.FlowReview
	FlowRunState    = flowrun.FlowRunState
	FlowDecision    = flowrun.FlowDecision
	FlowChoice      = flowrun.FlowChoice
	ImproveRound    = flowrun.ImproveRound
	RunTrigger      = flowrun.RunTrigger
	FlowTrial       = flowrun.FlowTrial
	TrialStep       = flowrun.TrialStep
	flowRun         = flowrun.Run
	pairedResult    = flowrun.PairedResult
)

var (
	errFlowStopped = flowrun.ErrStopped
	clip           = flowrun.Clip
	stepStates     = flowrun.StepStates
)
