package kbpages

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func sampleTree() Tree {
	return Tree{Name: "Support", Pages: []Page{
		{ID: "refund-service", Title: "Refund service", Parent: "billing", Kind: "technical", Type: "component", Domain: "Billing platform", Implements: []string{"refunds"}},
		{ID: "refunds", Title: "Refunds", Kind: "business", Type: "capability", Domain: "Payments", Purpose: "Give customers their money back.", Keywords: []string{"refund", "money back"}},
		{ID: "refund-request", Title: "Refund request", Parent: "refunds", Kind: "business", Type: "entity", Domain: "Payments"},
		{ID: "billing", Title: "Billing platform", Kind: "technical", Type: "system", Purpose: "Bills and refunds."},
	}}
}

func TestTreeOrderAndMasterIndex(t *testing.T) {
	tr := sampleTree()
	var ids []string
	for _, p := range tr.Ordered() {
		ids = append(ids, p.ID)
	}
	if strings.Join(ids, ",") != "refunds,refund-request,billing,refund-service" {
		t.Fatal(ids)
	}
	mi := tr.MasterIndex()
	for _, want := range []string{
		"# Support: knowledge index",
		"| [Refunds](refunds.md) | Payments | Give customers their money back. | refund, money back | [Refund request](refund-request.md) | [Refund service](refund-service.md) |",
		"| [Billing platform](billing.md) | Bills and refunds. |  | [Refund service](refund-service.md) | [Refunds](refunds.md) |",
		"- [Refunds](refunds.md) — Business capability: Give customers their money back.\n  - [Refund request](refund-request.md) — Business entity\n",
	} {
		if !strings.Contains(mi, want) {
			t.Errorf("missing %q in\n%s", want, mi)
		}
	}
}

func TestRenderAndStorage(t *testing.T) {
	tr := sampleTree()
	p, _ := tr.Page("refund-request")
	body := "## Definition\n<!-- kb: business entity | summary: What a refund request is. | keywords: claim -->\nA customer's ask for money back.\n\n" +
		"## Refund within 30 days\n<!-- kb: business rule | summary: The 30-day limit. -->\n**Rule:** A customer must ask within 30 days & keep the receipt.\n\n" +
		"```sh\nrefund --order <id>\n```\n\nSee [the refund service](refund-service.md#interfaces) and [the definition](#definition)."
	md := tr.Render(p, body, "2026-12-16")
	for _, want := range []string{
		"# Refund request\n<!-- kb-page: business entity | id: refund-request | parent: refunds | domain: Payments -->",
		"| Part of | [Refunds](refunds.md) |",
		"| Last reviewed | 2026-12-16 |",
		"| [Refund within 30 days](#refund-within-30-days) | Business | rule | The 30-day limit. |",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q in\n%s", want, md)
		}
	}
	titles := map[string]string{"refunds.md": "Refunds", "refund-service.md": "Refund service"}
	x := Storage(md, titles)
	for _, want := range []string{
		`<ac:structured-macro ac:name="details" ac:schema-version="1"><ac:rich-text-body><table>`,
		`<ac:link><ri:page ri:content-title="Refunds" /><ac:link-body>Refunds</ac:link-body></ac:link>`,
		`<ac:link ac:anchor="refund-within-30-days"><ac:link-body>Refund within 30 days</ac:link-body></ac:link>`,
		`<h2><ac:structured-macro ac:name="anchor" ac:schema-version="1"><ac:parameter ac:name="">refund-within-30-days</ac:parameter></ac:structured-macro>Refund within 30 days</h2>`,
		`<ac:parameter ac:name="language">bash</ac:parameter><ac:plain-text-body><![CDATA[refund --order <id>]]></ac:plain-text-body>`,
		`<ac:link ac:anchor="interfaces"><ri:page ri:content-title="Refund service" />`,
		"keep the receipt",
	} {
		if !strings.Contains(x, want) {
			t.Fatalf("missing %q in\n%s", want, x)
		}
	}
	if strings.Contains(x, "<!--") || strings.Contains(x, "<h1>") || strings.Contains(x, "KBPAGEPROPERTIESHERE") {
		t.Fatalf("markers, the title or a placeholder left:\n%s", x)
	}
	// well-formed XML (with Confluence's namespaces declared)
	if err := wellFormed(x); err != nil {
		t.Fatalf("%v\n%s", err, x)
	}
}

func TestFilesAndZip(t *testing.T) {
	tr := sampleTree()
	pages := map[string]string{}
	for _, p := range tr.Pages {
		pages[p.ID] = tr.Render(p, "## Purpose\nText.", "")
	}
	files := tr.Files(pages)
	var m Manifest
	if err := json.Unmarshal(files["manifest.json"], &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Pages) != 5 || m.Pages[0].ID != "index" || m.Pages[1].Parent != "index" || m.Pages[2].Parent != "refunds" || !strings.Contains(strings.Join(m.Pages[1].Labels, ","), "kb-domain-payments") {
		t.Fatalf("%+v", m.Pages)
	}
	for _, f := range []string{"README.md", "publish-to-confluence.mjs", "pages/index.xhtml", "pages/refunds.md", "pages/billing.xhtml"} {
		if len(files[f]) == 0 {
			t.Errorf("no %s", f)
		}
	}
	var b bytes.Buffer
	if err := WriteZip(&b, "support-confluence", files); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil || len(z.File) != len(files) || !strings.HasPrefix(z.File[0].Name, "support-confluence/") {
		t.Fatal(err, len(z.File))
	}
}

func wellFormed(x string) error {
	d := xml.NewDecoder(strings.NewReader(`<root xmlns:ac="urn:ac" xmlns:ri="urn:ri">` + x + `</root>`))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
