package core

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// A baseline as Discover writes it, with the mistakes agents make: a
// wrong line, a missing file, a heading that is not there, a unit page
// not in the index, a requirement that does not exist.
func writeBaselineFixture(t *testing.T, root string) {
	t.Helper()
	w := func(p, s string) {
		abs := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w("src/orders/pricing.go", strings.Repeat("// line\n", 40))
	w("src/orders/store.go", strings.Repeat("// line\n", 10))
	w("baseline/requirements.md", "# Requirements\n\n- EX-001 When an order is placed, the system shall price it.\n- EX-002 …\n")
	w("baseline/code-units/orders.md", "# orders\n\n### orders.OrderPricing\n\nWhere: src/orders/pricing.go:12\n\n### orders.Store\n\nWhere: src/orders/store.go:3\n\n### orders.Forgotten\n\nNot in the index.\n")
	w("baseline/index.md", `# Index of the code

## Modules

| Module | Path | What it is for | Page |
|---|---|---|---|
| orders | src/orders/ | Placing and pricing orders | [orders](code-units/orders.md) |

## Code units

| Unit | Kind | Where | What it does | Requirements | Tests |
|------|------|-------|--------------|--------------|-------|
| [orders.OrderPricing](code-units/orders.md#ordersorderpricing) | struct | `+"`src/orders/pricing.go:12`"+` | Prices an order \| with discounts | EX-001 | pricing_test.go::TestPrice, pricing_test.go::TestDiscount |
| [orders.Store](code-units/orders.md#ordersstore) | struct | src/orders/store.go:99 | Saves orders | EX-009 | no test |
| [orders.Ghost](code-units/orders.md#ordersghost) | func | src/orders/ghost.go:1 | Gone | | |

## Coverage

All of orders; billing not yet (too large for one run).
`)
	w("baseline/glossary.md", "# Glossary\n\n| Term | Meaning | Other names | Code units | Requirements |\n|---|---|---|---|---|\n| Order | What a customer buys | purchase | [orders.OrderPricing](code-units/orders.md#ordersorderpricing) | EX-001 |\n| Ledger | Money in and out | | billing.Ledger | |\n")
}

func TestReadCodeMap(t *testing.T) {
	root := t.TempDir()
	writeBaselineFixture(t, root)
	m := readCodeMap(root, "")
	if !m.Exists || len(m.Modules) != 1 || len(m.Units) != 3 || len(m.Glossary) != 2 {
		t.Fatalf("%+v", m)
	}
	u := m.Units[0]
	if u.ID != "orders.OrderPricing" || u.File != "src/orders/pricing.go" || u.Line != 12 || u.Doc != "baseline/code-units/orders.md" || u.DocLine != 3 ||
		u.Summary != "Prices an order | with discounts" || len(u.Tests) != 2 || u.Requirements[0] != "EX-001" || u.Module != "Code units" {
		t.Fatalf("%+v", u)
	}
	if m.Modules[0].Name != "orders" || m.Modules[0].Doc != "baseline/code-units/orders.md" || m.Modules[0].Units != 3 {
		t.Fatalf("%+v", m.Modules[0])
	}
	if !strings.Contains(m.Coverage, "billing not yet") {
		t.Fatal(m.Coverage)
	}
	if g := m.Glossary[0]; g.Term != "Order" || g.Aliases != "purchase" || g.Units[0] != "orders.OrderPricing" {
		t.Fatalf("%+v", g)
	}
	want := []string{
		"orders.Store src/orders/store.go:99: the file has 10 lines",
		"orders.Store EX-009: EX-009 is not in requirements.md",
		"orders.Ghost src/orders/ghost.go: the file does not exist",
		"orders.Ghost code-units/orders.md#ordersghost: no heading #ordersghost",
		"orders.Forgotten: this unit is not in index.md",
		"Ledger billing.Ledger: no code unit billing.Ledger in index.md",
	}
	var got []string
	for _, p := range m.Problems {
		got = append(got, strings.TrimSpace(p.Unit+" "+p.Link)+": "+p.Why)
	}
	if len(got) != len(want) {
		t.Fatalf("problems:\n%s", strings.Join(got, "\n"))
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Fatalf("problem %d = %q, want %q", i, got[i], want[i])
		}
	}
	if m.Problems[4].Doc != "baseline/code-units/orders.md" || m.Problems[4].Line != 11 {
		t.Fatalf("%+v", m.Problems[4])
	}
	fb := codeMapFeedback(m)
	if !strings.Contains(fb, "6 problems") || !strings.Contains(fb, "index.md:14: orders.Store src/orders/store.go:99: the file has 10 lines") || !strings.Contains(fb, "change no code") {
		t.Fatal(fb)
	}
}

// Pages a script wrote with fields it did not have: "undefined" in the
// index and on a unit page is a problem Discover is asked to fix.
func TestCodeMapFindsUndefinedFields(t *testing.T) {
	root := t.TempDir()
	writeBaselineFixture(t, root)
	idx := filepath.Join(root, "baseline", "index.md")
	b, _ := os.ReadFile(idx)
	_ = os.WriteFile(idx, []byte(strings.Replace(string(b), "| struct | src/orders/store.go:99 | Saves orders |", "| undefined | src/orders/store.go:9 | undefined |", 1)), 0o644)
	page := filepath.Join(root, "baseline", "code-units", "orders.md")
	b, _ = os.ReadFile(page)
	_ = os.WriteFile(page, []byte(string(b)+"\n### undefined\n\n- **Purpose:** undefined\n- Who uses it: `null`\n- Notes: returns undefined when the order is empty\n"), 0o644)
	var got []string
	for _, p := range readCodeMap(root, "").Problems {
		if strings.Contains(p.Why, "undefined") || strings.Contains(p.Why, "null") {
			got = append(got, path.Base(p.Doc)+": "+p.Why)
		}
	}
	want := []string{
		`index.md: its "kind" says undefined: write it from the code`,
		`index.md: its "what it does" says undefined: write it from the code`,
		`orders.md: a unit is named undefined: write its id from the code`,
		`orders.md: its "Purpose" says undefined: write it from the code`,
		`orders.md: its "Who uses it" says null: write it from the code`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s", strings.Join(got, "\n"))
	}
	if fb := codeMapFeedback(readCodeMap(root, "")); !strings.Contains(fb, "not with a script") {
		t.Fatal(fb)
	}
}

// No index yet: an empty map, not an error.
func TestReadCodeMapNone(t *testing.T) {
	m := readCodeMap(t.TempDir(), "svc")
	if m.Exists || m.Path != "svc/baseline" || m.Units == nil || m.Problems == nil {
		t.Fatalf("%+v", m)
	}
}

// What a real Discover run wrote: ranges of requirements, and words that
// name no test.
func TestCellLists(t *testing.T) {
	if got := strings.Join(reqIDsIn("EX-001–EX-003, EX-009; EX-010-012 and EX-020 to EX-021"), " "); got != "EX-001 EX-002 EX-003 EX-010 EX-011 EX-012 EX-020 EX-021 EX-009" {
		t.Fatal(got)
	}
	if got := listCell("tests/test_money.py; indirect"); len(got) != 1 || got[0] != "tests/test_money.py" {
		t.Fatalf("%q", got)
	}
	if got := listCell("no test"); len(got) != 0 {
		t.Fatalf("%q", got)
	}
}

func TestSplitRow(t *testing.T) {
	got := splitRow("| [a|b](x.md#a) | `c|d` | e \\| f |")
	if len(got) != 3 || got[0] != "[a|b](x.md#a)" || got[1] != "`c|d`" || got[2] != "e | f" {
		t.Fatalf("%q", got)
	}
}
