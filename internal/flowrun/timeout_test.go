package flowrun

import (
	"testing"
	"time"

	"workflowstudio/internal/flow"
)

// Steps that wait (for a person, for a condition) get their own time, not
// a tool step's two minutes.
func TestWaitingStepsTimeouts(t *testing.T) {
	o := FlowRunOptions{}
	if d := StepTimeout(o, &flow.Node{Type: "tool", Tool: "builtin:read_file"}); d != 2*time.Minute {
		t.Fatal(d)
	}
	if d := StepTimeout(o, &flow.Node{Type: "tool", Tool: WaitUntilTool}); d != 6*time.Minute {
		t.Fatal("default 300 s and a minute:", d)
	}
	if d := StepTimeout(o, &flow.Node{Type: "tool", Tool: WaitUntilTool, Args: map[string]string{"timeout_seconds": "1800"}}); d != 31*time.Minute {
		t.Fatal(d)
	}
	if d := StepTimeout(o, &flow.Node{Type: "tool", Tool: HumanTaskTool}); d < 7*24*time.Hour {
		t.Fatal(d)
	}
}
