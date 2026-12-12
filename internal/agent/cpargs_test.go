package agent

import (
	"encoding/json"
	"testing"
)

// apply_patch's arguments come as plain text: two different patches must
// not look like the same call (the loop detector paused real edits).
func TestCopilotPlainTextArgumentsAreKept(t *testing.T) {
	a := cpArgs(json.RawMessage(`"*** Begin Patch\n*** Update File: a.java"`))
	b := cpArgs(json.RawMessage(`"*** Begin Patch\n*** Update File: b.java"`))
	if a["input"] == nil || a["input"] == b["input"] {
		t.Fatalf("%v %v", a, b)
	}
	if m := cpArgs(json.RawMessage(`{"command":"ls"}`)); m["command"] != "ls" {
		t.Fatal(m)
	}
	if m := cpArgs(nil); len(m) != 0 {
		t.Fatal(m)
	}
}
