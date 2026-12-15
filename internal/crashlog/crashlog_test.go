package crashlog

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A process that panics leaves its reason in the crash file; Take moves it
// to crashes/ and returns it once.
func TestCrashIsKept(t *testing.T) {
	if os.Getenv("CRASHLOG_CHILD") != "" {
		Start(os.Getenv("CRASHLOG_DIR"), "app")
		var m map[string]int
		//lint:ignore SA5000 the crash is what this child process is for
		m["boom"] = 1 // panics: assignment to entry in nil map
		return
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=TestCrashIsKept")
	cmd.Env = append(os.Environ(), "CRASHLOG_CHILD=1", "CRASHLOG_DIR="+dir)
	if err := cmd.Run(); err == nil {
		t.Fatal("the child did not crash")
	}
	r := Take(dir)
	if r == nil || r.Kind != "app" || !strings.Contains(r.Text, "assignment to entry in nil map") || !strings.Contains(r.Text, "TestCrashIsKept") {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(r.Path); err != nil || filepath.Dir(r.Path) != filepath.Join(dir, "crashes") {
		t.Fatal(r.Path, err)
	}
	if again := Take(dir); again != nil {
		t.Fatalf("shown twice: %+v", again)
	}
}
