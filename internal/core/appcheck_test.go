package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runSlices runs Run all slices to its end and returns its last message
// and the app's own check events.
func runSlices(t *testing.T, h *Hub) (string, []string) {
	t.Helper()
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	if _, err := h.RunAllSlices(); err != nil {
		t.Fatal(err)
	}
	var app []string
	to := time.After(60 * time.Second)
	for {
		select {
		case e := <-ch:
			switch e.Type {
			case "app.check":
				app = append(app, e.Summary)
			case "sliceloop.stopped":
				t.Fatal(e.Summary)
			case "sliceloop.done":
				return e.Summary, app
			}
		case <-to:
			t.Fatal("the loop did not finish")
		}
	}
}

// Verify slice runs the build and the tests itself, without AI; a passing
// slice is VERIFIED and its capability committed once complete. The work's
// last slice is still checked by the agent (verify.md, the baseline).
func TestVerifySliceWithoutAI(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
	h, dir := startSliced(t, "## C1 Build\n- [ ] S1 a: a\n- [ ] S2 b: b\n## C2 Web\n- [ ] S3 c: c\n")
	ws := filepath.Dir(filepath.Dir(dir))
	gitT(t, ws, "init", "-q")
	gitT(t, ws, "commit", "-q", "--allow-empty", "-m", "start")
	if _, err := h.SaveBuildCommands([]CheckCommand{{ID: "deps", Label: "Install dependencies", Command: "exit 9"}, {ID: "build", Label: "Build", Command: "echo built"}, {ID: "test", Label: "Test", Command: "echo tests passed"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SkipBuildCheck("the commands are the test's"); err != nil {
		t.Fatal(err)
	}
	msg, app := runSlices(t, h)
	if !strings.Contains(msg, "All 3 slices") {
		t.Fatal(msg)
	}
	for _, n := range []string{"1", "2"} {
		b, _ := os.ReadFile(filepath.Join(dir, "verify-S"+n+".md"))
		if !strings.Contains(string(b), "Checked by the app, without AI") || !strings.Contains(string(b), "`echo tests passed`") || !strings.HasSuffix(strings.TrimSpace(strings.Split(string(b), "Commit:")[0]), "VERIFIED") {
			t.Fatalf("S%s checked by the app: %s", n, b)
		}
		if strings.Contains(string(b), "exit 9") {
			t.Fatal("dependencies are not installed again:", string(b))
		}
	}
	b1, _ := os.ReadFile(filepath.Join(dir, "verify-S1.md"))
	b2, _ := os.ReadFile(filepath.Join(dir, "verify-S2.md"))
	if strings.Contains(string(b1), "Commit:") || !strings.Contains(string(b2), "Commit:") {
		t.Fatal("C1 committed with its last slice, S2:", string(b1), string(b2))
	}
	if log := gitT(t, ws, "log", "--format=%s", "-1"); log != "C1 Build: done" {
		t.Fatal(log)
	}
	if strings.Contains(gitT(t, ws, "show", "--name-only", "--format=", "HEAD"), ".codegen") {
		t.Fatal("the app's own state is not committed")
	}
	b3, _ := os.ReadFile(filepath.Join(dir, "verify-S3.md"))
	if strings.Contains(string(b3), "Checked by the app") {
		t.Fatal("the last slice is the agent's:", string(b3))
	}
	// Next slice runs the commands once per slice; Verify slice reuses
	// that run while the project has not changed (slicetest.go); S2
	// continues S1's conversation, of the same capability (sliceconvo.go)
	if len(app) != 11 || !strings.Contains(app[4], "S2 continues the agent's conversation from S1") || !strings.Contains(app[1], "S1 a: the build and the tests pass") || !strings.Contains(app[2], "has not changed since") ||
		!strings.Contains(app[3], "S1 a: VERIFIED by the app") || !strings.Contains(app[3], "2 slices left") {
		t.Fatalf("%q", app)
	}
}

// When the build or the tests fail at Verify slice, the agent checks the
// slice, told what failed; a slice Next slice could not finish is the
// agent's.
func TestVerifySliceAgentWhenItFails(t *testing.T) {
	h, dir := startSliced(t, "## C1 Build\n- [ ] S1 a: a\n- [ ] S2 b: b\n")
	// the tests pass once (at the end of Next slice S1), then fail
	runs := filepath.Join(t.TempDir(), "runs")
	test := `if [ -f '` + runs + `' ]; then echo 'OrderTest failed'; exit 3; fi; touch '` + runs + `'`
	if _, err := h.SaveBuildCommands([]CheckCommand{{ID: "build", Label: "Build", Command: "echo compiling"}, {ID: "test", Label: "Test", Command: posix(test)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SkipBuildCheck("the commands are the test's"); err != nil {
		t.Fatal(err)
	}
	_, app := runSlices(t, h)
	if len(app) < 4 || !strings.Contains(app[1], "S1 a: the build and the tests pass") || !strings.Contains(app[3], "Test failed (exit 3): the agent checks S1") {
		t.Fatalf("%q", app)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "verify-S1.md"))
	if strings.Contains(string(b), "Checked by the app") {
		t.Fatal("the agent's verdict:", string(b))
	}
	if !strings.Contains(failedNote([]CheckResult{{Command: "mvn test", Exit: 1, Output: "BUILD FAILURE"}}), "`mvn test` FAILED (exit 1)") {
		t.Fatal("the agent is told what failed")
	}
	// not ticked: the agent's
	_ = os.WriteFile(filepath.Join(dir, "slices-log.md"), []byte("S1\nS2 NOT DONE\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "slices.md"), []byte("## C1 Build\n- [x] S1 a: a\n- [ ] S2 b: b\n- [ ] S3 c: c\n"), 0o644)
	if h.appCheckFor() != nil {
		t.Fatal("an unfinished slice is checked by the agent")
	}
	if lastLoggedSlice(dir) != 2 {
		t.Fatal(lastLoggedSlice(dir))
	}
}
