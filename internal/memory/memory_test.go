package memory

import (
	"database/sql"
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
		if _, err := d.Remember(Memory{Flow: "sales-qa", Family: "sales-qa", Kind: Action, Text: "Query sales", Detail: `{"region":"EU"}`}); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = d.Remember(Memory{Flow: "sales-qa", Family: "sales-qa", Kind: Action, Text: "Query sales", Detail: `{"region":"US"}`})
	top, _ := d.Top("sales-qa", Action, 1, 5)
	if len(top) != 2 || top[0].Uses != 3 || top[0].Detail != `{"region":"EU"}` {
		t.Fatalf("%+v", top)
	}
	// a guess, seen again, is kept
	_, _ = d.Remember(Memory{Family: "sales-qa", Flow: "sales-qa", Kind: Preference, Text: "Amounts in €", Status: Guessed})
	p, _ := d.Top("sales-qa", Preference, 1, 5)
	if p[0].Status != Guessed {
		t.Fatal(p[0].Status)
	}
	_, _ = d.Remember(Memory{Family: "sales-qa", Flow: "sales-qa", Kind: Preference, Text: "amounts  in €", Status: Guessed})
	p, _ = d.Top("sales-qa", Preference, 1, 5)
	if len(p) != 1 || p[0].Status != Kept || p[0].Uses != 2 {
		t.Fatalf("%+v", p)
	}
	// forgotten: not listed, not learned again
	f := Forgotten
	_ = d.Set(p[0].ID, &f, nil, nil)
	_, _ = d.Remember(Memory{Family: "sales-qa", Flow: "sales-qa", Kind: Preference, Text: "Amounts in €"})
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
	_, _ = d.Remember(Memory{Family: "f", Flow: "f", Kind: Recipe, Topic: "revenue by region", Text: "Which region has the most revenue?", Detail: "SELECT region, sum(revenue) FROM sales GROUP BY 1"})
	_, _ = d.Remember(Memory{Family: "f", Flow: "f", Kind: Recipe, Topic: "returns", Text: "How many orders were returned?"})
	_, _ = d.Remember(Memory{Family: "g", Flow: "g", Kind: Recipe, Text: "Revenue in another flow"})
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

// Tags: each argument on its own, the tool, the kind; searched with free
// text in one query; the key:value syntax.
func TestTagsAndFind(t *testing.T) {
	d := open(t)
	rec := func(text, sig, area string) {
		if _, err := d.Remember(Memory{Family: "sales-qa", Flow: "sales-qa", Kind: Recipe, Text: text, ArgsSig: sig, Area: area, Detail: "SELECT 1"}); err != nil {
			t.Fatal(err)
		}
	}
	rec("Which region has the most revenue?", "region=EU;year=2026", "data.query")
	rec("Which region has the most revenue? (US)", "region=US;year=2026", "data.query")
	rec("Revenue last quarter", "region=EU;year=2025", "data.query")
	_, _ = d.Remember(Memory{Family: "sales-qa", Flow: "sales-qa", Kind: Action, Text: "Chart revenue", Area: "tool:Chart it", ArgsSig: "year=2026"})
	_, _ = d.Remember(Memory{Family: "other", Flow: "other", Kind: Recipe, Text: "Revenue elsewhere", ArgsSig: "year=2026"})
	if tg := TagsOf(Memory{Family: "Sales-QA", Kind: Recipe, ArgsSig: "region=EU;year=2026", Area: "tool:Query sales", Topic: "revenue by region", Labels: []string{"Q4 review"}}); tg != "fam_sales_qa kind_recipe arg_region_eu argk_region arg_year_2026 argk_year tool_query_sales topic_revenue topic_region tag_q4_review" {
		t.Fatal(tg)
	}
	texts := func(ms []Memory) string {
		var out []string
		for _, m := range ms {
			out = append(out, m.Text)
		}
		return strings.Join(out, " | ")
	}
	// one argument, whatever the others; plus free text
	got, err := d.Find("sales-qa", ParseQuery("year:2026 revenue"))
	if err != nil || len(got) != 3 || strings.Contains(texts(got), "last quarter") || strings.Contains(texts(got), "elsewhere") {
		t.Fatalf("%s %v", texts(got), err)
	}
	// tags only, and a kind
	if got, _ = d.Find("sales-qa", ParseQuery("region:EU kind:recipe")); len(got) != 2 {
		t.Fatal(texts(got))
	}
	if got, _ = d.Find("sales-qa", ParseQuery("tool:Chart_it")); len(got) != 1 || got[0].Kind != Action {
		t.Fatal(texts(got))
	}
	if got, _ = d.Find("sales-qa", ParseQuery("year:2024 revenue")); len(got) != 0 {
		t.Fatal(texts(got))
	}
	q := ParseQuery("kind:recipe topic:Revenue year:2026 tag:Q4 by region")
	if strings.Join(q.Kinds, ",") != "recipe" || strings.Join(q.Tags, ",") != "topic_revenue,arg_year_2026,tag_q4" || q.Text != "by region" {
		t.Fatalf("%+v", q)
	}
	// a repeat with other arguments: tagged with both
	rec("Revenue last quarter", "region=US;year=2025", "data.query")
	if got, _ = d.Find("sales-qa", ParseQuery("region:US quarter")); len(got) != 1 || got[0].Uses != 2 {
		t.Fatal(texts(got))
	}
}

// A step 1 file (no tags) is brought up to date when opened: tags made,
// search works.
func TestMigrateFromVersion1(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, ".codegen"), 0o755)
	old, err := sql.Open("sqlite", "file:"+filepath.Join(root, File))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE memories(id TEXT PRIMARY KEY, flow TEXT NOT NULL, family TEXT NOT NULL, session TEXT NOT NULL DEFAULT '', kind TEXT NOT NULL, mkey TEXT NOT NULL,
			topic TEXT NOT NULL DEFAULT '', area TEXT NOT NULL DEFAULT '', args_sig TEXT NOT NULL DEFAULT '', text TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'kept', pinned INTEGER NOT NULL DEFAULT 0, uses INTEGER NOT NULL DEFAULT 1, created TEXT NOT NULL, last_used TEXT NOT NULL)`,
		`CREATE UNIQUE INDEX memories_key ON memories(family, kind, mkey)`,
		`CREATE VIRTUAL TABLE memories_fts USING fts5(topic, text, content='memories', content_rowid='rowid', tokenize='porter unicode61')`,
		`CREATE TRIGGER memories_ai AFTER INSERT ON memories BEGIN INSERT INTO memories_fts(rowid, topic, text) VALUES (new.rowid, new.topic, new.text); END`,
		`INSERT INTO memories(id, flow, family, kind, mkey, args_sig, text, created, last_used) VALUES ('m1', 'f', 'f', 'recipe', 'k', 'year=2026', 'Revenue by region', '2026-11-01T00:00:00Z', '2026-11-01T00:00:00Z')`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()
	d, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	got, err := d.Find("f", ParseQuery("year:2026 revenue"))
	if err != nil || len(got) != 1 || !strings.Contains(got[0].Tags, "arg_year_2026") {
		t.Fatalf("%+v %v", got, err)
	}
	// opening it again changes nothing
	d.Close()
	d2, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	if got, _ = d2.Find("f", ParseQuery("revenue")); len(got) != 1 {
		t.Fatal("after reopening")
	}
}
