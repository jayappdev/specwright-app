package builtin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readRoot(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

func TestApplyEditsAcrossFiles(t *testing.T) {
	b, root := box(t)
	out := call(t, b, "apply_edits", map[string]any{"changes": []any{
		map[string]any{"path": "web/app.ts", "edits": []any{map[string]any{"old_text": "placeOrder(id: string)", "new_text": "placeOrder(id: string, qty = 1)"}}},
		map[string]any{"path": "web/qty.ts", "content": "export const MAX = 9;\n"},
		map[string]any{"path": "README.md", "old_text": "TODO: write docs", "new_text": "Run it."},
		map[string]any{"path": "debug.log", "delete": true},
	}})
	if !strings.Contains(out, "Changed 4 files.") || !strings.Contains(out, "== web/qty.ts: created (1 line)") || !strings.Contains(out, "+ export function placeOrder(id: string, qty = 1) {") || !strings.Contains(out, "debug.log: deleted") {
		t.Fatalf("result:\n%s", out)
	}
	if !strings.Contains(readRoot(t, root, "web/app.ts"), "qty = 1") || readRoot(t, root, "web/qty.ts") != "export const MAX = 9;\n" ||
		readRoot(t, root, "README.md") != "# Orders\n\nRun it.\n" || readRoot(t, root, "debug.log") != "<missing>" {
		t.Fatal("not every change was written")
	}
}

// One change that does not apply leaves every file as it was.
func TestApplyEditsAllOrNothing(t *testing.T) {
	b, root := box(t)
	before := readRoot(t, root, "web/app.ts")
	for name, changes := range map[string][]any{
		"an edit that does not match": {
			map[string]any{"path": "web/app.ts", "old_text": "placeOrder", "new_text": "order"},
			map[string]any{"path": "README.md", "old_text": "not in the file", "new_text": "x"},
		},
		"a file changed twice": {
			map[string]any{"path": "web/app.ts", "old_text": "placeOrder", "new_text": "order"},
			map[string]any{"path": "./web/app.ts", "old_text": "fetch", "new_text": "get"},
		},
		"creating a file that exists": {
			map[string]any{"path": "web/app.ts", "old_text": "placeOrder", "new_text": "order"},
			map[string]any{"path": "README.md", "content": "new"},
		},
		"a path outside the workspace": {
			map[string]any{"path": "web/app.ts", "old_text": "placeOrder", "new_text": "order"},
			map[string]any{"path": "../evil.txt", "content": "x"},
		},
		"deleting a missing file": {
			map[string]any{"path": "web/app.ts", "old_text": "placeOrder", "new_text": "order"},
			map[string]any{"path": "nope.txt", "delete": true},
		},
	} {
		_, err := b.Call(context.Background(), "apply_edits", map[string]any{"changes": changes})
		if err == nil || !strings.Contains(err.Error(), "nothing was written") {
			t.Errorf("%s: %v", name, err)
		}
		if readRoot(t, root, "web/app.ts") != before {
			t.Fatalf("%s: web/app.ts was changed", name)
		}
	}
}

// When a write fails after others succeeded, those are put back.
func TestApplyEditsRollsBack(t *testing.T) {
	b, root := box(t)
	before := readRoot(t, root, "web/app.ts")
	_, err := b.Call(context.Background(), "apply_edits", map[string]any{"changes": []any{
		map[string]any{"path": "web/app.ts", "old_text": "placeOrder", "new_text": "order"},
		map[string]any{"path": "web/new.ts", "content": "x"},
		map[string]any{"path": "README.md/inside.txt", "content": "README.md is a file, so this cannot be written"},
	}})
	if err == nil || !strings.Contains(err.Error(), "were put back") {
		t.Fatalf("want a write failure that was rolled back, got %v", err)
	}
	if readRoot(t, root, "web/app.ts") != before || readRoot(t, root, "web/new.ts") != "<missing>" {
		t.Fatal("the earlier changes were not put back")
	}
}

func TestApplyEditsDryRun(t *testing.T) {
	b, root := box(t)
	before := readRoot(t, root, "web/app.ts")
	out := call(t, b, "apply_edits", map[string]any{"dry_run": true, "changes": []any{
		map[string]any{"path": "web/app.ts", "old_text": "placeOrder", "new_text": "order"},
	}})
	if !strings.Contains(out, "Dry run, nothing written: 1 file would change.") || readRoot(t, root, "web/app.ts") != before {
		t.Fatalf("dry run:\n%s", out)
	}
	if _, err := b.Call(context.Background(), "apply_edits", map[string]any{}); err == nil {
		t.Error("no changes should be refused")
	}
}
