package builtin

import (
	"fmt"
	"strings"
)

// catalogGroups orders and names the groups in the generated list.
var catalogGroups = []struct{ id, label string }{
	{"read", "Read"}, {"search", "Search"}, {"edit", "Edit"}, {"execute", "Run"},
	{"web", "Web"}, {"plan", "Plan"}, {"chart", "Charts"},
}

// Doc markers: CatalogMarkdown's list goes between them in
// docs/guide/builtin-tools.md (scripts/gen-builtins writes it there).
const (
	DocStart = "<!-- generated: builtin tools -->"
	DocEnd   = "<!-- end generated -->"
)

// CatalogMarkdown lists the built-in tools by group, one line each, for
// the guide: generated, so the count and the names never go stale.
func CatalogMarkdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d tools.\n\n", len(Tools()))
	seen := map[string]bool{}
	group := func(id, label string) {
		var names []string
		for _, t := range Tools() {
			if t.Group == id {
				names = append(names, "`"+t.Name+"`")
			}
		}
		if len(names) > 0 {
			fmt.Fprintf(&b, "- **%s:** %s\n", label, strings.Join(names, ", "))
		}
		seen[id] = true
	}
	for _, g := range catalogGroups {
		group(g.id, g.label)
	}
	for _, t := range Tools() { // a group added later still shows
		if !seen[t.Group] {
			group(t.Group, t.Group)
		}
	}
	return b.String()
}

// WithCatalog returns doc with the generated list between the markers.
func WithCatalog(doc string) (string, error) {
	i, j := strings.Index(doc, DocStart), strings.Index(doc, DocEnd)
	if i < 0 || j < i {
		return "", fmt.Errorf("the markers %q and %q are missing", DocStart, DocEnd)
	}
	return doc[:i+len(DocStart)] + "\n" + CatalogMarkdown() + doc[j:], nil
}
