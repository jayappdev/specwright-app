package kbbuild

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/kbskill"
)

func TestPlanEntries(t *testing.T) {
	long := strings.Repeat("Field one holds the order number. ", 100) + "\n\n" + strings.Repeat("Field two holds the date. ", 80)
	docs := []Doc{
		{Name: "a.md", Title: "Refunds", Parts: []Part{
			{Heading: "Refunds › Limit", Text: "A refund over 500 EUR must be approved.", Kind: "business", Type: "rule"},
			{Heading: "Refunds › Window", Text: "A refund must be asked for within 30 days.", Kind: "business", Type: "rule"},
			{Heading: "Refunds › Refund", Text: "A refund is money paid back.", Kind: "business", Type: "glossary"},
		}},
		{Name: "b.md", Title: "Orders table", Parts: []Part{{Heading: "Orders table", Text: long, Kind: "technical", Type: "data-model"}}},
	}
	ws := Workspace{Settings: Settings{Budget: 400000}}
	g := Gather(ws, nil, docs)
	text := func(k string) string {
		for di, d := range docs {
			for pi, key := range PartKeys(d) {
				if key == k {
					return ws.TextOf(k, docs[di].Parts[pi].Text)
				}
			}
		}
		return ""
	}
	ps := PlanEntries(ws, g.Items, text)
	var got []string
	for _, p := range ps {
		got = append(got, p.Title+"|"+p.Type+"|"+strings.Repeat("x", len(p.Items)))
	}
	want := []string{"Limit|business-rule|xx", "Refund|term|x", "Orders table (1 of 3)|data-dictionary|x", "Orders table (2 of 3)|data-dictionary|x", "Orders table (3 of 3)|data-dictionary|x"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	if ps[2].ID == ps[3].ID || PlanText(ps[2], text) == PlanText(ps[3], text) || !strings.Contains(PlanText(ps[4], text), "date") {
		t.Fatal("the parts of a big item are its pieces")
	}
	kept := map[string]bool{}
	for _, it := range g.Items {
		kept[it.Key] = true
	}
	if err := CheckPlan(ps, kept); err != nil {
		t.Fatal(err)
	}
	bad := append(ps, Plan{Title: "Again", Type: "concept", Items: []string{ps[0].Items[0]}})
	if err := CheckPlan(bad, kept); err == nil || !strings.Contains(err.Error(), "two entries") {
		t.Fatalf("%v", err)
	}
	if err := CheckPlan([]Plan{{Title: "C", Type: "connector", Items: ps[0].Items}}, kept); err == nil {
		t.Fatal("a connector is a person's")
	}
	// planning again gives the same ids
	if again := PlanEntries(ws, g.Items, text); again[0].ID != ps[0].ID {
		t.Fatal("ids are stable")
	}

	// the person's types win; Structure checks what is written
	ws.Classes = map[string]Class{g.Items[2].Key: {Type: "concept", Sure: 100, By: "you"}}
	ws.Entries = PlanEntries(ws, g.Items, text)
	ws.Entries[0].Markdown = "---\nid: new-1\ntitle: Refund limits\ntype: business-rule\nstatus: draft\nowner: Finance\ntags: [refund]\nupdated: 2026-12-19\nsource: Refunds\neffective: unknown\nauthority: unknown\n---\n\n## Summary\nRefund limits.\n"
	ws.Entries[0].Stamp = Stamp(PlanText(ws.Entries[0], text))
	st := Structure(ws, g, text, kbskill.CheckOptions{Today: "2026-12-19", Source: "Refunds"})
	if st.Items[2].Type != "concept" || st.Items[2].By != "you" || st.Written != 1 || st.Blocked != 1 || !st.Entries[0].Block || st.Entries[0].Stale {
		t.Fatalf("%+v", st.Entries[0])
	}
	if st.Packs["rules"] != 2 || st.Packs["technical"] != 1 || len(st.Unplaced) != 0 {
		t.Fatalf("%+v", st.Packs)
	}
}

func TestParseSortAndPartition(t *testing.T) {
	s := ParseSort("1: business-rule | 90\n2: TERM (40)\n3: connector | 99\n4: nonsense\n9: concept", 4)
	if len(s) != 2 || s[1].Type != "business-rule" || s[1].Sure != 90 || s[2].Type != "term" || s[2].Sure != 40 {
		t.Fatalf("%+v", s)
	}
	p := ParsePartition("ENTRY: Refund rules | business-rule | 1, 2\n- ENTRY: Terms | term | 3, 1\nENTRY: nothing | term |", 3)
	if len(p) != 2 || !reflect.DeepEqual(p[0].Nums, []int{1, 2}) || !reflect.DeepEqual(p[1].Nums, []int{3}) {
		t.Fatalf("%+v", p)
	}
}

func TestPlanAcrossDocuments(t *testing.T) {
	docs := []Doc{
		{Name: "a.md", Title: "Refunds", Parts: []Part{
			{Heading: "Refunds › Limit", Text: "A refund over 500 EUR must be approved.", Kind: "business", Type: "rule"},
			{Heading: "Refunds › Refund", Text: "A refund is money paid back.", Kind: "business", Type: "glossary"},
		}},
		{Name: "b.md", Title: "Returns", Parts: []Part{
			{Heading: "Returns › Window", Text: "A return must be asked for within 30 days.", Kind: "business", Type: "rule"},
		}},
	}
	ws := Workspace{Settings: Settings{Budget: 400000}}
	g := Gather(ws, nil, docs)
	text := func(string) string { return "a few words" }
	shape := func(ps []Plan) []string {
		var got []string
		for _, p := range ps {
			got = append(got, p.Type+"|"+strings.Repeat("x", len(p.Items)))
		}
		return got
	}
	if got := shape(PlanEntries(ws, g.Items, text)); !reflect.DeepEqual(got, []string{"business-rule|x", "term|x", "business-rule|x"}) {
		t.Fatalf("by document: %v", got)
	}
	ws.Group = GroupType
	if got := shape(PlanEntries(ws, g.Items, text)); !reflect.DeepEqual(got, []string{"business-rule|xx", "term|x"}) {
		t.Fatalf("across documents: %v", got)
	}
}

func TestPlanRewrite(t *testing.T) {
	var p Plan
	now := time.Now()
	p.Rewrite("one", "s", "ai", now)
	if len(p.Versions) != 0 {
		t.Fatal("the first words are no version")
	}
	p.Rewrite("one\n", "s", "you", now)
	if len(p.Versions) != 0 || p.By != "you" {
		t.Fatal("the same words make no version")
	}
	for i := range MaxVersions + 3 {
		p.Rewrite(fmt.Sprint("v", i), "s", "ai", now)
	}
	if len(p.Versions) != MaxVersions || p.Versions[len(p.Versions)-1].Text != fmt.Sprint("v", MaxVersions+1) || p.Markdown != fmt.Sprint("v", MaxVersions+2) {
		t.Fatalf("%d %+v", len(p.Versions), p.Versions[len(p.Versions)-1])
	}
}
