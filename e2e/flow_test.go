//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/core"
	"workflowstudio/internal/flow"
)

// Create a simple flow (input → AI step → saved output), run it on the
// CLI, and find it in the flow run history.
func TestCreateAndRunFlow(t *testing.T) {
	a := newApp(t, map[string]string{"README.md": "# Shop\n"})
	script(t, Rule{Match: []string{"Write release notes for"}, Reply: "Faster checkout and a fixed discount bug."})

	f, err := a.NewFlow("Release notes")
	if err != nil {
		t.Fatal(err)
	}
	f.Inputs = []flow.Input{{Name: "version", Label: "Version", Type: "text", Required: true}}
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "write", Type: "ai", Title: "Write", Prompt: "Write release notes for version {{inputs.version}}.", X: 240},
		flow.Node{ID: "md", Type: "output", Format: "md", Template: "# {{inputs.version}}\n\n{{steps.write}}\n", X: 440,
			Actions: []flow.Action{{Type: "save", Path: "out/notes-{{inputs.version}}.md"}}})
	f.Edges = []flow.Edge{{From: "start", To: "write"}, {From: "write", To: "md"}}
	if issues := a.ValidateFlow(*f); len(issues) > 0 {
		for _, i := range issues {
			if i.Level == "error" {
				t.Fatalf("issues %+v", issues)
			}
		}
	}
	if _, err := a.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	list, err := a.Flows()
	if err != nil || len(list) != 1 || list[0].ID != f.ID {
		t.Fatalf("flows %+v %v", list, err)
	}

	st, err := a.RunFlow(f.ID, core.FlowRunOptions{Review: "none", Inputs: map[string]string{"version": "1.4"}})
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "the flow run ends", func() string {
		if st, err = a.FlowRun(st.ID); err != nil {
			return err.Error()
		}
		if st.Status != "done" && st.Status != "failed" && st.Status != "stopped" {
			return st.Status
		}
		return ""
	})
	if st.Status != "done" {
		t.Fatalf("%s %s %+v", st.Status, st.Error, st.Steps)
	}
	b, err := os.ReadFile(filepath.Join(a.ws, "out", "notes-1.4.md"))
	if err != nil || !strings.Contains(string(b), "# 1.4") || !strings.Contains(string(b), "fixed discount bug") {
		t.Fatalf("output %q %v", b, err)
	}
	if n := len(calls(t)); n < 1 {
		t.Fatal("the AI step did not call the CLI")
	}
	eventually(t, "the run is in the history", func() string {
		runs, err := a.FlowRuns(10)
		if err != nil {
			return err.Error()
		}
		if len(runs) != 1 || runs[0].State != "done" {
			return "runs not recorded yet"
		}
		return ""
	})
}
