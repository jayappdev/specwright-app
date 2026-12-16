package store

import (
	"testing"
	"time"
)

func TestWorkspacesNewestFirstWithoutRepeats(t *testing.T) {
	s, err := openForTest(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i, r := range []Run{
		{ID: "1", Workspace: "/a", Started: now.Add(-3 * time.Hour)},
		{ID: "2", Workspace: "/b", Started: now.Add(-2 * time.Hour)},
		{ID: "3", Workspace: "/a", Started: now.Add(-1 * time.Hour)},
		{ID: "4", Workspace: "", Started: now},
	} {
		if err := s.SaveRun(r); err != nil {
			t.Fatal(i, err)
		}
	}
	got, err := s.Workspaces()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "/a" || got[1] != "/b" {
		t.Fatalf("Workspaces = %v", got)
	}
}
