package builtin

import (
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// fakeKey is built at run time so this file itself holds no token-shaped
// string for a scanner to report.
var fakeKey = "gh" + "p_" + "aB3dE5fG7hI9jK1lM3nO5pQ7rS9tU1vW3xY5"

func TestSecretScanChange(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	b, root := box(t)
	writeFiles(t, root, map[string]string{"config.yml": "name: shop\nold_token: " + fakeKey + "\n"})
	gitCommitAll(t, root)
	// the committed key is not part of the change; the new lines are
	writeFiles(t, root, map[string]string{
		"config.yml": "name: shop\nold_token: " + fakeKey + "\ndb: postgres://shop:Qz7!vR2mK9@db:5432/shop\n+++ a line that looks like a header\n",
		"new.env":    "API_KEY=\"" + fakeKey + "\"\nTEST_KEY=\"" + fakeKey + "\" # secret-scan: ignore\n",
	})
	var r ScanResult
	if err := json.Unmarshal([]byte(call(t, b, "secret_scan", map[string]any{"format": "json"})), &r); err != nil {
		t.Fatal(err)
	}
	if r.Scanned != "change" || len(r.Findings) != 2 {
		t.Fatalf("%+v", r)
	}
	got := map[string]string{}
	for _, f := range r.Findings {
		got[f.Path+":"+strconv.Itoa(f.Line)] = f.Rule
		if strings.Contains(f.Masked, fakeKey[6:]) || strings.Contains(f.Masked, "vR2mK9") {
			t.Errorf("not masked: %s", f.Masked)
		}
	}
	if got["config.yml:3"] != "url-password" || got["new.env:1"] != "github" {
		t.Fatalf("findings %v", got)
	}
	text := call(t, b, "secret_scan", map[string]any{})
	if !strings.Contains(text, "Found 2 possible secrets in the change") || !strings.Contains(text, "config.yml:3:") {
		t.Fatalf("text:\n%s", text)
	}
	if err := callErr(t, b, "secret_scan", map[string]any{"fail": true}); err == nil || !strings.Contains(err.Error(), "new.env:1:") {
		t.Fatalf("fail: %v", err)
	}
	// a whole file, including what is committed
	if out := call(t, b, "secret_scan", map[string]any{"path": "config.yml"}); !strings.Contains(out, "config.yml:2:12 GitHub token: ghp_…") {
		t.Fatalf("file:\n%s", out)
	}
	// nothing in the box's own files
	if out := call(t, b, "secret_scan", map[string]any{"path": "src"}); !strings.HasPrefix(out, "No secrets found in the folder") {
		t.Fatalf("folder:\n%s", out)
	}
}

func TestAddedLines(t *testing.T) {
	diff := "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1 +1,2 @@\n-old\n+new\n++++ looks like a header\n@@ -9,0 +10 @@\n+ten\ndiff --git a/y b/y\n--- a/y\n+++ /dev/null\n@@ -1 +0,0 @@\n-gone\n"
	h := addedLines(diff)
	if len(h) != 2 || h[0].path != "x" || h[0].first != 1 || len(h[0].lines) != 2 || h[0].lines[1] != "+++ looks like a header" || h[1].first != 10 || h[1].lines[0] != "ten" {
		t.Fatalf("%+v", h)
	}
}
