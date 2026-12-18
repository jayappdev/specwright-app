package main

// App methods: The flow designer and flow triggers. Split from app.go by area (M5); App
// itself, its start and its shutdown stay in app.go.

import (
	"time"
	"workflowstudio/internal/features"

	"workflowstudio/internal/core"
	"workflowstudio/internal/flow"
)

// --- flow designer ---

// Flows lists the project's flows.
func (a *App) Flows() ([]flow.Summary, error) { return ok(a.hub.Flows()) }

// LoadFlow reads a flow.
func (a *App) LoadFlow(id string) (*flow.Flow, error) { return ok(a.hub.LoadFlow(id)) }

// NewFlow creates an empty flow.
func (a *App) NewFlow(name string) (*flow.Flow, error) { return ok(a.hub.NewFlow(name)) }

// SaveFlow stores a flow and returns its check results.
func (a *App) SaveFlow(f flow.Flow) (core.FlowState, error) { return ok(a.hub.SaveFlow(f)) }

// RunFlowTests runs a saved flow's tests; TryFlowTests those of a flow as
// it is being edited; KeepRunAsTest saves a finished run as a test.
func (a *App) RunFlowTests(id string) ([]flow.TestResult, error) { return ok(a.hub.RunFlowTests(id)) }
func (a *App) TryFlowTests(f flow.Flow) []flow.TestResult        { return val(a.hub.TryFlowTests(f)) }
func (a *App) KeepRunAsTest(runID, name string) (core.FlowState, error) {
	return ok(a.hub.KeepRunAsTest(runID, name))
}

// DeleteFlow removes a flow.
func (a *App) DeleteFlow(id string) error { return a.hub.DeleteFlow(id) }

// ValidateFlow checks a flow.
func (a *App) ValidateFlow(f flow.Flow) []flow.Issue { return val(a.hub.ValidateFlow(f)) }

// ExportFlow returns a portable flow file.
func (a *App) ExportFlow(id string) (string, error) { return ok(a.hub.ExportFlow(id)) }

// ImportFlow adds an exported flow to the project.
func (a *App) ImportFlow(data string) (core.FlowState, error) { return ok(a.hub.ImportFlow(data)) }

// PreviewFlowStep runs a merge, transform or output step on sample data.
func (a *App) PreviewFlowStep(f flow.Flow, nodeID string, sample flow.Data) core.FlowPreview {
	return val(a.hub.PreviewFlowStep(f, nodeID, sample))
}

// FlowShapes works out what data every step of a flow gets and gives.
func (a *App) FlowShapes(f flow.Flow, samples map[string]string) map[string]flow.StepShape {
	return val(a.hub.FlowShapes(f, samples))
}

// ParseSchema reads a JSON Schema, or learns one from example JSON.
func (a *App) ParseSchema(text string) (*flow.Schema, error) { return ok(flow.ParseSchema(text)) }

// DesignFlows asks the AI designer for flow options (new, or improvements of a flow).
func (a *App) DesignFlows(r core.DesignRequest) (core.DesignResult, error) {
	if err := gate(features.Designer); err != nil {
		return core.DesignResult{}, err
	}
	return ok(a.hub.DesignFlows(r))
}

// --- triggers (schedules) ---

// FlowTriggers lists a flow's triggers with their state ("" = every flow's).
func (a *App) FlowTriggers(flowID string) ([]core.TriggerView, error) {
	return ok(a.hub.FlowTriggers(flowID))
}

// AllowFlowTriggers lets the flow's triggers start by themselves on this
// computer after its file changed outside Flow Studio.
func (a *App) AllowFlowTriggers(flowID string) error { return a.hub.AllowFlowTriggers(flowID) }

// PreviewSchedule lists a schedule's next run times.
func (a *App) PreviewSchedule(s flow.Schedule) ([]time.Time, error) {
	return ok(a.hub.PreviewSchedule(s))
}

// SaveTriggerSecrets keeps a trigger's secret values, encrypted on this computer.
func (a *App) SaveTriggerSecrets(flowID, triggerID string, values map[string]string) ([]string, error) {
	return ok(a.hub.SaveTriggerSecrets(flowID, triggerID, values))
}

// RunTriggerNow starts a trigger's run now.
func (a *App) RunTriggerNow(flowID, triggerID string) (core.FlowRunState, error) {
	return ok(a.hub.RunTriggerNow(flowID, triggerID))
}

// FlowSkills says which of a flow's agent skills exist.
func (a *App) FlowSkills(id string) (core.FlowSkillResult, error) { return ok(a.hub.FlowSkills(id)) }

// PublishFlowSkill writes a flow's skills for Claude Code and Copilot.
func (a *App) PublishFlowSkill(id string) (core.FlowSkillResult, error) {
	return ok(a.hub.PublishFlowSkill(id))
}

// RemoveFlowSkill deletes the skills Flow Studio wrote for a flow.
func (a *App) RemoveFlowSkill(id string) (core.FlowSkillResult, error) {
	return ok(a.hub.RemoveFlowSkill(id))
}
