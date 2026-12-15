package trace

// ReqIF export (OMG Requirements Interchange Format 1.0, the format DOORS,
// Polarion, Jama and other requirements tools import): every item of a
// feature as a SpecObject (id, kind, text, status) and its links as typed
// SpecRelations: a design element satisfies a requirement, a task
// implements or verifies one (or builds a design element), a clarification
// clarifies one.

import (
	"encoding/xml"
	"fmt"
	"sort"
	"strings"
	"time"
)

// relation kinds
var reqifRelations = []struct{ id, name string }{
	{"SRT-satisfies", "satisfies"},
	{"SRT-implements", "implements"},
	{"SRT-verifies", "verifies"},
	{"SRT-clarifies", "clarifies"},
}

// ReqIF is a feature's items and links as a ReqIF document.
func ReqIF(feature string, items []Item, m Matrix, at time.Time) string {
	stamp := at.UTC().Format("2006-01-02T15:04:05Z")
	esc := func(s string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(s))
		return strings.ReplaceAll(b.String(), "\n", "&#10;")
	}
	ident := func(id string) string { return "SO-" + strings.Map(identRune, id) }
	status := map[string]string{}
	for _, r := range m.Rows {
		status[r.ID] = r.Status
	}
	var live []Item
	known := map[string]bool{}
	for _, it := range items {
		if it.Removed.IsZero() {
			live = append(live, it)
			known[it.ID] = true
		}
	}
	sort.SliceStable(live, func(i, j int) bool { return idLess(live[i].ID, live[j].ID) })

	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	w(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	w(`<REQ-IF xmlns="http://www.omg.org/spec/ReqIF/20110401/reqif.xsd">` + "\n")
	w(`  <THE-HEADER>` + "\n")
	w(`    <REQ-IF-HEADER IDENTIFIER="H-%s">`+"\n", strings.Map(identRune, feature))
	w(`      <CREATION-TIME>%s</CREATION-TIME>`+"\n", stamp)
	w(`      <REQ-IF-TOOL-ID>Workflow Studio</REQ-IF-TOOL-ID>` + "\n")
	w(`      <REQ-IF-VERSION>1.0</REQ-IF-VERSION>` + "\n")
	w(`      <SOURCE-TOOL-ID>Workflow Studio (Spec Kit)</SOURCE-TOOL-ID>` + "\n")
	w(`      <TITLE>%s</TITLE>`+"\n", esc("Traceability: "+feature))
	w(`    </REQ-IF-HEADER>` + "\n")
	w(`  </THE-HEADER>` + "\n")
	w(`  <CORE-CONTENT>` + "\n")
	w(`    <REQ-IF-CONTENT>` + "\n")
	w(`      <DATATYPES>` + "\n")
	w(`        <DATATYPE-DEFINITION-STRING IDENTIFIER="DT-String" LAST-CHANGE="%s" LONG-NAME="String" MAX-LENGTH="32000"/>`+"\n", stamp)
	w(`      </DATATYPES>` + "\n")
	w(`      <SPEC-TYPES>` + "\n")
	w(`        <SPEC-OBJECT-TYPE IDENTIFIER="SOT-Item" LAST-CHANGE="%s" LONG-NAME="Spec Kit item">`+"\n", stamp)
	w(`          <SPEC-ATTRIBUTES>` + "\n")
	attrs := []struct{ id, name string }{{"AD-ForeignID", "ReqIF.ForeignID"}, {"AD-Kind", "Kind"}, {"AD-Text", "ReqIF.Text"}, {"AD-Status", "Status"}, {"AD-Pattern", "EARS pattern"}}
	for _, a := range attrs {
		w(`            <ATTRIBUTE-DEFINITION-STRING IDENTIFIER="%s" LAST-CHANGE="%s" LONG-NAME="%s"><TYPE><DATATYPE-DEFINITION-STRING-REF>DT-String</DATATYPE-DEFINITION-STRING-REF></TYPE></ATTRIBUTE-DEFINITION-STRING>`+"\n", a.id, stamp, a.name)
	}
	w(`          </SPEC-ATTRIBUTES>` + "\n")
	w(`        </SPEC-OBJECT-TYPE>` + "\n")
	for _, r := range reqifRelations {
		w(`        <SPEC-RELATION-TYPE IDENTIFIER="%s" LAST-CHANGE="%s" LONG-NAME="%s"/>`+"\n", r.id, stamp, r.name)
	}
	w(`        <SPECIFICATION-TYPE IDENTIFIER="ST-Feature" LAST-CHANGE="%s" LONG-NAME="Feature"/>`+"\n", stamp)
	w(`      </SPEC-TYPES>` + "\n")

	w(`      <SPEC-OBJECTS>` + "\n")
	for _, it := range live {
		text := it.Text
		if it.Title != "" {
			text = it.Title + ": " + text
		}
		st := status[it.ID]
		if it.Kind == "task" {
			st = map[bool]string{true: "done", false: "open"}[it.Done]
		}
		w(`        <SPEC-OBJECT IDENTIFIER="%s" LAST-CHANGE="%s">`+"\n", ident(it.ID), stamp)
		w(`          <TYPE><SPEC-OBJECT-TYPE-REF>SOT-Item</SPEC-OBJECT-TYPE-REF></TYPE>` + "\n")
		w(`          <VALUES>` + "\n")
		for _, v := range []struct{ def, val string }{{"AD-ForeignID", it.ID}, {"AD-Kind", it.Kind}, {"AD-Text", text}, {"AD-Status", st}, {"AD-Pattern", it.Pattern}} {
			if v.val == "" {
				continue
			}
			w(`            <ATTRIBUTE-VALUE-STRING THE-VALUE="%s"><DEFINITION><ATTRIBUTE-DEFINITION-STRING-REF>%s</ATTRIBUTE-DEFINITION-STRING-REF></DEFINITION></ATTRIBUTE-VALUE-STRING>`+"\n", esc(v.val), v.def)
		}
		w(`          </VALUES>` + "\n")
		w(`        </SPEC-OBJECT>` + "\n")
	}
	w(`      </SPEC-OBJECTS>` + "\n")

	w(`      <SPEC-RELATIONS>` + "\n")
	n := 0
	for _, it := range live {
		for _, l := range it.Links {
			if !known[l] {
				continue
			}
			rel := ""
			switch {
			case it.Kind == "design":
				rel = "SRT-satisfies"
			case it.Kind == "clarification":
				rel = "SRT-clarifies"
			case it.Kind == "task" && it.Test && !strings.HasPrefix(l, "DES-"):
				rel = "SRT-verifies"
			case it.Kind == "task":
				rel = "SRT-implements"
			default:
				continue
			}
			n++
			w(`        <SPEC-RELATION IDENTIFIER="SR-%d" LAST-CHANGE="%s"><TYPE><SPEC-RELATION-TYPE-REF>%s</SPEC-RELATION-TYPE-REF></TYPE><SOURCE><SPEC-OBJECT-REF>%s</SPEC-OBJECT-REF></SOURCE><TARGET><SPEC-OBJECT-REF>%s</SPEC-OBJECT-REF></TARGET></SPEC-RELATION>`+"\n",
				n, stamp, rel, ident(it.ID), ident(l))
		}
	}
	w(`      </SPEC-RELATIONS>` + "\n")

	w(`      <SPECIFICATIONS>` + "\n")
	w(`        <SPECIFICATION IDENTIFIER="SP-%s" LAST-CHANGE="%s" LONG-NAME="%s">`+"\n", strings.Map(identRune, feature), stamp, esc(feature))
	w(`          <TYPE><SPECIFICATION-TYPE-REF>ST-Feature</SPECIFICATION-TYPE-REF></TYPE>` + "\n")
	w(`          <CHILDREN>` + "\n")
	for _, it := range live {
		w(`            <SPEC-HIERARCHY IDENTIFIER="SH-%s" LAST-CHANGE="%s"><OBJECT><SPEC-OBJECT-REF>%s</SPEC-OBJECT-REF></OBJECT></SPEC-HIERARCHY>`+"\n", strings.Map(identRune, it.ID), stamp, ident(it.ID))
	}
	w(`          </CHILDREN>` + "\n")
	w(`        </SPECIFICATION>` + "\n")
	w(`      </SPECIFICATIONS>` + "\n")
	w(`    </REQ-IF-CONTENT>` + "\n")
	w(`  </CORE-CONTENT>` + "\n")
	w(`</REQ-IF>` + "\n")
	return b.String()
}

// identRune keeps a ReqIF identifier valid (letters, digits, - and _).
func identRune(r rune) rune {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		return r
	}
	return '_'
}
