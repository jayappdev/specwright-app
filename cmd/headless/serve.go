package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/core"
)

// serve keeps the project open and runs its schedules and other triggers
// (files that change, flows that finish) until ctx ends: a background
// runner for when the app is closed. The app and the runner share the
// project's trigger claim (core/triggerowner.go), so a trigger fires in one
// of them only; while the app holds it, the runner waits and says so.
// It prints what fires and how each triggered run ends.
func serve(ctx context.Context, h *core.Hub, ws string, w io.Writer, asJSON bool) int {
	events, unsub := h.Bus.Subscribe(4096, func(e bus.Event) bool {
		switch e.Type {
		case "trigger.fired", "trigger.queued", "triggers.elsewhere", "triggers.here", "flow.state":
			return true
		}
		return false
	})
	defer unsub()
	say := func(kind, text string, data map[string]any) {
		if asJSON {
			b, _ := json.Marshal(map[string]any{"type": kind, "time": time.Now().Format(time.RFC3339), "summary": text, "data": data})
			fmt.Fprintln(w, string(b))
			return
		}
		fmt.Fprintf(w, "%s  %s\n", time.Now().Format("2006-01-02 15:04:05"), text)
	}
	say("serve.started", "Running the schedules and triggers of "+ws+". Stop with Ctrl-C.", map[string]any{"workspace": ws})
	ended := map[string]bool{} // triggered runs already reported
	triggered := map[string]bool{}
	for {
		select {
		case <-ctx.Done():
			say("serve.stopped", "Stopped. Runs still going were stopped, and the app takes the triggers over when it is open.", nil)
			return 0
		case e, ok := <-events:
			if !ok {
				return 0
			}
			// reportEnd says flow.ended once for a triggered run that has ended.
			reportEnd := func(id string) {
				if !triggered[id] || ended[id] {
					return
				}
				st, err := h.FlowRun(id)
				if err != nil || !flowEnded(st.Status) {
					return
				}
				ended[id] = true
				msg := fmt.Sprintf("%s: %s (run %s)", st.FlowName, st.Status, st.ID)
				if st.Error != "" {
					msg += ": " + st.Error
				}
				say("flow.ended", msg, map[string]any{"runId": st.ID, "flow": st.FlowID, "status": st.Status, "error": st.Error})
			}
			switch e.Type {
			case "flow.state":
				reportEnd(e.RunID)
			default:
				say(e.Type, e.Summary, e.Data)
				if e.Type == "trigger.fired" {
					if id, _ := e.Data["run"].(string); id != "" {
						triggered[id] = true
						// trigger.fired is published after the run starts, so a
						// short run can end before it; its last flow.state was
						// then skipped, and only this check reports its end.
						reportEnd(id)
					}
				}
			}
		}
	}
}
