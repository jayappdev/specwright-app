//go:build windows

package agent

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A prompt passed to an npm .cmd shim reaches the program whole: through
// cmd.exe it was cut at its first line break (and lost the flags after it),
// which left every Copilot chat on Windows with "No text answer".
func TestProcNpmShimKeepsArguments(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "node_modules", "@github", "copilot", "npm-loader.js")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("console.log(JSON.stringify(process.argv.slice(2)))\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(dir, "copilot.cmd")
	if err := os.WriteFile(shim, []byte(copilotShim), 0o644); err != nil {
		t.Fatal(err)
	}
	prompt := "First line\nSecond line & more | 100% \"quoted\" <tag> ^caret"
	var got []string
	_, _, err := proc{bin: shim, args: []string{"-p", prompt, "--output-format", "json"}, onLine: func(l string) {
		_ = json.Unmarshal([]byte(l), &got)
	}}.run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-p", prompt, "--output-format", "json"}
	if len(got) != len(want) {
		t.Fatalf("arguments %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("arguments %q, want %q", got, want)
		}
	}
}
