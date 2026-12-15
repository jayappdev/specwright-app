//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/core"
	"workflowstudio/internal/workflow"
)

// tinyGo is a project the build check really builds and tests with go.
var tinyGo = map[string]string{
	"go.mod":           "module example.com/shop\n\ngo 1.21\n",
	"price.go":         "package shop\n\n// Total is the price after a percent discount.\nfunc Total(cents, discount int) int { return cents * (100 - discount) / 100 }\n",
	"price_test.go":    "package shop\n\nimport \"testing\"\n\nfunc TestTotal(t *testing.T) {\n\tif got := Total(1000, 10); got != 900 {\n\t\tt.Fatal(got)\n\t}\n}\n",
	"README.md":        "# Shop\n",
	"cmd/shop/main.go": "package main\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/shop\"\n)\n\nfunc main() { fmt.Println(shop.Total(1000, 10)) }\n",
}

// A Bugfix track step: it waits for the build check, the check really
// builds and tests the tiny Go project and passes, and then the step runs
// on the CLI to its gate and is approved.
func TestBugfixStepWithBuildCheck(t *testing.T) {
	a := newApp(t, tinyGo)
	wf, err := a.SwitchTrack(workflow.TrackBugfix)
	if err != nil {
		t.Fatal(err)
	}
	if !workflow.IsBugfix(wf.ID) || wf.Steps[0].ID != "reproduce" {
		t.Fatalf("%s %+v", wf.ID, wf.Steps[0])
	}
	script(t,
		Rule{Match: []string{workflow.ReproduceCmd}, Writes: map[string]string{
			"bugs/001-full-discount/report.md": "# Bug\n\nA 100% discount gives a negative total.\n",
		}, Reply: "Reproduced it in bugs/001-full-discount/."},
		Rule{Match: []string{"You review the"}, Reply: "```json\n{\"summary\": \"Fine.\", \"findings\": []}\n```"},
	)
	a.setInput(t, "reproduce", "A 100% discount gives a wrong total.")

	// a code-changing step waits for the build check
	if _, err := a.RunStep("reproduce"); err == nil || !strings.Contains(err.Error(), "build check") {
		t.Fatalf("ran before the build check: %v", err)
	}
	c, err := a.BuildCheck()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Stacks) != 1 || c.Stacks[0].ID != "go" || len(c.Commands) == 0 {
		t.Fatalf("detected %+v", c)
	}
	if _, err := a.RunBuildCheck(); err != nil {
		t.Fatal(err)
	}
	var done core.BuildCheck
	eventually(t, "the build check ends", func() string {
		done, _ = a.BuildCheck()
		if done.Running != "" || done.Last == nil {
			return "running " + done.Running
		}
		return ""
	})
	if !done.Last.OK {
		t.Fatalf("build check failed: %+v", done.Last.Results)
	}
	var ran []string
	for _, r := range done.Last.Results {
		ran = append(ran, r.Command)
	}
	if !strings.Contains(strings.Join(ran, " | "), "go test") {
		t.Fatalf("the check did not run the tests: %v", ran)
	}

	id, err := a.RunStep("reproduce")
	if err != nil {
		t.Fatal(err)
	}
	a.waitEvent(t, id, "gate.wait")
	if err := a.DecideAs(id, "approve", "", ""); err != nil {
		t.Fatal(err)
	}
	if e := a.waitEvent(t, id, "run.end"); e.Str("state") != "done" {
		t.Fatalf("run ended %v", e.Data)
	}
	if _, err := os.Stat(filepath.Join(a.ws, "bugs", "001-full-discount", "report.md")); err != nil {
		t.Fatal(err)
	}
	var prompt string
	for _, c := range calls(t) {
		if strings.Contains(c.Prompt, workflow.ReproduceCmd) {
			prompt = c.Prompt
		}
	}
	for _, want := range []string{"A 100% discount gives a wrong total.", "Change no production code"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("missing %q in the prompt:\n%s", want, prompt)
		}
	}
	eventually(t, "root cause opens", func() string {
		if s := a.step(t, "reproduce"); s.Status != "done" {
			return "reproduce " + s.Status
		}
		if s := a.step(t, "cause"); s.Status == "locked" {
			return "cause locked"
		}
		return ""
	})
}
