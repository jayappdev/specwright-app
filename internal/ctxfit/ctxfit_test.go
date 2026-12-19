package ctxfit

import (
	"strings"
	"testing"
)

func TestFitReasons(t *testing.T) {
	long := strings.Repeat("filler words here ", 60) // about 270 tokens
	srcs := []Source{
		{Parts: []string{"Billing overview", "Invoices are sent monthly to billing contacts.", "The office has a garden."}},
		{Parts: []string{"Invoices are sent monthly to billing contacts.", "billing " + long, "billing refunds take five days"}},
	}
	r := Fit("billing invoices", 60, srcs)
	got := func(s, p int) string { return r.Sources[s].Parts[p].Reason }
	if got(0, 0) != Kept || got(0, 1) != Kept {
		t.Fatalf("the start and the on-topic part are kept: %+v", r.Sources[0].Parts)
	}
	if got(0, 2) != OffTopic {
		t.Fatalf("the garden is not about the goal: %q", got(0, 2))
	}
	if got(1, 0) != Repeat || r.Sources[1].Parts[0].RepeatOf != [2]int{0, 1} {
		t.Fatalf("a repeat names what it repeats: %+v", r.Sources[1].Parts[0])
	}
	if got(1, 1) != OverBudget {
		t.Fatalf("the long part does not fit: %q", got(1, 1))
	}
	if r.Used > r.Budget {
		t.Fatalf("used %d of %d", r.Used, r.Budget)
	}
}

func TestFitPins(t *testing.T) {
	long := strings.Repeat("many words ", 100)
	srcs := []Source{{
		Parts: []string{"Start", long, "the goal topic is here", "the goal again"},
		Pins:  []Pin{Auto, Keep, Drop},
	}}
	r := Fit("goal topic", 50, srcs)
	ps := r.Sources[0].Parts
	if !ps[1].Kept || ps[1].Reason != KeptByYou {
		t.Fatalf("a part kept by you stays, over the budget too: %+v", ps[1])
	}
	if ps[2].Kept || ps[2].Reason != LeftByYou {
		t.Fatalf("a part left out by you is never kept: %+v", ps[2])
	}
	if r.Used <= r.Budget {
		t.Fatalf("what you keep counts, even past the budget: %d of %d", r.Used, r.Budget)
	}
}

func TestFitNoGoalKeepsInOrder(t *testing.T) {
	r := Fit("", 1000, []Source{{Parts: []string{"a", "b"}}, {Priority: "low", Parts: []string{"c"}}})
	for si, s := range r.Sources {
		for pi, p := range s.Parts {
			if !p.Kept {
				t.Fatalf("source %d part %d: %q", si, pi, p.Reason)
			}
		}
	}
}
