package wincred

import (
	"testing"

	"workflowstudio/internal/flow"
)

func TestWincredBlobs(t *testing.T) {
	for _, v := range []string{"hunter2", "pä$$wörd ✓", "x"} {
		if got := Value(Blob(v)); got != v {
			t.Fatalf("round trip %q → %q", v, got)
		}
	}
	if got := Value([]byte("utf8-pässword")); got != "utf8-pässword" {
		t.Fatalf("utf-8: %q", got)
	}
	if b := Blob("ab"); string(b) != "a\x00b\x00" {
		t.Fatalf("not UTF-16LE: %q", b)
	}
	if got := Value(nil); got != "" {
		t.Fatal(got)
	}
	own := Targets(flow.KeychainRef{Service: "SpecWright", Account: "token"})
	other := Targets(flow.KeychainRef{Service: "git:https://github.com", Account: "ann"})
	if len(own) != 1 || own[0] != "SpecWright/token" || len(other) != 2 || other[1] != "git:https://github.com" {
		t.Fatalf("%v %v", own, other)
	}
}
