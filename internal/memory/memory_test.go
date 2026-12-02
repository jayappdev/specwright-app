package memory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func open(t *testing.T) *DB {
	t.Helper()
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, ".codegen"), 0o755)
	d, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

// Repeats merge (counted), forgotten stays forgotten, a guess seen again is kept.
func TestRememberMerges(t *testing.T) {
	d := open(t)
	for i := 0; i < 3; i++ {
		if err := d.Remember(Memory{Flow: "sales-qa", Family: "sales-qa", Kind: Action, Text: "Query sales", Detail: `{"region":"EU"}`}); err != nil {
			t.Fatal(err)
		}
	}
	_ = d.Remember(Memory{Flow: "sales-qa", Family: "sales-qa", Kind: Action, Text: "Query sales", Detail: `{"region":"US"}`})
	top, _ := d.Top("sales-qa", Action, 1, 5)
	if len(top) != 2 || top[0].Uses != 3 || top[0].Detail != `{"region":"EU"}` {
		t.Fatalf("%+v", top)
	}
	// a guess, seen again, is kept
	_ = d.Remember(Memory{Family: "sales-qa", Flow: "sales-qa", Kind: Preference, Text: "Amounts in €", Status: Guessed})
	p, _ := d.Top("sales-qa", Preference, 1, 5)
	if p[0].Status != Guessed {
		t.Fatal(p[0].Status)
	}
	_ = d.Remember(Memory{Family: "sales-qa", Flow: "sales-qa", Kind: Preference, Text: "amounts  in €", Status: Guessed})
	p, _ = d.Top("sales-qa", Preference, 1, 5)
	if len(p) != 1 || p[0].Status != Kept || p[0].Uses != 2 {
		t.Fatalf("%+v", p)
	}
	// forgotten: not listed, not learned again
	f := Forgotten
	_ = d.Set(p[0].ID, &f, nil, nil)
	_ = d.Remember(Memory{Family: "sales-qa", Flow: "sales-qa", Kind: Preference, Text: "Amounts in €"})
	if p, _ = d.Top("sales-qa", Preference, 1, 5); len(p) != 0 {
		t.Fatalf("a forgotten memory came back: %+v", p)
	}
	if all, _ := d.List("sales-qa", 10); len(all) != 3 {
		t.Fatalf("%d", len(all))
	}
	// another family sees nothing of these
	if o, _ := d.Top("other", Action, 1, 5); len(o) != 0 {
		t.Fatal("families mixed")
	}
}

// Search: key words, prefix match, one family, kinds asked, a limit.
func TestSearch(t *testing.T) {
	d := open(t)
	_ = d.Remember(Memory{Family: "f", Flow: "f", Kind: Recipe, Topic: "revenue by region", Text: "Which region has the most revenue?", Detail: "SELECT region, sum(revenue) FROM sales GROUP BY 1"})
	_ = d.Remember(Memory{Family: "f", Flow: "f", Kind: Recipe, Topic: "returns", Text: "How many orders were returned?"})
	_ = d.Remember(Memory{Family: "g", Flow: "g", Kind: Recipe, Text: "Revenue in another flow"})
	got, err := d.Search("f", "What is the revenue for each region please?", []string{Recipe}, 3)
	if err != nil || len(got) != 1 || !strings.HasPrefix(got[0].Detail, "SELECT region") {
		t.Fatalf("%+v %v", got, err)
	}
	if got, _ = d.Search("f", "the of and", []string{Recipe}, 3); len(got) != 0 {
		t.Fatal("stop words matched")
	}
	if got, _ = d.Search("f", "revenu", []string{Action}, 3); len(got) != 0 {
		t.Fatal("kind filter")
	}
}

func TestArgsSigAndKeywords(t *testing.T) {
	if s := ArgsSig(map[string]string{"year": " 2026 ", "region": "EU", "empty": ""}); s != "region=EU;year=2026" {
		t.Fatal(s)
	}
	if k := strings.Join(Keywords("Which REGION grew the most in 2026, and which region shrank?"), ","); k != "region,grew,most,2026,shrank" {
		t.Fatal(k)
	}
}
