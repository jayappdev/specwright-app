package extension

import (
	"os"
	"path/filepath"
	"testing"
)

// The agent runs in the project's folder: the MCP config's path must not
// be relative to this app's folder (a relative headless -store), or the
// agent cannot find it ("MCP config file not found").
func TestMCPConfigPathIsAbsolute(t *testing.T) {
	br, err := StartBridge(&prov{root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer br.Close()
	t.Chdir(t.TempDir())
	p, err := br.WriteMCPConfig(filepath.Join("history", "tmp"), false)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(p) {
		t.Fatalf("relative: %s", p)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
}
