package core

// Knowledge triggers (flow.OnKnowledge): a flow starts when a knowledge
// base is indexed or published. Indexing fires from IndexKnowledgeBase,
// publishing from PublishKnowledge (a real run, not a preview), whoever
// started it: you, the builder, a flow's knowledge tools or save_knowledge.

import (
	"encoding/json"
	"fmt"
	"strings"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/kbbuild"
	"workflowstudio/internal/textutil"
)

// onKnowledgeEvent starts the flows whose knowledge triggers watch kb for
// event. extra: the event's own values ({{trigger.entries}},
// {{trigger.report}}).
func (h *Hub) onKnowledgeEvent(root, kb, event string, extra map[string]string) {
	if root == "" || !h.rootIs(root) || !h.ownsTriggers(root) {
		return
	}
	list, err := flow.List(root)
	if err != nil {
		return
	}
	name := kb
	if i := slicesIndex(h.loadKBs(root), kb); i >= 0 {
		name = h.loadKBs(root)[i].Name
	}
	vars := map[string]string{"kb": kb, "kbname": name, "event": event}
	for k, v := range extra {
		vars[k] = v
	}
	ts := h.triggers(root)
	for _, sum := range list {
		f, err := h.forTriggers(root, sum.ID)
		if err != nil || f.IsChatflow() {
			continue
		}
		for _, t := range f.Triggers {
			if t.Kind != "knowledge" || !t.Enabled || t.Knowledge == nil || !t.Knowledge.Matches(kb, event) {
				continue
			}
			now := triggerNow()
			// a flow this trigger started, which indexes or publishes the
			// same knowledge base, would start itself again and again
			if h.kbTriggerLive(f.ID, kb) {
				ts.mu.Lock()
				ts.current(trigKey(f.ID, t.ID), t, now).LastError = fmt.Sprintf("skipped at %s: a run it started is still going, and starting again would loop", now.Format("Jan 2 15:04"))
				_ = ts.save()
				ts.mu.Unlock()
				continue
			}
			ts.mu.Lock()
			ts.current(trigKey(f.ID, t.ID), t, now)
			ts.mu.Unlock()
			h.startTriggered(root, f, t, fmt.Sprintf("%s %s", name, event), vars, nil, 0)
		}
	}
}

// kbTriggerLive says a run of flowID that a knowledge trigger on kb
// started is still going.
func (h *Hub) kbTriggerLive(flowID, kb string) bool {
	h.mu.RLock()
	var runs []*flowRun
	for _, fr := range h.flowRuns {
		runs = append(runs, fr)
	}
	h.mu.RUnlock()
	for _, fr := range runs {
		st := fr.Snapshot()
		if st.FlowID == flowID && st.Trial == nil && slicesContains(flowLive, st.Status) &&
			st.Options.Trigger != nil && st.Options.Trigger.Kind == "knowledge" && st.Options.Trigger.Vars["kb"] == kb {
			return true
		}
	}
	return false
}

// kbPublishedVars: what a publish gives its triggers: how many entries
// went out, and the report as JSON (cut to a size an input can hold).
func kbPublishedVars(rep kbbuild.Report) map[string]string {
	n := 0
	seen := map[string]bool{}
	for _, o := range rep.Outcomes {
		if o.Action != "fail" && o.Action != "skip" && o.Entry != "" && !seen[o.Entry] {
			seen[o.Entry] = true
			n++
		}
	}
	b, _ := json.Marshal(rep)
	return map[string]string{"entries": fmt.Sprint(n), "report": textutil.Clip(strings.TrimSpace(string(b)), 20000)}
}
