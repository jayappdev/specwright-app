package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/core"
	"workflowstudio/internal/crashlog"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	h, err := core.New(core.Options{StoreDir: filepath.Join(t.TempDir(), "store"), Agent: "mock"})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{hub: h}
	t.Cleanup(func() { a.shutdown(context.TODO()) })
	return a
}

// A crash report is shown once.
func TestLastCrashOnce(t *testing.T) {
	lastCrashMu.Lock()
	lastCrash = &crashlog.Report{}
	lastCrashMu.Unlock()
	a := &App{}
	if a.LastCrash() == nil {
		t.Fatal("the report was not returned")
	}
	if a.LastCrash() != nil {
		t.Fatal("the report was returned twice")
	}
}

// Only web and mail addresses go to the browser; nothing opens before
// the window is up.
func TestOpenURLGuards(t *testing.T) {
	a := &App{}
	for _, u := range []string{"file:///etc/passwd", "javascript:alert(1)", "/Applications/Calculator.app", "", "ftp://x"} {
		if err := a.OpenURL(u); err == nil || !strings.Contains(err.Error(), "only web and mail") {
			t.Errorf("OpenURL(%q) = %v", u, err)
		}
	}
	for _, u := range []string{"https://example.com", " http://example.com/a?b=c ", "mailto:someone@example.com"} {
		if err := a.OpenURL(u); err == nil || !strings.Contains(err.Error(), "not ready") {
			t.Errorf("OpenURL(%q) before startup = %v", u, err)
		}
	}
}

// shutdown works before startup (no subscription yet).
func TestShutdownBeforeStartup(t *testing.T) {
	// not t.TempDir: the new hub's background writes may still land in the
	// store as it closes, and TempDir's cleanup fails on a folder not empty
	dir, err := os.MkdirTemp("", "shutdown")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { time.Sleep(100 * time.Millisecond); _ = os.RemoveAll(dir) })
	h, err := core.New(core.Options{StoreDir: filepath.Join(dir, "store"), Agent: "mock"})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{hub: h}
	a.shutdown(context.TODO())
}

// A prompt run through the App's bindings: it runs, is listed, and its
// events are kept.
func TestAppRunsAPrompt(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the mock agent")
	}
	a := newTestApp(t)
	ws := filepath.Join(t.TempDir(), "project")
	_ = os.MkdirAll(ws, 0o755)
	if _, err := a.OpenWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	events, unsub := a.hub.Bus.Subscribe(4096, nil)
	defer unsub()
	id, err := a.RunPrompt("say hi", core.PromptOptions{})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.After(60 * time.Second)
	for done := false; !done; {
		select {
		case e := <-events:
			if e.RunID == id && e.Type == "run.end" {
				if s := e.Str("state"); s != "done" {
					t.Fatalf("the run ended %s", s)
				}
				done = true
			}
		case <-deadline:
			t.Fatal("the run did not end")
		}
	}
	runs, err := a.Runs(10)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range runs {
		found = found || r.ID == id
	}
	if !found {
		t.Fatalf("run %s not listed in %d runs", id, len(runs))
	}
	// The brief first: the run can still record an event after run.end, so
	// the full list read second has at least as many.
	brief, err := a.RunEventsBrief(id, 3)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := a.RunEvents(id)
	if err != nil || len(evs) == 0 {
		t.Fatalf("RunEvents: %d, %v", len(evs), err)
	}
	if len(brief) == 0 || len(brief) > len(evs) {
		t.Fatalf("RunEventsBrief: %d of %d, %v", len(brief), len(evs), err)
	}
}
