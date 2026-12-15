package extension

import (
	"os"
	"testing"

	"workflowstudio/internal/mcpclient/mcptest"
)

// TestMain lets this test binary also be an MCP server (mcptest) for the
// MCP tool tests.
func TestMain(m *testing.M) {
	mcptest.Serve()
	os.Exit(m.Run())
}
