package core

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"workflowstudio/internal/extension"
)

// Knowledge bases (with their files and condensed copies), connectors
// (with their tool, never credentials) and skills go to another project in
// one zip, and come in there ready to use.
func TestLibraryZipExportAndImport(t *testing.T) {
	stubKeychain(t)
	src, _ := flowHub(t)
	root := src.Root()
	write := func(root, p, c string) {
		abs := filepath.Join(root, filepath.FromSlash(p))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(root, "docs/refunds.md", "# Refunds\n\n## Policy\n\nCustomers can get a refund within 30 days. Gift cards are never refunded.\n")
	kb, err := src.SaveKnowledgeBase(KnowledgeBase{Name: "Support docs", Desc: "Refund policies", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	// a condensed copy, reviewed
	cfile := filepath.ToSlash(filepath.Join(kbCondensedDir, kb.ID, "docs", "refunds.md"))
	write(root, cfile, "# Refunds\n\nRefund within 30 days; never gift cards.\n")
	if err := saveCondensed(root, CondenseState{KB: kb.ID, Docs: []CondensedDoc{{Name: "docs/refunds.md", Title: "Refunds", File: cfile, Review: ReviewApproved}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.SaveExtension(extension.Extension{Name: "pg", Desc: "Postgres", Lang: "Bash", Scope: "project",
		Params:  []extension.Param{{Name: "db", Type: "string", Required: true}, {Name: "sql", Type: "string", Required: true}},
		Secrets: []extension.Secret{{Name: "DB_PASS"}}, Command: `echo {{db}} {{sql}}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.ApproveExtension("pg"); err != nil {
		t.Fatal(err)
	}
	con, err := src.SaveConnector(Connector{Name: "Orders DB", Tool: "pg", Fixed: map[string]string{"db": "orders"}, Dynamic: []string{"sql"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.SaveProjectLibrary(LibrarySave{Kind: "skill", Name: "refunds", Content: "---\nname: refunds\ndescription: How to refund\n---\n\n# Refunds\n"}); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "lib")
	ex, err := src.ExportLibraryZip(dest, LibrarySelection{KBs: []string{kb.ID}, Connectors: []string{con.ID}, Skills: []string{"refunds"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(ex.Path, ".zip") {
		t.Fatal(ex.Path)
	}
	zr, err := zip.OpenReader(ex.Path)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	zr.Close()
	for _, want := range []string{"manifest.json", "tools.json", "knowledge/" + kb.ID + "/files/docs/refunds.md",
		"knowledge/" + kb.ID + "/condensed/condensed.json", "knowledge/" + kb.ID + "/condensed/docs/refunds.md", "skills/refunds/SKILL.md"} {
		if !slices.Contains(names, want) {
			t.Fatalf("missing %s in %v", want, names)
		}
	}
	for _, n := range names {
		if strings.Contains(n, "/index/") || strings.HasSuffix(n, "index.db") {
			t.Fatal("an index is in the zip:", n)
		}
	}

	// another project
	dst, _ := flowHub(t)
	droot := dst.Root()
	pv, err := dst.PreviewLibraryZip(ex.Path)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, it := range pv.Items {
		kinds[it.Kind] = true
		if it.Exists {
			t.Fatal("nothing is there yet:", it)
		}
	}
	if len(kinds) != 4 {
		t.Fatal(pv.Items)
	}
	res, err := dst.ImportLibraryZip(ex.Path, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Imported) != 4 || len(res.Skipped) != 0 {
		t.Fatal(res)
	}
	if b, _ := os.ReadFile(filepath.Join(droot, "docs", "refunds.md")); !strings.Contains(string(b), "Gift cards") {
		t.Fatal("its files")
	}
	kbs := dst.loadKBs(droot)
	if len(kbs) != 1 || kbs[0].Indexed.IsZero() || kbs[0].Desc != "Refund policies" {
		t.Fatal("indexed when it came in", kbs)
	}
	if st := loadCondensed(droot, kb.ID); len(st.Docs) != 1 || st.Docs[0].Review != ReviewApproved {
		t.Fatal("its condensed copies and their review", st)
	}
	if _, err := dst.SetKnowledgeUse(kb.ID, KBUseCondensed); err != nil {
		t.Fatal(err)
	}
	hits, err := dst.SearchKnowledgeBase(kb.ID, "gift cards refund", "")
	if err != nil || len(hits) == 0 || hits[0].Version != "condensed" {
		t.Fatal("its condensed copies are searched", err, hits)
	}
	if cs := dst.loadConnectors(droot); len(cs) != 1 || cs[0].Fixed["db"] != "orders" || cs[0].Tool != "pg" {
		t.Fatal(cs)
	}
	if e, err := dst.exts.Get("pg"); err != nil || e.Approved {
		t.Fatal("the tool comes in, needing approval", err, e.Approved)
	}
	if _, err := os.Stat(filepath.Join(droot, filepath.FromSlash(dst.projectSkillsDir()), "refunds", "SKILL.md")); err != nil {
		t.Fatal("the skill", err)
	}

	// again: what the project has is kept, unless replaced
	res, err = dst.ImportLibraryZip(ex.Path, false)
	if err != nil || len(res.Imported) != 0 || len(res.Skipped) != 4 {
		t.Fatal(err, res)
	}
	// a file of the project's that differs is kept; the zip's goes apart
	write(droot, "docs/refunds.md", "# Our own refunds\n")
	res, err = dst.ImportLibraryZip(ex.Path, true)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(droot, "docs", "refunds.md")); string(b) != "# Our own refunds\n" {
		t.Fatal("the project's file was overwritten")
	}
	k := dst.loadKBs(droot)[0]
	if !strings.HasPrefix(k.Sources[0].Value, ".codegen/knowledge/.sources/"+kb.ID+"/") || k.Sources[0].Args["from"] != "docs" {
		t.Fatal(k.Sources)
	}
	if hits, _ := dst.SearchKnowledgeBase(kb.ID, "gift cards", ""); len(hits) == 0 {
		t.Fatal("the zip's copy is indexed")
	}
}

func TestLibraryZipRejectsOtherZips(t *testing.T) {
	h, _ := flowHub(t)
	p := filepath.Join(t.TempDir(), "x.zip")
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	w, _ := z.Create("../evil.txt")
	_, _ = w.Write([]byte("x"))
	_ = z.Close()
	_ = f.Close()
	if _, err := h.PreviewLibraryZip(p); err == nil {
		t.Fatal("a zip with a path outside it")
	}
	if _, err := h.ExportLibraryZip(filepath.Join(t.TempDir(), "y.zip"), LibrarySelection{}); err == nil {
		t.Fatal("nothing chosen")
	}
}
