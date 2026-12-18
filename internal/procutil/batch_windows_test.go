//go:build windows

package procutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A batch file in a folder with a space in its name, as npm.cmd is under
// C:\Program Files, runs and gets each argument whole. The script echoes
// %1 with its quotes on purpose: %~1 would strip them, and the & would
// then run as a command inside the script itself.
func TestBatchInFolderWithSpace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Program Files", "tool")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	bat := filepath.Join(dir, "echoargs.cmd")
	if err := os.WriteFile(bat, []byte("@echo off\r\necho [%1] [%2]\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := Command(bat, "a & b", "two words").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != `["a & b"] ["two words"]` {
		t.Fatalf("got %q", got)
	}
}
