package builtin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func state(t *testing.T, b *Box, a map[string]any) string {
	t.Helper()
	a["store"] = "inbox-triage"
	return call(t, b, "state_store", a)
}

func TestStateStoreValues(t *testing.T) {
	b, root := box(t)
	if got := state(t, b, map[string]any{"key": "last_id"}); got != "null" {
		t.Fatalf("a first run reads null, got %q", got)
	}
	state(t, b, map[string]any{"action": "set", "key": "last_id", "value": 42.0})
	state(t, b, map[string]any{"action": "set", "key": "owners", "value": []any{"ana", "bo"}})
	if got := state(t, b, map[string]any{"key": "last_id"}); got != "42" {
		t.Fatalf("get = %q", got)
	}
	var many map[string]any
	if err := json.Unmarshal([]byte(state(t, b, map[string]any{"keys": []any{"owners", "missing"}})), &many); err != nil || many["missing"] != nil || len(many["owners"].([]any)) != 2 {
		t.Fatalf("get keys = %v %v", many, err)
	}
	if out := state(t, b, map[string]any{"action": "list"}); !strings.Contains(out, "2 keys") || !strings.Contains(out, `owners = ["ana","bo"]`) {
		t.Fatalf("list:\n%s", out)
	}
	// kept between runs: in the project's Workflow Studio folder, as JSON
	if _, err := os.Stat(filepath.Join(root, ".codegen", "state", "inbox-triage.json")); err != nil {
		t.Fatal(err)
	}
	b2 := New(Config{})
	b2.SetRoot(root)
	if got := state(t, b2, map[string]any{"key": "last_id"}); got != "42" {
		t.Fatalf("another box (a later run) reads %q", got)
	}
	state(t, b, map[string]any{"action": "delete", "key": "last_id"})
	if got := state(t, b, map[string]any{"key": "last_id"}); got != "null" {
		t.Fatalf("after delete: %q", got)
	}
	if _, err := b.Call(context.Background(), "state_store", map[string]any{"store": "inbox-triage", "action": "clear"}); err == nil {
		t.Fatal("clear needs confirm")
	}
	state(t, b, map[string]any{"action": "clear", "confirm": true})
	if out := state(t, b, map[string]any{"action": "list"}); !strings.Contains(out, "0 keys") {
		t.Fatalf("after clear:\n%s", out)
	}
}

func TestStateStoreSeen(t *testing.T) {
	b, _ := box(t)
	seen := func(a map[string]any) (fresh []string, before int) {
		a["action"] = "seen"
		var r struct {
			New    []string `json:"new"`
			Before int      `json:"seen_before"`
		}
		if err := json.Unmarshal([]byte(state(t, b, a)), &r); err != nil {
			t.Fatal(err)
		}
		return r.New, r.Before
	}
	if n, before := seen(map[string]any{"items": []any{"A", "B", "A"}}); strings.Join(n, ",") != "A,B" || before != 0 {
		t.Fatalf("first: %v %d", n, before)
	}
	if n, before := seen(map[string]any{"items": []any{"B", "C"}, "check_only": true}); strings.Join(n, ",") != "C" || before != 1 {
		t.Fatalf("check only: %v %d", n, before)
	}
	if n, _ := seen(map[string]any{"items": []any{"C"}}); strings.Join(n, ",") != "C" {
		t.Fatalf("check_only must not remember: %v", n)
	}
	if n, before := seen(map[string]any{"items": []any{"A", "B", "C"}}); len(n) != 0 || before != 3 {
		t.Fatalf("all seen: %v %d", n, before)
	}
}

func TestStateStoreRefusals(t *testing.T) {
	b, _ := box(t)
	for name, a := range map[string]map[string]any{
		"no store":           {"key": "x"},
		"a bad store name":   {"store": "../etc", "key": "x"},
		"set without key":    {"store": "s", "action": "set", "value": 1.0},
		"set without value":  {"store": "s", "action": "set", "key": "x"},
		"seen without items": {"store": "s", "action": "seen"},
		"an unknown action":  {"store": "s", "action": "pop"},
	} {
		if _, err := b.Call(context.Background(), "state_store", a); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Runs at the same time do not lose each other's changes.
func TestStateStoreConcurrent(t *testing.T) {
	b, _ := box(t)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _ = b.Call(context.Background(), "state_store", map[string]any{"store": "s", "action": "seen", "items": []any{string(rune('a' + i))}})
		}(i)
	}
	wg.Wait()
	out := call(t, b, "state_store", map[string]any{"store": "s", "action": "list"})
	if !strings.Contains(out, "20 items seen") {
		t.Fatalf("lost updates:\n%s", out)
	}
}

func TestItemList(t *testing.T) {
	for in, want := range map[string]string{
		`["A-1", "A-2", 7]`: "A-1|A-2|7",
		"A-1\nA-2\n\n":      "A-1|A-2",
		"A-1, A-2":          "A-1|A-2",
		"":                  "",
	} {
		if got := strings.Join(itemList(in), "|"); got != want {
			t.Errorf("itemList(%q) = %q, want %q", in, got, want)
		}
	}
	if got := strings.Join(itemList([]any{"x", "y"}), "|"); got != "x|y" {
		t.Errorf("a list: %q", got)
	}
}
