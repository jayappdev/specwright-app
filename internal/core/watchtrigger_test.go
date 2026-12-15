package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/flow"
)

func TestWatchTriggerStartsARunPerNewItem(t *testing.T) {
	h, ws := flowHub(t)
	saveTool(t, h, "list-issues", "cat issues.json")
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(ws, "issues.json"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"issues":[{"id":1},{"id":2}]}`)
	f, _ := flow.Load(ws, "notes")
	f.Triggers = []flow.Trigger{{ID: "new", Kind: "watch", Name: "New issues", Enabled: true,
		Watch:  &flow.Watch{Tool: "list-issues", Every: 5, Mode: "items", Path: "issues", Key: "id", Each: true},
		Inputs: map[string]string{"version": "{{trigger.key}}", "tickets": "{{trigger.item}}"}}}
	f.Rev = ""
	if st, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	} else {
		for _, is := range st.Issues {
			if is.Level == "error" {
				t.Fatal(is.Message)
			}
		}
	}
	f, _ = flow.Load(ws, "notes")
	tr := f.Triggers[0]

	// first check: remembers the two, starts nothing
	h.checkWatch(ws, f, tr)
	v, _ := h.FlowTriggers("notes")
	if len(v) != 1 || v[0].State.Checked.IsZero() || v[0].State.Runs != 0 || v[0].State.LastError != "" || len(v[0].State.Seen) != 2 {
		t.Fatalf("%+v", v)
	}
	// a new issue: one run, with the item
	write(`{"issues":[{"id":3},{"id":1},{"id":2}]}`)
	h.checkWatch(ws, f, tr)
	v, _ = h.FlowTriggers("notes")
	if v[0].State.Runs != 1 || v[0].State.LastRunID == "" {
		t.Fatalf("%+v", v[0].State)
	}
	st := waitFlow(t, h, v[0].State.LastRunID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if st.Options.Inputs["version"] != "3" || st.Options.Inputs["tickets"] != `{"id":3}` {
		t.Fatalf("%+v", st.Options.Inputs)
	}
	// nothing new: nothing starts
	h.checkWatch(ws, f, tr)
	if v, _ = h.FlowTriggers("notes"); v[0].State.Runs != 1 {
		t.Fatalf("%+v", v[0].State)
	}
	// a broken answer is reported, not fired on
	write(`oops`)
	h.checkWatch(ws, f, tr)
	if v, _ = h.FlowTriggers("notes"); !strings.Contains(v[0].State.LastError, "not JSON") || v[0].State.Runs != 1 {
		t.Fatalf("%+v", v[0].State)
	}
}

func TestWatchOnlyReads(t *testing.T) {
	h, ws := flowHub(t)
	for tool, want := range map[string]string{
		"builtin:create_file": "can change things",
		"builtin:nope":        "no built-in",
		"not-a-tool":          "not available",
	} {
		_, err := h.watchCall(h.ctx, ws, &flow.Watch{Tool: tool, Args: map[string]string{"path": "x", "content": "y"}})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", tool, err)
		}
	}
	// a POST sends data out
	_, err := h.watchCall(h.ctx, ws, &flow.Watch{Tool: "builtin:http_request", Args: map[string]string{"url": "https://example.com", "method": "POST", "body": "x"}})
	if err == nil {
		t.Error("a POST must be refused")
	}
}
