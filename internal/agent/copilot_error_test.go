package agent

import (
	"testing"
)

// Copilot says why a run failed in a session.error event on stdout.
func TestCopilotSessionError(t *testing.T) {
	var logs []string
	p := &copilotJSON{emit: func(e Event) { logs = append(logs, e.Summary) }, names: map[string]string{}}
	p.line(`{"type":"session.error","data":{"errorType":"query","message":"Execution failed: Model \"claude-fable-5.2\" is not available."}}`)
	if p.errMsg != `Model "claude-fable-5.2" is not available.` || len(logs) != 1 {
		t.Fatalf("%q %v", p.errMsg, logs)
	}
	if m := cpUnavailableRE.FindStringSubmatch(p.errMsg); m == nil || m[1] != "claude-fable-5.2" {
		t.Fatal(m)
	}
}
