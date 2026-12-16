package kbpages

import (
	"archive/zip"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

//go:embed assets/publish-to-confluence.mjs
var publishScript []byte

// ManifestPage is one page as the publish script reads it.
type ManifestPage struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Parent   string   `json:"parent,omitempty"` // its parent's id
	Kind     string   `json:"kind,omitempty"`
	Type     string   `json:"type,omitempty"`
	File     string   `json:"file"`     // its storage format
	Markdown string   `json:"markdown"` // its Markdown
	Labels   []string `json:"labels"`
}

// Manifest lists the pages, the master index first, then each page after
// its parent.
type Manifest struct {
	Name  string         `json:"name"`
	Pages []ManifestPage `json:"pages"`
}

// IndexTitle is the master index page's title.
func (t Tree) IndexTitle() string { return t.Name + ": knowledge index" }

// Files are what goes in the zip: each page as Markdown and in storage
// format, the master index, the manifest, the publish script and a
// README. pages holds each page's rendered Markdown by id.
func (t Tree) Files(pages map[string]string) map[string][]byte {
	titles := map[string]string{FileName(IndexID): t.IndexTitle()}
	for _, p := range t.Pages {
		titles[FileName(p.ID)] = p.Title
	}
	out := map[string][]byte{}
	m := Manifest{Name: t.Name}
	add := func(id, title, parent, kind, typ, md string, labels []string) {
		out["pages/"+id+".md"] = []byte(md)
		out["pages/"+id+".xhtml"] = []byte(Storage(md, titles))
		m.Pages = append(m.Pages, ManifestPage{ID: id, Title: title, Parent: parent, Kind: kind, Type: typ, File: "pages/" + id + ".xhtml", Markdown: "pages/" + id + ".md", Labels: labels})
	}
	add(IndexID, t.IndexTitle(), "", "", "index", t.MasterIndex(), []string{"kb-managed", "kb-index"})
	for _, p := range t.Ordered() {
		md, ok := pages[p.ID]
		if !ok {
			continue
		}
		parent := p.Parent
		if parent == "" {
			parent = IndexID // the top pages go under the master index
		}
		add(p.ID, p.Title, parent, p.Kind, p.Type, md, Labels(p))
	}
	mj, _ := json.MarshalIndent(m, "", "  ")
	out["manifest.json"] = append(mj, '\n')
	out["publish-to-confluence.mjs"] = publishScript
	out["README.md"] = []byte(t.readme(len(m.Pages)))
	return out
}

func (t Tree) readme(n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s for Confluence\n\n", t.Name)
	fmt.Fprintf(&b, "%d pages: the master index, \"%s\", and under it each business capability and technical system, with their sub-capabilities, business entities and components under them.\n\n", n, t.IndexTitle())
	b.WriteString(`Each page is here twice: pages/<id>.md (Markdown, to read or keep in git) and pages/<id>.xhtml (Confluence's storage format, what the publish script sends). Every page starts with its properties (a Page Properties macro in Confluence) and an index of its sections, each with its kind (business or technical), type, summary and keywords.

## Publish to Confluence Cloud

1. Create an API token: id.atlassian.com › Security › API tokens.
2. In a terminal, in this folder (Node.js 18 or later):

       export CONFLUENCE_EMAIL=you@your-company.com
       export CONFLUENCE_API_TOKEN=<the token>
       node publish-to-confluence.mjs --site https://your-company.atlassian.net --space KEY --parent "Knowledge" --dry-run

   --dry-run shows what it would publish; run it again without --dry-run to publish. --parent is the page to put the master index under (the space's home when left out); --prefix "KB: " starts every title with it, when the space has pages with the same titles.
3. Run it again after preparing the pages again: it updates the pages it published before (they carry the label kb-managed) and never changes another page.

On Windows (PowerShell): $env:CONFLUENCE_EMAIL="..."; $env:CONFLUENCE_API_TOKEN="..."; then the same node command.

The token stays in your terminal: it is not saved in these files.
`)
	return b.String()
}

// WriteZip writes files as a zip, in name order, under a folder of the
// zip's own name.
func WriteZip(w io.Writer, folder string, files map[string][]byte) error {
	z := zip.NewWriter(w)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f, err := z.Create(folder + "/" + n)
		if err != nil {
			return err
		}
		if _, err := f.Write(files[n]); err != nil {
			return err
		}
	}
	return z.Close()
}
