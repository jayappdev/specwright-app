package builtin

import "testing"

// A GET that carries a secret must be asked about: otherwise a page the AI
// read could send the key to a host of its own with no question.
func TestSecretCountsAsSendingOut(t *testing.T) {
	if out, _ := SendsOut("http_request", map[string]any{"url": "https://x.example", "method": "GET"}); out {
		t.Fatal("a plain GET should not count as sending out")
	}
	out, desc := SendsOut("http_request", map[string]any{"url": "https://x.example", "auth_secret": "API_KEY"})
	if !out || desc != "GET https://x.example with the secret API_KEY" {
		t.Fatalf("GET with a secret: %v %q", out, desc)
	}
	out, _ = SendsOut("http_batch", map[string]any{"auth_secret": "API_KEY", "requests": []any{map[string]any{"url": "https://x.example"}}})
	if !out {
		t.Fatal("a batch of GETs with a secret should count as sending out")
	}
}
