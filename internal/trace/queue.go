package trace

// Queue state (design §3.4, M3): where each item stands in a phase's queue,
// kept in trace.json with the item. The app (core queue.go) runs the
// queue; this file has the states and the rules.

import "time"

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
	State string    `json:"state"`
	Run   string    `json:"run,omitempty"`  // the last run on it
	Runs  int       `json:"runs,omitempty"` // how many runs it took
	Note  string    `json:"note,omitempty"` // the waiver's reason, the redo's feedback, why it failed, "changed"
	By    string    `json:"by,omitempty"`   // who accepted or waived it: "you", "the done check"
	At    time.Time `json:"at"`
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

// reopen puts an item whose text changed back in the queue of every phase
// it was done or under review in.
func reopen(it *Item, at time.Time) {
	for name, p := range it.Phases {
		if p.State == Done || p.State == Review {
			it.Phases[name] = &Phase{State: Queued, Note: "changed since it was " + p.State, At: at, Runs: p.Runs}
		}
	}
}

// QueueItems are the items of a phase's queue, in order: for implement,
// the tasks (tasks.md order); removed items are out.
func QueueItems(t File, phase string) []Item {
	var out []Item
	for _, it := range t.Items {
		if !it.Removed.IsZero() {
			continue
		}
		if phase == "implement" && it.Kind == "task" {
			out = append(out, it)
		}
	}
	sortTasks(out)
	return out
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
