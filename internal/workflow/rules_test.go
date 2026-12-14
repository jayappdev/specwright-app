package workflow

import (
	"strings"
	"testing"
)

func TestRuleMatches(t *testing.T) {
	for _, c := range []struct {
		pat  string
		file string
		want bool
	}{
		{"*.sql", "db/migrations/V1__init.sql", true}, // no "/": the name, in any folder
		{"*.sql", "db/schema.SQL", false},
		{"**/*.java", "src/main/java/a/Order.java", true},
		{"**/*.java", "Order.java", true}, // "**/" may stand for no folder
		{"src/**/*.java", "src/Order.java", true},
		{"src/**/*.java", "test/Order.java", false},
		{"db/**", "db/migrations/V1__init.sql", true},
		{"db/", "db/x.sql", true}, // a folder: all under it
		{"db/**", "dbx/a.sql", false},
		{"src/*/Order.java", "src/a/b/Order.java", false}, // "*" stays in one folder
		{"./src/?.go", "src/a.go", true},
		{"", "a.go", false},
	} {
		if got := (Rule{Files: []string{c.pat}}).Matches([]string{c.file}); got != c.want {
			t.Errorf("%q vs %q = %v, want %v", c.pat, c.file, got, c.want)
		}
	}
	if !(Rule{}).Matches(nil) {
		t.Error("a rule naming no files must match")
	}
}

func scopedSetup() (*Workflow, *Profile) {
	w := &Workflow{Steps: []Step{{ID: "slice", Cmd: SliceCmd, Options: Options{Rules: true}}}}
	p := &Profile{Lang: "Java", Build: "Maven", Rules: []Rule{
		{ID: "R1", Text: "money is BigDecimal"},
		{ID: "R2", Text: "migrations are append-only", Files: []string{"db/**", "*.sql"}},
		{ID: "R3", Text: "controllers return DTOs", Files: []string{"**/web/*.java"}},
	}}
	return w, p
}

// A slice's prompt gives only the rules for its files; a step whose files
// are not known gives them all, each with its files.
func TestComposeScopedRules(t *testing.T) {
	w, p := scopedSetup()
	i := 0
	out := Compose(w, i, p, nil, nil, "")
	if !strings.Contains(out, "- R1: money is BigDecimal") || !strings.Contains(out, "## Rules for some files") ||
		!strings.Contains(out, "- R2 (`db/**`, `*.sql`): migrations are append-only") || !strings.Contains(out, "R3 (`**/web/*.java`)") {
		t.Fatal("files not known: every rule, scoped ones with their files:\n", out)
	}
	w.Steps[i].Files = []string{"src/main/java/shop/web/OrderController.java"}
	out = Compose(w, i, p, nil, nil, "")
	if !strings.Contains(out, "- R1: money is BigDecimal") || !strings.Contains(out, "## Rules for this run's files") ||
		!strings.Contains(out, "R3 (`**/web/*.java`)") || strings.Contains(out, "R2") {
		t.Fatal("a slice changing a controller: R1 and R3 only:\n", out)
	}
	w.Steps[i].Files = []string{"README.md"}
	if out = Compose(w, i, p, nil, nil, ""); strings.Contains(out, "R2") || strings.Contains(out, "R3") || strings.Contains(out, "Rules for") {
		t.Fatal("no file matches: no scoped rule:\n", out)
	}
}

// The instruction file, read in every session, only lists scoped rules.
func TestContextDocListsScopedRules(t *testing.T) {
	w, p := scopedSetup()
	doc := ContextDoc(w, p, nil, nil)
	if !strings.Contains(doc, "- R1: money is BigDecimal") || !strings.Contains(doc, "- R2: `db/**`, `*.sql`") || strings.Contains(doc, "append-only") {
		t.Fatal(doc)
	}
}

func TestRulesMarkdownFilesLine(t *testing.T) {
	_, p := scopedSetup()
	md := RulesMarkdown(p.Rules)
	if !strings.Contains(md, "## R2\n\nFiles: `db/**`, `*.sql`\n\nmigrations are append-only\n") || !strings.Contains(md, "## R1\n\nmoney is BigDecimal\n") {
		t.Fatal(md)
	}
}
