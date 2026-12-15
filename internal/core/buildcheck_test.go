package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/workflow"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, s := range files {
		abs := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// The stacks, the tools and versions they need, and one deps, build and
// test command each, from the build files alone.
func TestDetectBuild(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":           "module x\n\ngo 1.22\n",
		"package.json":     `{"engines":{"node":">=18"},"scripts":{"build":"vite build","test":"vitest run"}}`,
		"pnpm-lock.yaml":   "",
		"pom.xml":          "<project><properties><maven.compiler.release>17</maven.compiler.release></properties></project>",
		"mvnw":             "",
		"requirements.txt": "pytest\n",
		"Makefile":         "build:\n\tgo build\n", // ignored: other stacks build it
	})
	c := detectBuild(dir)
	var stacks, tools []string
	for _, s := range c.Stacks {
		stacks = append(stacks, s.ID)
	}
	for _, x := range c.Tools {
		tools = append(tools, x.ID+"@"+x.Need)
	}
	if strings.Join(stacks, " ") != "go node python maven" {
		t.Fatal(stacks)
	}
	if strings.Join(tools, " ") != "go@1.22 node@18 pnpm@ python@ java@17" { // Maven: the wrapper, no mvn needed
		t.Fatal(tools)
	}
	// format: gofmt for Go; Prettier, Ruff/Black and Spotless only when the project uses them
	if len(c.Commands) != 4 || c.Commands[3].ID != formatID || c.Commands[3].Command != "gofmt -w {files:.go}" || c.Commands[0].ID != "deps" || !strings.Contains(c.Commands[0].Command, "go mod download && pnpm install --frozen-lockfile") ||
		!strings.Contains(c.Commands[1].Command, "pnpm run build") || !strings.Contains(c.Commands[2].Command, "-m pytest") || !strings.Contains(c.Commands[2].Command, "mvn") {
		t.Fatalf("%+v", c.Commands)
	}
	f := t.TempDir()
	writeFiles(t, f, map[string]string{
		"package.json":   `{"scripts":{"test":"jest"},"devDependencies":{"prettier":"3.0.0"}}`,
		"pom.xml":        "<project><build><plugins><plugin><artifactId>spotless-maven-plugin</artifactId></plugin></plugins></build></project>",
		"pyproject.toml": "[project]\nname='x'\n[tool.ruff]\nline-length=100\n",
	})
	fc := detectBuild(f)
	if last := fc.Commands[len(fc.Commands)-1]; last.ID != formatID || !strings.Contains(last.Command, "npx prettier --write --ignore-unknown {files:.js,") ||
		!strings.Contains(last.Command, "-m ruff format -q {files:.py}") || !strings.Contains(last.Command, "mvn -B -q spotless:apply -DspotlessFiles={regex:.java,.kt}") {
		t.Fatalf("%+v", last)
	}
	// Python with no manifest: its sources; pytest named in the README
	py := t.TempDir()
	writeFiles(t, py, map[string]string{"shop/orders.py": "x = 1\n", "tests/test_orders.py": "import unittest\n", "README.md": "Run the tests with `python3 -m pytest`."})
	if c := detectBuild(py); len(c.Stacks) != 1 || c.Stacks[0].File != "*.py files" || len(c.Commands) != 3 || !strings.Contains(c.Commands[0].Command, "pip install pytest") {
		t.Fatalf("%+v", c)
	}
	// a project with no build files: nothing to check
	if c := detectBuild(t.TempDir()); len(c.Stacks) != 0 || len(c.Commands) != 0 {
		t.Fatalf("%+v", c)
	}
}

func TestToolVersions(t *testing.T) {
	for _, c := range []struct{ id, out, want string }{
		{"go", "go version go1.22.3 darwin/arm64", "1.22.3"},
		{"node", "v20.11.1", "20.11.1"},
		{"java", "openjdk version \"17.0.2\" 2022-01-18", "17.0.2"},
		{"java", "java version \"1.8.0_391\"", "8.0"},
		{"java", "openjdk version \"21\" 2023-09-19", "21"},
		{"python", "Python 3.12.1", "3.12.1"},
	} {
		if got := versionOf(c.id, c.out); got != c.want {
			t.Errorf("%s %q: %s, want %s", c.id, c.out, got, c.want)
		}
	}
	if !versionLess("1.21.5", "1.22") || versionLess("1.22.0", "1.22") || !versionLess("8.0", "17") || versionLess("21", "17") {
		t.Fatal("versionLess")
	}
	if ti := toolInfo("go"); ti.Link == "" || (runtime.GOOS == "darwin" && (len(ti.Install) == 0 || ti.Install[0].Command != "brew install go")) {
		t.Fatalf("%+v", ti)
	}
}

// Code-changing steps wait for a passing build check, or for a person to go
// ahead without one; a failing check says where it failed.
func TestBuildGateAndRun(t *testing.T) {
	h, ws := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackBugfix); err != nil {
		t.Fatal(err)
	}
	if h.buildGate(workflow.ReproduceCmd) != "" {
		t.Fatal("gated a project with nothing to build")
	}
	writeFiles(t, ws, map[string]string{"go.mod": "module x\n\ngo 1.1\n"})
	if why := h.buildGate(workflow.ReproduceCmd); !strings.Contains(why, "has not run yet") {
		t.Fatal(why)
	}
	if h.buildGate(workflow.DiscoverCmd) != "" {
		t.Fatal("gated a reading step")
	}
	setInput(t, h, "reproduce", "A 100% discount gives HTTP 500.")
	if _, err := h.RunStep("reproduce"); err == nil || !strings.Contains(err.Error(), "build check") {
		t.Fatal(err)
	}
	ch, stop := h.Bus.Subscribe(16, func(e bus.Event) bool { return e.Type == "buildcheck.changed" })
	defer stop()
	run := func() BuildCheck {
		t.Helper()
		if _, err := h.RunBuildCheck(); err != nil {
			t.Fatal(err)
		}
		deadline := time.After(20 * time.Second)
		for {
			select {
			case <-ch:
			case <-deadline:
				t.Fatal("the build check did not end")
			}
			c, _ := h.BuildCheck()
			if c.Running == "" && c.Last != nil {
				return c
			}
		}
	}
	// the person's own commands: one fails
	if _, err := h.SaveBuildCommands([]CheckCommand{{ID: "build", Label: "Build", Command: "echo building"}, {ID: "test", Label: "Test", Command: "echo FAIL-LINE && exit 3"}}); err != nil {
		t.Fatal(err)
	}
	c := run()
	if c.Last.OK || len(c.Last.Results) != 2 || c.Last.Results[1].Exit != 3 || !strings.Contains(c.Last.Results[1].Output, "FAIL-LINE") {
		t.Fatalf("%+v", c.Last)
	}
	if why := h.buildGate(workflow.FixCmd); !strings.Contains(why, "failed") {
		t.Fatal(why)
	}
	if b := buildBrief(ws, "", workflow.FixCmd); !strings.Contains(b, "`echo building` works") || !strings.Contains(b, "failed (exit 3)") {
		t.Fatal(b)
	}
	// going ahead without one, with why
	if _, err := h.SkipBuildCheck(""); err == nil {
		t.Fatal("skipped without a reason")
	}
	if _, err := h.SkipBuildCheck("the tests need a database we do not have here"); err != nil {
		t.Fatal(err)
	}
	if h.buildGate(workflow.FixCmd) != "" || !strings.Contains(buildBrief(ws, "", workflow.FixCmd), "without a working build") {
		t.Fatal("skip")
	}
	// a passing run clears the skip
	if _, err := h.SaveBuildCommands([]CheckCommand{{ID: "build", Label: "Build", Command: "echo ok"}}); err != nil {
		t.Fatal(err)
	}
	if c := run(); !c.Last.OK || c.Skip != nil || h.buildGate(workflow.SliceCmd) != "" {
		t.Fatalf("%+v %+v", c.Last, c.Skip)
	}
}
