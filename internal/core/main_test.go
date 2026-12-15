package core

import (
	"context"
	"os"
	"testing"
	"time"

	"workflowstudio/internal/extension"
	"workflowstudio/internal/mcpclient/mcptest"
)

// A permission prompt nobody answers in a test fails it in seconds rather
// than waiting the app's ten minutes: a test that should answer one sets an
// asker (SetPermissionAsker).
func TestMain(m *testing.M) {
	// this binary is also the fake MCP server of mcpservers_test.go
	mcptest.Serve()
	if os.Getenv("FLOWWRIGHT_TEST_SLEEP") == "1" { // another Workflow Studio, for claim tests
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	AskPermissionTimeout = 3 * time.Second
	// not the person's own Copilot store
	copilotMultipliers = func() map[string]float64 { return nil }
	osNotify = func(string, string) {} // no OS notifications from the tests (attention_test.go records them)
	os.Exit(m.Run())
}

// allowAgentActions answers yes to every permission prompt, for tests that
// play an agent whose actions a person approves.
func allowAgentActions(h *Hub) {
	h.SetPermissionAsker(func(context.Context, extension.PermissionRequest) extension.PermissionAnswer {
		return extension.PermissionAnswer{Allow: true}
	})
}

// setTriggerClock gives the trigger scheduler a fake clock for this test.
func setTriggerClock(t *testing.T, f func() time.Time) {
	t.Helper()
	triggerClock.Store(&f)
	t.Cleanup(func() { triggerClock.Store(nil) })
}
