package flow

import (
	"strings"
	"testing"
)

func TestWatchItemsFindsOnlyNewOnes(t *testing.T) {
	w := &Watch{Tool: "t", Every: 5, Mode: "items", Path: "data.issues", Key: "id"}
	ans := func(ids ...string) string {
		var p []string
		for _, id := range ids {
			p = append(p, `{"id":"`+id+`","title":"T`+id+`"}`)
		}
		return `{"data":{"issues":[` + strings.Join(p, ",") + `]}}`
	}
	// the first check only remembers what is there
	r, err := w.Look(ans("1", "2"), nil, "", true)
	if err != nil || !r.Baseline || len(r.Items) != 0 || len(r.Seen) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = w.Look(ans("3", "1", "2"), r.Seen, "", false)
	if err != nil || len(r.Items) != 1 || r.Items[0].Key != "3" || !strings.Contains(r.Items[0].JSON, `"T3"`) {
		t.Fatalf("%+v %v", r, err)
	}
	// an item that left the list and comes back is not new
	seen := r.Seen
	r, _ = w.Look(ans("3"), seen, "", false)
	r, _ = w.Look(ans("1", "3"), r.Seen, "", false)
	if len(r.Items) != 0 {
		t.Fatalf("%+v", r.Items)
	}
	// no key: the whole item tells them apart
	w.Key = ""
	r, _ = w.Look(ans("1"), nil, "", true)
	r, _ = w.Look(ans("1", "9"), r.Seen, "", false)
	if len(r.Items) != 1 || !strings.Contains(r.Items[0].JSON, `"9"`) {
		t.Fatalf("%+v", r.Items)
	}
	if _, err := w.Look("not json", nil, "", false); err == nil {
		t.Fatal("an items watch needs JSON")
	}
	if _, err := (&Watch{Mode: "items", Path: "data"}).Look(ans("1"), nil, "", false); err == nil || !strings.Contains(err.Error(), "not a list") {
		t.Fatal(err)
	}
}

func TestWatchValue(t *testing.T) {
	w := &Watch{Tool: "t", Every: 1, Mode: "value", Path: "build.status"}
	r, err := w.Look(`{"build":{"status":"running"}}`, nil, "", true)
	if err != nil || r.Changed || r.Value != "running" {
		t.Fatalf("%+v %v", r, err)
	}
	if r, _ = w.Look(`{"build":{"status":"running"}}`, nil, "running", false); r.Changed {
		t.Fatal("same value")
	}
	if r, _ = w.Look(`{"build":{"status":"failed"}}`, nil, "running", false); !r.Changed || r.Value != "failed" {
		t.Fatalf("%+v", r)
	}
	// plain text, no path: the whole answer
	if r, err = (&Watch{Mode: "value"}).Look("v2\n", nil, "v1", false); err != nil || !r.Changed || r.Value != "v2" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestWatchValidation(t *testing.T) {
	f := New("w", "W")
	f.Triggers = []Trigger{{ID: "a", Kind: "watch", Enabled: true, Watch: &Watch{Tool: "x", Every: 0, Mode: "odd"}}}
	n := 0
	for _, is := range Validate(f, nil) {
		if is.Level == "error" && strings.Contains(is.Message, "Watch") {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("want the interval and the mode refused: %+v", Validate(f, nil))
	}
	if d := (&Watch{Tool: "builtin:http_request", Every: 1, Mode: "items", Path: "items"}).Describe(); d != "when http_request shows new items in items (checked every minute)" {
		t.Fatal(d)
	}
}
