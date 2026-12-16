// Package kbpages turns a knowledge base's classified sections, arranged
// into a page tree, into pages for people and for the AI: Markdown with
// each page's own index, a master index of every business capability and
// technical system, and the same pages in Confluence's storage format, with
// a manifest and a script that publishes them to Confluence Cloud.
//
// The tree follows the knowledge skill (kbskill): business pages are
// capabilities with their sub-capabilities and business entities under
// them; technical pages are systems with their components under them; the
// rules and details are sections of those pages.
package kbpages

import (
	"fmt"
	"sort"
	"strings"

	"workflowstudio/internal/kbskill"
)

// Page is one page of the tree.
type Page struct {
	ID     string `json:"id"` // a slug, unique in the tree: names its files
	Title  string `json:"title"`
	Parent string `json:"parent,omitempty"` // its parent page's id ("" at the top)
	Kind   string `json:"kind"`             // business | technical
	Type   string `json:"type"`             // capability, sub-capability, entity | system, component
	// Domain: a business page's domain (Payments); a technical one's is
	// its system's name
	Domain     string   `json:"domain,omitempty"`
	Purpose    string   `json:"purpose,omitempty"` // one line
	Keywords   []string `json:"keywords,omitempty"`
	Implements []string `json:"implements,omitempty"` // technical: the business pages it implements, by id
	Owner      string   `json:"owner,omitempty"`
	// Sources: the sections it is written from (their keys)
	Sources []string `json:"sources,omitempty"`
	Stamp   string   `json:"stamp,omitempty"` // its sources' and plan's hash when written
	File    string   `json:"file,omitempty"`  // its Markdown, in the project
	Missing []string `json:"missing,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// Tree is a knowledge base's pages.
type Tree struct {
	Name  string `json:"name"` // the knowledge base's name: the master index's title
	Pages []Page `json:"pages"`
}

// IndexID is the master index page's id.
const IndexID = "index"

// Page finds a page by id.
func (t Tree) Page(id string) (Page, bool) {
	for _, p := range t.Pages {
		if p.ID == id {
			return p, true
		}
	}
	return Page{}, false
}

// Children are a page's child pages, in the tree's order.
func (t Tree) Children(id string) []Page {
	var out []Page
	for _, p := range t.Pages {
		if p.Parent == id && p.ID != id {
			out = append(out, p)
		}
	}
	return out
}

// Top are the pages of a kind with no parent.
func (t Tree) Top(kind string) []Page {
	var out []Page
	for _, p := range t.Pages {
		if p.Parent == "" && p.Kind == kind {
			out = append(out, p)
		}
	}
	return out
}

// implementedBy: the technical pages that implement a business page
func (t Tree) implementedBy(id string) []Page {
	var out []Page
	for _, p := range t.Pages {
		for _, b := range p.Implements {
			if b == id {
				out = append(out, p)
			}
		}
	}
	return out
}

// Ordered is the pages parents first, each followed by its children, so
// a page is published after the page it goes under.
func (t Tree) Ordered() []Page {
	var out []Page
	seen := map[string]bool{}
	var walk func(p Page)
	walk = func(p Page) {
		if seen[p.ID] {
			return
		}
		seen[p.ID] = true
		out = append(out, p)
		for _, c := range t.Children(p.ID) {
			walk(c)
		}
	}
	for _, k := range []string{kbskill.Business, kbskill.Technical} {
		for _, p := range t.Top(k) {
			walk(p)
		}
	}
	for _, p := range t.Pages { // a parent that is missing: at the top
		walk(p)
	}
	return out
}

// FileName is a page's Markdown file name.
func FileName(id string) string { return id + ".md" }

func link(p Page) string { return fmt.Sprintf("[%s](%s)", p.Title, FileName(p.ID)) }

func links(ps []Page) string {
	var l []string
	for _, p := range ps {
		l = append(l, link(p))
	}
	return strings.Join(l, ", ")
}

// TypeLabel is a type as people read it.
func TypeLabel(t string) string {
	if t == "" {
		return ""
	}
	t = strings.ReplaceAll(t, "-", " ")
	return strings.ToUpper(t[:1]) + t[1:]
}

// Props are a page's properties, as its index shows them.
func (t Tree) Props(p Page, reviewed string) []kbskill.Prop {
	props := []kbskill.Prop{
		{Name: "Kind", Value: kbskill.KindLabel(p.Kind)},
		{Name: "Type", Value: TypeLabel(p.Type)},
	}
	if p.Kind == kbskill.Technical {
		props = append(props, kbskill.Prop{Name: "System", Value: p.Domain})
	} else {
		props = append(props, kbskill.Prop{Name: "Domain", Value: p.Domain})
	}
	if parent, ok := t.Page(p.Parent); ok {
		props = append(props, kbskill.Prop{Name: "Part of", Value: link(parent)})
	}
	props = append(props,
		kbskill.Prop{Name: "Purpose", Value: p.Purpose},
		kbskill.Prop{Name: "Pages under it", Value: links(t.Children(p.ID))},
		kbskill.Prop{Name: "Key terms", Value: strings.Join(p.Keywords, ", ")})
	if p.Kind == kbskill.Technical {
		var imp []Page
		for _, id := range p.Implements {
			if b, ok := t.Page(id); ok {
				imp = append(imp, b)
			}
		}
		props = append(props, kbskill.Prop{Name: "Implements", Value: links(imp)})
	} else {
		props = append(props, kbskill.Prop{Name: "Implemented by", Value: links(t.implementedBy(p.ID))})
	}
	props = append(props,
		kbskill.Prop{Name: "Owner", Value: p.Owner},
		kbskill.Prop{Name: "Last reviewed", Value: reviewed},
		kbskill.Prop{Name: "Page id", Value: p.ID})
	return props
}

// Render is a page as Markdown: its title, its page marker, its index
// (properties and On this page) and its sections (body, as the AI wrote
// them).
func (t Tree) Render(p Page, body, reviewed string) string {
	meta := kbskill.PageMeta{Kind: p.Kind, Type: p.Type, Fields: map[string]string{
		"id": p.ID, "parent": p.Parent, "domain": p.Domain, "keywords": strings.Join(p.Keywords, ", "), "implements": strings.Join(p.Implements, ", "),
	}}
	md := "# " + p.Title + "\n" + kbskill.PageMarker(meta, "id", "parent", "domain", "keywords", "implements") + "\n\n" + strings.TrimSpace(body) + "\n"
	return kbskill.WithIndex(FileName(p.ID), md, t.Props(p, reviewed))
}

// MasterIndex is the page above all the others: every business capability
// with its domain, purpose, key terms, the pages under it and the systems
// that implement it; every technical system with its components and the
// capabilities it implements; then the whole tree.
func (t Tree) MasterIndex() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s: knowledge index\n\n", t.Name)
	b.WriteString("Start here. Each business capability and each technical system has a page; the pages under it hold its sub-capabilities, business entities or components, and their rules and details are sections of those pages. Every page begins with its properties and an index of its sections.\n\n")
	biz := t.Top(kbskill.Business)
	if len(biz) > 0 {
		b.WriteString("## Business capabilities\n\n| Capability | Domain | Purpose | Key terms | Sub-capabilities and entities | Implemented by |\n|---|---|---|---|---|---|\n")
		sorted := append([]Page(nil), biz...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Domain < sorted[j].Domain })
		for _, p := range sorted {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", link(p), cell(p.Domain), cell(p.Purpose), cell(strings.Join(p.Keywords, ", ")), links(t.Children(p.ID)), links(t.implementedBy(p.ID)))
		}
		b.WriteString("\n")
	}
	tech := t.Top(kbskill.Technical)
	if len(tech) > 0 {
		b.WriteString("## Technical systems\n\n| System | Purpose | Key terms | Components | Implements |\n|---|---|---|---|---|\n")
		for _, p := range tech {
			imp := map[string]bool{}
			var ps []Page
			for _, q := range append([]Page{p}, t.Children(p.ID)...) {
				for _, id := range q.Implements {
					if bp, ok := t.Page(id); ok && !imp[id] {
						imp[id] = true
						ps = append(ps, bp)
					}
				}
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", link(p), cell(p.Purpose), cell(strings.Join(p.Keywords, ", ")), links(t.Children(p.ID)), links(ps))
		}
		b.WriteString("\n")
	}
	b.WriteString("## All pages\n\n")
	var walk func(p Page, depth int)
	walk = func(p Page, depth int) {
		fmt.Fprintf(&b, "%s- %s — %s %s", strings.Repeat("  ", depth), link(p), kbskill.KindLabel(p.Kind), strings.ReplaceAll(p.Type, "-", " "))
		if p.Purpose != "" {
			b.WriteString(": " + p.Purpose)
		}
		b.WriteString("\n")
		for _, c := range t.Children(p.ID) {
			walk(c, depth+1)
		}
	}
	for _, k := range []string{kbskill.Business, kbskill.Technical} {
		for _, p := range t.Top(k) {
			walk(p, 0)
		}
	}
	return b.String()
}

func cell(s string) string {
	return strings.TrimSpace(strings.NewReplacer("|", "\\|", "\n", " ").Replace(s))
}

// Labels are a page's Confluence labels: what it is, so Confluence can
// list pages by kind, type and domain.
func Labels(p Page) []string {
	l := []string{"kb-managed", "kb-" + p.Kind, "kb-" + p.Type}
	if d := slug(p.Domain); d != "" {
		l = append(l, "kb-domain-"+d)
	}
	return l
}

func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteRune('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// Slug makes a page id from a title.
func Slug(s string) string {
	s = slug(s)
	if len(s) > 60 {
		s = strings.Trim(s[:60], "-")
	}
	return s
}
