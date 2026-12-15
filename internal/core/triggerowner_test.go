package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"workflowstudio/internal/bus"
)

// otherApp starts another process of this program (so it counts as a
// Workflow Studio) and returns its id; it is stopped when the test ends.
func otherApp(t *testing.T) *exec.Cmd {
	t.Helper()
	c := exec.Command(os.Args[0], "-test.run=^$")
	c.Env = append(os.Environ(), "FLOWWRIGHT_TEST_SLEEP=1")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Process.Kill(); _, _ = c.Process.Wait() })
	return c
}

func TestTriggerClaimGoesToOneProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "triggers.lock")
	if mine, _ := takeTriggers(path); !mine {
		t.Fatal("a free claim is taken")
	}
	if mine, _ := takeTriggers(path); !mine {
		t.Fatal("this process keeps its own claim")
	}
	releaseTriggers(path)

	other := otherApp(t)
	pid := other.Process.Pid
	_ = os.WriteFile(path, []byte(strconv.Itoa(pid)), 0o644)
	if mine, owner := takeTriggers(path); mine || owner != pid {
		t.Fatalf("a live Workflow Studio's claim: mine %v, owner %d", mine, owner)
	}
	old := time.Now().Add(-2 * triggerStale())
	_ = os.Chtimes(path, old, old) // it stopped touching it: stuck, or the id was reused
	if mine, _ := takeTriggers(path); !mine {
		t.Fatal("a stale claim is taken over")
	}
	_ = os.WriteFile(path, []byte(strconv.Itoa(pid)), 0o644)
	_ = other.Process.Kill()
	_, _ = other.Process.Wait()
	if mine, _ := takeTriggers(path); !mine {
		t.Fatal("a claim of a process that has gone is taken over")
	}
}

func TestSchedulerWaitsWhileAnotherRunsTheTriggers(t *testing.T) {
	h, ws := newHub(t)
	other := otherApp(t)
	claim := h.triggerClaim(ws)
	_ = os.WriteFile(claim, []byte(strconv.Itoa(other.Process.Pid)), 0o644)
	ch, unsub := h.Bus.Subscribe(16, func(e bus.Event) bool { return e.Type == "triggers.elsewhere" })
	defer unsub()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan bool, 1)
	go func() { done <- h.waitForTriggers(ctx, ws, claim) }()
	select {
	case e := <-ch:
		if e.Data["pid"] != other.Process.Pid {
			t.Fatalf("%+v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no triggers.elsewhere event")
	}
	cancel()
	if <-done {
		t.Fatal("it ran the triggers while another process held them")
	}
}
