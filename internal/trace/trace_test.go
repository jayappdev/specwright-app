package trace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLintPatterns(t *testing.T) {
	for _, c := range []struct{ text, pattern, system string }{
		{"THE SYSTEM SHALL hash passwords using bcrypt with cost factor 12.", Ubiquitous, "SYSTEM"},
		{"WHEN a payment webhook is received, THE SYSTEM SHALL verify the HMAC signature.", Event, "SYSTEM"},
		{"WHILE the system is in maintenance mode, THE SYSTEM SHALL return HTTP 503.", State, "SYSTEM"},
		{"WHERE the enterprise SSO module is enabled, THE SYSTEM SHALL validate tokens against the SAML IdP.", Optional, "SYSTEM"},
		{"IF a requested time slot overlaps an existing booking, THEN THE SYSTEM SHALL reject the reservation.", Unwanted, "SYSTEM"},
		{"WITHIN 500 ms of receiving a query, THE SYSTEM SHALL return ranked results.", Complex, "SYSTEM"},
		{"WHILE in offline mode, WHEN a sale is recorded, THE SYSTEM SHALL queue it for sync.", Complex, "SYSTEM"},
		{"WHEN the user saves the file THE VALUATION SERVICE SHALL store it.", Event, "VALUATION SERVICE"},
	} {
		e := Lint(c.text, "")
		if e.Pattern != c.pattern || e.System != c.system || len(e.Findings) != 0 {
			t.Errorf("%q: %+v", c.text, e)
		}
	}
}

func TestLintFindings(t *testing.T) {
	codes := func(text, system string) string {
		var cs []string
		for _, f := range Lint(text, system).Findings {
			cs = append(cs, f.Code)
		}
		return strings.Join(cs, ",")
	}
	for text, want := range map[string]string{
		"The service MUST validate every symbol.":                                    "no-shall",
		"THE SYSTEM SHALL log in AND THE SYSTEM SHALL log out.":                      "many-shall",
		"WHEN a request arrives, WHILE idle, THE SYSTEM SHALL answer.":               "order",
		"IF the price is missing, THE SYSTEM SHALL reject the request.":              "if-then",
		"WHERE, THE SYSTEM SHALL export reports.":                                    "where-empty",
		"WITHIN a short time of a query, THE SYSTEM SHALL answer.":                   "within",
		"THE SYSTEM SHALL NOT store card numbers.":                                   "shall-not",
		"THE SYSTEM SHALL respond fast and be user-friendly.":                        "vague",
		"THE SYSTEM SHALL authenticate users via [NEEDS CLARIFICATION: auth method]": "clarify",
		"Users can export reports, THE SYSTEM SHALL keep them.":                      "no-pattern",
		"when a webhook is received, the system shall verify it.":                    "case",
		"THE BILLING SHALL send invoices.":                                           "system-name",
	} {
		system := ""
		if strings.Contains(text, "BILLING") {
			system = "valuation service"
		}
		if got := codes(text, system); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
	// the fix changes only the keywords
	e := Lint("if the price is missing, then the system shall reject the request.", "")
	fix := e.Findings[len(e.Findings)-1]
	if fix.Code != "case" || fix.Fix != "IF the price is missing, THEN THE SYSTEM SHALL reject the request." || e.Pattern != Unwanted {
		t.Fatalf("%+v", e)
	}
	if got := Capitalise("the system shall not keep the card."); got != "THE SYSTEM SHALL NOT keep the card." {
		t.Fatal(got)
	}
}

func TestSplitAndFind(t *testing.T) {
	doc := "Intro text.\n\n# Plan\n\n## Technical Context\n\nGo 1.23. FR-001 and T010.\n\n```md\n# not a heading\n```\n\n### Storage\n\nPostgreSQL.\n\n## Structure\n\nsrc/\n"
	ss := Split("plan.md", doc)
	var titles []string
	for _, s := range ss {
		titles = append(titles, s.Title())
	}
	if strings.Join(titles, "|") != "plan.md|plan.md › Plan|plan.md › Plan › Technical Context|plan.md › Plan › Technical Context › Storage|plan.md › Plan › Structure" {
		t.Fatal(titles)
	}
	if got := strings.Join(ss[2].Items, ","); got != "FR-001,T010" {
		t.Fatal(got)
	}
	i, ok := Find(ss, "technical context")
	if !ok || i != 2 || !strings.Contains(WithSubsections(ss, i), "PostgreSQL") || strings.Contains(WithSubsections(ss, i), "src/") {
		t.Fatal(i, ok, WithSubsections(ss, i))
	}
	if ss[2].Subtree <= ss[2].Tokens {
		t.Fatal("subtree size counts the subsections")
	}
	if one := Split("contracts/api.yaml", "# a yaml comment\nopenapi: 3.1\n"); len(one) != 1 {
		t.Fatal("a YAML file is one section", one)
	}
}

func TestFeatureTrace(t *testing.T) {
	p := t.TempDir()
	write := func(rel, s string) {
		abs := filepath.Join(p, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".specify/feature.json", `{"feature_directory": "specs/002-alerts"}`)
	write(".specify/memory/constitution.md", "# Constitution\n\n## Testing\n\nTests first.\n")
	write("specs/001-old/spec.md", "# Old\n")
	write("specs/002-alerts/spec.md", "# Alerts\n\n- **System name**: ALERT SERVICE\n\n## Requirements\n\n### Functional Requirements\n\n- **FR-001**: WHEN a price moves more than 5 %, THE ALERT SERVICE SHALL notify the owner.\n- **FR-002**: the system shall keep alerts for 30 days.\n\n### Measurable Outcomes\n\n- **SC-001**: 95 % of alerts arrive within 1 minute.\n")
	write("specs/002-alerts/plan.md", "# Plan\n\n## Storage\n\nAlerts table, for FR-002.\n")
	write("specs/002-alerts/contracts/alerts.yaml", "openapi: 3.1\n")

	fs := Features(p)
	if len(fs) != 2 || !fs[1].Current {
		t.Fatal(fs)
	}
	f, err := Pick(p, "")
	if err != nil || f.Name != "002-alerts" {
		t.Fatal(f, err)
	}
	if _, err := Pick(p, "999"); err == nil {
		t.Fatal("an unknown feature")
	}
	docs := Docs(p, f)
	var names []string
	for _, d := range docs {
		names = append(names, d.Name)
	}
	if strings.Join(names, ",") != "spec.md,plan.md,contracts/alerts.yaml,constitution.md" {
		t.Fatal(names)
	}
	items := Requirements(docs[0])
	if len(items) != 3 || items[0].Pattern != Event || items[0].EARS.Errors() != 0 || items[1].EARS.Errors() != 1 || items[2].EARS != nil {
		t.Fatalf("%+v", items)
	}
	if items[0].Section != "spec.md › Alerts › Requirements › Functional Requirements" {
		t.Fatal(items[0].Section)
	}

	// trace.json: added, then changed and removed, never dropped
	tr, _ := Load(p, f)
	t0 := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	if !Merge(&tr, items, t0) || Save(p, f, tr) != nil {
		t.Fatal("first merge")
	}
	if Merge(&tr, items, t0.Add(time.Hour)) {
		t.Fatal("nothing changed")
	}
	if fixed, err := FixCase(p, f, nil); err != nil || strings.Join(fixed, ",") != "FR-002" {
		t.Fatal(fixed, err)
	}
	b, _ := os.ReadFile(filepath.Join(p, "specs/002-alerts/spec.md"))
	if !strings.Contains(string(b), "- **FR-002**: THE SYSTEM SHALL keep alerts for 30 days.") {
		t.Fatal(string(b))
	}
	items = Requirements(Docs(p, f)[0])[:2] // SC-001 gone from the spec
	t1 := t0.Add(2 * time.Hour)
	if !Merge(&tr, items, t1) || tr.Items[1].Changed != t1 || tr.Items[2].Removed != t1 || len(tr.Items) != 3 {
		t.Fatalf("%+v", tr.Items)
	}
	if err := Save(p, f, tr); err != nil {
		t.Fatal(err)
	}
	if again, _ := Load(p, f); len(again.Items) != 3 || again.Items[0].EARS != nil {
		t.Fatalf("%+v", again)
	}

	// what the AI reads: queries on the index
	x, err := Open(t.TempDir(), p, f)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if st, err := x.Sync(); err != nil || st.Read != 4 || st.Kept != 0 {
		t.Fatal(st, err)
	}
	if st, _ := x.Sync(); st.Read != 0 || st.Kept != 4 {
		t.Fatal("unchanged documents are not read again", st)
	}
	write("specs/002-alerts/research.md", "# Research\n\n## Delivery\n\nWeb push beats e-mail for latency.\n")
	if st, _ := x.Sync(); st.Read != 1 || st.Kept != 4 {
		t.Fatal("only the new document is read", st)
	}
	out, err := x.Outline("")
	if err != nil || !strings.Contains(out, "## plan.md") || !strings.Contains(out, "- Storage (") || !strings.Contains(out, "FR-002") || strings.Index(out, "## research.md") < strings.Index(out, "## plan.md") {
		t.Fatal(out, err)
	}
	sec, n, err := x.Section("plan", "storage", 0)
	if err != nil || !strings.Contains(sec, "Alerts table") || n == 0 || !strings.HasPrefix(sec, "# plan.md › Plan › Storage") {
		t.Fatal(sec, err)
	}
	if _, _, err := x.Section("plan.md", "nowhere", 0); err == nil || !strings.Contains(err.Error(), "headings: Plan; Storage") {
		t.Fatal(err)
	}
	it, _, err := x.Item("fr-002")
	if err != nil || !strings.Contains(it, "EARS pattern: ubiquitous") || !strings.Contains(it, "plan.md › Plan › Storage: Alerts table, for FR-002.") {
		t.Fatal(it, err)
	}
	found, _, err := x.Search("latency of push delivery", 5)
	if err != nil || !strings.Contains(found, "1. research.md › Research › Delivery") || !strings.Contains(found, "«latency»") {
		t.Fatal(found, err)
	}
	items, system, err := x.Items()
	if err != nil || len(items) != 3 || system != "ALERT SERVICE" || items[0].EARS == nil {
		t.Fatalf("%+v %s %v", items, system, err)
	}
	if err := os.Remove(filepath.Join(p, "specs/002-alerts/research.md")); err != nil {
		t.Fatal(err)
	}
	if st, _ := x.Sync(); st.Removed != 1 {
		t.Fatal(st)
	}
	if found, _, _ = x.Search("latency", 5); !strings.HasPrefix(found, "Nothing in") {
		t.Fatal("a removed document is out of the search", found)
	}
}
