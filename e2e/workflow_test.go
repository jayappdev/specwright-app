//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Opening a project: the workspace state, its files, and the agent found
// on PATH is the fake one.
func TestOpenProject(t *testing.T) {
	a := newApp(t, map[string]string{"README.md": "# Shop\n", "src/orders.go": "package src\n"})
	st, err := a.Workspace()
	if err != nil {
		t.Fatal(err)
	}
	if st.Root != a.ws {
		t.Fatalf("root %q, want %q", st.Root, a.ws)
	}
	files, err := a.ListFiles()
	if err != nil {
		t.Fatal(err)
	}
	if !contains(files, "README.md") || !contains(files, "src/orders.go") {
		t.Fatalf("files %v", files)
	}
	if s, err := a.ReadFile("README.md"); err != nil || s != "# Shop\n" {
		t.Fatalf("%q %v", s, err)
	}
	info := a.Info()
	var found bool
	for _, ag := range info.Agents {
		if ag.Name == "claude" {
			found = true
			if !ag.Available || !strings.HasPrefix(ag.Path, binDir) {
				t.Fatalf("claude is not the fake: %+v", ag)
			}
		}
	}
	if !found {
		t.Fatalf("no claude agent in %+v", info.Agents)
	}
}

// A Spec workflow step runs on the CLI to its approval gate, and approving
// it finishes the step, with the file the agent wrote attributed to it.
func TestSpecStepToGateAndApprove(t *testing.T) {
	a := newApp(t, map[string]string{"README.md": "# Shop\n"})
	a.specKitReady(t)
	script(t,
		Rule{Match: []string{"/speckit-constitution"}, Writes: map[string]string{
			".specify/memory/constitution.md": "# Constitution\n\n## Core principles\n1. Every service method has a unit test.\n",
		}, Reply: "Drafted the constitution: one principle."},
		Rule{Match: []string{"You review the"}, Reply: "```json\n{\"summary\": \"Looks fine.\", \"findings\": []}\n```"},
	)
	if _, err := a.RunStep("specify"); err == nil {
		t.Fatal("specify must wait for the constitution")
	}
	a.setInput(t, "constitution", "tests everywhere")
	id, err := a.RunStep("constitution")
	if err != nil {
		t.Fatal(err)
	}
	a.waitEvent(t, id, "gate.wait")
	if s := a.step(t, "constitution"); s.Status == "done" {
		t.Fatal("done before approval")
	}
	// The gate's review runs on its own; approval waits for it to finish.
	eventually(t, "approving after the review", func() string {
		if err := a.DecideAs(id, "approve", "", ""); err != nil {
			if strings.Contains(err.Error(), "still running") {
				return err.Error()
			}
			t.Fatal(err)
		}
		return ""
	})
	if e := a.waitEvent(t, id, "run.end"); e.Str("state") != "done" {
		t.Fatalf("run ended %v", e.Data)
	}
	eventually(t, "the step is done", func() string {
		if s := a.step(t, "constitution"); s.Status != "done" {
			return s.Status
		}
		return ""
	})
	b, err := os.ReadFile(filepath.Join(a.ws, ".specify", "memory", "constitution.md"))
	if err != nil || !strings.Contains(string(b), "unit test") {
		t.Fatalf("constitution %q %v", b, err)
	}
	// the CLI got the step's command with its input, in the project
	var stepCall *Call
	for _, c := range calls(t) {
		if strings.Contains(c.Prompt, "/speckit-constitution") {
			stepCall = &c
			break
		}
	}
	if stepCall == nil || !strings.Contains(stepCall.Prompt, "tests everywhere") || !contains(stepCall.Args, "stream-json") {
		t.Fatalf("step call %+v", stepCall)
	}
	evs, err := a.RunEvents(id)
	if err != nil {
		t.Fatal(err)
	}
	var wrote, usage bool
	for _, e := range evs {
		if (e.Type == "fs.write" || e.Type == "fs.edit") && e.Str("path") == ".specify/memory/constitution.md" {
			wrote = true
		}
		if e.Type == "run.usage" {
			usage = true
		}
	}
	if !wrote || !usage {
		t.Fatalf("events: write %v usage %v", wrote, usage)
	}
	// the gate's review ran on the CLI too, read-only
	var reviewed bool
	for _, c := range calls(t) {
		if c.Rule == 1 && contains(c.Args, "--disallowedTools") {
			reviewed = true
		}
	}
	if !reviewed {
		t.Fatal("no read-only review call")
	}
	// the step's run is in the history
	eventually(t, "the run is recorded", func() string {
		runs, err := a.Runs(10)
		if err != nil {
			return err.Error()
		}
		for _, r := range runs {
			if r.ID == id && r.State == "done" && r.Step == "constitution" {
				return ""
			}
		}
		return "not recorded"
	})
	// the next step is open now
	if s := a.step(t, "specify"); s.Status == "locked" {
		t.Fatal("specify still locked")
	}
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
