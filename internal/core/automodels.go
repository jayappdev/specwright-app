package core

import (
	"slices"
	"strings"

	"flowwright/internal/agent"
	"flowwright/internal/workflow"
)

// stepModel: the model a step of the open workflow runs on. Reading steps
// (Discover, Root cause, Inventory, Map) and slice steps (Next slice and
// its check) have models of their own; when none is chosen and Auto is
// on, the agent's everyday model ("balanced") instead of the workflow's.
// The other steps (planning, design, the last check) keep the workflow's
// model. Callers hold h.mu.
func (h *Hub) stepModel(cmd, model string) string {
	var own string
	switch {
	case workflow.ReadOnlyCmd(cmd):
		own = h.wf.ReadModel
	case slices.Contains(sliceLoop, cmd):
		own = h.wf.SliceModel
	default:
		return model
	}
	if own != "" {
		return own
	}
	if h.wf.AutoModels && model != "auto" { // Copilot's own Auto picks per request already
		if m := h.everydayModel(); m != "" {
			return m
		}
	}
	return model
}

// everydayModel: the agent's "balanced" model (an alias that follows the
// latest version first, then a Sonnet), "" when it lists none.
func (h *Hub) everydayModel() string {
	drv, err := h.Agents.Get(h.agentName)
	if err != nil {
		return ""
	}
	ml, ok := drv.(agent.ModelLister)
	if !ok {
		return ""
	}
	var pick *agent.ModelInfo
	rank := func(m agent.ModelInfo) int {
		switch {
		case m.Alias:
			return 2
		case strings.Contains(strings.ToLower(m.ID), "sonnet"):
			return 1
		}
		return 0
	}
	ms := ml.Models(h.ctx)
	for i, m := range ms {
		if m.Tier == "balanced" && (pick == nil || rank(m) > rank(*pick)) {
			pick = &ms[i]
		}
	}
	if pick == nil {
		return ""
	}
	return pick.ID
}
