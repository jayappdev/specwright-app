package kbbuild

import (
	"strings"
	"testing"

	"workflowstudio/internal/ctxfit"
)

func docs() []Doc {
	big := strings.Repeat("refund policy words ", 400) // about 2000 tokens
	return []Doc{
		{Name: "docs/refunds.md", Title: "Refunds", Source: "folder:docs", Parts: []Part{
			{Heading: "Refunds", Text: "Refunds take five days."},
			{Heading: "Office", Text: "The office has a garden and a café."},
			{Heading: "Long", Text: big},
		}},
		{Name: "https://example.com/faq", Title: "FAQ", Source: "url:https://example.com/faq", Parts: []Part{
			{Text: "Refunds take five days."},
			{Text: "Refund requests go to the billing team."},
		}},
	}
}

func TestGatherFitsAndPlansBatches(t *testing.T) {
	ws := Workspace{Settings: Settings{Goal: "refund requests", Budget: 1000, Batches: 3}}
	srcs := []Source{{Key: "folder:docs", Label: "docs", Kind: "folder"}, {Key: "url:https://example.com/faq", Label: "FAQ", Kind: "url"}}
	g := Gather(ws, srcs, docs())
	if g.Cap != 3000 || g.Used > g.Cap {
		t.Fatalf("cap %d, used %d", g.Cap, g.Used)
	}
	by := map[string]Item{}
	for _, it := range g.Items {
		by[it.Heading+"|"+it.Preview] = it
	}
	if it := by["Office|The office has a garden and a café."]; it.Kept || it.Reason != ctxfit.OffTopic {
		t.Fatalf("off topic: %+v", it)
	}
	rep := by["|Refunds take five days."]
	if rep.Reason != ctxfit.Repeat || rep.RepeatOf != g.Items[0].Key {
		t.Fatalf("the FAQ's first line repeats the refunds page: %+v", rep)
	}
	// the long part is bigger than one batch: it gets one of its own
	long := g.Items[2]
	if !long.Kept || long.Batch < 2 || g.Planned < 2 {
		t.Fatalf("long part %+v, planned %d", long, g.Planned)
	}
	if len(g.Sources) != 2 || g.Sources[0].Items != 3 || g.Sources[1].Items != 2 {
		t.Fatalf("sources: %+v", g.Sources)
	}
	if g.Counts.Repeat != 1 || g.Counts.OffTopic != 1 {
		t.Fatalf("counts: %+v", g.Counts)
	}
}

func TestGatherPinsByKey(t *testing.T) {
	d := docs()
	office := ItemKey(d[0].Name, d[0].Parts[1].Text)
	first := ItemKey(d[0].Name, d[0].Parts[0].Text)
	ws := Workspace{Settings: Settings{Goal: "refund requests"}, Pins: map[string]string{office: "keep", first: "drop"}}
	g := Gather(ws, nil, d)
	if it := g.Items[1]; !it.Kept || it.Reason != ctxfit.KeptByYou || it.Pin != "keep" {
		t.Fatalf("kept by you: %+v", it)
	}
	if it := g.Items[0]; it.Kept || it.Reason != ctxfit.LeftByYou {
		t.Fatalf("left out by you: %+v", it)
	}
	// with the first left out, the FAQ's copy of it is not a repeat any more
	if it := g.Items[3]; it.Reason == ctxfit.Repeat {
		t.Fatalf("not a repeat of a part left out: %+v", it)
	}
	if g.Sources[0].Label != "Other documents" && g.Sources[0].Key != "folder:docs" {
		t.Fatalf("a source not listed is still summed: %+v", g.Sources)
	}
}

func TestSettingsFixed(t *testing.T) {
	s := Settings{Budget: 10, Batches: 900, Priority: map[string]string{"a": "normal", "b": "high", "c": "bogus"}}.Fixed()
	if s.Budget != MinBudget || s.Batches != MaxBatches || len(s.Priority) != 1 || s.Priority["b"] != "high" {
		t.Fatalf("%+v", s)
	}
	if d := (Settings{}).Fixed(); d.Budget != DefaultBudget || d.Batches != DefaultBatches {
		t.Fatalf("defaults: %+v", d)
	}
}

func TestItemKeyIgnoresSpacingAndCase(t *testing.T) {
	if ItemKey("a", "Hello   World") != ItemKey("a", "hello world") || ItemKey("a", "x") == ItemKey("b", "x") {
		t.Fatal("keys")
	}
}

func TestParseReading(t *testing.T) {
	r, err := ParseReading("KIND: activity\nTITLE: \"Refunds\"\n===\nSteps.\n===\nQUESTIONS:\n1. Who approves?\n- Who approves?\nnone\n")
	if err != nil || r.Kind != "activity" || r.Title != "Refunds" || r.Text != "Steps." || len(r.Questions) != 1 || r.Questions[0] != "Who approves?" {
		t.Fatalf("%+v %v", r, err)
	}
	if r, _ = ParseReading("KIND: poem\nTITLE: x\n===\nWords.\n===\nQUESTIONS:\nnone"); r.Kind != "" || len(r.Questions) != 0 {
		t.Fatalf("%+v", r)
	}
	if r, err = ParseReading("Just words."); err != nil || r.Text != "Just words." {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err = ParseReading("KIND: data\n===\n\n===\nnone"); err == nil {
		t.Fatal("no text")
	}
}
