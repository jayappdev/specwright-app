package builtin

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintFormatGo(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go is not installed")
	}
	b, root := box(t)
	t.Setenv("GOFLAGS", "-mod=mod")
	dir := filepath.Join(root, "svc")
	writeFiles(t, dir, map[string]string{
		"go.mod":  "module example.com/svc\n\ngo 1.22\n",
		"a.go":    "package svc\n\nimport \"fmt\"\n\nfunc Hello(n int) string { return fmt.Sprintf(\"%s\", n) }\n",
		"b.go":    "package svc\n\nfunc   Two() int {\nreturn 2\n}\n",
		"ok/c.go": "package ok\n\n// One is one.\nfunc One() int { return 1 }\n",
	})
	var r LintResult
	if err := json.Unmarshal([]byte(call(t, b, "lint_format", map[string]any{"path": "svc", "format": "json"})), &r); err != nil {
		t.Fatal(err)
	}
	if r.OK || strings.Join(r.Unformatted, ",") != "svc/b.go" || len(r.Issues) != 1 || r.Issues[0].File != "svc/a.go" || r.Issues[0].Line != 5 || r.Issues[0].Tool != "go vet" {
		t.Fatalf("%+v", r)
	}
	text := call(t, b, "lint_format", map[string]any{"path": "svc"})
	if !strings.HasPrefix(text, "1 issue, 1 file to format (ran gofmt, go vet") || !strings.Contains(text, "- svc/a.go:5:") || !strings.Contains(text, "Not formatted (fix: true formats them):\n- svc/b.go") {
		t.Fatalf("text:\n%s", text)
	}
	// fix formats b.go; the vet issue stays
	text = call(t, b, "lint_format", map[string]any{"path": "svc", "fix": true})
	if !strings.Contains(text, "Fixed first with gofmt") || !strings.HasPrefix(text, "1 issue, 0 files to format") {
		t.Fatalf("fix:\n%s", text)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "b.go")); string(got) != "package svc\n\nfunc Two() int {\n\treturn 2\n}\n" {
		t.Fatalf("b.go: %q", got)
	}
	if err := callErr(t, b, "lint_format", map[string]any{"path": "src"}); err == nil || !strings.Contains(err.Error(), "no linter or formatter found") {
		t.Fatalf("none: %v", err)
	}
}

func TestLintParsers(t *testing.T) {
	dir := "/work/app"
	is, _ := parseLines("# example.com/svc\nvet: ./a.go:5:41: fmt.Sprintf format %s has arg n of wrong type int\n"+
		"src/app.py:3:1: F401 [*] `os` imported but unused\n"+
		"/work/app/x.go:9:2: this value of err is never used (SA4006)\n"+
		"src/main.rs:4:9: warning: unused variable: `x`\n"+
		"Found 1 error.\n", dir)
	want := []LintIssue{
		{File: "a.go", Line: 5, Column: 41, Message: "fmt.Sprintf format %s has arg n of wrong type int"},
		{File: "src/app.py", Line: 3, Column: 1, Rule: "F401", Message: "[*] `os` imported but unused"},
		{File: "x.go", Line: 9, Column: 2, Rule: "SA4006", Message: "this value of err is never used"},
		{File: "src/main.rs", Line: 4, Column: 9, Severity: "warning", Message: "unused variable: `x`"},
	}
	if len(is) != len(want) {
		t.Fatalf("%+v", is)
	}
	for i := range want {
		if is[i] != want[i] {
			t.Errorf("%d: %+v, want %+v", i, is[i], want[i])
		}
	}

	is, _ = parseESLint(`[{"filePath":"/work/app/src/a.js","messages":[{"ruleId":"no-unused-vars","severity":2,"message":"'x' is assigned a value but never used.","line":3,"column":7},{"ruleId":null,"severity":1,"message":"Unused eslint-disable directive","line":1,"column":1}]}]`, dir)
	if len(is) != 2 || is[0] != (LintIssue{File: "src/a.js", Line: 3, Column: 7, Severity: "error", Rule: "no-unused-vars", Message: "'x' is assigned a value but never used."}) || is[1].Severity != "warning" {
		t.Fatalf("eslint %+v", is)
	}
	if _, f := parseFileList("")("src/a.js\nsrc/b.css\n", dir); strings.Join(f, ",") != "src/a.js,src/b.css" {
		t.Fatalf("prettier %v", f)
	}
	if _, f := parseFileList("Would reformat: ")("Would reformat: src/app.py\n1 file would be reformatted\n", dir); strings.Join(f, ",") != "src/app.py" {
		t.Fatalf("ruff format %v", f)
	}
	if _, f := parseFileList("would reformat ")("would reformat /work/app/src/app.py\n\nOh no! 💥 💔 💥\n1 file would be reformatted.\n", dir); strings.Join(f, ",") != "src/app.py" {
		t.Fatalf("black %v", f)
	}
	if _, f := parseCargoFmt("Diff in /work/app/src/main.rs at line 1:\n fn main() {\n-  x\n+    x\n", dir); strings.Join(f, ",") != "src/main.rs" {
		t.Fatalf("cargo fmt %v", f)
	}
	if _, f := parseSpotless("[ERROR] Failed to execute goal com.diffplug.spotless:spotless-maven-plugin:2.43.0:check (default-cli) on project shop: The following files had format violations:\n[ERROR]     src/main/java/shop/Order.java\n[ERROR]         @@ -1,3 +1,3 @@\n[ERROR] Run 'mvn spotless:apply' to fix these violations.\n", dir); strings.Join(f, ",") != "src/main/java/shop/Order.java" {
		t.Fatalf("spotless %v", f)
	}
	is, _ = parseMavenLint("[WARN] /work/app/src/main/java/shop/Order.java:[12,5] (javadoc) MissingJavadocMethod: Missing a Javadoc comment.\n[ant:checkstyle] [ERROR] /work/app/src/main/java/shop/Cart.java:7:1: Line is longer than 100 characters. [LineLength]\n", dir)
	if len(is) != 2 || is[0].File != "src/main/java/shop/Order.java" || is[0].Line != 12 || is[0].Column != 5 || is[0].Severity != "warning" ||
		is[1].Rule != "LineLength" || is[1].Line != 7 || is[1].Severity != "error" {
		t.Fatalf("checkstyle %+v", is)
	}
}
