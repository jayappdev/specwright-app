package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFillFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("quoting differs")
	}
	files := []string{"src/a.go", "web/App.tsx", "web/x.css", "README.md", "src/Order Service.java", "bad'name.go"}
	cases := []struct{ cmd, want string }{
		{"gofmt -w {files:.go}", "gofmt -w 'src/a.go'"},
		{"npx prettier --write {files:.tsx,.CSS}", "npx prettier --write 'web/App.tsx' 'web/x.css'"},
		{"mvn spotless:apply -DspotlessFiles={regex:.java}", `mvn spotless:apply -DspotlessFiles='.*src[/\\]Order Service\.java'`},
		// one part per stack: the one with no file drops out
		{"gofmt -w {files:.go} && black {files:.py}", "gofmt -w 'src/a.go'"},
		{"black {files:.py}", ""},
	}
	for _, c := range cases {
		got, ok := fillFiles(c.cmd, files)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q %v", c.cmd, got, ok)
		}
	}
}

// Next slice formats the files the slice changed before the build, not
// the work's documents nor files it did not touch; the build check never
// runs the format command.
func TestSliceFormatsItsFiles(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	h, _ := startSliced(t, "## C1 Build\n- [ ] S1 a: a\n")
	root, _ := h.trackProjectDir(h.Root())
	gitIn := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	writeFiles(t, root, map[string]string{"old.txt": "x\n", "main.go": "package main\n"})
	gitIn("init", "-q")
	gitIn("add", "-A")
	gitIn("commit", "-q", "-m", "start")
	// the slice changed main.go and added new.go; old.txt is untouched
	writeFiles(t, root, map[string]string{"main.go": "package main\n// changed\n", "new.go": "package main\n"})
	log := filepath.Join(t.TempDir(), "formatted")
	if _, err := h.SaveBuildCommands([]CheckCommand{{ID: "build", Label: "Build", Command: "echo compiling"}, {ID: "test", Label: "Test", Command: "echo ok"},
		{ID: formatID, Label: "Format", Command: "echo {files:.go,.txt,.md} > " + shellQuote(log)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SkipBuildCheck("the commands are the test's"); err != nil {
		t.Fatal(err)
	}
	app := sliceOnce(t, h)
	if !strings.Contains(app[len(app)-1], "S1 a: the build and the tests pass") {
		t.Fatalf("%q", app)
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal("not formatted:", err)
	}
	got := strings.Fields(strings.ReplaceAll(string(b), `"`, "")) // cmd's echo keeps the quotes
	if strings.Join(got, " ") != "main.go new.go" {
		t.Fatalf("formatted %q", got)
	}
	if cmds := h.appCommands(); len(cmds) != 2 {
		t.Fatalf("the build and the tests only: %+v", cmds)
	}
}
