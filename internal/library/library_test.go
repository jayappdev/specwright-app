package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/extension"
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

// a project's Workflow Studio folder with a tool, a flow and a knowledge base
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
	// paths Workflow Studio and the agents use lead to the library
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

// Connectors follow a renamed tool; skills, their versions and scripts
// come in, renamed on a clash.
func TestJoinConnectorsSkillsAndScripts(t *testing.T) {
	tmp := t.TempDir()
	lib := filepath.Join(tmp, "library")
	aRoot, a := filepath.Join(tmp, "shop"), filepath.Join(tmp, "data-shop")
	bRoot, b := filepath.Join(tmp, "billing"), filepath.Join(tmp, "data-billing")
	for _, p := range []struct{ root, data, v string }{{aRoot, a, "shop"}, {bRoot, b, "billing"}} {
		project(t, p.root, p.data, "console.log('"+p.v+"')", "W "+p.v)
		write(t, filepath.Join(p.data, "connectors.json"), `[{"id":"orders","name":"Orders","tool":"report","fixed":{"db":"`+p.v+`"},"dynamic":["q"]}]`)
		write(t, filepath.Join(p.data, "skills", "project", "money", "SKILL.md"), "money in "+p.v)
		write(t, filepath.Join(p.data, "skill-versions", "money", "versions.json"), `["`+p.v+`"]`)
		write(t, filepath.Join(p.data, "scripts", "build.sh"), "echo "+p.v)
	}
	if _, err := Join(a, lib, aRoot); err != nil {
		t.Fatal(err)
	}
	rep, err := Join(b, lib, bRoot)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Names["tool"]["report"] != "report-billing" || rep.Names["connector"]["orders"] != "orders-billing" ||
		rep.Names["skill:project"]["money"] != "money-billing" || rep.Names["script"]["build.sh"] != "build-billing.sh" {
		t.Fatalf("%+v", rep.Names)
	}
	var cons []map[string]any
	if err := readList(filepath.Join(lib, "tools", "connectors.json"), &cons); err != nil || len(cons) != 2 {
		t.Fatalf("%v %+v", err, cons)
	}
	if c := cons[1]; c["id"] != "orders-billing" || c["tool"] != "report-billing" || c["name"] != "Orders (billing)" {
		t.Fatalf("%+v", c)
	}
	if bs, _ := os.ReadFile(filepath.Join(lib, "skills", "project", "money-billing", "SKILL.md")); string(bs) != "money in billing" {
		t.Fatalf("%q", bs)
	}
	if bs, _ := os.ReadFile(filepath.Join(lib, "skill-versions", "money-billing", "versions.json")); string(bs) != `["billing"]` {
		t.Fatalf("the versions did not follow the skill: %q", bs)
	}
	if bs, _ := os.ReadFile(filepath.Join(lib, "scripts", "build-billing.sh")); string(bs) != "echo billing" {
		t.Fatalf("%q", bs)
	}
	if !Linked(b) {
		t.Fatal("not linked")
	}
}
