package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A block with the marker's old words (SpecWright) is replaced, not
// added to, and a file left with two keeps one.
func TestUpsertBlockOldMarker(t *testing.T) {
	old := "<!-- SPECWRIGHT:BEGIN — managed by SpecWright (Choose input); edits inside this block are replaced -->\nold rules\n" + ctxEnd + "\n"
	for name, start := range map[string]string{
		"old words": "# Team\nKeep.\n\n" + old,
		"two":       "# Team\nKeep.\n\n" + old + "\n" + ctxBegin + "\nnewer\n" + ctxEnd + "\n",
	} {
		f := filepath.Join(t.TempDir(), "copilot-instructions.md")
		if err := os.WriteFile(f, []byte(start), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := upsertBlock(f, "R-1: Money is BigDecimal"); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(f)
		s := string(b)
		if strings.Count(s, ctxBeginPrefix) != 1 || !strings.HasPrefix(s, "# Team\nKeep.\n\n"+ctxBegin+"\nR-1") ||
			strings.Contains(s, "old rules") || strings.Contains(s, "newer") || !strings.HasSuffix(s, ctxEnd+"\n") {
			t.Fatalf("%s:\n%s", name, s)
		}
		if changed, _ := upsertBlock(f, "R-1: Money is BigDecimal"); changed {
			t.Fatal(name, ": changed again")
		}
	}
}

// A requirement's code and tests, as a Discover run writes them: links are
// their text, and a comma between line numbers does not split.
func TestSplitList(t *testing.T) {
	for in, want := range map[string]string{
		"[web.PortfolioValuationController](code-units/web.md#webportfoliovaluationcontroller) (`web/PortfolioValuationController.java:18,26`)": "web.PortfolioValuationController (web/PortfolioValuationController.java:18,26)",
		"`A#one`, `B#two`; C": "A#one|B#two|C",
		"a (b, c), d":         "a (b, c)|d",
		"No test":             "",
	} {
		if got := strings.Join(splitList(in), "|"); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
