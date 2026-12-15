package core

import (
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/bus"
)

// recordNotify replaces osNotify for one test; the channel gets "title|message".
func recordNotify(t *testing.T) chan string {
	t.Helper()
	got := make(chan string, 16)
	old := osNotify
	osNotify = func(title, msg string) { got <- title + "|" + msg }
	t.Cleanup(func() { osNotify = old })
	return got
}

func TestNotifySettingsDefaultsAndSave(t *testing.T) {
	h, _ := newHub(t)
	s := h.NotifySettings()
	if !s.Reviews || !s.Gates || !s.Permissions || !s.LongRuns || s.LongRunMinutes != 1 || s.WhenFocusedToo {
		t.Fatalf("defaults: %+v", s)
	}
	s.Gates, s.LongRunMinutes = false, 10
	if _, err := h.SaveNotifySettings(s); err != nil {
		t.Fatal(err)
	}
	if got := h.NotifySettings(); got.Gates || got.LongRunMinutes != 10 || !got.Reviews {
		t.Fatalf("saved: %+v", got)
	}
	s.LongRunMinutes = 0
	if _, err := h.SaveNotifySettings(s); err == nil {
		t.Fatal("0 minutes saved")
	}
}

func TestAttentionKinds(t *testing.T) {
	h, _ := newHub(t)
	s := defaultNotifySettings()
	at := time.Now()
	cases := []struct {
		e     bus.Event
		title string // "" for no notification
	}{
		{bus.Event{Type: "flow.review", RunID: "f1", Step: "n1", Summary: "Waiting for your review of Draft"}, "A flow run is waiting for you"},
		{bus.Event{Type: "permission.request", Summary: "Allow Bash? rm -rf build", Data: map[string]any{"id": "p1"}}, "Workflow Studio asks before a tool runs"},
		{bus.Event{Type: "workflow.changed", Step: "specify", Data: map[string]any{"status": "paused"}}, "A Spec workflow step waits for your approval"},
		{bus.Event{Type: "workflow.changed", Step: "specify", Data: map[string]any{"status": "running"}}, ""},
		{bus.Event{Type: "workflow.changed", Step: PlaygroundStep, Data: map[string]any{"status": "paused"}}, ""},
		// a run of two minutes that finished, one that failed, one stopped, one short
		{bus.Event{Type: "run.start", RunID: "r1", Summary: "Started flow Report", TS: at}, ""},
		{bus.Event{Type: "run.end", RunID: "r1", TS: at.Add(2 * time.Minute), Data: map[string]any{"state": "done"}}, "Flow Report finished"},
		{bus.Event{Type: "run.start", RunID: "r2", Step: PlaygroundStep, TS: at}, ""},
		{bus.Event{Type: "run.end", RunID: "r2", TS: at.Add(3 * time.Minute), Data: map[string]any{"state": "failed", "reason": "timeout"}}, "Ask AI failed"},
		{bus.Event{Type: "run.start", RunID: "r3", Summary: "Started flow X", TS: at}, ""},
		{bus.Event{Type: "run.end", RunID: "r3", TS: at.Add(5 * time.Minute), Data: map[string]any{"state": "stopped"}}, ""},
		{bus.Event{Type: "run.start", RunID: "r4", Summary: "Started flow Y", TS: at}, ""},
		{bus.Event{Type: "run.end", RunID: "r4", TS: at.Add(20 * time.Second), Data: map[string]any{"state": "done"}}, ""},
	}
	for _, c := range cases {
		title, msg, _ := h.attentionOf(c.e, s)
		if title != c.title {
			t.Errorf("%s %v: title %q, want %q (%s)", c.e.Type, c.e.Data, title, c.title, msg)
		}
	}
	// each kind can be turned off
	off := NotifySettings{LongRunMinutes: 1}
	for _, e := range []bus.Event{
		{Type: "flow.review", RunID: "f1", Summary: "x"},
		{Type: "permission.request", Data: map[string]any{"id": "p2"}},
		{Type: "workflow.changed", Step: "plan", Data: map[string]any{"status": "paused"}},
	} {
		if title, _, _ := h.attentionOf(e, off); title != "" {
			t.Errorf("%s notified while off: %q", e.Type, title)
		}
	}
}

func TestAttentionSendFocusAndOnce(t *testing.T) {
	h, _ := newHub(t)
	got := recordNotify(t)
	h.SetWindowFocused(true)
	h.attentionSend("k1", "T", "M")
	h.SetWindowFocused(false)
	h.attentionSend("k1", "T", "M")
	h.attentionSend("k1", "T", "M") // the same wait again
	h.attentionSend("k2", "T2", "M2")
	var all []string
	for len(got) > 0 {
		all = append(all, <-got)
	}
	if strings.Join(all, ",") != "T|M,T2|M2" {
		t.Fatalf("sent %v", all)
	}
	s := h.NotifySettings()
	s.WhenFocusedToo = true
	if _, err := h.SaveNotifySettings(s); err != nil {
		t.Fatal(err)
	}
	h.SetWindowFocused(true)
	h.attentionSend("k3", "T3", "M3")
	if len(got) != 1 {
		t.Fatal("not sent while focused, though asked to")
	}
}

// the listener: a permission prompt on the bus becomes a notification
func TestAttentionLoopNotifies(t *testing.T) {
	h, _ := newHub(t)
	got := recordNotify(t)
	h.Bus.Publish(bus.Event{Type: "permission.request", Summary: "Allow Bash? make", Data: map[string]any{"id": "loop1"}})
	select {
	case m := <-got:
		if !strings.Contains(m, "Allow Bash? make") {
			t.Fatalf("got %q", m)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no notification")
	}
}
