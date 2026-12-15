package main

// App methods: The Spec workflow: its steps, runs, approvals and harness. Split from app.go by area (M5); App
// itself, its start and its shutdown stay in app.go.

import (
	"workflowstudio/internal/bus"
	"workflowstudio/internal/core"
	"workflowstudio/internal/harness"
	"workflowstudio/internal/library"
	"workflowstudio/internal/store"
	"workflowstudio/internal/workflow"
)

// --- workflow ------------------------------------------------------------

func (a *App) Workflow() (*workflow.Workflow, error)  { return ok(a.hub.Workflow()) }
func (a *App) SaveWorkflow(w workflow.Workflow) error { return a.hub.SaveWorkflow(w) }
func (a *App) ResetWorkflow() error                   { return a.hub.ResetWorkflow() }
func (a *App) Compose(step, feedback string) (string, error) {
	return ok(a.hub.Compose(step, feedback))
}
func (a *App) RunStep(step string) (string, error) { return ok(a.hub.RunStep(step)) }

// RunPrompt runs a free-form playground prompt and returns the run id.
func (a *App) RunPrompt(prompt string, o core.PromptOptions) (string, error) {
	return ok(a.hub.RunPrompt(prompt, o))
}

// Decide answers a paused run's gate as a named person ("" = git's
// user.name). In the Spec workflow the decision is recorded first.
func (a *App) Decide(runID, kind, feedback, by string) error {
	return a.hub.DecideAs(runID, kind, feedback, by)
}
func (a *App) CancelRun(runID string) error { return a.hub.CancelRun(runID) }

// SliceProgress: how many slices of the work under way are done and left.
func (a *App) SliceProgress() (core.SliceProgress, error) { return ok(a.hub.SliceProgress()) }

// SteerRun sends an instruction to a running step's agent.
func (a *App) SteerRun(runID, text string) error { return a.hub.SteerRun(runID, text) }
func (a *App) Live() *core.LiveRun               { return val(a.hub.Live()) }

// MetricsValue: the hourly rate and prices behind Metrics' return on
// investment.
func (a *App) MetricsValue() core.ValueSettings { return val(a.hub.MetricsValue()) }

// SaveMetricsValue stores them.
func (a *App) SaveMetricsValue(v core.ValueSettings) (core.ValueSettings, error) {
	return ok(a.hub.SaveMetricsValue(v))
}

// RunHoursSaved is what a run added to hours saved, and how (History).
func (a *App) RunHoursSaved(runID string) (core.RunHours, error) {
	return ok(a.hub.RunHoursSaved(runID))
}

// SaveStepHours stores the team's hours per spec workflow step (empty: the
// defaults again).
func (a *App) SaveStepHours(hours map[string]float64) (core.HoursRules, error) {
	return ok(a.hub.SaveStepHours(hours))
}

// StepEstimate is what a step of the open workflow will cost (Copilot
// premium requests, or dollars from the history).
func (a *App) StepEstimate(step string) (core.Estimate, error) {
	return ok(a.hub.StepEstimate(step))
}

// EstimateWorkflow is what the steps not approved yet will cost.
func (a *App) EstimateWorkflow() (core.WorkflowEstimate, error) {
	return ok(a.hub.EstimateWorkflow())
}

// WorkflowSpend is what the open workflow's runs spent, all of them.
func (a *App) WorkflowSpend() (core.WorkflowSpend, error) { return ok(a.hub.WorkflowSpend()) }

// ModelMultipliers are the Copilot model multipliers set in Settings.
func (a *App) ModelMultipliers() map[string]float64 { return a.hub.ModelMultipliers() }

// SaveModelMultipliers sets them (0 or less removes a model).
func (a *App) SaveModelMultipliers(m map[string]float64) error {
	return a.hub.SaveModelMultipliers(m)
}

// ReportTimeSaved records the minutes an Ask AI answer saved, as its asker
// says (0 takes it back).
func (a *App) ReportTimeSaved(runID string, minutes int) (core.RunHours, error) {
	return ok(a.hub.ReportTimeSaved(runID, minutes))
}

// HoursSavedRules is how Metrics works out hours saved (its help page).
func (a *App) HoursSavedRules() core.HoursRules { return a.hub.HoursSavedRules() }

func (a *App) Runs(limit int) ([]store.Run, error)    { return ok(a.hub.Runs(limit)) }
func (a *App) AllRuns(limit int) ([]store.Run, error) { return ok(a.hub.AllRuns(limit)) }

// BringInFolder brings another folder's flows, knowledge bases, tools,
// connectors and skills into the shared library.
func (a *App) BringInFolder(dir string) (library.Report, error) { return a.hub.BringInFolder(dir) }
func (a *App) RunEvents(runID string) ([]bus.Event, error)      { return ok(a.hub.RunEvents(runID)) }

// RunEventsBrief is RunEvents with long values cut to about max characters
// (answers whole): for Ask AI, which shows a run rather than its record.
func (a *App) RunEventsBrief(runID string, max int) ([]bus.Event, error) {
	return ok(a.hub.RunEventsBrief(runID, max))
}
func (a *App) SearchHistory(q string, limit int) ([]store.Hit, error) {
	return ok(a.hub.SearchHistory(q, limit))
}

// lessons from reviews, and tool reliability (core/lessons.go, core/toolstats.go)
func (a *App) FlowLessons(flowID string) ([]store.Lesson, error) {
	return ok(a.hub.FlowLessons(flowID))
}
func (a *App) AddFlowLesson(flowID, step, text string) (store.Lesson, error) {
	return ok(a.hub.AddFlowLesson(flowID, step, text))
}
func (a *App) UpdateLesson(id int64, text string, off bool) error {
	return a.hub.UpdateLesson(id, text, off)
}
func (a *App) DeleteLesson(id int64) error                   { return a.hub.DeleteLesson(id) }
func (a *App) ToolStats() (map[string]store.ToolStat, error) { return ok(a.hub.ToolStats()) }

// the history database's size and copies; the trigger queue
func (a *App) HistoryDBInfo() store.DBInfo                 { return a.hub.Store.Info() }
func (a *App) BackupHistoryNow() (store.BackupFile, error) { return ok(a.hub.Store.Backup()) }
func (a *App) TriggerQueue() ([]core.QueueView, error)     { return ok(a.hub.TriggerQueue()) }
func (a *App) CancelQueued(id int64) error                 { return a.hub.CancelQueued(id) }
func (a *App) ToolArgExamples(tool string) ([]map[string]any, error) {
	return ok(a.hub.ToolArgExamples(tool))
}

// ---- the Spec workflow's harness (core harness.go) ----

// SpecHarness is a feature's harness: each step's people and document
// version, the record and the open proposals.
func (a *App) SpecHarness(feature string) (core.HarnessView, error) {
	return a.hub.SpecHarness(feature)
}

// AssignStep names who is responsible for a step and who approves it.
func (a *App) AssignStep(step string, responsible []string, approver, waiver string) (core.HarnessView, error) {
	return a.hub.AssignStep(step, responsible, approver, waiver)
}

// PersonaHistory is a persona's versions, what changed and the runs that used each.
func (a *App) PersonaHistory(id string) ([]core.PersonaVersion, error) {
	return a.hub.PersonaHistory(id)
}

// ReviewStep runs a Spec workflow step's reviews again.
func (a *App) ReviewStep(step string) (core.HarnessView, error) { return a.hub.ReviewStep(step) }

// DismissFinding sets a review's finding aside, as the step's approver.
func (a *App) DismissFinding(step, reviewID, findingID, by, reason string) (core.HarnessView, error) {
	return a.hub.DismissFinding(step, reviewID, findingID, by, reason)
}

// DecideWaiver approves or rejects the waiver for a departure from an
// enterprise standard in plan.md, as Plan's waiver approver.
func (a *App) DecideWaiver(standard string, approve bool, by, comment string) (core.HarnessView, error) {
	return a.hub.DecideWaiver(standard, approve, by, comment)
}

// Personas lists the Spec workflow's personas.
func (a *App) Personas() ([]harness.Persona, error) { return a.hub.Personas() }

// SetPersonaKnowledge sets a persona's knowledge bases (key knowledge) or
// standards (key standards), raising its version.
func (a *App) SetPersonaKnowledge(id, key string, ids []string) ([]harness.Persona, error) {
	return a.hub.SetPersonaKnowledge(id, key, ids)
}

// SavePersona saves a persona file in the project.
func (a *App) SavePersona(text string) ([]harness.Persona, error) { return a.hub.SavePersona(text) }

// ResetPersona goes back to a built-in persona.
func (a *App) ResetPersona(id string) ([]harness.Persona, error) { return a.hub.ResetPersona(id) }

// ApproveDoc approves a step's document again after it changed.
func (a *App) ApproveDoc(step, by, comment string) (core.HarnessView, error) {
	return a.hub.ApproveDoc(step, by, comment)
}

// People are the project's people.
func (a *App) People() ([]harness.Person, error) { return a.hub.People() }

// SavePeople saves the project's people.
func (a *App) SavePeople(ps []harness.Person) ([]harness.Person, error) { return a.hub.SavePeople(ps) }

// DecideProposal confirms or declines a superseded or obsolete proposal.
func (a *App) DecideProposal(feature, id string, confirm bool, by, note string) (core.HarnessView, error) {
	return a.hub.DecideProposal(feature, id, confirm, by, note)
}

// MarkObsolete marks a requirement superseded or obsolete, as a person.
func (a *App) MarkObsolete(feature, item, supersededBy, reason, by string) (core.HarnessView, error) {
	return a.hub.MarkObsolete(feature, item, supersededBy, reason, by)
}

// RunAllSlices runs Next slice and Verify slice, slice after slice,
// without stopping for approval, until every slice passed its check.
func (a *App) RunAllSlices() (*workflow.Workflow, error) { return ok(a.hub.RunAllSlices()) }

// SetSliceCommands: while Run all slices is on, its steps run the build
// check's commands and read-only git commands without asking.
func (a *App) SetSliceCommands(on bool) (*workflow.Workflow, error) {
	return ok(a.hub.SetSliceCommands(on))
}

// StopSliceLoop stops Run all slices after the step under way.
func (a *App) StopSliceLoop() (*workflow.Workflow, error) { return ok(a.hub.StopSliceLoop()) }

// SetSliceAside sets slice n's failed check aside to revisit later, or
// takes it back so Next slice fixes it next (n 0: every slice set aside).
func (a *App) SetSliceAside(n int, aside bool) (core.SliceProgress, error) {
	return ok(a.hub.SetSliceAside(n, aside))
}
