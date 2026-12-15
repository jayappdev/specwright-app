package textutil

import (
	"encoding/json"
	"os"
	"testing"
)

// The Go and JS content detectors give the same format for the same text:
// both check testdata/content-formats.json (the JS side in
// frontend/src/ContentView.test.js).
func TestContentExtSharedCases(t *testing.T) {
	b, err := os.ReadFile("../../testdata/content-formats.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct{ Text, Want string }
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.Cases {
		if got := ContentExt(c.Text); got != c.Want {
			t.Errorf("ContentExt(%q) = %s, want %s", c.Text, got, c.Want)
		}
	}
}
