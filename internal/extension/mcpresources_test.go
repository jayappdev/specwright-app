package extension

import (
	"strings"
	"testing"
)

// Resources and prompts: empty lists, and a read that says to use the tools.
func TestMCPResources(t *testing.T) {
	for _, m := range []string{"resources/list", "resources/templates/list", "prompts/list"} {
		if res, err := handleMCP(nil, rpcReq{Method: m}); err != nil || res == nil {
			t.Fatalf("%s: %v %v", m, res, err)
		}
	}
	_, err := handleMCP(nil, rpcReq{Method: "resources/read"})
	if err == nil || err.Code == -32601 || !strings.Contains(err.Message, "tools") {
		t.Fatalf("%+v", err)
	}
}
