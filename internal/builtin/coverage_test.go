package builtin

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLineRanges(t *testing.T) {
	if got := lineRanges([]int{3, 4, 5, 9, 11, 12}, 10); got != "3-5, 9, 11-12" {
		t.Fatalf("got %q", got)
	}
	if got := lineRanges([]int{1, 3, 5}, 2); got != "1, 3, …" {
		t.Fatalf("got %q", got)
	}
}

func TestCoverageReports(t *testing.T) {
	b, root := box(t)
	writeFiles(t, root, map[string]string{
		"go.mod":                            "module example.com/shop\n\ngo 1.22\n",
		"orders/order.go":                   "package orders\n",
		"web/src/cart.js":                   "x\n",
		"py/pkg/calc.py":                    "x\n",
		"src/main/java/com/acme/Order.java": "x\n",
		"reports/cover.out":                 "mode: set\nexample.com/shop/orders/order.go:3.20,5.2 1 1\nexample.com/shop/orders/order.go:6.10,8.3 2 0\nother.org/lib/x.go:1.1,2.2 1 1\n",
		"reports/lcov.info":                 "TN:\nSF:web/src/cart.js\nDA:1,4\nDA:2,0\nDA:3,0\nend_of_record\n",
		"reports/coverage.xml":              `<?xml version="1.0" ?><coverage><sources><source>` + filepath.Join(root, "py") + `</source></sources><packages><package><classes><class filename="pkg/calc.py"><lines><line number="1" hits="1"/><line number="2" hits="0"/></lines></class></classes></package></packages></coverage>`,
		"reports/jacoco.xml":                `<?xml version="1.0"?><!DOCTYPE report PUBLIC "-//JACOCO//DTD Report 1.1//EN" "report.dtd"><report name="x"><package name="com/acme"><sourcefile name="Order.java"><line nr="5" mi="0" ci="3"/><line nr="6" mi="2" ci="0"/></sourcefile></package></report>`,
	})
	cases := map[string]string{
		"reports/cover.out":    "orders/order.go: 50.0% (3 of 6); not run: lines 6-8",
		"reports/lcov.info":    "web/src/cart.js: 33.3% (1 of 3); not run: lines 2-3",
		"reports/coverage.xml": "py/pkg/calc.py: 50.0% (1 of 2); not run: lines 2",
		"reports/jacoco.xml":   "src/main/java/com/acme/Order.java: 50.0% (1 of 2); not run: lines 6",
	}
	for rep, want := range cases {
		out := call(t, b, "coverage", map[string]any{"report": rep})
		if !strings.Contains(out, want) {
			t.Errorf("%s: want %q in:\n%s", rep, want, out)
		}
	}
	out := call(t, b, "coverage", map[string]any{"report": "reports/lcov.info", "files": []any{"web/src/cart.js", "orders/order.go"}})
	if !strings.Contains(out, "The files given: 33.3% (1 of 3 lines)") || !strings.Contains(out, "Not in the report (no test loads them): orders/order.go") {
		t.Errorf("files scope:\n%s", out)
	}
	if err := callErr(t, b, "coverage", map[string]any{"report": "go.mod"}); err == nil {
		t.Error("want an error for a file that is not a report")
	}
	if err := callErr(t, b, "coverage", map[string]any{"report": "../x.info"}); err == nil {
		t.Error("a report outside the workspace must be refused")
	}
}

// TestCoverageRunsGo runs real go tests with coverage and checks the
// changed-lines figure against a commit.
func TestCoverageRunsGo(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	b, root := box(t)
	writeFiles(t, root, map[string]string{
		"go.mod":            "module example.com/calc\n\ngo 1.22\n",
		"calc/calc.go":      "package calc\n\nfunc Sign(n int) int {\n\tif n < 0 {\n\t\treturn -1\n\t}\n\treturn 1\n}\n",
		"calc/calc_test.go": "package calc\n\nimport \"testing\"\n\nfunc TestSign(t *testing.T) {\n\tif Sign(2) != 1 {\n\t\tt.Fatal()\n\t}\n}\n",
	})
	gitCommitAll(t, root)
	// A new function no test calls.
	f := filepath.Join(root, "calc", "calc.go")
	src, _ := os.ReadFile(f)
	if err := os.WriteFile(f, append(src, []byte("\nfunc Twice(n int) int {\n\treturn n * 2\n}\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	out := call(t, b, "coverage", map[string]any{"changed": true})
	for _, want := range []string{"Tests passed: 1 passed", "Changed lines: 0.0% (0 of", "calc/calc.go: 0.0%"} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}
	out = call(t, b, "coverage", map[string]any{})
	if !strings.Contains(out, "Line coverage:") || !strings.Contains(out, "not run: lines 5-6, 10-12") {
		t.Errorf("whole project:\n%s", out)
	}
}
