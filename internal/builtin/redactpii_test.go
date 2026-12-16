package builtin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRedactPII(t *testing.T) {
	b, root := box(t)
	in := "Ada Lovelace (ada@example.com, +44 20 7946 0958) paid with 4111 1111 1111 1111 from GB82 WEST 1234 5698 7654 32.\n" +
		"ada LOVELACE wrote again from ada@example.com at 10.0.0.12 on 2026-12-15; order 12345678, SSN 078-05-1120.\n" +
		"Not a card: 1234 5678 9012 3456. Not an IP: 999.1.1.1. Ticket ORD-77."
	out := call(t, b, "redact_pii", map[string]any{"text": in, "names": []any{"Ada Lovelace", "Ada"}, "terms": []any{"ORD-77"}, "mapping_path": ".pii/map.json"})
	for _, gone := range []string{"Lovelace", "ada@example.com", "7946", "4111", "GB82", "10.0.0.12", "078-05-1120", "ORD-77"} {
		if strings.Contains(out, gone) {
			t.Errorf("%q left in:\n%s", gone, out)
		}
	}
	for _, kept := range []string{"2026-12-15", "1234 5678 9012 3456", "999.1.1.1", "order 12345678"} {
		if !strings.Contains(out, kept) {
			t.Errorf("%q should stay:\n%s", kept, out)
		}
	}
	// the same person and address, the same placeholder
	if strings.Count(out, "[NAME_1]") != 2 || strings.Count(out, "[EMAIL_1]") != 2 {
		t.Errorf("consistent placeholders:\n%s", out)
	}
	// a later answer gets the originals back; a second call keeps numbering
	back := call(t, b, "redact_pii", map[string]any{"op": "restore", "text": "Write to [EMAIL_1] about [NAME_1].", "mapping_path": ".pii/map.json"})
	if back != "Write to ada@example.com about Ada Lovelace." {
		t.Errorf("restore: %q", back)
	}
	out2 := call(t, b, "redact_pii", map[string]any{"text": "bob@example.org and ada@example.com", "mapping_path": ".pii/map.json", "format": "json"})
	var r struct {
		Text   string
		Counts map[string]int
	}
	_ = json.Unmarshal([]byte(out2), &r)
	if r.Text != "[EMAIL_2] and [EMAIL_1]" || r.Counts["email"] != 2 {
		t.Errorf("%s", out2)
	}
	// Windows has no Unix modes: there the file is private through the user's folder.
	if st, _ := os.Stat(filepath.Join(root, ".pii", "map.json")); st == nil || (runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0) {
		t.Errorf("the mapping file should be private: %v", st)
	}
	// only some kinds
	if out := call(t, b, "redact_pii", map[string]any{"text": "x@y.io 10.1.2.3", "kinds": []any{"ip"}}); out != "x@y.io [IP_1]" {
		t.Errorf("%q", out)
	}
	if err := callErr(t, b, "redact_pii", map[string]any{"text": "x", "kinds": []any{"dna"}}); err == nil {
		t.Error("an unknown kind should fail")
	}
}
