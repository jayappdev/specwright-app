package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sliceOnce runs Next slice once and returns the app's own events and
// whether the agent was asked to fix something.
func sliceOnce(t *testing.T, h *Hub) []string {
	t.Helper()
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	setInput(t, h, "slice", "go")
	if _, err := h.RunStep("slice"); err != nil {
		t.Fatal(err)
	}
	var app []string
	to := time.After(60 * time.Second)
	for {
		select {
		case e := <-ch:
			if e.Step != "slice" {
				continue
			}
			switch e.Type {
			case "app.check":
				app = append(app, e.Summary)
			case "gate.wait", "run.end":
				return app
			}
		case <-to:
			t.Fatal("Next slice did not end")
		}
	}
}

func testCommands(t *testing.T, h *Hub, test string) {
	t.Helper()
	if _, err := h.SaveBuildCommands([]CheckCommand{{ID: "build", Label: "Build", Command: "echo compiling"}, {ID: "test", Label: "Test", Command: test}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SkipBuildCheck("the commands are the test's"); err != nil {
		t.Fatal(err)
	}
}

// With build commands, the agent edits and compiles; the app runs the
// tests, gives a failure back to the agent in the same conversation, and
// ticks and logs the slice once they pass.
func TestSliceTestedByTheApp(t *testing.T) {
	h, dir := startSliced(t, "## C1 Build\n- [ ] S1 a: a\n- [ ] S2 b: b\n")
	fixed := filepath.Join(t.TempDir(), "fixed")
	// fails until the agent has had one go at it
	testCommands(t, h, `if [ -f '`+fixed+`' ]; then echo ok; else touch '`+fixed+`'; echo 'OrderTest failed'; exit 3; fi`)
	app := sliceOnce(t, h)
	if len(app) != 4 || !strings.Contains(app[1], "Test failed (exit 3): the agent fixes it (1 of 3)") || !strings.Contains(app[3], "S1 a: the build and the tests pass") {
		t.Fatalf("%q", app)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "slices.md"))
	if !strings.Contains(string(b), "- [x] S1 a") {
		t.Fatal("ticked by the app:", string(b))
	}
	log, _ := os.ReadFile(filepath.Join(dir, "slices-log.md"))
	if !strings.Contains(string(log), "S1 a: the build and the tests pass, run by the app without AI") || lastLoggedSlice(dir) != 1 {
		t.Fatal(string(log))
	}
}

// A slice whose tests still fail after the agent's fixes is left NOT
// DONE, unticked, with its changes kept.
func TestSliceNotDoneWhenTestsKeepFailing(t *testing.T) {
	h, dir := startSliced(t, "## C1 Build\n- [ ] S1 a: a\n- [ ] S2 b: b\n")
	testCommands(t, h, "echo 'OrderTest failed' && exit 3")
	app := sliceOnce(t, h)
	if len(app) != 8 || !strings.Contains(app[5], "(3 of 3)") || !strings.Contains(app[7], "S1 a: NOT DONE: Test still fails after 3 fixes (exit 3)") {
		t.Fatalf("%q", app)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "slices.md"))
	if !strings.Contains(string(b), "- [ ] S1 a") {
		t.Fatal("not ticked:", string(b))
	}
	log, _ := os.ReadFile(filepath.Join(dir, "slices-log.md"))
	if !strings.Contains(string(log), "S1 a: NOT DONE. After 3 fixes, `echo 'OrderTest failed' && exit 3` still fails (exit 3): OrderTest failed") {
		t.Fatal(string(log))
	}
}

// The agent is told to compile, not test, only when the app tests the
// slice; without build commands it tests the slice itself, as before.
func TestSlicePromptAppTested(t *testing.T) {
	h, _ := startSliced(t, "## C1 Build\n- [ ] S1 a: a\n")
	extra, _, _ := h.personaPrompt("slice")
	p, err := h.composeWith("slice", "", extra)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, sliceSelfTested) || !strings.Contains(p, sliceSelfRuns) {
		t.Fatal("the agent tests the slice itself:", p)
	}
	a := appTested(p)
	if strings.Contains(a, sliceSelfTested) || !strings.Contains(a, sliceAppTested) || !strings.Contains(a, sliceAppRuns) || strings.Contains(a, "running the related tests") {
		t.Fatal("the app tests it:", a)
	}
	if h.sliceTestFor() != nil {
		t.Fatal("no build commands: the agent tests it")
	}
	fix := appTested("x " + fixSelfTicked + " y")
	if fix != "x "+fixAppTicked+" y" {
		t.Fatal(fix)
	}
	// a slice's persona: who it is and what it never does, not a
	// feature's duties
	if !strings.Contains(extra, "## You never") || strings.Contains(extra, "## You are responsible for") || strings.Contains(extra, "Design patterns (you MUST") {
		t.Fatal(extra)
	}
}

func TestSetTick(t *testing.T) {
	p := filepath.Join(t.TempDir(), "slices.md")
	_ = os.WriteFile(p, []byte("## C1\n- [ ] S1 a\n- [ ] S12 b\n  * [x] S2 c\n"), 0o644)
	_ = setTick(p, 1, true)
	_ = setTick(p, 2, false)
	b, _ := os.ReadFile(p)
	if string(b) != "## C1\n- [x] S1 a\n- [ ] S12 b\n  * [ ] S2 c\n" {
		t.Fatalf("%q", b)
	}
}

// Verify slice reuses Next slice's passing run only while the project is
// as it was then: a change to the code runs the commands again.
func TestTestedUnchanged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
	h, _ := newHub(t)
	dir := t.TempDir()
	folder := filepath.Join(dir, "changes", "001-x")
	_ = os.MkdirAll(folder, 0o755)
	gitT(t, dir, "init", "-q")
	_ = os.WriteFile(filepath.Join(dir, "Main.java"), []byte("class Main {}\n"), 0o644)
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-q", "-m", "start")
	cmds := []CheckCommand{{ID: "test", Command: "mvn -q test"}}
	rs := []CheckResult{{ID: "test", Command: "mvn -q test", OK: true}}
	_ = os.WriteFile(filepath.Join(dir, "Main.java"), []byte("class Main { int x; }\n"), 0o644)
	h.sliceTested = map[string]sliceTested{folder: {N: 2, Tree: treeState(dir, folder), Results: rs, At: time.Now()}}
	// the work's documents and the app's own files do not count
	_ = os.WriteFile(filepath.Join(folder, "verify-S2.md"), []byte("x"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, ".codegen"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".codegen", "state.json"), []byte("{}"), 0o644)
	if got, _ := h.testedUnchanged(folder, dir, 2, cmds); got == nil {
		t.Fatal("unchanged: reused")
	}
	if got, _ := h.testedUnchanged(folder, dir, 3, cmds); got != nil {
		t.Fatal("another slice: run again")
	}
	if got, _ := h.testedUnchanged(folder, dir, 2, []CheckCommand{{ID: "test", Command: "mvn test"}}); got != nil {
		t.Fatal("other commands: run again")
	}
	_ = os.WriteFile(filepath.Join(dir, "Main.java"), []byte("class Main { int y; }\n"), 0o644)
	if got, _ := h.testedUnchanged(folder, dir, 2, cmds); got != nil {
		t.Fatal("the code changed: run again")
	}
}
