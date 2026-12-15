package workflow

import (
	"testing"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/loop"
)

// The app's own commands between the agent's turns (a slice's build and
// tests, then a fix) are not the agent repeating itself: the same reply
// on every fix round is no loop. Without them, it is.
func TestCheckLoopAppCommandsStartAfresh(t *testing.T) {
	reply := agent.Event{Type: "model.text", Data: map[string]any{"text": "I fixed the failing test in OrderService."}}
	app := agent.Event{Type: "tool.call", Data: map[string]any{"tool": "run_command", "id": "a", "args": map[string]any{"command": "mvn test"}, "by": "app"}}
	d := loop.New(loop.Config{})
	for i := 0; i < 6; i++ {
		if v := checkLoop(d, reply); v != nil {
			t.Fatalf("round %d: %s", i, v.Reason)
		}
		_ = checkLoop(d, app)
	}
	d = loop.New(loop.Config{})
	var v *loop.Verdict
	for i := 0; i < 3 && v == nil; i++ {
		v = checkLoop(d, reply)
	}
	if v == nil {
		t.Fatal("the same reply three times in a row is a loop")
	}
}
