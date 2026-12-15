package core

import (
	"strings"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/workflow"
)

// stepModel: the model a step of the open workflow runs on. With Auto
// models on, the step's tier picks it (workflow.StepTier): the agent's
// most capable model, or its everyday one. Otherwise, and for an agent
// that lists no models, model (the workflow's, or the app's). Copilot's
// own "auto" picks per request already and is kept. Callers hold h.mu.
func (h *Hub) stepModel(cmd, model string) string {
	if h.wf == nil || !h.wf.AutoModels || model == "auto" {
		return model
	}
	if m := h.tierModel(workflow.StepTier(cmd)); m != "" {
		return m
	}
	return model
}

// reviewModel: the model persona reviews run on: the everyday one with
// Auto models on (they only read, and a person decides after them).
// Callers hold h.mu.
func (h *Hub) reviewModel(model string) string {
	if h.wf == nil || !h.wf.AutoModels || model == "auto" {
		return model
	}
	if m := h.tierModel(workflow.TierEveryday); m != "" {
		return m
	}
	return model
}

// tierModel: the agent's model for a tier, "" when it lists none. The
// most capable: the first "best" alias (one that follows the latest
// version), else the first "best". The everyday: a "balanced" alias, then
// a Sonnet, then any "balanced".
func (h *Hub) tierModel(tier string) string {
	drv, err := h.Agents.Get(h.agentName)
	if err != nil {
		return ""
	}
	ml, ok := drv.(agent.ModelLister)
	if !ok {
		return ""
	}
	// only the models the account has not refused (modelfallback.go)
	skip := h.unavailableModels(h.agentName)
	var ms []agent.ModelInfo
	for _, m := range ml.Models(h.ctx) {
		if !skip[m.ID] {
			ms = append(ms, m)
		}
	}
	if m := pickTier(ms, tier); m != nil {
		return m.ID
	}
	return ""
}

func pickTier(ms []agent.ModelInfo, tier string) *agent.ModelInfo {
	want, rank := "balanced", func(m agent.ModelInfo) int {
		switch {
		case m.Alias:
			return 2
		case strings.Contains(strings.ToLower(m.ID), "sonnet"):
			return 1
		}
		return 0
	}
	if tier == workflow.TierStrong {
		want = "best"
		rank = func(m agent.ModelInfo) int {
			if m.Alias {
				return 1
			}
			return 0
		}
	}
	var pick *agent.ModelInfo
	for i, m := range ms {
		if m.Tier == want && (pick == nil || rank(m) > rank(*pick)) {
			pick = &ms[i]
		}
	}
	return pick
}
