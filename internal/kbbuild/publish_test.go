package kbbuild

import (
	"strings"
	"testing"
	"time"
)

func TestPublishRules(t *testing.T) {
	// a page already there: a page this made is updated, others as chosen
	for _, c := range []struct {
		mode string
		made bool
		want string
	}{
		{ExistsUpdate, true, "update"}, {ExistsUpdate, false, "skip"},
		{ExistsOverwrite, false, "overwrite"}, {ExistsOverwrite, true, "update"},
		{ExistsAppend, false, "append"}, {ExistsAppend, true, "update"},
		{ExistsSkip, true, "skip"}, {ExistsSkip, false, "skip"},
	} {
		if got := ExistingAction(c.mode, c.made); got != c.want {
			t.Errorf("%s made=%v: %s, want %s", c.mode, c.made, got, c.want)
		}
	}
	if s := (PublishSettings{Confluence: ConfluenceTarget{Exists: "bogus", Auth: "x"}}).Fixed(); s.Confluence.Exists != ExistsUpdate || s.Confluence.Auth != "" {
		t.Fatalf("%+v", s)
	}
	if f := EntryFile("semantic", "term", 7, "Fee code: FX/12"); f != "semantic/term/007-fee-code-fx-12.md" {
		t.Fatal(f)
	}
	if f := EntryFile("", "", 1, "!!!"); f != "other/entry/001-entry.md" {
		t.Fatal(f)
	}
	at := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	md := IndexMarkdown("Fees", []IndexRow{{Title: "A | B", Type: "term", Pack: "semantic", File: "semantic/term/001-a.md"}, {Title: "Rule", Type: "rule", Pack: "rules", File: "rules/rule/002-rule.md"}}, at)
	for _, want := range []string{"# Fees", "2 entries, published 19 December 2026", "## semantic", "| [A \\| B](semantic/term/001-a.md) | term |", "## rules"} {
		if !strings.Contains(md, want) {
			t.Fatalf("no %q in\n%s", want, md)
		}
	}
	if s := AppendStorage("<p>Old</p>", "<p>New</p>", at); s != "<p>Old</p>\n<hr/>\n<h2>Added 19 December 2026</h2>\n<p>New</p>" {
		t.Fatal(s)
	}
	if s := Fill("{{ title }} ({{type}}) {{nope}}", map[string]string{"title": "Fee", "type": "term"}); s != "Fee (term) {{nope}}" {
		t.Fatal(s)
	}
	var r Report
	r.Add(Outcome{Action: "create"})
	r.Add(Outcome{Action: "create"})
	if r.Counts["create"] != 2 || len(r.Outcomes) != 2 {
		t.Fatalf("%+v", r)
	}
}
