package core

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"workflowstudio/internal/flow"
)

// A trigger whose flow file was written by anything but Flow Studio (a
// cloned repository, a git pull, an AI's file edits) does not start by
// itself until the person turns it on here; saves in the app keep that.
func TestTriggersFromElsewhereWaitForThePerson(t *testing.T) {
	stubKeychain(t)
	clock := time.Date(2026, 12, 18, 9, 0, 0, 0, time.Local)
	var mu sync.Mutex
	setTriggerClock(t, func() time.Time { mu.Lock(); defer mu.Unlock(); return clock })
	advance := func(d time.Duration) { mu.Lock(); clock = clock.Add(d); mu.Unlock() }
	h, ws := flowHub(t)

	f, _ := flow.Load(ws, "notes")
	f.Triggers = []flow.Trigger{{ID: "hourly", Kind: "schedule", Name: "Hourly", Enabled: true,
		Schedule: &flow.Schedule{Mode: "every", Every: 1, Unit: "hours"}, Inputs: map[string]string{"version": "1"}}}
	f.Rev = ""
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	view := func(id string) TriggerView {
		t.Helper()
		v, err := h.FlowTriggers(id)
		if err != nil || len(v) != 1 {
			t.Fatal(v, err)
		}
		return v[0]
	}
	if view("notes").NotHere {
		t.Fatal("a flow saved here is on here")
	}

	// the file changes outside the app: same flow, another prompt
	p := flow.Path(ws, "notes")
	b, _ := os.ReadFile(p)
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), "Write notes for", "Write all notes for", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if !view("notes").NotHere {
		t.Fatal("a flow changed outside the app must be off here")
	}
	h.checkTriggers(ws) // works out the next run
	advance(time.Hour + 5*time.Second)
	h.checkTriggers(ws)
	if v := view("notes"); v.State.LastRunID != "" || v.State.Runs != 0 {
		t.Fatalf("it must not start by itself: %+v", v.State)
	}

	// saves in the app keep the flow off: tags, a rename, a new version
	if _, err := h.SetFlowTags("notes", []string{"weekly"}); err != nil {
		t.Fatal(err)
	}
	if !view("notes").NotHere {
		t.Fatal("changing tags must not turn the triggers on")
	}
	st, err := h.RenameFlow("notes", "Weekly notes")
	if err != nil {
		t.Fatal(err)
	}
	id := st.Flow.ID
	if !view(id).NotHere {
		t.Fatal("renaming must not turn the triggers on")
	}
	cur, _ := flow.Load(ws, id)
	ver, err := h.SaveFlowVersion(id, *cur)
	if err != nil {
		t.Fatal(err)
	}
	if !view(ver.Flow.ID).NotHere {
		t.Fatal("a new version keeps the original's standing")
	}

	// the person turns them on: it runs on time, and saves keep it on
	if err := h.AllowFlowTriggers(id); err != nil {
		t.Fatal(err)
	}
	if view(id).NotHere {
		t.Fatal("turned on here")
	}
	h.checkTriggers(ws) // the run time that passed while it was off counts as missed, as for a trigger turned off
	advance(time.Hour)
	h.checkTriggers(ws)
	if v := view(id); v.State.LastRunID == "" {
		t.Fatalf("it should run now: %+v", v.State)
	}
	if _, err := h.SetFlowTags(id, []string{"daily"}); err != nil {
		t.Fatal(err)
	}
	if view(id).NotHere {
		t.Fatal("a save in the app keeps the triggers on")
	}

	// an imported flow starts off
	exp, err := h.ExportFlow(id)
	if err != nil {
		t.Fatal(err)
	}
	imp, err := h.ImportFlow(exp)
	if err != nil {
		t.Fatal(err)
	}
	if !view(imp.Flow.ID).NotHere {
		t.Fatal("an imported flow's triggers must start off here")
	}
	// the list of allowed flows is the person's own
	if fi, err := os.Stat(filepath.Join(h.Store.Dir(), "triggers", "allowed.json")); err != nil || (fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/') {
		t.Fatal(fi, err)
	}
}

// The headless command runs the folder a person told it to serve as it is.
func TestHeadlessRunsTheFolderTriggers(t *testing.T) {
	h, ws := flowHub(t)
	f, _ := flow.Load(ws, "notes")
	f.Rev = "elsewhere"
	if h.flowAllowedHere(ws, f) {
		t.Fatal("a revision never saved here is not allowed")
	}
	h.headless = true
	if !h.flowAllowedHere(ws, f) {
		t.Fatal("headless serves the folder's flows as they are")
	}
}

// Every save of a flow by the app goes through saveFlowFrom, which keeps
// the triggers' standing; a plain flow.Save would leave them off (or, worse,
// a later change would forget to keep them off).
func TestFlowsAreSavedThroughSaveFlowFrom(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	re := regexp.MustCompile(`\bflow\.Save\(`)
	for _, p := range files {
		if strings.HasSuffix(p, "_test.go") || p == "triggerallow.go" {
			continue
		}
		b, _ := os.ReadFile(p)
		if re.Match(b) {
			t.Errorf("%s calls flow.Save: use h.saveFlow or saveFlowFrom (triggerallow.go)", p)
		}
	}
}
