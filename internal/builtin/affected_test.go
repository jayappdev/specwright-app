package builtin

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, data := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func gitCommitAll(t *testing.T, root string) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "start"},
	} {
		c := exec.Command("git", args...)
		c.Dir = root
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
}

func affectedJSON(t *testing.T, b *Box, a map[string]any) AffectedResult {
	t.Helper()
	a["format"] = "json"
	var r AffectedResult
	if err := json.Unmarshal([]byte(call(t, b, "affected_tests", a)), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func targets(r AffectedResult) string {
	var out []string
	for _, p := range r.Selected {
		out = append(out, p.Target)
	}
	return strings.Join(out, ",")
}

func TestAffectedGo(t *testing.T) {
	for _, tool := range []string{"git", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	b, root := box(t)
	t.Setenv("GOFLAGS", "-mod=mod")
	writeFiles(t, root, map[string]string{
		"go.mod":              "module example.com/m\n\ngo 1.22\n",
		"lib/lib.go":          "package lib\n\nfunc Two() int { return 2 }\n",
		"lib/lib_test.go":     "package lib\n\nimport \"testing\"\n\nfunc TestTwo(t *testing.T) { if Two() != 2 { t.Fatal() } }\n",
		"lib/testdata/in.txt": "x\n",
		"app/app.go":          "package app\n\nimport \"example.com/m/lib\"\n\nfunc Four() int { return lib.Two() * 2 }\n",
		"app/app_test.go":     "package app\n\nimport \"testing\"\n\nfunc TestFour(t *testing.T) { if Four() != 4 { t.Fatal() } }\n",
		"other/o.go":          "package other\n\nfunc One() int { return 1 }\n",
		"other/o_test.go":     "package other\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {}\n",
		"README.md":           "# m\n",
	})
	gitCommitAll(t, root)

	if r := affectedJSON(t, b, map[string]any{}); len(r.Changed) != 0 || !strings.Contains(r.Note, "nothing changed") {
		t.Fatalf("clean: %+v", r)
	}
	// a change in lib reaches app, which imports it, and not other
	writeFiles(t, root, map[string]string{"lib/lib.go": "package lib\n\nfunc Two() int { return 1 + 1 }\n"})
	r := affectedJSON(t, b, map[string]any{"dry_run": true})
	if targets(r) != "example.com/m/app,example.com/m/lib" || r.Selected[0].Why != "uses example.com/m/lib" {
		t.Fatalf("lib: %+v", r)
	}
	out := call(t, b, "affected_tests", map[string]any{})
	if !strings.Contains(out, "Tests chosen (2)") || !strings.Contains(out, "2 passed") {
		t.Fatalf("run:\n%s", out)
	}

	// testdata belongs to its package; a README to none
	exec.Command("git", "-C", root, "checkout", "-q", ".").Run()
	writeFiles(t, root, map[string]string{"lib/testdata/in.txt": "y\n", "README.md": "# changed\n"})
	r = affectedJSON(t, b, map[string]any{"dry_run": true})
	if targets(r) != "example.com/m/lib" || !strings.Contains(r.Note, "Not in a Go package: README.md") {
		t.Fatalf("testdata: %+v", r)
	}
	if r = affectedJSON(t, b, map[string]any{"dry_run": true, "files": []any{"lib/lib_test.go"}}); targets(r) != "example.com/m/lib" {
		t.Fatalf("a test file reached other packages: %+v", r)
	}
	// given files, and go.mod runs everything
	r = affectedJSON(t, b, map[string]any{"dry_run": true, "files": []any{"other/o.go"}})
	if targets(r) != "example.com/m/other" {
		t.Fatalf("files: %+v", r)
	}
	r = affectedJSON(t, b, map[string]any{"dry_run": true, "files": []any{"go.mod"}})
	if !r.All || !strings.Contains(r.Note, "go.mod changed") {
		t.Fatalf("go.mod: %+v", r)
	}
	// only docs changed: nothing to run
	r = affectedJSON(t, b, map[string]any{"files": []any{"README.md"}})
	if r.Tests != nil || !strings.Contains(r.Note, "reach no tests") {
		t.Fatalf("docs: %+v", r)
	}
	if err := callErr(t, b, "affected_tests", map[string]any{"since": "--output=x"}); err == nil {
		t.Fatal("a since that is an option was accepted")
	}
}

func TestAffectedPython(t *testing.T) {
	b, root := box(t)
	writeFiles(t, root, map[string]string{
		"pyproject.toml":          "[project]\nname='m'\n",
		"src/shop/orders.py":      "def total(): return 1\n",
		"src/shop/prices.py":      "def price(): return 2\n",
		"tests/test_orders.py":    "def test_total(): pass\n",
		"tests/test_checkout.py":  "from shop.orders import total\n\ndef test_x(): pass\n",
		"tests/test_prices.py":    "import shop.prices\n",
		"tests/unit/conftest.py":  "",
		"tests/unit/test_misc.py": "def test_m(): pass\n",
	})
	r := affectedJSON(t, b, map[string]any{"dry_run": true, "files": []any{"src/shop/orders.py"}})
	if targets(r) != "tests/test_checkout.py,tests/test_orders.py" {
		t.Fatalf("orders: %+v", r)
	}
	r = affectedJSON(t, b, map[string]any{"dry_run": true, "files": []any{"tests/unit/conftest.py", "tests/test_prices.py"}})
	if targets(r) != "tests/test_prices.py,tests/unit" {
		t.Fatalf("conftest: %+v", r)
	}
	if r = affectedJSON(t, b, map[string]any{"dry_run": true, "files": []any{"pyproject.toml"}}); !r.All {
		t.Fatalf("pyproject: %+v", r)
	}
}

func TestAffectedJava(t *testing.T) {
	b, root := box(t)
	writeFiles(t, root, map[string]string{
		"pom.xml":                                "<project/>",
		"src/main/java/shop/OrderStore.java":     "class OrderStore {}",
		"src/main/java/shop/Prices.java":         "class Prices {}",
		"src/test/java/shop/OrderStoreTest.java": "class OrderStoreTest {}",
		"src/test/java/shop/CheckoutIT.java":     "class CheckoutIT { OrderStore s; }",
		"src/test/java/shop/PricesTest.java":     "class PricesTest {}",
	})
	r := affectedJSON(t, b, map[string]any{"dry_run": true, "files": []any{"src/main/java/shop/OrderStore.java"}})
	if targets(r) != "CheckoutIT,OrderStoreTest" || !strings.Contains(r.Note, "-Dtest=CheckoutIT,OrderStoreTest") {
		t.Fatalf("maven: %+v", r)
	}
	r = affectedJSON(t, b, map[string]any{"dry_run": true, "tool": "gradle", "files": []any{"src/test/java/shop/PricesTest.java"}})
	if targets(r) != "PricesTest" || !strings.Contains(r.Note, "--tests PricesTest") {
		t.Fatalf("gradle: %+v", r)
	}
}

func TestAffectedJS(t *testing.T) {
	b, root := box(t)
	writeFiles(t, root, map[string]string{
		"package.json":    `{"devDependencies":{"vitest":"1"}}`,
		"src/sum.js":      "export const sum = (a, b) => a + b\n",
		"src/sum.test.js": "",
	})
	r := affectedJSON(t, b, map[string]any{"dry_run": true, "files": []any{"src/sum.js", "README.md"}})
	if targets(r) != "src/sum.js" || !strings.Contains(r.Note, "vitest related --run --passWithNoTests src/sum.js") {
		t.Fatalf("vitest: %+v", r)
	}
	writeFiles(t, root, map[string]string{"package.json": `{"devDependencies":{"mocha":"1"}}`})
	if err := callErr(t, b, "affected_tests", map[string]any{"files": []any{"src/sum.js"}}); err == nil || !strings.Contains(err.Error(), "Jest or Vitest") {
		t.Fatalf("mocha: %v", err)
	}
}
