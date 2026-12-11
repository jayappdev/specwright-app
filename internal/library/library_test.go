package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codegen/internal/extension"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tool(name, rel, script string) extension.Extension {
	e := extension.Extension{Name: name, Kind: "script", Scope: "project", Lang: "Node.js",
		Command: "node " + rel + " {{x}}", ScriptPath: rel, Script: script, Approved: true}
	e.Hash = e.Fingerprint()
	return e
}

// a project's FlowWright folder with a tool, a flow and a knowledge base
func project(t *testing.T, root, data, script, flowName string) {
	rel := ".codegen/tools/project/report.js"
	write(t, filepath.Join(data, "tools", "project", "report.js"), script)
	b, _ := json.Marshal(registry{Version: 1, Extensions: []extension.Extension{tool("report", rel, script)}})
	write(t, filepath.Join(data, "extensions.json"), string(b))
	write(t, filepath.Join(data, "flows", "weekly.json"), `{"id":"weekly","name":"`+flowName+`"}`)
	write(t, filepath.Join(data, "knowledge", "knowledge.json"), `[{"id":"docs","name":"Docs","sources":[{"kind":"folder","value":"docs"},{"kind":"file","value":".codegen/knowledge/notes/n.md"}]}]`)
	write(t, filepath.Join(data, "knowledge", "docs", "index.db"), "index of "+root)
	write(t, filepath.Join(data, "knowledge", "notes", "n.md"), "notes of "+root)
}

func TestJoinSharesAndLosesNothing(t *testing.T) {
	tmp := t.TempDir()
	lib := filepath.Join(tmp, "library")
	shopRoot, shop := filepath.Join(tmp, "shop"), filepath.Join(tmp, "data-shop")
	billRoot, bill := filepath.Join(tmp, "billing"), filepath.Join(tmp, "data-billing")
	project(t, shopRoot, shop, "console.log('shop')", "Weekly")
	project(t, billRoot, bill, "console.log('billing')", "Weekly for billing")

	rep, err := Join(shop, lib, shopRoot)
	if err != nil || rep.Added != 3 || len(rep.Renamed) != 0 || rep.Kept == "" {
		t.Fatalf("%v %+v", err, rep)
	}
	if !Linked(shop) {
		t.Fatal("shop does not use the library")
	}
	// paths FlowWright and the agents use lead to the library
	if b, _ := os.ReadFile(filepath.Join(shop, "tools", "project", "report.js")); string(b) != "console.log('shop')" {
		t.Fatalf("%q", b)
	}

	rep, err = Join(bill, lib, billRoot)
	if err != nil || rep.Added != 0 || len(rep.Renamed) != 3 {
		t.Fatalf("%v %+v", err, rep)
	}
	reg, _ := readRegistry(filepath.Join(lib, "tools", "extensions.json"))
	if len(reg.Extensions) != 2 || reg.Extensions[1].Name != "report-billing" {
		t.Fatalf("%+v", reg.Extensions)
	}
	r := reg.Extensions[1]
	if r.ScriptPath != ".codegen/tools/project/report-billing.js" || r.Command != "node .codegen/tools/project/report-billing.js {{x}}" || r.Runnable() != nil {
		t.Fatalf("renamed tool: %+v %v", r, r.Runnable())
	}
	if b, _ := os.ReadFile(filepath.Join(lib, "tools", "project", "report-billing.js")); string(b) != "console.log('billing')" {
		t.Fatalf("%q", b)
	}
	var fl map[string]any
	b, _ := os.ReadFile(filepath.Join(lib, "flows", "weekly-billing.json"))
	if json.Unmarshal(b, &fl) != nil || fl["id"] != "weekly-billing" || fl["name"] != "Weekly for billing" {
		t.Fatalf("%s", b)
	}
	var kbs []map[string]any
	b, _ = os.ReadFile(filepath.Join(lib, "knowledge", "knowledge.json"))
	if json.Unmarshal(b, &kbs) != nil || len(kbs) != 2 {
		t.Fatalf("%s", b)
	}
	src := kbs[1]["sources"].([]any)
	if kbs[1]["id"] != "docs-billing" || src[0].(map[string]any)["value"] != filepath.Join(billRoot, "docs") ||
		src[1].(map[string]any)["value"] != ".codegen/knowledge/notes/n-billing.md" {
		t.Fatalf("%+v", kbs[1])
	}
	if b, _ := os.ReadFile(filepath.Join(lib, "knowledge", "docs-billing", "index.db")); string(b) != "index of "+billRoot {
		t.Fatalf("%q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(lib, "knowledge", "notes", "n-billing.md")); string(b) != "notes of "+billRoot {
		t.Fatalf("%q", b)
	}
	// both see the same library
	if b, _ := os.ReadFile(filepath.Join(bill, "flows", "weekly.json")); !strings.Contains(string(b), `"Weekly"`) {
		t.Fatalf("%s", b)
	}
	// what billing had is kept as it was
	if b, _ := os.ReadFile(filepath.Join(rep.Kept, "extensions.json")); !strings.Contains(string(b), `"report"`) {
		t.Fatalf("kept: %s", b)
	}
	// a second time does nothing
	if rep, err := Join(bill, lib, billRoot); err != nil || rep.Added+rep.Same+len(rep.Renamed) != 0 {
		t.Fatalf("%v %+v", err, rep)
	}
}

// The same tool, flow and base in two projects come in once.
func TestJoinTheSameOnce(t *testing.T) {
	tmp := t.TempDir()
	lib := filepath.Join(tmp, "library")
	a, b := filepath.Join(tmp, "a"), filepath.Join(tmp, "b")
	root := filepath.Join(tmp, "same")
	project(t, root, a, "x", "W")
	project(t, root, b, "x", "W")
	if _, err := Join(a, lib, root); err != nil {
		t.Fatal(err)
	}
	rep, err := Join(b, lib, root)
	if err != nil || rep.Same != 3 || len(rep.Renamed) != 0 {
		t.Fatalf("%v %+v", err, rep)
	}
}
