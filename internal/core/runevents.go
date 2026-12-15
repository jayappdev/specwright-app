package core

import (
	"fmt"
	"unicode/utf8"

	"workflowstudio/internal/bus"
)

// RunEventsBrief is RunEvents for a screen that shows a run, not its full
// record: long values (the composed prompt, a tool's output) are cut to
// about max characters; the AI's answer (model.text) is kept whole. The
// desktop window gets every answer through one bridge, and a Condense job's
// runs each carry a whole knowledge-base section as their prompt: sent in
// full, opening such a conversation stalled the window for minutes. History
// still reads the full record (RunEvents).
func (h *Hub) RunEventsBrief(runID string, max int) ([]bus.Event, error) {
	evs, err := h.Store.Events(runID)
	if err != nil {
		return nil, err
	}
	if max <= 0 {
		max = 4000
	}
	return briefEvents(evs, max), nil
}

func briefEvents(evs []bus.Event, max int) []bus.Event {
	out := make([]bus.Event, len(evs))
	for i, e := range evs {
		out[i] = e
		if e.Type == "model.text" || len(e.Data) == 0 {
			continue
		}
		cut := false
		d := make(map[string]any, len(e.Data))
		for k, v := range e.Data {
			d[k] = clipValue(v, max, &cut)
		}
		if cut {
			d["clipped"] = true // the screen can say so and offer the full record
		}
		out[i].Data = d
	}
	return out
}

// clipValue cuts the strings in v (nested maps and lists too) to max characters.
func clipValue(v any, max int, cut *bool) any {
	switch x := v.(type) {
	case string:
		if len(x) <= max {
			return x
		}
		n := 0
		for i := range x { // cut on a character boundary
			if n == max {
				*cut = true
				return x[:i] + fmt.Sprintf("\n…(%d more characters: the full text is in History)", utf8.RuneCountInString(x[i:]))
			}
			n++
		}
		return x
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, y := range x {
			m[k] = clipValue(y, max, cut)
		}
		return m
	case []any:
		l := make([]any, len(x))
		for i, y := range x {
			l[i] = clipValue(y, max, cut)
		}
		return l
	}
	return v
}
