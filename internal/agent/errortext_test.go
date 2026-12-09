package agent

import "testing"

// A tool error object shows its message, not map[code:… message:…].
func TestErrorText(t *testing.T) {
	obj := map[string]any{"code": "failure", "message": "MCP error -32601: method not found: resources/read"}
	if got := errorText(obj); got != "MCP error -32601: method not found: resources/read" {
		t.Fatal(got)
	}
	if got := errorText("plain"); got != "plain" {
		t.Fatal(got)
	}
	if got := errorText(map[string]any{"code": "x"}); got != `{"code":"x"}` {
		t.Fatal(got)
	}
}
