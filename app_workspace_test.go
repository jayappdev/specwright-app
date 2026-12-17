package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An import reads the chosen file in Go; a file too large for an import
// says so instead of being read whole.
func TestReadTextFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "check.flow.json")
	if err := os.WriteFile(p, []byte(`{"id":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := readTextFile(p)
	if err != nil || f.Name != "check.flow.json" || f.Text != `{"id":"x"}` {
		t.Fatalf("got %+v, %v", f, err)
	}
	if err := os.Truncate(p, maxOpenText+1); err != nil {
		t.Fatal(err)
	}
	if _, err := readTextFile(p); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err %v", err)
	}
}
