package core

// Models the account cannot use. An agent's CLI lists every model it
// knows (Copilot: `copilot help config`), not the ones the person's plan
// or organization offers, so Auto models can pick one the account does
// not have. The agent refuses it before any request (nothing is spent);
// the app remembers the model for a week and Auto picks the next one of
// the tier, and a run on Auto goes on with it at once.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/workflow"
)

const unavailableFor = 7 * 24 * time.Hour

var unavailMu sync.Mutex

func (h *Hub) unavailablePath() string {
	return filepath.Join(h.Store.Dir(), "unavailable-models.json")
}

// unavailable: agent → model → when the agent refused it.
func (h *Hub) readUnavailable() map[string]map[string]time.Time {
	out := map[string]map[string]time.Time{}
	if b, err := os.ReadFile(h.unavailablePath()); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

// unavailableModels: the models agentName refused in the last week.
func (h *Hub) unavailableModels(agentName string) map[string]bool {
	unavailMu.Lock()
	defer unavailMu.Unlock()
	out := map[string]bool{}
	for m, at := range h.readUnavailable()[agentName] {
		if time.Since(at) < unavailableFor {
			out[m] = true
		}
	}
	return out
}

// markUnavailable remembers that agentName refused model.
func (h *Hub) markUnavailable(agentName, model string) {
	if agentName == "" || model == "" {
		return
	}
	unavailMu.Lock()
	defer unavailMu.Unlock()
	all := h.readUnavailable()
	if all[agentName] == nil {
		all[agentName] = map[string]time.Time{}
	}
	all[agentName][model] = time.Now()
	if b, err := json.MarshalIndent(all, "", "  "); err == nil {
		_ = os.WriteFile(h.unavailablePath(), b, 0o644)
	}
}

// modelFallback stands in front of the agent for one run: when the agent
// refuses the run's model, it is remembered, and on Auto models the run
// goes on with the tier's next model (once).
type modelFallback struct {
	agent.Driver
	h     *Hub
	agent string
	tier  string
	auto  bool
}

func (h *Hub) modelFallbackFor(cmd string) func(agent.Driver) agent.Driver {
	h.mu.RLock()
	name := h.agentName
	auto := h.wf != nil && h.wf.AutoModels
	h.mu.RUnlock()
	tier := workflow.StepTier(cmd)
	return func(d agent.Driver) agent.Driver {
		return &modelFallback{Driver: d, h: h, agent: name, tier: tier, auto: auto}
	}
}

func (f *modelFallback) Run(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	res, err := f.Driver.Run(ctx, req, emit)
	var mu *agent.ModelUnavailableError
	if err == nil || !errors.As(err, &mu) {
		return res, err
	}
	f.h.markUnavailable(f.agent, mu.Model)
	if !f.auto {
		return res, fmt.Errorf("%w. This account cannot use %s: pick another model, or Auto", err, mu.Model)
	}
	f.h.mu.RLock()
	next := f.h.tierModel(f.tier)
	f.h.mu.RUnlock()
	if next == "" || next == mu.Model {
		return res, err
	}
	emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("%s is not available on this account: running on %s instead (Auto models will skip %s for a week)", mu.Model, next, mu.Model)})
	req.Model = next
	return f.Driver.Run(ctx, req, emit)
}
