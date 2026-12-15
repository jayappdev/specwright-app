package core

// What a Spec workflow step will cost, before it runs. GitHub Copilot
// counts a premium request per prompt sent to its CLI, times the model's
// multiplier (tool calls within a run are free), so a step costs about
// its runs times the multiplier. Its runs: the step itself, a review per
// supporting persona at its gate, Discover's parts, Next slice's fix
// rounds and its last fix by the most capable model, Auto models' one
// more pass. The cost of a run: what this model's runs cost before (the
// usage history, once there are enough), else the multiplier set in
// Settings, else the one Copilot recorded for it (its session store,
// agent/copilotusage.go), else 1. For Claude, dollars, from the history only.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/harness"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/workflow"
)

// historyRuns: the runs of a model the history needs before its average
// is used
const historyRuns = 3

// Estimate is what a step, or the rest of the workflow, will cost.
type Estimate struct {
	Step  string   `json:"step,omitempty"`
	Title string   `json:"title,omitempty"`
	Unit  string   `json:"unit"` // "premium" (Copilot premium requests) | "usd" | "" (not known)
	Low   float64  `json:"low"`
	High  float64  `json:"high"`
	Model string   `json:"model,omitempty"`
	Runs  []string `json:"runs,omitempty"`  // what runs: "1 run", "2 reviews"…
	Basis string   `json:"basis,omitempty"` // where a run's cost comes from
}

// WorkflowEstimate is the steps not approved yet, and their sum.
type WorkflowEstimate struct {
	Estimate
	Steps []Estimate `json:"steps"`
}

// runCost: what one run of model costs (premium requests or dollars), and
// where that comes from.
type runCost struct {
	unit  string
	each  float64
	basis string
}

// costOf: the cost of a run of model on the current agent.
func (h *Hub) costOf(agentName, model string, hist map[string][]float64, mult map[string]float64) runCost {
	switch agentName {
	case "copilot":
		if xs := hist["copilot|"+model]; len(xs) >= historyRuns {
			return runCost{"premium", mean(xs), fmt.Sprintf("the average of your last %d runs of %s", len(xs), textutil.FirstNonEmpty(model, "the default model"))}
		}
		if m, ok := mult[model]; ok && model != "" {
			return runCost{"premium", m, fmt.Sprintf("%s's multiplier in Settings (%g×)", model, m)}
		}
		if m, ok := h.copilotMult()[model]; ok && model != "" {
			return runCost{"premium", m, fmt.Sprintf("%s's multiplier, as Copilot recorded it for your last run of it (%g×)", model, m)}
		}
		return runCost{"premium", 1, "1 premium request a run: " + textutil.FirstNonEmpty(model, "this model") + " has too few runs yet, and no multiplier in Settings"}
	case "claude":
		if xs := hist["claude|"+model]; len(xs) >= historyRuns {
			return runCost{"usd", mean(xs), fmt.Sprintf("the average of your last %d runs of %s", len(xs), textutil.FirstNonEmpty(model, "the default model"))}
		}
	}
	return runCost{}
}

func mean(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// usageHistory: the cost of each finished run, newest last, by agent and
// model ("copilot|gpt-5"): premium requests for Copilot, dollars
// otherwise. At most 20 of each.
func (h *Hub) usageHistory() map[string][]float64 {
	out := map[string][]float64{}
	es, err := h.Store.LedgerEntries()
	if err != nil {
		return out
	}
	for _, e := range es {
		if e.State == "cancelled" || e.State == "failed" {
			continue // stopped part way: not what a run costs
		}
		k := e.Agent + "|" + e.Model
		v := e.CostUSD
		if e.Agent == "copilot" {
			v = float64(e.PremiumRequests)
		}
		if v == 0 {
			continue // not counted (an older CLI, a mock)
		}
		out[k] = append(out[k], v)
		if len(out[k]) > 20 {
			out[k] = out[k][1:]
		}
	}
	return out
}

// stepRuns: how many runs a step makes, at least and at most, and what they
// are. Callers hold h.mu (read).
func (h *Hub) stepRuns(st workflow.Step) (low, high float64, what []string, reviews int) {
	low, high = 1, 1
	what = []string{"1 run"}
	if h.harnessOnLocked() {
		if r, ok := harness.Rule(st.ID); ok && len(r.Support) > 0 {
			reviews = len(r.Support)
			what = append(what, fmt.Sprintf("%d %s at its gate", reviews, countWord(reviews, "review", "reviews")))
		}
	}
	switch st.Cmd {
	case workflow.DiscoverCmd:
		dir := filepath.Join(h.root, filepath.FromSlash(h.profile.SpecProject))
		if !fileExists(filepath.Join(dir, baselineDir, "requirements.md")) {
			if n := len(discoverParts(projectModules(dir))); n >= 2 {
				low, high = float64(n+1), float64(n+1)
				what[0] = fmt.Sprintf("%d runs (%d parts, then the rest)", n+1, n)
			}
		}
	case workflow.SliceCmd:
		high = 1 + 2*sliceFixRounds + 1
		what = append(what, fmt.Sprintf("up to %d fix rounds, and a last fix by the most capable model", 2*sliceFixRounds))
	case workflow.SliceCheckCmd:
		low = 0
		what[0] = "0 or 1 run (the app checks it without AI first)"
	}
	if check, _ := workflow.CheckedCmd(st.Cmd); check && h.wf.AutoModels {
		high++
		what = append(what, "1 more by the most capable model if its checks fail")
	}
	return low, high, what, reviews
}

// estimateLocked: a step's estimate. Callers hold h.mu (read).
func (h *Hub) estimateLocked(st workflow.Step, hist map[string][]float64, mult map[string]float64) Estimate {
	model := h.stepModel(st.Cmd, textutil.FirstNonEmpty(h.wf.Model, h.model))
	low, high, what, reviews := h.stepRuns(st)
	e := Estimate{Step: st.ID, Title: st.Title, Model: model, Runs: what}
	c := h.costOf(h.agentName, model, hist, mult)
	if c.unit == "" {
		return e
	}
	e.Unit, e.Basis = c.unit, c.basis
	e.Low, e.High = low*c.each, high*c.each
	if reviews > 0 {
		rc := h.costOf(h.agentName, h.reviewModel(textutil.FirstNonEmpty(h.wf.Model, h.model)), hist, mult)
		if rc.unit == c.unit {
			e.Low += float64(reviews) * rc.each
			e.High += float64(reviews) * rc.each
		}
	}
	return e
}

// StepEstimate is what a step of the open workflow will cost.
func (h *Hub) StepEstimate(stepID string) (Estimate, error) {
	hist, mult := h.usageHistory(), h.multipliers()
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.wf == nil {
		return Estimate{}, fmt.Errorf("no workflow")
	}
	i := h.wf.Index(stepID)
	if i < 0 {
		return Estimate{}, fmt.Errorf("no step %q", stepID)
	}
	return round(h.estimateLocked(h.wf.Steps[i], hist, mult)), nil
}

// EstimateWorkflow is what the steps not approved yet will cost. With Run
// all slices on, Next slice and its check count once per slice left.
func (h *Hub) EstimateWorkflow() (WorkflowEstimate, error) {
	hist, mult := h.usageHistory(), h.multipliers()
	left := 0
	if p, err := h.SliceProgress(); err == nil {
		left = p.Left + len(p.Aside)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	var w WorkflowEstimate
	if h.wf == nil {
		return w, fmt.Errorf("no workflow")
	}
	w.Steps = []Estimate{}
	known := true
	for _, st := range h.wf.Steps {
		if st.Status == "done" && !(left > 0 && (st.Cmd == workflow.SliceCmd || st.Cmd == workflow.SliceCheckCmd)) {
			continue
		}
		e := h.estimateLocked(st, hist, mult)
		if left > 1 && h.wf.SliceLoop && (st.Cmd == workflow.SliceCmd || st.Cmd == workflow.SliceCheckCmd) {
			e.Low, e.High = e.Low*float64(left), e.High*float64(left)
			e.Runs = append(e.Runs, fmt.Sprintf("for each of the %d slices left", left))
		}
		e = round(e)
		w.Steps = append(w.Steps, e)
		if e.Unit == "" {
			known = false
			continue
		}
		// the sum of the rows as shown, so the total is what they add up to
		w.Unit = e.Unit
		w.Low += e.Low
		w.High += e.High
	}
	if !known {
		w.Basis = "some steps' models have no history yet: they are not counted"
	}
	w.Estimate = round(w.Estimate)
	return w, nil
}

// round: whole premium requests, dollars to the cent.
func round(e Estimate) Estimate {
	f := 1.0
	if e.Unit == "usd" {
		f = 100
	}
	e.Low = math.Round(e.Low*f) / f
	e.High = math.Round(e.High*f) / f
	return e
}

// --- multipliers -----------------------------------------------------------

// The multipliers of Copilot's models, as the person sets them in
// Settings (GitHub changes them; the app does not guess).
type multipliersFile struct {
	Multipliers map[string]float64 `json:"multipliers"`
	SetAt       time.Time          `json:"setAt,omitzero"`
}

var multMu sync.Mutex

func (h *Hub) multipliersPath() string { return filepath.Join(h.Store.Dir(), "model-multipliers.json") }

func (h *Hub) multipliers() map[string]float64 {
	multMu.Lock()
	defer multMu.Unlock()
	var f multipliersFile
	if b, err := os.ReadFile(h.multipliersPath()); err == nil {
		_ = json.Unmarshal(b, &f)
	}
	if f.Multipliers == nil {
		f.Multipliers = map[string]float64{}
	}
	return f.Multipliers
}

// ModelMultipliers are the Copilot model multipliers set in Settings.
func (h *Hub) ModelMultipliers() map[string]float64 { return h.multipliers() }

// SaveModelMultipliers sets them (a model with 0 or less is removed).
func (h *Hub) SaveModelMultipliers(m map[string]float64) error {
	f := multipliersFile{Multipliers: map[string]float64{}, SetAt: time.Now()}
	for k, v := range m {
		if k = strings.TrimSpace(k); k != "" && v > 0 {
			f.Multipliers[k] = v
		}
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	multMu.Lock()
	defer multMu.Unlock()
	return os.WriteFile(h.multipliersPath(), b, 0o644)
}

// copilotMultipliers: the multipliers Copilot recorded for its models (a
// variable, for the tests: the real one reads the person's Copilot store).
var copilotMultipliers = agent.CopilotMultipliers

func (h *Hub) copilotMult() map[string]float64 { return copilotMultipliers() }

// WorkflowSpend is what the open workflow's runs spent, every run of
// every step (reruns, rejected and failed runs, open items, reviews), since
// it was last started over.
type WorkflowSpend struct {
	Runs            int     `json:"runs"`
	PremiumRequests int     `json:"premiumRequests"`
	CostUSD         float64 `json:"costUSD"`
}

func (h *Hub) WorkflowSpend() (WorkflowSpend, error) {
	h.mu.RLock()
	if h.wf == nil {
		h.mu.RUnlock()
		return WorkflowSpend{}, fmt.Errorf("no workflow")
	}
	id, since, root := h.wf.ID, h.wf.Since, h.root
	h.mu.RUnlock()
	runs, err := h.Store.Runs(root, 0)
	if err != nil {
		return WorkflowSpend{}, err
	}
	var s WorkflowSpend
	for _, r := range runs {
		if r.Workflow != id || r.Started.Before(since) {
			continue
		}
		s.Runs++
		s.PremiumRequests += r.Usage.PremiumRequests
		s.CostUSD += r.Usage.CostUSD
	}
	return s, nil
}
