package features

import (
	"os"
	"testing"
)

// TestBuiltEdition checks what a build made with real -ldflags gets. It
// runs only when FEATURES_EXPECT is set, as docs/guide/building.md shows:
//
//	FEATURES_EXPECT=askai,chats go test -tags production \
//	  -ldflags "$(go run ./scripts/edition -features chats,askai)" ./internal/features -run TestBuiltEdition
func TestBuiltEdition(t *testing.T) {
	want, ok := os.LookupEnv("FEATURES_EXPECT")
	if !ok {
		t.Skip("set FEATURES_EXPECT to check a build's flags")
	}
	e := Current()
	if got := Canonical(e.On); got != want {
		t.Fatalf("this build has %q, want %q (%s)", got, want, e.Problem)
	}
	t.Logf("%s: %q signed=%v problem=%q", e.Name, Canonical(e.On), e.Signed, e.Problem)
}
