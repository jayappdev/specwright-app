package core

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestFailingTests(t *testing.T) {
	cases := []struct {
		cmd, out string
		tool     string
		names    []string
		only     string // the focused command ("" when there is none)
	}{
		{
			cmd:  "mvn -B -q test",
			out:  "[INFO] Running com.shop.OrderTest\n[ERROR] Tests run: 3, Failures: 1, Errors: 0, Skipped: 0, Time elapsed: 0.1 s <<< FAILURE! -- in com.shop.PriceTest\n[ERROR] Failures: \n[ERROR]   OrderTest.total:42 expected:<1> but was:<2>\n[ERROR]   com.shop.OrderTest.empty:12 boom\n[ERROR]   PriceTest.round:7 x\n[ERROR] Tests run: 9, Failures: 3\n",
			tool: "maven", names: []string{"OrderTest#empty", "OrderTest#total", "PriceTest"},
			only: "mvn -B -q test -Dtest=OrderTest#empty,OrderTest#total,PriceTest -Dsurefire.failIfNoSpecifiedTests=false -DfailIfNoTests=false",
		},
		{
			cmd:  "./gradlew test",
			out:  "> Task :test\n\nOrderTest > total() FAILED\n    org.opentest4j.AssertionFailedError at OrderTest.java:42\n\ncom.shop.PriceTest > round() FAILED\n",
			tool: "gradle", names: []string{"OrderTest", "com.shop.PriceTest"},
			only: "./gradlew test --tests 'OrderTest' --tests 'com.shop.PriceTest'",
		},
		{
			cmd:  "go test ./...",
			out:  "--- FAIL: TestOrders (0.00s)\n    --- FAIL: TestOrders/empty (0.00s)\n--- FAIL: TestPrice (0.01s)\nFAIL\nFAIL\tshop/orders\t0.2s\n",
			tool: "go", names: []string{"TestOrders", "TestPrice"},
			only: "go test ./... -run '^(TestOrders|TestPrice)$'",
		},
		{
			cmd:  ".venv/bin/python -m pytest",
			out:  "=== short test summary info ===\nFAILED tests/test_orders.py::test_total - assert 1 == 2\nFAILED tests/test_orders.py::TestX::test_y\nERROR tests/test_price.py - ImportError\n",
			tool: "pytest", names: []string{"tests/test_orders.py::TestX::test_y", "tests/test_orders.py::test_total", "tests/test_price.py"},
			only: ".venv/bin/python -m pytest 'tests/test_orders.py::TestX::test_y' 'tests/test_orders.py::test_total' 'tests/test_price.py'",
		},
		{
			cmd:  "npx vitest run",
			out:  " FAIL  src/orders.test.ts > total\n ❯ src/price.spec.js (2 tests | 1 failed)\n",
			tool: "jest", names: []string{"src/orders.test.ts", "src/price.spec.js"},
			only: "npx vitest run 'src/orders.test.ts' 'src/price.spec.js'",
		},
		// a chain, or a tool it does not know: the whole command
		{cmd: "npm test && .venv/bin/python -m pytest", out: "FAILED tests/test_a.py::test_b\n"},
		{cmd: "make test", out: "--- FAIL: TestX\n"},
		// no names found: the whole command
		{cmd: "go test ./...", out: "panic: boom\nFAIL\tshop\t0.1s\n", tool: "go"},
	}
	for _, c := range cases {
		tool, names := failingTests(c.cmd, c.out)
		if tool != c.tool || !reflect.DeepEqual(names, c.names) {
			t.Errorf("%s: %s %q, want %s %q", c.cmd, tool, names, c.tool, c.names)
		}
		f, ok := focusedCommand(CheckCommand{ID: "test", Label: "Test", Command: c.cmd}, names)
		if c.only == "" {
			if ok {
				t.Errorf("%s: no focused command, got %s", c.cmd, f.Command)
			}
			continue
		}
		if !ok || f.Command != c.only || f.Label != "Test (the failing tests)" {
			t.Errorf("%s: focused %v %q, want %q", c.cmd, ok, f.Command, c.only)
		}
	}
	many := make([]string, maxFocused+1)
	for i := range many {
		many[i] = "TestX"
	}
	if _, ok := focusedCommand(CheckCommand{Command: "go test ./..."}, many); ok {
		t.Error("too many failing tests: the whole suite")
	}
}

// A fix round reruns the build and the failing tests first, and the whole
// suite once they pass.
func TestSliceFixRoundRerunsFailingTests(t *testing.T) {
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	// a pytest that fails twice, then passes, and notes its arguments
	script := "#!/bin/sh\necho \"run:$*\" >> '" + calls + "'\nn=$(grep -c run: '" + calls + "')\nif [ \"$n\" -le 2 ]; then echo 'FAILED tests/test_orders.py::test_total - assert 1 == 2'; exit 1; fi\necho passed\n"
	if err := os.WriteFile(filepath.Join(bin, "pytest"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		// cmd runs no script without an extension: a .cmd hands it to Git's sh
		cmdFile := "@sh \"" + filepath.ToSlash(filepath.Join(bin, "pytest")) + "\" %*\r\n@exit /b %errorlevel%\r\n"
		if err := os.WriteFile(filepath.Join(bin, "pytest.cmd"), []byte(cmdFile), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	h, dir := startSliced(t, "## C1 Build\n- [ ] S1 a: a\n- [ ] S2 b: b\n")
	testCommands(t, h, "pytest -q")
	app := sliceOnce(t, h)
	b, _ := os.ReadFile(calls)
	got := strings.Split(strings.TrimSpace(string(b)), "\n")
	want := []string{"run:-q", "run:-q tests/test_orders.py::test_total", "run:-q tests/test_orders.py::test_total", "run:-q"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pytest ran %q, want %q (app: %q)", got, want, app)
	}
	joined := strings.Join(app, "\n")
	if !strings.Contains(joined, "reruns the 1 failing test first") || !strings.Contains(joined, "They pass: the app runs the whole suite once") || !strings.Contains(app[len(app)-1], "S1 a: the build and the tests pass") {
		t.Fatalf("%q", app)
	}
	// Verify slice reuses the whole suite's run, not the focused one
	if s, _ := os.ReadFile(filepath.Join(dir, "slices-log.md")); !strings.Contains(string(s), "- `pytest -q` passed") {
		t.Fatal(string(s))
	}
}
