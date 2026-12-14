package agent

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestVersionIsCachedUntilTheBinaryChanges(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	bin := filepath.Join(dir, "fake")
	write := func(v string) {
		script := "#!/bin/sh\necho x >> " + count + "\necho " + v + "\n"
		if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	calls := func() int { b, _ := os.ReadFile(count); return strings.Count(string(b), "x") }
	write("1.0")
	if !NeedsProbe(bin) {
		t.Fatal("a new binary needs a probe")
	}
	if v := version(CachedOnly(context.Background()), bin); v != "" || calls() != 0 {
		t.Fatalf("cached-only asked the binary: %q, %d calls", v, calls())
	}
	if v := version(context.Background(), bin); v != "1.0" {
		t.Fatalf("version = %q", v)
	}
	if v := version(CachedOnly(context.Background()), bin); v != "1.0" || calls() != 1 || NeedsProbe(bin) {
		t.Fatalf("second ask: %q, %d calls", v, calls())
	}
	write("2.0.0") // another size: asked again
	if v := version(context.Background(), bin); v != "2.0.0" || calls() != 2 {
		t.Fatalf("after change: %q, %d calls", v, calls())
	}
}
