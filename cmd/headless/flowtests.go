package main

import (
	"encoding/json"
	"fmt"
	"io"

	"workflowstudio/internal/core"
	"workflowstudio/internal/flow"
)

// testFlows runs the saved tests of one flow (want: its id or name) or of
// every flow that has some (want "all"), with the dry run: no tools, no
// network and no AI, so it fits a CI job. It answers 0 when every test
// passes, 2 when one fails, and 1 when there is nothing to run.
func testFlows(h *core.Hub, want string, w io.Writer, asJSON bool) int {
	list, err := h.Flows()
	if err != nil {
		return fail(err)
	}
	var ids []string
	if want == "all" {
		for _, s := range list {
			ids = append(ids, s.ID)
		}
	} else {
		s, err := findFlow(h, want)
		if err != nil {
			return fail(err)
		}
		ids = []string{s.ID}
	}
	ran, failed := 0, 0
	for _, id := range ids {
		rs, err := h.RunFlowTests(id)
		if err != nil {
			return fail(err)
		}
		for _, r := range rs {
			ran++
			if !r.Result.OK {
				failed++
			}
			printTest(w, id, r, asJSON)
		}
	}
	if ran == 0 {
		return fail(fmt.Errorf("no saved flow tests to run (keep a finished run as a test: Runs › Keep as a test)"))
	}
	if !asJSON {
		fmt.Fprintf(w, "\n%d of %d flow tests pass\n", ran-failed, ran)
	}
	if failed > 0 {
		return exitFlowEnded
	}
	return 0
}

func printTest(w io.Writer, flowID string, r flow.TestResult, asJSON bool) {
	if asJSON {
		b, _ := json.Marshal(map[string]any{"type": "flow.test", "flow": flowID, "test": r.ID, "name": r.Name, "ok": r.Result.OK, "checks": r.Result.Checks})
		fmt.Fprintln(w, string(b))
		return
	}
	mark := "ok  "
	if !r.Result.OK {
		mark = "FAIL"
	}
	fmt.Fprintf(w, "%s %s › %s\n", mark, flowID, r.Name)
	for _, c := range r.Result.Checks {
		if !c.OK {
			note := ""
			if c.Note != "" {
				note = " (" + c.Note + ")"
			}
			fmt.Fprintf(w, "     %s%s\n", c.Label, note)
		}
	}
}
