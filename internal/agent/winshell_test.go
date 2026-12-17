package agent

import (
	"strings"
	"testing"
)

// The PowerShell note is for Windows runs that may use the shell only.
func TestShellNote(t *testing.T) {
	if n := shellNote("windows", Request{}); !strings.Contains(n, "Get-ChildItem") || !strings.Contains(n, "glob") {
		t.Fatalf("note %q", n)
	}
	for _, c := range []struct {
		goos string
		req  Request
	}{{"linux", Request{}}, {"darwin", Request{}}, {"windows", Request{ReadOnly: true}}} {
		if n := shellNote(c.goos, c.req); n != "" {
			t.Fatalf("%s %+v: %q", c.goos, c.req, n)
		}
	}
}

// The other tests check prompts as given, on every OS.
func init() { hostOS = "test" }

// A -p run on Windows carries the note at the end of its prompt.
func TestCopilotArgsCarryTheShellNote(t *testing.T) {
	hostOS = "windows"
	t.Cleanup(func() { hostOS = "test" })
	a := (&Copilot{}).Args(Request{Prompt: "List the services"})
	if !strings.HasPrefix(a[1], "List the services\n\n") || !strings.HasSuffix(a[1], windowsShellNote) {
		t.Fatalf("prompt %q", a[1])
	}
	if a := (&Copilot{}).Args(Request{Prompt: "x", ReadOnly: true}); a[1] != "x" {
		t.Fatalf("read-only prompt %q", a[1])
	}
}
