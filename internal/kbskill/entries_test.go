package kbskill

import (
	"strings"
	"testing"
)

// The template pack's own worked example: a policy and a how-to, written by
// the AI from the refund notes.
const refundEntries = "```markdown\n" + `---
id: new-2
title: Refund eligibility limit
type: policy
status: draft
owner: unassigned
tags: [refund, billing]
updated: 2026-12-18
source: Refund notes
effective: 2026-03-01
authority: unknown
related: [new-3]
depends_on: []
---

## Summary
Customers can request a refund within 30 days of purchase. A refund over $500 needs sign-off from a finance manager.

## Rule
- R1: A refund request must be made within 30 days of purchase.
- R2: If a refund is over $500, a finance manager must sign it off.

## Applies to
Not stated in source.

## Effective date
2026-03-01

## Sources
Refund notes

---
id: new-3
title: How to process a refund
type: how-to
status: active
owner: unassigned
tags: [refund, billing]
updated: 2026-12-18
source: Refund notes
actor: Support agent
related: []
depends_on: [new-2]
---

## Summary
An agent processes a customer refund in the billing system by opening the order and submitting a refund with a reason code.

## When to use
A customer asks for a refund within 30 days of purchase.

## Prerequisites
Finance manager sign-off, when the refund is over $500.

## Steps
1. Open the order in the billing system.
2. Click Refund.
3. Pick a reason code.
4. Submit the refund.

## Expected result
The customer gets the money in 5 to 7 business days.

## If something goes wrong (optional)
The refund is refused: check the order is within 30 days.

## Sources
Refund notes
` + "```"

func TestEntriesWorkedExamplePasses(t *testing.T) {
	es, stray, err := ParseEntries(refundEntries)
	if err != nil || stray != "" || len(es) != 2 {
		t.Fatalf("parse: %d entries, stray %q, err %v", len(es), stray, err)
	}
	es = Repair(es, CheckOptions{Today: "2026-12-18"})
	if es[1].Fields["status"] != "draft" {
		t.Errorf("the AI's status is draft, got %q", es[1].Fields["status"])
	}
	if strings.Contains(es[1].Body, "(optional)") {
		t.Error("(optional) left in a heading")
	}
	ps := Check(es, stray, CheckOptions{})
	for _, p := range ps {
		if p.Block {
			t.Errorf("blocked: entry %d %s: %s", p.Entry, p.Check, p.Text)
		}
	}
	page := Render(es[0])
	for _, want := range []string{"---\nid: new-2\n", "\n# Refund eligibility limit\n", "<!-- kb: business policy | summary: Customers can request", "| Effective | 2026-03-01 |", "**On this page**"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q:\n%s", want, page)
		}
	}
	// the page reads back as the same entry
	back, stray, err := ParseEntries(page)
	if err != nil || stray != "" || len(back) != 1 || back[0].Title() != "Refund eligibility limit" || back[0].Get("effective") != "2026-03-01" {
		t.Fatalf("read back: %+v %q %v", back, stray, err)
	}
	if ps := Check(back, "", CheckOptions{Known: map[string]bool{"new-3": true}}); Blocking(ps) {
		t.Errorf("the page fails its own checks: %+v", ps)
	}
	if !IsEntry(page) || IsEntry("# Notes\n\nSome text") {
		t.Error("IsEntry")
	}
	if hs := Outline("x", page); len(hs) == 0 || hs[0].Class.Type != "policy" || hs[0].Class.Kind != Business {
		t.Errorf("outline: %+v", hs)
	}
}

func blocks(ps []Problem) map[string]bool {
	out := map[string]bool{}
	for _, p := range ps {
		if p.Block {
			out[p.Check] = true
		}
	}
	return out
}

func TestEntriesChecksBlock(t *testing.T) {
	cases := []struct{ name, md, check string }{
		{"no metadata", "# Notes\n\nWhat we found.", "B1"},
		{"text first", "Here you go:\n\n---\ntitle: A term\ntype: term\ntags: [x]\nsource: s\n---\n\n## Summary\nA term is a word.\n\n## Sources\ns", "B1"},
		{"unknown type", "---\ntitle: X\ntype: notes\ntags: [x]\nsource: s\n---\n\n## Summary\nX.", "B2"},
		{"connector by the AI", "---\ntitle: X\ntype: connector\ntags: [x]\nsource: s\nsystem: a\naccess: read\nfreshness: live\n---\n\n## Summary\nX.", "B2"},
		{"no tags", "---\ntitle: A term\ntype: term\nsource: s\n---\n\n## Summary\nA term is a word.\n\n## Sources\ns", "B3"},
		{"bad tag", "---\ntitle: A term\ntype: term\ntags: [Customer Support]\nsource: s\n---\n\n## Summary\nA term is a word.\n\n## Sources\ns", "B3"},
		{"wrong heading", "---\ntitle: A term\ntype: term\ntags: [x]\nsource: s\n---\n\n## Summary\nA term is a word.\n\n## Notes\nmore\n\n## Sources\ns", "B5"},
		{"missing heading", "---\ntitle: A term\ntype: term\ntags: [x]\nsource: s\n---\n\n## Summary\nA term is a word.", "B5"},
		{"empty section", "---\ntitle: A term\ntype: term\ntags: [x]\nsource: s\n---\n\n## Summary\nA term is a word.\n\n## Sources\n", "B5"},
		{"long summary", "---\ntitle: A term\ntype: term\ntags: [x]\nsource: s\n---\n\n## Summary\n" + strings.Repeat("word ", 60) + "\n\n## Sources\ns", "B6"},
		{"dangling link", "---\ntitle: A term\ntype: term\ntags: [x]\nsource: s\nrelated: [new-9]\n---\n\n## Summary\nA term is a word.\n\n## Sources\ns", "B7"},
		{"see above", "---\ntitle: A term\ntype: term\ntags: [x]\nsource: s\n---\n\n## Summary\nA term is a word, see above.\n\n## Sources\ns", "B8"},
		{"pack field", "---\ntitle: How to pay\ntype: how-to\ntags: [x]\nsource: s\n---\n\n## Summary\nPaying.", "P1"},
		{"bad date", "---\ntitle: Refund policy\ntype: policy\ntags: [x]\nsource: s\neffective: March 2026\nauthority: Finance\n---\n\n## Summary\nRefunds.", "B9"},
	}
	for _, c := range cases {
		es, stray, err := ParseEntries(c.md)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		es = Repair(es, CheckOptions{Today: "2026-12-18", Source: "Conversation"})
		ps := Check(es, stray, CheckOptions{})
		if !blocks(ps)[c.check] {
			t.Errorf("%s: want a %s block, got %+v", c.name, c.check, ps)
		}
		if msg := FixMessage(es, ps); !strings.HasPrefix(msg, "Nothing was saved") {
			t.Errorf("%s: fix message %q", c.name, msg)
		}
	}
}

func TestEntriesSecretsBlock(t *testing.T) {
	tok := "ghp_" + "aB3dE5fG7hJ9kL1mN3pQ5rS7tU9vW1xY3zA5"
	md := "---\ntitle: Billing API\ntype: interface\ntags: [billing]\nsource: s\nsystem: Billing\nversion: unknown\n---\n\n## Summary\nThe billing API.\n\n## Address\n`/v1/bill`\n\n## Inputs\ntoken " + tok + "\n\n## Outputs\nNot stated in source.\n\n## Errors\nNot stated in source.\n\n## Sources\ns"
	es, _, _ := ParseEntries(md)
	es = Repair(es, CheckOptions{})
	if !blocks(Check(es, "", CheckOptions{}))["T3"] {
		t.Error("a token in an entry must block")
	}
}

func TestEntriesGuideHasEveryTemplate(t *testing.T) {
	g := EntriesGuide()
	for _, ty := range EntryTypes {
		has := strings.Contains(g, "type: "+ty.Name+"\n")
		if has == ty.ByPerson {
			t.Errorf("guide and %s: has template %v", ty.Name, has)
		}
		if KindOfType(ty.Name) == "" || !ValidType(ty.Kind(), ty.Name) {
			t.Errorf("%s is not a %s type for the markers", ty.Name, ty.Kind())
		}
	}
	for _, want := range []string{"## Core rules", "Not stated in source.", "## Choosing the type", "| 1 | Does it record a dated event"} {
		if !strings.Contains(g, want) {
			t.Errorf("guide lacks %q", want)
		}
	}
	if KindOfType("reference") != Technical {
		t.Error("a bare reference marker stays technical")
	}
}

// The metadata pack: a data classification entry passes, and one that
// names no sensitivity is warned; Source writes an entry back so it reads
// the same.
func TestMetadataPackAndSource(t *testing.T) {
	md := `---
id: new-1
title: Customer table classification
type: data-classification
status: draft
owner: Data office
tags: [customers, privacy]
updated: 2026-12-19
source: Data handbook
data_set: crm.customers
---

## Summary
The CRM customer table is confidential and kept for seven years after the account closes.

## Data
The crm.customers table: names, addresses and phone numbers.

## Classification
| Data | Sensitivity | Handling |
|---|---|---|
| Names, addresses | confidential | Only support and billing may read them |

## Retention
Seven years after the account closes, then deleted.

## Sources
Data handbook`
	es, stray, err := ParseEntries(md)
	if err != nil || stray != "" || len(es) != 1 {
		t.Fatalf("%v %q %d", err, stray, len(es))
	}
	o := CheckOptions{Today: "2026-12-19", Source: "Data handbook", Tags: []string{"customers", "privacy"}}
	if ps := Check(es, "", o); Blocking(ps) || len(ps) != 0 {
		t.Fatalf("%+v", ps)
	}
	if KindOfType("data-lineage") != Business || PackOf("metadata").Label != "Metadata" {
		t.Fatal("the metadata types are business knowledge, in the Metadata pack")
	}
	back, _, err := ParseEntries(Source(es[0]))
	if err != nil || len(back) != 1 || back[0].Get("data_set") != "crm.customers" || strings.TrimSpace(back[0].Body) != strings.TrimSpace(es[0].Body) {
		t.Fatalf("%v %+v", err, back)
	}
	bad := strings.Replace(md, "| Names, addresses | confidential |", "| Names, addresses | private |", 1)
	es, _, _ = ParseEntries(bad)
	ps := Check(es, "", o)
	if len(ps) != 1 || ps[0].Check != "M1" || ps[0].Block {
		t.Fatalf("%+v", ps)
	}
	if !strings.Contains(EntriesGuide(), "type: data-lineage\n") {
		t.Fatal("the guide has the metadata templates")
	}
}
