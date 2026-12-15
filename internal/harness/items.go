package harness

import (
	"fmt"

	"workflowstudio/internal/trace"
)

// ItemChanges are the record entries for what changed between two
// snapshots of a feature's items: added, reworded (with its new version),
// removed, or struck through by hand in the spec. Status changes confirmed
// in the app are recorded where they are decided, not here.
func ItemChanges(before, after []trace.Item, at func(trace.Item) Entry) []Entry {
	old := map[string]trace.Item{}
	for _, it := range before {
		old[it.ID] = it
	}
	var out []Entry
	add := func(it trace.Item, action, desc string) {
		e := at(it)
		e.Item, e.Action, e.Description, e.Hash = it.ID, action, desc, it.Hash
		e.Version = fmt.Sprint(max(it.Version, 1))
		out = append(out, e)
	}
	for _, it := range after {
		o, ok := old[it.ID]
		switch {
		case !ok:
			add(it, Created, it.Text)
		case o.Removed.IsZero() && !it.Removed.IsZero():
			add(it, Removed, "No longer in "+docOf(it))
		case o.Hash != it.Hash || !o.Removed.IsZero() && it.Removed.IsZero():
			add(it, Changed, it.Text)
		}
		if ok && o.Status != it.Status && it.Status != "" && it.StatusBy == "" {
			// struck through by hand in the spec
			a := ObsoleteAct
			if it.Status == trace.Superseded {
				a = SupersededAct
			}
			add(it, a, "Struck through in "+docOf(it)+by(it.SupersededBy)+reason(it.Reason))
		}
	}
	return out
}

func docOf(it trace.Item) string {
	if it.Doc != "" {
		return it.Doc
	}
	return "spec.md"
}

func by(id string) string {
	if id == "" {
		return ""
	}
	return ", superseded by " + id
}

func reason(r string) string {
	if r == "" {
		return ""
	}
	return ": " + r
}
