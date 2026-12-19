package kbbuild

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func shapeDocs() []Doc {
	return []Doc{
		{Name: "a.md", Title: "A", Source: "folder:x", Parts: []Part{{Heading: "Fees", Text: "The fee code is FX12 for transfers."}, {Heading: "Waiver", Text: "Fees are waived for 30 days."}}},
		{Name: "b.md", Title: "B", Source: "folder:x", Parts: []Part{{Heading: "Waiver", Text: "Fees are waived for 14 days."}}},
	}
}

func TestEditsVersionsAndLost(t *testing.T) {
	docs := shapeDocs()
	ws := Workspace{KB: "k"}
	g := Gather(ws, nil, docs)
	it := g.Items[0]
	now := time.Unix(1000, 0)
	ws.SetEdit(it, docs[0].Parts[0].Text, "The fee code is FX-12 for transfers.", "you", "", now)
	ws.SetEdit(it, docs[0].Parts[0].Text, "The fee code is FX-12 for all transfers.", "ai", "say all", now)
	e := ws.Edits[it.Key]
	if e.Text != "The fee code is FX-12 for all transfers." || e.By != "ai" || len(e.Versions) != 2 || e.Versions[0].By != "source" || e.Versions[1].By != "you" {
		t.Fatalf("%+v", e)
	}
	g = Gather(ws, nil, docs)
	if g.Items[0].Edited != "ai" || !strings.Contains(g.Items[0].Preview, "FX-12 for all") || g.Counts.Edited != 1 {
		t.Fatalf("the edit is used: %+v", g.Items[0])
	}
	// back to the original: no longer edited, its versions kept
	ws.SetEdit(it, docs[0].Parts[0].Text, docs[0].Parts[0].Text, "you", "", now)
	if e := ws.Edits[it.Key]; e.Text != "" || len(e.Versions) != 3 {
		t.Fatalf("%+v", e)
	}
	if g = Gather(ws, nil, docs); g.Items[0].Edited != "" || g.Counts.Edited != 0 {
		t.Fatalf("%+v", g.Items[0])
	}
	// the source changed under an edit: the edit is listed as lost
	ws.SetEdit(it, docs[0].Parts[0].Text, "Changed by you.", "you", "", now)
	docs[0].Parts[0].Text = "The fee code is FX13."
	g = Gather(ws, nil, docs)
	if len(g.Lost) != 1 || g.Lost[0].Text != "Changed by you." || g.Lost[0].Heading != "Fees" {
		t.Fatalf("%+v", g.Lost)
	}
}

func TestOrderAndConflicts(t *testing.T) {
	docs := shapeDocs()
	ws := Workspace{KB: "k", Settings: Settings{Budget: 1000}}
	g := Gather(ws, nil, docs)
	k := []string{g.Items[0].Key, g.Items[1].Key, g.Items[2].Key}
	ws.Order = []string{k[2], k[0]}
	g = Gather(ws, nil, docs)
	got := []string{g.Items[0].Key, g.Items[1].Key, g.Items[2].Key}
	// the one not named follows the item it came after in its source
	if !reflect.DeepEqual(got, []string{k[2], k[0], k[1]}) {
		t.Fatalf("%v", got)
	}
	ws.Conflicts = []Conflict{{ID: "c1", Topic: "waiver period", Sides: []Side{{Key: k[1], Says: "30 days"}, {Key: k[2], Says: "14 days"}}}}
	g = Gather(ws, nil, docs)
	if g.Counts.Conflicts != 1 || len(g.Conflicts) != 1 || g.Items[0].Conflict != "c1" || g.Items[1].Conflict != "" {
		t.Fatalf("%+v %+v", g.Counts, g.Items)
	}
	ws.Conflicts[0].Choice = "both"
	if g = Gather(ws, nil, docs); g.Counts.Conflicts != 0 || g.Items[0].Conflict != "" || len(g.Conflicts) != 1 {
		t.Fatalf("a settled conflict is listed, not open: %+v", g.Counts)
	}
	// an item gone: nothing to choose between
	docs = docs[:1]
	if g = Gather(ws, nil, docs); len(g.Conflicts) != 0 {
		t.Fatalf("%+v", g.Conflicts)
	}
}

func TestParseAnswers(t *testing.T) {
	before := []string{"one", "two", "three", "four"}
	got := ParseChanges("```\nHere you are.\n=== PASSAGE 1\nOne, better.\n=== PASSAGE 2 UNCHANGED\n=== PASSAGE 3 REMOVE\n=== PASSAGE 4\n<<<\nfour\n>>>\n=== PASSAGE 9\nno such\n```", 4, before)
	want := []Change{{N: 1, Text: "One, better."}, {N: 3, Remove: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if o := ParseOrder("3, 1\n1\n7", 3); !reflect.DeepEqual(o, []int{3, 1, 2}) {
		t.Fatalf("%v", o)
	}
	cs := ParseConflicts("- CONFLICT: waiver period | 2: 30 days | passage 3: 14 days\nCONFLICT: lonely | 1: x\nNONE", 3)
	if len(cs) != 1 || cs[0].Topic != "waiver period" || cs[0].Says[3] != "14 days" || !reflect.DeepEqual(cs[0].Nums, []int{2, 3}) {
		t.Fatalf("%+v", cs)
	}
	if ConflictID("Waiver  period", []string{"b", "a"}) != ConflictID("waiver period", []string{"a", "b"}) {
		t.Fatal("the same conflict, the same id")
	}
	if Replace("fx12 and FX12.", "FX12", "FX-12") != "FX-12 and FX-12." || !Contains("aFX12", "fx12") {
		t.Fatal("replace")
	}
}
