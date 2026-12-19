package kbbuild

// Publish: where the written entries go (drafts in a knowledge base, a
// folder or zip, Confluence, a connector), what was done with each, and
// the small rules core/kbpublish.go follows: file names, the index page,
// what to do with a Confluence page that is already there, and a
// connector's field map.

import (
	"fmt"
	"html"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// PublishSettings are the targets chosen in Publish.
type PublishSettings struct {
	Drafts bool `json:"drafts"`
	// Into: the knowledge base the drafts go into: "" this one, "new" a
	// new one named IntoName, else another's id
	Into     string `json:"into,omitempty"`
	IntoName string `json:"intoName,omitempty"`
	// Path: a folder, or a file ending .zip, the person chose
	Path       string           `json:"path,omitempty"`
	Storage    bool             `json:"storage,omitempty"` // with each page in Confluence's storage format too
	Confluence ConfluenceTarget `json:"confluence"`
	Connector  ConnectorTarget  `json:"connector"`
}

// ConfluenceTarget is where in Confluence the entries go.
type ConfluenceTarget struct {
	On     bool   `json:"on"`
	Link   string `json:"link,omitempty"`   // a space, or the page to put them under
	Secret string `json:"secret,omitempty"` // the secret's name, never its value
	Auth   string `json:"auth,omitempty"`   // cloud | pat | "" (by the site's name)
	Exists string `json:"exists,omitempty"` // a page of that title there already: Exists*
}

// What to do with a Confluence page of the same title already there.
const (
	ExistsUpdate    = "update"    // update the pages this made, leave the others (the default)
	ExistsOverwrite = "overwrite" // replace any page, once you confirm it
	ExistsAppend    = "append"    // add the entry below the page, in a dated section
	ExistsSkip      = "skip"      // leave every page there is
)

// ConnectorTarget is a connector that writes, and its field map: each of
// its parameters filled from the entry's fields ({{title}}, {{body}}…).
type ConnectorTarget struct {
	On   bool              `json:"on"`
	Tool string            `json:"tool,omitempty"`
	Map  map[string]string `json:"map,omitempty"`
}

// Outcome is what was done, or would be in a dry run, with one entry at
// one target.
type Outcome struct {
	Target string `json:"target"` // drafts | files | confluence | connector
	Entry  string `json:"entry,omitempty"`
	Title  string `json:"title"`
	// Action: create, update, overwrite, append, skip, save, write or fail
	Action string `json:"action"`
	Link   string `json:"link,omitempty"`
	Page   string `json:"page,omitempty"` // a Confluence page's id
	Note   string `json:"note,omitempty"`
}

// Report is one publish, or a dry run.
type Report struct {
	Dry      bool           `json:"dry"`
	At       time.Time      `json:"at"`
	Outcomes []Outcome      `json:"outcomes"`
	Counts   map[string]int `json:"counts"` // by action
	// Left: the entries not published, and why (not written yet, or a
	// problem that stops saving)
	Left []Outcome `json:"left,omitempty"`
}

// Add records an outcome.
func (r *Report) Add(o Outcome) {
	r.Outcomes = append(r.Outcomes, o)
	if r.Counts == nil {
		r.Counts = map[string]int{}
	}
	r.Counts[o.Action]++
}

// Published is what the last publish made, so the next one replaces it
// instead of adding again.
type Published struct {
	// the drafts: the knowledge base and the files saved
	KB    string   `json:"kb,omitempty"`
	Files []string `json:"files,omitempty"`
	Last  *Report  `json:"last,omitempty"`
}

// Fixed are the settings within their bounds.
func (s PublishSettings) Fixed() PublishSettings {
	s.Into, s.IntoName, s.Path = strings.TrimSpace(s.Into), strings.TrimSpace(s.IntoName), strings.TrimSpace(s.Path)
	c := &s.Confluence
	c.Link, c.Secret = strings.TrimSpace(c.Link), strings.TrimSpace(c.Secret)
	if !slices.Contains([]string{ExistsUpdate, ExistsOverwrite, ExistsAppend, ExistsSkip}, c.Exists) {
		c.Exists = ExistsUpdate
	}
	if c.Auth != "cloud" && c.Auth != "pat" {
		c.Auth = ""
	}
	s.Connector.Tool = strings.TrimSpace(s.Connector.Tool)
	return s
}

// ExistingAction is what Publish does with a Confluence page of the
// entry's title that is there already: made (labelled) by an earlier
// publish of this knowledge base, or not.
func ExistingAction(mode string, made bool) string {
	switch {
	case mode == ExistsSkip:
		return "skip"
	case made:
		// a page this made is brought up to date in every other mode, so
		// publishing again does not pile up appended sections
		return "update"
	case mode == ExistsOverwrite:
		return "overwrite"
	case mode == ExistsAppend:
		return "append"
	}
	return "skip"
}

// EntryFile is where an entry goes in a folder or zip: by pack and type,
// numbered so the files sort as the entries do.
func EntryFile(pack, typ string, num int, title string) string {
	s := slugOf(title)
	if s == "" {
		s = "entry"
	}
	return path.Join(nonEmpty(pack, "other"), nonEmpty(typ, "entry"), fmt.Sprintf("%03d-%s.md", num, s))
}

// IndexRow is one entry in the index page.
type IndexRow struct {
	Title, Type, Pack, File string
}

// IndexMarkdown is the folder's index page: the entries by pack, each a
// link to its file.
func IndexMarkdown(name string, rows []IndexRow, at time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%d entries, published %s.\n", name, len(rows), at.Format("2 January 2006"))
	var packs []string
	for _, r := range rows {
		if !slices.Contains(packs, r.Pack) {
			packs = append(packs, r.Pack)
		}
	}
	for _, p := range packs {
		fmt.Fprintf(&b, "\n## %s\n\n| Entry | Type |\n|---|---|\n", nonEmpty(p, "Other"))
		for _, r := range rows {
			if r.Pack == p {
				fmt.Fprintf(&b, "| [%s](%s) | %s |\n", cellText(r.Title), r.File, r.Type)
			}
		}
	}
	return b.String()
}

// AppendStorage puts an entry below a Confluence page's own content, in a
// section headed with the date, in the storage format.
func AppendStorage(old, add string, at time.Time) string {
	return strings.TrimSpace(old) + "\n<hr/>\n<h2>" + html.EscapeString("Added "+at.Format("2 January 2006")) + "</h2>\n" + add
}

var reVar = regexp.MustCompile(`\{\{\s*([a-z_]+)\s*\}\}`)

// Fill puts an entry's values into a connector parameter's template:
// {{title}}, {{body}}, {{markdown}}, {{type}}, {{pack}}, {{id}},
// {{summary}}, {{source}}, {{date}}. A name it does not know is left as
// written, so a mistake shows.
func Fill(tmpl string, vals map[string]string) string {
	return reVar.ReplaceAllStringFunc(tmpl, func(m string) string {
		k := reVar.FindStringSubmatch(m)[1]
		if v, ok := vals[k]; ok {
			return v
		}
		return m
	})
}

// FillNames are the values a connector's field map can use.
var FillNames = []string{"title", "body", "markdown", "type", "pack", "id", "summary", "source", "date"}

func nonEmpty(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

func cellText(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ").Replace(s)
}

var reNotSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugOf(s string) string {
	s = strings.Trim(reNotSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(s) > 60 {
		s = strings.Trim(s[:60], "-")
	}
	return s
}
