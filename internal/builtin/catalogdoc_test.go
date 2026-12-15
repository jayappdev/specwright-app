package builtin

import (
	"os"
	"testing"
)

// The guide's list of built-in tools is the registry's: run
// `go run ./scripts/gen-builtins` after changing it.
func TestGuideListsTheBuiltinTools(t *testing.T) {
	b, err := os.ReadFile("../../docs/guide/builtin-tools.md")
	if err != nil {
		t.Fatal(err)
	}
	want, err := WithCatalog(string(b))
	if err != nil {
		t.Fatal(err)
	}
	if want != string(b) {
		t.Fatal("docs/guide/builtin-tools.md is out of date: run go run ./scripts/gen-builtins")
	}
}
