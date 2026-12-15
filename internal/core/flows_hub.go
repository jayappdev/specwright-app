package core

// The Hub's side of the flows service (flows.go): the methods the app
// binds, which hand over to h.flows. The Hub itself is the service's
// workspace, tools and run history.

import "workflowstudio/internal/flow"

func (h *Hub) Flows() ([]flow.Summary, error)          { return h.flows.Flows() }
func (h *Hub) LoadFlow(id string) (*flow.Flow, error)  { return h.flows.LoadFlow(id) }
func (h *Hub) NewFlow(name string) (*flow.Flow, error) { return h.flows.NewFlow(name) }
func (h *Hub) SaveFlow(f flow.Flow) (FlowState, error) { return h.flows.SaveFlow(f) }
func (h *Hub) SetFlowTags(id string, tags []string) ([]string, error) {
	return h.flows.SetFlowTags(id, tags)
}
func (h *Hub) DeleteFlow(id string) error                { return h.flows.DeleteFlow(id) }
func (h *Hub) ValidateFlow(f flow.Flow) []flow.Issue     { return h.flows.ValidateFlow(f) }
func (h *Hub) ExportFlow(id string) (string, error)      { return h.flows.ExportFlow(id) }
func (h *Hub) ImportFlow(data string) (FlowState, error) { return h.flows.ImportFlow(data) }
func (h *Hub) FlowOps() map[string]any                   { return h.flows.FlowOps() }
func (h *Hub) PreviewFlowStep(f flow.Flow, nodeID string, sample flow.Data) FlowPreview {
	return h.flows.PreviewFlowStep(f, nodeID, sample)
}
func (h *Hub) FlowShapes(f flow.Flow, samples map[string]string) map[string]flow.StepShape {
	return h.flows.FlowShapes(f, samples)
}

// flowTools are the tools a flow can call (rename.go checks against them).
func (h *Hub) flowTools() []flow.ToolInfo { return h.flows.flowTools() }
