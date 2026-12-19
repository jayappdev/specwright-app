package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/ctxfit"
	"workflowstudio/internal/kbbuild"
)

func TestKnowledgeBuildGathers(t *testing.T) {
	h, _ := newHub(t)
	root := h.Root()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/refunds.md", "# Refunds\n\nRefund requests are answered within five days.\n")
	write("docs/policy/returns.md", "# Returns\n\nReturns need the receipt. Refund requests go to billing.\n")
	write("notes/faq.md", "# FAQ\n\nRefund requests are answered within five days.\n\n# Email\n\nRefund requests by email are fine.\n\n# Visiting\n\nThe office has a garden.\n")
	row := func(r string, cells ...string) string {
		out := "<row>"
		for i, c := range cells {
			out += `<c r="` + string(rune('A'+i)) + r + `" t="inlineStr"><is><t>` + c + `</t></is></c>`
		}
		return out + "</row>"
	}
	office(t, filepath.Join(root, "data.xlsx"), map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Refunds" r:id="rId1"/><sheet name="Secret" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Target="worksheets/sheet2.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData>` + row("1", "region", "refunds", "note") + row("2", "north", "12", "late") + row("3", "south", "9", "ok") + `</sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml":   `<worksheet><sheetData>` + row("1", "do not read this sheet") + `</sheetData></worksheet>`,
	})

	// a sheet that is not in the workbook is refused when it is saved
	if _, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Bad", Sources: []KBSource{{Kind: "file", Value: "data.xlsx", Args: map[string]string{"sheets": "Q4"}}}}); err == nil || !strings.Contains(err.Error(), "its sheets: Refunds, Secret") {
		t.Fatalf("a missing sheet: %v", err)
	}
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Refunds", Sources: []KBSource{
		{Kind: "folder", Value: "docs"},
		{Kind: "file", Value: "docs/policy/returns.md"},
		{Kind: "folder", Value: "notes"},
		{Kind: "file", Value: "data.xlsx", Args: map[string]string{"sheets": "refunds", "cells": "A1:B3"}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	// before indexing there are the sources, and nothing to gather
	st, err := h.KnowledgeBuild(kb.ID)
	if err != nil || st.Gathered != nil || len(st.Sources) != 4 || st.Workspace.Step != "sources" {
		t.Fatalf("%+v %v", st, err)
	}
	if st.Sources[3].Label != "data.xlsx (refunds, A1:B3)" {
		t.Fatalf("the sheet chosen is shown: %q", st.Sources[3].Label)
	}
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}

	st, err = h.SaveKnowledgeBuild(kb.ID, "gather", kbbuild.Settings{Goal: "refund requests", Budget: 1000, Batches: 2, Priority: map[string]string{"folder:notes": "low"}})
	if err != nil {
		t.Fatal(err)
	}
	g := st.Gathered
	if g == nil || st.Workspace.Step != "gather" || g.Cap != 2000 || g.Settings.Priority["folder:notes"] != "low" {
		t.Fatalf("%+v", st)
	}
	var all strings.Builder
	by := map[string]kbbuild.Item{}
	for _, it := range g.Items {
		all.WriteString(it.Doc + ": " + it.Preview + "\n")
		by[it.Doc+"|"+it.Heading] = it
	}
	if strings.Contains(all.String(), "do not read") || strings.Contains(all.String(), "late") {
		t.Fatalf("only the sheet and cells chosen are read:\n%s", all.String())
	}
	if !strings.Contains(all.String(), "north") {
		t.Fatalf("the sheet chosen is read:\n%s", all.String())
	}
	// each document is counted under the source that gave it: the file
	// listed on its own, not the folder around it
	src := map[string]string{}
	for _, it := range g.Items {
		src[it.Doc] = it.Source
	}
	if src["docs/refunds.md"] != "folder:docs" || src["docs/policy/returns.md"] != "file:docs/policy/returns.md" || src["notes/faq.md"] != "folder:notes" || src["data.xlsx"] != "file:data.xlsx" {
		t.Fatalf("sources: %v", src)
	}
	var faq, office kbbuild.Item
	for _, it := range g.Items {
		if it.Doc == "notes/faq.md" && strings.Contains(it.Preview, "five days") {
			faq = it
		}
		if strings.Contains(it.Preview, "garden") {
			office = it
		}
	}
	if faq.Reason != ctxfit.Repeat || office.Reason != ctxfit.OffTopic {
		t.Fatalf("faq %+v\noffice %+v\n%s", faq, office, all.String())
	}

	// keep the off-topic part by hand: it stays kept, also after a new indexing
	st, err = h.PinKnowledgeItems(kb.ID, []string{office.Key}, "keep")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	st, _ = h.KnowledgeBuild(kb.ID)
	found := false
	for _, it := range st.Gathered.Items {
		if it.Key == office.Key {
			found = it.Kept && it.Reason == ctxfit.KeptByYou
		}
	}
	if !found || st.Workspace.Step != "gather" {
		t.Fatalf("kept by you, after indexing again: %+v", st.Gathered.Counts)
	}
	if _, err := h.PinKnowledgeItems(kb.ID, []string{office.Key}, "maybe"); err == nil {
		t.Fatal("keep, drop or nothing")
	}
	st, _ = h.PinKnowledgeItems(kb.ID, []string{office.Key}, "")
	if len(st.Workspace.Pins) != 0 {
		t.Fatalf("given back to Gather: %v", st.Workspace.Pins)
	}

	// deleting the knowledge base deletes its workspace
	if err := h.DeleteKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(kbBuildPath(root, kb.ID)); !os.IsNotExist(err) {
		t.Fatalf("the workspace is left: %v", err)
	}
}
