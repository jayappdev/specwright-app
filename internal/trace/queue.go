package trace

// Item tracking (design §3.4, §9a): where each item stands in each phase,
// kept in trace.json with the item. Clarify, Plan and Tasks track the
// requirements, decided by checks on the documents (Check); Implement
// tracks the tasks, done when a run reports them verified or the person
// accepts them. The app (core queue.go) runs the phases; this file has the
// states and the rules.

import (
	"slices"
	"strings"
	"time"
)

// Item states in a phase.
const (
	Queued  = "queued"  // waiting
	Running = "running" // a run is working on it
	Review  = "review"  // the run finished; the person (or the done check) accepts it
	Done    = "done"    // accepted
	Failed  = "failed"  // the run failed; run it again or waive it
	Waived  = "waived"  // left out on purpose, with a reason
)

// Phase is an item's place in one phase's queue.
type Phase struct {
	State string `json:"state"`
	Run   string `json:"run,omitempty"`  // the last run on it
	Runs  int    `json:"runs,omitempty"` // how many runs it took
	Note  string `json:"note,omitempty"` // what is missing, the waiver's reason, the redo's feedback, why it failed
	// Verified: the run reported its build and tests passed (spec_report),
	// with Evidence ("mvn test: 14 passed")
	Verified bool     `json:"verified,omitempty"`
	Evidence string   `json:"evidence,omitempty"`
	Files    []string `json:"files,omitempty"` // what the run changed for it
	// Tests and Coverage: what Verify ran for a requirement, and the line
	// coverage (percent) it reported
	Tests    []string  `json:"tests,omitempty"`
	Coverage *float64  `json:"coverage,omitempty"`
	By       string    `json:"by,omitempty"` // who accepted or waived it: "you", "the done check"
	At       time.Time `json:"at"`
}

// Closed reports whether a state ends the item's part in the phase.
func Closed(state string) bool { return state == Done || state == Waived }

// PhaseOf is an item's state in a phase (queued when it has none).
func (it Item) PhaseOf(phase string) Phase {
	if p := it.Phases[phase]; p != nil {
		return *p
	}
	return Phase{State: Queued}
}

// SetPhase records an item's state in a phase. It reports whether the
// item exists.
func (t *File) SetPhase(id, phase string, p Phase) bool {
	for i := range t.Items {
		if t.Items[i].ID == id {
			if t.Items[i].Phases == nil {
				t.Items[i].Phases = map[string]*Phase{}
			}
			if old := t.Items[i].Phases[phase]; old != nil && p.Runs == 0 {
				p.Runs = old.Runs
			}
			t.Items[i].Phases[phase] = &p
			return true
		}
	}
	return false
}

// AddCode records files a task changed (its code links), once each.
func (t *File) AddCode(id string, files []string) bool {
	for i := range t.Items {
		if t.Items[i].ID != id {
			continue
		}
		changed := false
		for _, f := range files {
			f = strings.TrimPrefix(strings.TrimSpace(f), "./")
			if f != "" && !slices.Contains(t.Items[i].Code, f) {
				t.Items[i].Code = append(t.Items[i].Code, f)
				changed = true
			}
		}
		return changed
	}
	return false
}

// reopen puts an item whose text changed back in the queue of every phase
// it was done or under review in.
func reopen(it *Item, at time.Time) {
	for name, p := range it.Phases {
		if p.State == Done || p.State == Review {
			it.Phases[name] = &Phase{State: Queued, Note: "changed since it was " + p.State, At: at, Runs: p.Runs}
		}
	}
}

// Tracked are the phases whose items are tracked.
var Tracked = []string{"clarify", "plan", "tasks", "implement", "verify"}

// QueueItems are a phase's items, in order: Implement's tasks (tasks.md
// order); the requirements for Clarify, Plan and Tasks. Removed,
// superseded and obsolete items are out.
func QueueItems(t File, phase string) []Item {
	var out []Item
	for _, it := range t.Items {
		if !it.Active() {
			continue // removed, superseded or obsolete
		}
		if phase == "implement" && it.Kind == "task" || phase != "implement" && it.Kind == "requirement" { // verify: the requirements
			out = append(out, it)
		}
	}
	if phase == "implement" {
		sortTasks(out)
	}
	return out
}

// Check is a requirement's check in Clarify, Plan or Tasks: whether the
// documents now do what the phase must, and what is missing when not.
// ears is the requirement's EARS check; row its traceability row.
func Check(phase string, ears *EARS, row Row, m Matrix) (bool, string) {
	switch phase {
	case "clarify":
		if ears != nil {
			for _, f := range ears.Findings {
				if f.Level == "error" {
					return false, f.Message
				}
			}
		}
		return true, ""
	case "plan":
		if !m.HasPlan {
			return false, "no plan.md yet"
		}
		if len(row.Design) == 0 {
			return false, "no design element satisfies it"
		}
		return true, ""
	case "tasks":
		switch {
		case !m.HasTasks:
			return false, "no tasks.md yet"
		case len(row.Tasks) == 0:
			return false, "no task builds it"
		case len(row.Tests) == 0:
			return false, "no test task"
		}
		return true, ""
	}
	return false, ""
}

// sortTasks orders tasks as tasks.md lists them (by line).
func sortTasks(items []Item) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].Line < items[j-1].Line; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

// Next is the next item to run in a phase: the first one queued or failed
// earlier in tasks.md order. (Failed ones are not retried by themselves:
// they come back only when queued again.)
func Next(items []Item, phase string) (Item, bool) {
	for _, it := range items {
		if it.PhaseOf(phase).State == Queued {
			return it, true
		}
	}
	return Item{}, false
}

// Complete reports whether every item of a phase is done or waived, and
// how many are still open.
func Complete(items []Item, phase string) (bool, int) {
	open := 0
	for _, it := range items {
		if !Closed(it.PhaseOf(phase).State) {
			open++
		}
	}
	return open == 0, open
}

// SyncDone marks tasks ticked [X] in tasks.md done in the implement queue
// when they have no state yet there (work done before the queue, or by
// hand). It reports whether anything changed.
func SyncDone(t *File, at time.Time) bool {
	changed := false
	for i := range t.Items {
		it := &t.Items[i]
		if it.Kind == "task" && it.Done && it.Removed.IsZero() {
			if p := it.Phases["implement"]; p == nil {
				t.SetPhase(it.ID, "implement", Phase{State: Done, By: "ticked in tasks.md", At: at})
				changed = true
			}
		}
	}
	return changed
}
