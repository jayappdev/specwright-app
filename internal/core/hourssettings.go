package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"workflowstudio/internal/store"
)

// Hours saved that people set rather than the product: the spec workflow's
// hours per step (a team's own estimate) and the time an Ask AI answer
// saved, as the person who asked reports it.

// stepHoursFile: the team's hours per spec workflow step.
type stepHoursFile struct {
	Hours map[string]float64 `json:"hours"`
	SetBy string             `json:"setBy,omitempty"`
	SetAt time.Time          `json:"setAt,omitzero"`
}

var hoursMu sync.Mutex

func (h *Hub) stepHoursPath() string  { return filepath.Join(h.Store.Dir(), "hours-steps.json") }
func (h *Hub) selfReportPath() string { return filepath.Join(h.Store.Dir(), "hours-self.json") }

func (h *Hub) readStepHours() stepHoursFile {
	var f stepHoursFile
	if b, err := os.ReadFile(h.stepHoursPath()); err == nil {
		_ = json.Unmarshal(b, &f)
	}
	return f
}

// stepHours: the hours each step's first approval counts, the team's
// figure where it set one, else the default (HoursSaved).
func (h *Hub) stepHours() map[string]float64 {
	f := h.readStepHours()
	out := make(map[string]float64, len(HoursSaved))
	for s, v := range HoursSaved {
		out[s] = v
		if t, ok := f.Hours[s]; ok {
			out[s] = t
		}
	}
	return out
}

// SaveStepHours stores the team's hours per step; nil or empty goes back to
// the defaults. Every figure counts from then on, for past approvals too.
func (h *Hub) SaveStepHours(hours map[string]float64) (HoursRules, error) {
	hoursMu.Lock()
	defer hoursMu.Unlock()
	if len(hours) == 0 {
		if err := os.Remove(h.stepHoursPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return h.HoursSavedRules(), err
		}
		return h.HoursSavedRules(), nil
	}
	f := stepHoursFile{Hours: map[string]float64{}, SetAt: time.Now()}
	for s, v := range hours {
		if _, ok := HoursSaved[s]; !ok {
			return h.HoursSavedRules(), fmt.Errorf("%q is not a spec workflow step", s)
		}
		if v < 0 || v > 1000 {
			return h.HoursSavedRules(), fmt.Errorf("%s: give between 0 and 1,000 hours", stepTitle(s))
		}
		f.Hours[s] = v
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	f.SetBy = gitUserName(ctx, os.Environ())
	cancel()
	b, _ := json.MarshalIndent(f, "", "  ")
	if err := os.WriteFile(h.stepHoursPath(), b, 0o600); err != nil {
		return h.HoursSavedRules(), err
	}
	return h.HoursSavedRules(), nil
}

// selfReport: the minutes an Ask AI answer saved, as its asker said.
type selfReport struct {
	Minutes int       `json:"minutes"`
	At      time.Time `json:"at"`
}

func (h *Hub) selfReports() map[string]selfReport {
	m := map[string]selfReport{}
	if b, err := os.ReadFile(h.selfReportPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// SelfReportLimit: the most an answer can be said to have saved (8 h).
const SelfReportLimit = 480

// ReportTimeSaved records how many minutes an Ask AI answer saved, as the
// person who asked says (0 takes it back). Metrics counts it as
// self-reported.
func (h *Hub) ReportTimeSaved(runID string, minutes int) (RunHours, error) {
	if minutes < 0 || minutes > SelfReportLimit {
		return RunHours{}, fmt.Errorf("give between 0 and %d minutes", SelfReportLimit)
	}
	ents, err := h.Store.LedgerEntries()
	if err != nil {
		return RunHours{}, err
	}
	ok := false
	for _, e := range ents {
		if e.RunID == runID && runID != "" && sourceOf(e) == srcAsk {
			ok = true
			break
		}
	}
	if !ok {
		return RunHours{}, errors.New("only a finished Ask AI answer can be counted")
	}
	hoursMu.Lock()
	m := h.selfReports()
	if minutes == 0 {
		delete(m, runID)
	} else {
		m[runID] = selfReport{Minutes: minutes, At: time.Now()}
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	err = os.WriteFile(h.selfReportPath(), b, 0o600)
	hoursMu.Unlock()
	if err != nil {
		return RunHours{}, err
	}
	return h.RunHoursSaved(runID)
}

// hoursCfg: the figures people set, read once per Metrics call.
type hoursCfg struct {
	step map[string]float64
	self map[string]selfReport
}

func (h *Hub) hoursCfg() hoursCfg { return hoursCfg{step: h.stepHours(), self: h.selfReports()} }

// selfHours: the hours an Ask AI entry's asker reported, once per run.
func (c hoursCfg) selfHours(e store.LedgerEntry, seen map[string]bool) float64 {
	if sourceOf(e) != srcAsk || e.RunID == "" || seen[e.RunID] {
		return 0
	}
	r, ok := c.self[e.RunID]
	if !ok {
		return 0
	}
	seen[e.RunID] = true
	return float64(r.Minutes) / 60
}
