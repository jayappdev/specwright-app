package loop

import "testing"

func TestRepeatTrips(t *testing.T) {
	d := New(Config{})
	args := map[string]any{"file_path": "a.go"}
	for i := 1; i <= 2; i++ {
		if d.ToolCall("Read", args) != nil {
			t.Fatalf("tripped too early, at call %d", i)
		}
	}
	if v := d.ToolCall("Read", args); v == nil || v.Count != 3 {
		t.Fatalf("want loop at 3, got %+v", v)
	}
}

func TestWindowTrips(t *testing.T) {
	d := New(Config{MaxRepeat: 10, MaxInWin: 3})
	for i := 0; i < 2; i++ {
		d.ToolCall("Read", "x")
		d.ToolCall("Write", i)
	}
	if v := d.ToolCall("Read", "x"); v == nil {
		t.Fatal("want window loop")
	}
}

func TestDistinctCallsPass(t *testing.T) {
	d := New(Config{})
	for i := 0; i < 50; i++ {
		if v := d.ToolCall("Read", i); v != nil {
			t.Fatalf("false positive at %d: %+v", i, v)
		}
	}
}

func TestCallsWithoutArgumentsAreNotALoop(t *testing.T) {
	d := New(Config{})
	for i := 0; i < 10; i++ {
		for _, args := range []any{nil, map[string]any{}} {
			if v := d.ToolCall("apply_patch", args); v != nil {
				t.Fatalf("edits without reported arguments taken for a loop at %d: %+v", i, v)
			}
		}
	}
}

// The same call whose answer keeps changing (a build polled until it ends,
// a file read again after each edit) is progress, not a loop.
func TestSameCallNewAnswerIsProgress(t *testing.T) {
	d := New(Config{})
	args := map[string]any{"command": "npm test"}
	for i := 0; i < 20; i++ {
		id := string(rune('a' + i))
		if v := d.Call(id, "bash", args); v != nil {
			t.Fatalf("progress taken for a loop at %d: %+v", i, v)
		}
		d.Result(id, true, "tests run: "+string(rune('0'+i%10))+string(rune('a'+i)))
	}
}

// The same call getting the same answer is a loop, and the verdict says
// what led to it.
func TestSameCallSameAnswerTrips(t *testing.T) {
	d := New(Config{})
	args := map[string]any{"path": "src/app.go"}
	var v *Verdict
	n := 0
	for v == nil && n < 10 {
		id := string(rune('a' + n))
		v = d.Call(id, "view", args)
		d.Result(id, true, "package main")
		n++
	}
	if v == nil || n != 4 {
		t.Fatalf("want a loop at the 4th call (the 3rd with the same answer), got %+v after %d", v, n)
	}
	if r := d.Recent(); len(r) != 4 || r[3] != v.Action {
		t.Fatalf("recent: %q", r)
	}
}

// Copilot reports the same intent before many calls; that is not a loop.
func TestBookkeepingIsNotALoop(t *testing.T) {
	d := New(Config{})
	for i := 0; i < 20; i++ {
		id := string(rune('a' + i))
		if v := d.Call(id, "report_intent", map[string]any{"intent": "Exploring codebase"}); v != nil {
			t.Fatalf("report_intent taken for a loop at %d: %+v", i, v)
		}
		d.Result(id, true, "Intent logged")
		if v := d.Call(id+"x", "view", map[string]any{"path": "src/" + id}); v != nil {
			t.Fatalf("reading files taken for a loop at %d: %+v", i, v)
		}
		if v := d.Call(id+"y", "TodoWrite", map[string]any{"todos": "same"}); v != nil {
			t.Fatalf("TodoWrite taken for a loop at %d: %+v", i, v)
		}
	}
}
