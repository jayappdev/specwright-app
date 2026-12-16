package kbskill

import (
	"strings"
	"testing"
)

func TestSkillPages(t *testing.T) {
	p := Prompt(Business)
	if !strings.Contains(p, "The section marker") || !strings.Contains(p, "Capability") || strings.Contains(p, "A component page") {
		t.Errorf("business prompt: %.200s", p)
	}
	if p := Prompt(); !strings.Contains(p, "A component page") || !strings.Contains(p, "A capability page") {
		t.Error("both kinds by default")
	}
	// every type the skills write is one the app knows
	for _, k := range []string{Business, Technical} {
		for _, ty := range Types[k] {
			if !strings.Contains(Skill(k), "| "+ty+" |") {
				t.Errorf("%s skill does not list %s", k, ty)
			}
		}
	}
}

func TestMarkers(t *testing.T) {
	c := Class{Kind: Business, Type: "rule", Summary: "Who gets a refund | and when", Keywords: []string{"refund", "money back"}}
	m := Marker(c)
	got, ok := ParseMarker("## Refunds\n" + m + "\ntext")
	if !ok || got.Kind != Business || got.Type != "rule" || got.Summary != "Who gets a refund / and when" || len(got.Keywords) != 2 || !got.Marked {
		t.Fatalf("%s → %+v", m, got)
	}
	if got, ok := ParseMarker("<!-- kb: rule -->"); !ok || got.Kind != Business || got.Type != "rule" {
		t.Errorf("type alone: %+v", got)
	}
	if got, ok := ParseMarker("<!-- kb: technical nonsense -->"); !ok || got.Type != "reference" {
		t.Errorf("unknown type: %+v", got)
	}
	if _, ok := ParseMarker("<!-- kb: other -->"); ok {
		t.Error("unknown kind accepted")
	}
	if s := StripMarkers("a " + m + " b"); s != "a  b" {
		t.Errorf("strip: %q", s)
	}
	p := PageMeta{Kind: Business, Type: "capability", Fields: map[string]string{"id": "refunds", "domain": "Payments"}}
	pm := PageMarker(p, "id", "domain", "owner")
	if got, ok := ParsePageMarker(pm); !ok || got.Fields["domain"] != "Payments" || got.Type != "capability" {
		t.Errorf("%s → %+v", pm, got)
	}
}

func TestGuess(t *testing.T) {
	cases := []struct{ doc, head, text, kind, typ string }{
		{"policy.md", "Refunds", "A customer must ask for a refund within 30 days of delivery. Managers approve refunds over 500 EUR.", Business, "rule"},
		{"glossary.md", "Order", "An order means a confirmed purchase by a customer.", Business, "concept"},
		{"api.md", "Create a refund", "POST /v1/refunds with a JSON body `{\"orderId\": 1}`; the response is 201.", Technical, "api"},
		{"deploy.md", "Release", "1. Run the build\n2. Deploy:\n```sh\nkubectl apply -f refund.yaml\n```", Technical, "runbook"},
		{"refund_service.go", "", "func Refund(ctx context.Context) error { return nil }", Technical, "reference"},
		{"notes.md", "Schema", "The `refund_request` table has the columns `id`, `order_id` and `status`.", Technical, "data-model"},
	}
	for _, c := range cases {
		g := Guess(c.doc, c.head, c.text)
		if g.Kind != c.kind || g.Type != c.typ {
			t.Errorf("%s/%s: %s %s, want %s %s", c.doc, c.head, g.Kind, g.Type, c.kind, c.typ)
		}
	}
}

func TestClassifyDocInherits(t *testing.T) {
	secs := []Section{
		{"Refunds", "<!-- kb: business capability | summary: Refunds -->\nWhat refunds are for."},
		{"Refunds", "More text under the same heading."},
		{"Refunds › Table", "The `refund` table has the columns `id`, `status`."}, // technical words, under a marked heading
		{"Deploying", "```sh\nmake deploy\n```"},
	}
	cs := ClassifyDoc("x.md", secs)
	if cs[0].Type != "capability" || cs[1].Type != "capability" || !cs[1].Marked {
		t.Errorf("marker and its heading: %+v %+v", cs[0], cs[1])
	}
	if cs[2].Kind != Technical {
		t.Errorf("a technical subsection keeps its own kind when it is clearly technical: %+v", cs[2])
	}
	if cs[3].Kind != Technical {
		t.Errorf("guessed: %+v", cs[3])
	}
}

func TestWithIndex(t *testing.T) {
	md := `# Refunds
<!-- kb-page: business capability | id: refunds -->

## Purpose
<!-- kb: business capability | summary: What refunds are for. | keywords: refund, money back -->
Refunds give customers their money back.

### Refund within 30 days
<!-- kb: business rule | summary: The 30-day limit. -->
A customer must ask within 30 days.

## Refund API
POST /v1/refunds creates one.

` + "```md\n## not a heading\n```\n"
	out := WithIndex("refunds.md", md, []Prop{{"Kind", "Business"}, {"Owner", ""}, {"Domain", "Pay|ments"}})
	for _, want := range []string{
		"# Refunds\n<!-- kb-page: business capability | id: refunds -->\n\n<!-- kb-index -->",
		"| Domain | Pay\\|ments |",
		"| [Purpose](#purpose) | Business | capability | What refunds are for. | refund, money back |",
		"| ↳ [Refund within 30 days](#refund-within-30-days) | Business | rule | The 30-day limit. |",
		"| [Refund API](#refund-api) | Technical | api |",
		"<!-- /kb-index -->\n\n## Purpose",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "| Owner |") || strings.Contains(out, "not a heading](") {
		t.Errorf("empty property or fenced heading listed:\n%s", out)
	}
	if again := WithIndex("refunds.md", out, []Prop{{"Kind", "Business"}, {"Domain", "Pay|ments"}}); again != out {
		t.Errorf("not stable:\n%s\n---\n%s", out, again)
	}
}

func TestNormalize(t *testing.T) {
	md := "# Notes\n\n## Refund limit\nRefunds over 500 EUR must be approved by finance.\n\n## Refund job\n<!-- kb: technical runbook -->\nRun `make refunds`.\n\n```md\n## not a heading\n```\n"
	out := Normalize("notes.md", md)
	if !strings.Contains(out, "## Refund limit\n<!-- kb: business rule -->\n") || strings.Count(out, "<!-- kb: technical") != 1 {
		t.Fatalf("markers:\n%s", out)
	}
	if !strings.Contains(out, "| Holds | Business and technical |") || !strings.Contains(out, "[Refund job](#refund-job) | Technical | runbook") {
		t.Fatalf("index:\n%s", out)
	}
	if again := Normalize("notes.md", out); again != out {
		t.Fatalf("not stable:\n%s\n---\n%s", out, again)
	}
	if Normalize("n.md", "Just a line.") != "Just a line." {
		t.Error("notes without sections are left as they are")
	}
}
