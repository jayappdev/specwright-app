// Package kbskill is the app's own knowledge skill: how knowledge is
// classified (business or technical, section by section), the hierarchy
// and page formats of each kind, and the markers that carry a section's
// classification in Markdown.
//
// The skill is for the app's AI work only (condensing, saving notes,
// preparing pages for Confluence): it is never listed with the skills a
// person manages, and never written into a project's skill folders.
package kbskill

import (
	"embed"
	"regexp"
	"slices"
	"strings"
)

//go:embed skills/*.md
var skillFS embed.FS

// The two kinds of knowledge.
const (
	Business  = "business"
	Technical = "technical"
)

// Types are each kind's types, in the order the skill lists them; the
// knowledge entries' types (entrytypes.go) come after the first ten of each.
var Types = map[string][]string{
	Business: {"capability", "sub-capability", "entity", "concept", "rule", "process", "role", "metric", "decision", "glossary",
		"term", "how-to", "policy", "business-rule", "reference", "profile", "meeting-summary", "incident",
		"data-ownership", "data-classification", "data-lineage"},
	Technical: {"system", "component", "api", "data-model", "integration", "config", "runbook", "troubleshooting", "convention", "reference",
		"interface", "data-dictionary", "connector"},
}

// defaultType is a kind's type when nothing says more.
var defaultType = map[string]string{Business: "concept", Technical: "reference"}

// ValidKind reports whether k is one of the two kinds.
func ValidKind(k string) bool { return k == Business || k == Technical }

// ValidType reports whether t is a type of kind k.
func ValidType(k, t string) bool { return slices.Contains(Types[k], t) }

// KindOfType is the kind a type belongs to ("" when none).
// "reference" is a type of both: a bare one stays technical, as before
// the entries' factual reference came.
func KindOfType(t string) string {
	for _, k := range []string{Technical, Business} {
		if slices.Contains(Types[k], t) {
			return k
		}
	}
	return ""
}

func page(name string) string {
	b, err := skillFS.ReadFile("skills/" + name + ".md")
	if err != nil {
		panic(err) // embedded: cannot happen
	}
	return strings.TrimSpace(string(b))
}

// Core is the skill's core: the two kinds, how to write a section, the
// marker.
func Core() string { return page("core") }

// Skill is one kind's skill.
func Skill(kind string) string {
	if kind == Technical {
		return page("technical")
	}
	return page("business")
}

// Prompt is what an AI request is given of the skill: the core and the
// skills of the kinds named (both when none is).
func Prompt(kinds ...string) string {
	if len(kinds) == 0 {
		kinds = []string{Business, Technical}
	}
	parts := []string{Core()}
	for _, k := range []string{Business, Technical} {
		if slices.Contains(kinds, k) {
			parts = append(parts, Skill(k))
		}
	}
	return strings.Join(parts, "\n\n---\n\n")
}

// ConfluenceSkillName is the skill the Confluence flows in
// examples/flows carry.
const ConfluenceSkillName = "confluence-knowledge"

// ConfluenceSkill is the whole skill, with how to read and write Confluence
// pages, as a SKILL.md: the importable Confluence flows carry it, so the
// pages they read and write follow the same format as the app's own, and
// what they collate is saved as knowledge entries in the template packs
// (EntriesGuide), the way the app saves knowledge itself.
func ConfluenceSkill() string {
	return "---\nname: " + ConfluenceSkillName + "\n" +
		"description: Read Confluence Cloud pages into knowledge entries that follow the template packs, and write knowledge to Confluence pages, as business or technical knowledge with page properties and a section index.\n" +
		"---\n\n" + Prompt() + "\n\n---\n\n" + page("confluence") + "\n\n---\n\n" + EntriesGuide() + "\n"
}

// ---- section markers ----

// Class is a section's classification.
type Class struct {
	Kind     string   `json:"kind"`               // business | technical
	Type     string   `json:"type"`               // one of the kind's types
	Summary  string   `json:"summary,omitempty"`  // one sentence
	Keywords []string `json:"keywords,omitempty"` // key terms and synonyms
	// Marked: it came from a marker (the AI's or a person's), not the
	// app's guess
	Marked bool `json:"marked,omitempty"`
}

var (
	reMarker = regexp.MustCompile(`<!--\s*kb:\s*([a-z]+)(?:\s+([a-z-]+))?\s*((?:\|[^|>]*)*)-->`)
	rePage   = regexp.MustCompile(`<!--\s*kb-page:\s*([a-z]+)(?:\s+([a-z-]+))?\s*((?:\|[^|>]*)*)-->`)
)

// fields reads "| key: value | key: value"
func fields(s string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(s, "|") {
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		out[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	return out
}

// SplitList cuts "a, b; c" into its items.
func SplitList(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' }) {
		if w = strings.TrimSpace(w); w != "" && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// ParseMarker reads the first section marker in text.
func ParseMarker(text string) (Class, bool) {
	m := reMarker.FindStringSubmatch(text)
	if m == nil {
		return Class{}, false
	}
	c := Class{Kind: m[1], Type: m[2], Marked: true}
	if !ValidKind(c.Kind) {
		if k := KindOfType(c.Kind); k != "" { // "<!-- kb: rule -->"
			c.Kind, c.Type = k, m[1]
		} else {
			return Class{}, false
		}
	}
	if !ValidType(c.Kind, c.Type) {
		c.Type = defaultType[c.Kind]
	}
	f := fields(m[3])
	c.Summary = f["summary"]
	c.Keywords = SplitList(f["keywords"])
	return c, true
}

// Marker writes a section marker.
func Marker(c Class) string {
	var b strings.Builder
	b.WriteString("<!-- kb: " + c.Kind + " " + c.Type)
	if c.Summary != "" {
		b.WriteString(" | summary: " + clean(c.Summary))
	}
	if len(c.Keywords) > 0 {
		b.WriteString(" | keywords: " + clean(strings.Join(c.Keywords, ", ")))
	}
	b.WriteString(" -->")
	return b.String()
}

// clean keeps a marker's value from ending the comment or a field
func clean(s string) string {
	s = strings.NewReplacer("|", "/", "-->", "—", "\n", " ").Replace(s)
	return strings.TrimSpace(s)
}

// StripMarkers removes the section and page markers (for reading text as
// prose, or showing it).
func StripMarkers(text string) string {
	text = reMarker.ReplaceAllString(text, "")
	text = rePage.ReplaceAllString(text, "")
	return text
}

// PageMeta is a page's own marker: its kind, type and properties.
type PageMeta struct {
	Kind   string            `json:"kind"`
	Type   string            `json:"type"`
	Fields map[string]string `json:"fields,omitempty"`
}

// ParsePageMarker reads a page marker.
func ParsePageMarker(text string) (PageMeta, bool) {
	m := rePage.FindStringSubmatch(text)
	if m == nil || !ValidKind(m[1]) {
		return PageMeta{}, false
	}
	p := PageMeta{Kind: m[1], Type: m[2], Fields: fields(m[3])}
	if !ValidType(p.Kind, p.Type) {
		p.Type = defaultType[p.Kind]
	}
	return p, true
}

// PageMarker writes a page marker; fields in the order given by keys.
func PageMarker(p PageMeta, keys ...string) string {
	var b strings.Builder
	b.WriteString("<!-- kb-page: " + p.Kind + " " + p.Type)
	for _, k := range keys {
		if v := p.Fields[k]; v != "" {
			b.WriteString(" | " + k + ": " + clean(v))
		}
	}
	b.WriteString(" -->")
	return b.String()
}
