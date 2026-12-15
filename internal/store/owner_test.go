package store

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

// a run another Workflow Studio window is running is not marked interrupted;
// one whose window is gone is
func TestMarkInterruptedSkipsLiveOwners(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// another Workflow Studio window: this program again
	cmd := exec.Command(os.Args[0], "-test.run=^TestOtherWindow$")
	cmd.Env = append(os.Environ(), "STORE_OTHER_WINDOW=1")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	defer cmd.Process.Kill()
	// a live process that is not Workflow Studio: the id of a window that closed,
	// reused by the system
	reused := exec.Command("sleep", "30")
	if err := reused.Start(); err != nil {
		t.Skip(err)
	}
	defer reused.Process.Kill()
	gone := exec.Command("true")
	_ = gone.Run()
	now := time.Now()
	for _, r := range []Run{
		{ID: "mine", State: "running", Started: now},
		{ID: "other-window", State: "running", Started: now, Owner: cmd.Process.Pid},
		{ID: "closed-window", State: "running", Started: now, Owner: gone.Process.Pid},
		{ID: "reused-id", State: "running", Started: now, Owner: reused.Process.Pid},
	} {
		if err := s.SaveRun(r); err != nil {
			t.Fatal(err)
		}
	}
	if r, _ := s.GetRun("mine"); r.Owner != os.Getpid() {
		t.Fatalf("a live run records its owner: %d", r.Owner)
	}
	if n := s.MarkInterrupted(); n != 3 {
		t.Fatalf("interrupted %d, want 3 (this process's, the closed window's and the reused id's)", n)
	}
	if evs, _ := s.Events("reused-id"); len(evs) != 1 || evs[0].Type != "run.end" {
		t.Fatalf("an interrupted run ends with run.end: %+v", evs)
	}
	if r, _ := s.GetRun("other-window"); r.State != "running" {
		t.Fatalf("the other window's run: %s", r.State)
	}
	if r, _ := s.GetRun("closed-window"); r.State != "interrupted" {
		t.Fatalf("the closed window's run: %s", r.State)
	}
}

// TestOtherWindow stands in for another Workflow Studio window (above).
func TestOtherWindow(t *testing.T) {
	if os.Getenv("STORE_OTHER_WINDOW") == "" {
		t.Skip("run by TestMarkInterruptedSkipsLiveOwners")
	}
	time.Sleep(30 * time.Second)
}
