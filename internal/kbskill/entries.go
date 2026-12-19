package kbskill

// Knowledge entries: reading them from the AI's answer, putting right what
// the app supplies itself (ids, dates, status), checking them against
// their type's template and writing them out as pages the index, search
// and Confluence work already read.

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"workflowstudio/internal/secretscan"
)

// Entry is one knowledge entry.
type Entry struct {
	Fields map[string]string   // scalar fields
	Lists  map[string][]string // list fields
	Keys   []string            // every field, in the order written
	Body   string              // the Markdown after the metadata block
}

// listFields are written as lists.
var listFields = []string{"tags", "related", "depends_on", "supersedes", "proposed_tags", "participants", "decided_by",
	"synonyms", "broader", "narrower", "systems", "applies_to"}

// Get is a field's value as text (a list joined with commas).
func (e Entry) Get(k string) string {
	if v, ok := e.Fields[k]; ok {
		return v
	}
	return strings.Join(e.Lists[k], ", ")
}

// List is a field's values (a scalar "a, b" split).
func (e Entry) List(k string) []string {
	if l, ok := e.Lists[k]; ok {
		return l
	}
	if v := strings.TrimSpace(e.Fields[k]); v != "" {
		return SplitList(strings.Trim(v, "[]"))
	}
	return nil
}

// Has reports whether the field was written.
func (e Entry) Has(k string) bool { return slices.Contains(e.Keys, k) }

// Set writes a scalar field.
func (e *Entry) Set(k, v string) {
	if !e.Has(k) {
		e.Keys = append(e.Keys, k)
	}
	delete(e.Lists, k)
	e.Fields[k] = v
}

// SetList writes a list field.
func (e *Entry) SetList(k string, v []string) {
	if !e.Has(k) {
		e.Keys = append(e.Keys, k)
	}
	delete(e.Fields, k)
	e.Lists[k] = v
}

func (e *Entry) drop(k string) {
	e.Keys = slices.DeleteFunc(e.Keys, func(x string) bool { return x == k })
	delete(e.Fields, k)
	delete(e.Lists, k)
}

// Title is the entry's title.
func (e Entry) Title() string { return strings.TrimSpace(e.Fields["title"]) }

// Type is the entry's type.
func (e Entry) Type() string { return strings.ToLower(strings.TrimSpace(e.Fields["type"])) }

var (
	reFenceOuter = regexp.MustCompile("(?s)^```(?:markdown|md)?\\s*\n(.*?)\n```$")
	reYAMLKey    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*\s*:`)
	reH1         = regexp.MustCompile(`(?m)^#\s+(.+?)\s*$`)
)

// ParseEntries reads the entries in an answer: each starts with a "---"
// metadata block. Text before the first entry is returned as stray (an
// answer should have none).
func ParseEntries(md string) (entries []Entry, stray string, err error) {
	md = strings.TrimSpace(strings.ReplaceAll(md, "\r\n", "\n"))
	if m := reFenceOuter.FindStringSubmatch(md); m != nil {
		md = m[1]
	}
	lines := strings.Split(md, "\n")
	// the start of each metadata block: a "---" line, outside code, whose
	// next line is a "key:" and which closes within 60 lines
	var starts, ends []int
	inFence := false
	for i := 0; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if strings.HasPrefix(t, "```") {
			inFence = !inFence
			continue
		}
		if inFence || t != "---" || i+1 >= len(lines) || !reYAMLKey.MatchString(strings.TrimSpace(lines[i+1])) {
			continue
		}
		end := -1
		for j := i + 1; j < len(lines) && j < i+60; j++ {
			if strings.TrimSpace(lines[j]) == "---" {
				end = j
				break
			}
		}
		if end < 0 {
			continue
		}
		starts, ends = append(starts, i), append(ends, end)
		i = end
	}
	if len(starts) == 0 {
		return nil, md, nil
	}
	stray = strings.TrimSpace(strings.Join(lines[:starts[0]], "\n"))
	for n, s := range starts {
		stop := len(lines)
		if n+1 < len(starts) {
			stop = starts[n+1]
		}
		e, perr := parseFront(strings.Join(lines[s+1:ends[n]], "\n"))
		if perr != nil {
			return nil, stray, fmt.Errorf("entry %d: its metadata block is not valid YAML: %v", n+1, perr)
		}
		e.Body = cleanBody(strings.Join(lines[ends[n]+1:stop], "\n"))
		// an "# Title" of its own: the title when the block has none
		if m := reH1.FindStringSubmatch(e.Body); m != nil {
			if e.Title() == "" {
				e.Set("title", m[1])
			}
			e.Body = strings.TrimSpace(reH1.ReplaceAllStringFunc(e.Body, firstOnly()))
		}
		entries = append(entries, e)
	}
	return entries, stray, nil
}

// firstOnly removes the first match only
func firstOnly() func(string) string {
	done := false
	return func(s string) string {
		if done {
			return s
		}
		done = true
		return ""
	}
}

// cleanBody: the app's own index and section markers out (an entry read
// back from its page), the rest as written
func cleanBody(s string) string {
	s = stripIndex(s)
	s = reMarker.ReplaceAllString(s, "")
	s = regexp.MustCompile(`\n{3,}`).ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func parseFront(src string) (Entry, error) {
	e := Entry{Fields: map[string]string{}, Lists: map[string][]string{}}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		return e, err
	}
	if len(doc.Content) == 0 {
		return e, nil
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return e, fmt.Errorf("it is not a list of \"field: value\" lines")
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := strings.ToLower(strings.TrimSpace(m.Content[i].Value))
		v := m.Content[i+1]
		if k == "" || e.Has(k) {
			continue
		}
		switch v.Kind {
		case yaml.SequenceNode:
			var l []string
			for _, it := range v.Content {
				if s := strings.TrimSpace(it.Value); s != "" {
					l = append(l, s)
				}
			}
			e.SetList(k, l)
		case yaml.ScalarNode:
			if slices.Contains(listFields, k) {
				e.SetList(k, SplitList(strings.Trim(v.Value, "[]")))
			} else {
				e.Set(k, strings.TrimSpace(v.Value))
			}
		default:
			b, _ := yaml.Marshal(v)
			e.Set(k, strings.TrimSpace(string(b)))
		}
	}
	return e, nil
}

// Problem is a check an entry failed.
type Problem struct {
	Entry int    `json:"entry"` // 1-based; 0: the answer as a whole
	Title string `json:"title,omitempty"`
	Check string `json:"check"` // B5, P1…
	// Block: the entry cannot be saved until it is fixed (else a person
	// should look)
	Block bool   `json:"block"`
	Text  string `json:"text"`
}

// CheckOptions: what the checks need from around the entries.
type CheckOptions struct {
	// ByPerson: a person reviewed the entries (they may set a status other
	// than draft, and write connector entries)
	ByPerson bool
	// Known: ids of the entries already saved, which links may name
	Known map[string]bool
	// Tags: the knowledge base's tags so far (a new tag is a warning)
	Tags []string
	// Today, Source: what the app fills in
	Today  string
	Source string
}

var (
	reTag     = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	reID      = regexp.MustCompile(`^(?:kb-\d{4,}|new-\d+)$`)
	reDate    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reH2      = regexp.MustCompile(`^##\s+(.+?)\s*#*\s*$`)
	reBanned  = regexp.MustCompile(`(?i)\b(as mentioned above|see above|as discussed|as stated above|mentioned earlier)\b`)
	reNumItem = regexp.MustCompile(`^\s{0,3}\d+[.)]\s+`)
	reModal   = regexp.MustCompile(`(?i)\b(must|may|should)\b`)
	reOptMark = regexp.MustCompile(`(?i)\s*\(optional\)\s*$`)
)

// dateFields must be YYYY-MM-DD (or unknown)
var dateFields = []string{"updated", "event_date", "effective", "expires", "as_of", "valid_until", "review_by"}

// Repair fills in what the app supplies rather than the AI: temporary ids,
// today's date, the source, status draft, schema 1; and drops "(optional)"
// from headings.
func Repair(es []Entry, o CheckOptions) []Entry {
	for i := range es {
		e := &es[i]
		if strings.TrimSpace(e.Fields["id"]) == "" {
			e.Set("id", "new-"+strconv.Itoa(i+1))
		}
		if v := e.Fields["updated"]; !reDate.MatchString(v) && o.Today != "" {
			e.Set("updated", o.Today)
		}
		if strings.TrimSpace(e.Fields["source"]) == "" && o.Source != "" {
			e.Set("source", o.Source)
		}
		if st := strings.ToLower(strings.TrimSpace(e.Fields["status"])); !o.ByPerson || !slices.Contains(Statuses, st) {
			e.Set("status", "draft")
		}
		if strings.TrimSpace(e.Fields["owner"]) == "" {
			e.Set("owner", "unassigned")
		}
		if e.Has("type") {
			e.Set("type", strings.ToLower(strings.TrimSpace(e.Fields["type"])))
		}
		if tags := e.List("tags"); len(tags) > 0 {
			for j, t := range tags {
				tags[j] = strings.ToLower(strings.TrimSpace(t))
			}
			e.SetList("tags", tags)
		}
		e.drop("covers") // the plan's notes, not a field
		if !e.Has("schema") {
			e.Set("schema", "1")
		}
		lines := strings.Split(e.Body, "\n")
		for j, l := range lines {
			if m := reH2.FindStringSubmatch(l); m != nil {
				lines[j] = "## " + reOptMark.ReplaceAllString(m[1], "")
			}
		}
		e.Body = strings.Join(lines, "\n")
	}
	return es
}

// bodySections: the entry's ## sections, in order (### and deeper stay in
// their section)
func bodySections(body string) (titles []string, texts []string) {
	inFence := false
	cur := -1
	var b []strings.Builder
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
		}
		if m := reH2.FindStringSubmatch(l); m != nil && !inFence {
			titles = append(titles, m[1])
			b = append(b, strings.Builder{})
			cur++
			continue
		}
		if cur >= 0 {
			b[cur].WriteString(l + "\n")
		}
	}
	for i := range b {
		texts = append(texts, strings.TrimSpace(b[i].String()))
	}
	return titles, texts
}

func words(s string) int { return len(strings.Fields(StripMarkers(s))) }

// Check runs the checks on entries that Repair has been through.
func Check(es []Entry, stray string, o CheckOptions) []Problem {
	var out []Problem
	if len(es) == 0 {
		return []Problem{{Check: "B1", Block: true, Text: "No entries: each entry starts with a \"---\" metadata block (id, title, type, status, owner, tags, updated, source), then its type's headings."}}
	}
	if stray != "" {
		out = append(out, Problem{Check: "B1", Block: true, Text: "There is text before the first entry. Answer with the entries only, each starting with its \"---\" metadata block."})
	}
	ids := map[string]int{}
	for _, e := range es {
		ids[strings.TrimSpace(e.Fields["id"])]++
	}
	for i, e := range es {
		n := i + 1
		add := func(check string, block bool, f string, a ...any) {
			out = append(out, Problem{Entry: n, Title: e.Title(), Check: check, Block: block, Text: fmt.Sprintf(f, a...)})
		}
		// 1: the required fields
		var missing []string
		for _, k := range BaseRequired {
			if k == "tags" {
				continue // check 3
			}
			if strings.TrimSpace(e.Get(k)) == "" {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			add("B1", true, "The metadata block lacks %s.", strings.Join(missing, ", "))
		}
		// 2: type and status
		t, ok := LookupType(e.Type())
		switch {
		case e.Type() == "":
		case !ok:
			add("B2", true, "type %q is not a type: use one of %s.", e.Type(), strings.Join(TypeNames(false), ", "))
		case t.ByPerson && !o.ByPerson:
			add("B2", true, "A %s entry is written by a person, not the AI: choose another type.", t.Name)
		}
		if st := e.Fields["status"]; st != "" && !slices.Contains(Statuses, st) {
			add("B2", true, "status %q: use draft, active or deprecated.", st)
		}
		if s := strings.ToLower(e.Get("sensitivity")); s != "" && !slices.Contains(Sensitivities, s) {
			add("M2", true, "sensitivity %q: use public, internal, confidential or restricted.", s)
		}
		// 3: tags
		tags := e.List("tags")
		switch {
		case len(tags) == 0 || len(tags) > 5:
			add("B3", true, "Give 1 to 5 tags (it has %d).", len(tags))
		default:
			var bad, fresh []string
			for _, tg := range tags {
				if !reTag.MatchString(tg) {
					bad = append(bad, tg)
				} else if len(o.Tags) > 0 && !slices.Contains(o.Tags, tg) {
					fresh = append(fresh, tg)
				}
			}
			if len(bad) > 0 {
				add("B3", true, "Tags are lowercase words joined by hyphens (customer-support): fix %s.", strings.Join(bad, ", "))
			}
			if len(fresh) > 0 {
				add("B3", false, "New tags for this knowledge base: %s. Reuse its tags where they fit: %s.", strings.Join(fresh, ", "), strings.Join(firstN(o.Tags, 30), ", "))
			}
		}
		// 4: the id
		if id := strings.TrimSpace(e.Fields["id"]); id != "" {
			if !reID.MatchString(id) {
				add("B4", true, "id %q: write new-1, new-2… (the app gives the permanent id).", id)
			} else if ids[id] > 1 {
				add("B4", true, "id %s is used by more than one entry.", id)
			}
		}
		// 7: links
		for _, k := range []string{"related", "depends_on", "supersedes", "broader", "narrower"} {
			for _, l := range e.List(k) {
				if ids[l] == 0 && !o.Known[l] {
					add("B7", true, "%s names %q, which is no entry here or in the knowledge bases: link by id (new-2) or leave it out.", k, l)
				}
			}
		}
		// 13: the title
		title := e.Title()
		if len([]rune(title)) > 70 || strings.Contains(strings.ToLower(title), " and ") {
			add("B13", false, "Keep the title to one topic, 70 characters or fewer, without \"and\".")
		}
		if ok && t.Name == "how-to" && title != "" && !strings.HasPrefix(strings.ToLower(title), "how to") {
			add("B13", false, "A how-to title starts with \"How to\".")
		}
		// the pack's own fields
		if ok {
			p := PackOf(t.Pack)
			var lack []string
			for _, k := range p.Required {
				if strings.TrimSpace(e.Get(k)) == "" {
					lack = append(lack, k)
				}
			}
			if len(lack) > 0 {
				add(packCheck(p)+"1", true, "A %s entry needs %s in its metadata block (write unknown when the source does not say).", t.Name, strings.Join(lack, ", "))
			}
			if v := strings.ToLower(e.Get("access")); t.Pack == "connector" && v != "" && v != "read" && v != "read-write" {
				add("C2", true, "access %q: use read or read-write.", v)
			}
			if v := strings.ToLower(e.Get("freshness")); t.Pack == "connector" && v != "" && !slices.Contains([]string{"live", "hourly", "daily"}, v) {
				add("C3", true, "freshness %q: use live, hourly or daily.", v)
			}
		}
		for _, k := range dateFields {
			if v := strings.TrimSpace(e.Get(k)); v != "" && v != "unknown" && !reDate.MatchString(v) {
				add("B9", true, "%s %q: write the date as YYYY-MM-DD, or unknown.", k, v)
			}
		}
		// 5 and 6: the headings and the Summary
		titles, texts := bodySections(e.Body)
		if ok {
			for _, msg := range headingProblems(t, titles) {
				add("B5", true, "%s", msg)
			}
		}
		si := slices.IndexFunc(titles, func(s string) bool { return strings.EqualFold(s, "Summary") })
		switch {
		case si < 0:
		case texts[si] == "":
			add("B6", true, "The Summary is empty.")
		case words(texts[si]) > 50:
			add("B6", true, "The Summary has %d words: keep it to 1 to 2 sentences, 50 words or fewer.", words(texts[si]))
		}
		if ok {
			for j, h := range titles {
				if texts[j] != "" {
					continue
				}
				if s, found := templateSection(t, h); found && !s.Optional {
					add("B5", true, "## %s is empty: write exactly \"Not stated in source.\" when the source has nothing for it.", h)
				} else if found {
					add("B5", true, "## %s is empty: leave the optional section out.", h)
				}
			}
		}
		// 8: phrases that point elsewhere
		if m := reBanned.FindString(e.Body); m != "" {
			add("B8", true, "Sections must stand alone: replace %q with the name of what it points to.", m)
		}
		// 9: the size
		w := words(e.Body)
		if w > 600 {
			add("B9", true, "The body has %d words: split it into entries of 600 words or fewer.", w)
		} else if ok && t.MaxWords > 0 && w > t.MaxWords {
			add(packCheck(PackOf(t.Pack))+"5", false, "A %s is %d words or fewer (it has %d).", t.Name, t.MaxWords, w)
		} else if ok && t.MinWords > 0 && w < t.MinWords {
			add(packCheck(PackOf(t.Pack))+"5", false, "A %s is usually %d to %d words (it has %d).", t.Name, t.MinWords, t.MaxWords, w)
		}
		// no secrets, anywhere
		var vals []string
		for _, k := range e.Keys {
			vals = append(vals, e.Get(k))
		}
		if f := secretscan.Text(e.Body + "\n" + strings.Join(vals, "\n")); len(f) > 0 {
			add("T3", true, "It holds what looks like a secret (%s): write <REDACTED> in its place.", f[0].Name)
		}
		// the packs' cheap checks
		if ok {
			out = append(out, packProblems(n, e, t, titles, texts)...)
		}
		// 11 and 12: for a person to look at
		if strings.Contains(e.Body, "Not stated in source.") {
			add("B11", false, "Some sections are \"Not stated in source.\": check whether you know the answer.")
		}
		if strings.EqualFold(e.Get("owner"), "unassigned") {
			add("B12", false, "No owner: name the team or role that owns it, if you know.")
		}
		if len(e.List("proposed_tags")) > 0 {
			add("B12", false, "Proposed tags to approve or remove: %s.", strings.Join(e.List("proposed_tags"), ", "))
		}
	}
	return out
}

func firstN(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// packCheck: the prefix of a pack's checks (S, P, F, RP, E, T, C)
func packCheck(p Pack) string {
	switch p.Name {
	case "semantic":
		return "S"
	case "procedural":
		return "P"
	case "factual":
		return "F"
	case "rules":
		return "RP"
	case "episodic":
		return "E"
	case "technical":
		return "T"
	case "connector":
		return "C"
	case "metadata":
		return "M"
	}
	return "B"
}

func templateSection(t EntryType, title string) (TemplateSection, bool) {
	for _, s := range t.Sections {
		if strings.EqualFold(s.Title, title) {
			return s, true
		}
	}
	return TemplateSection{}, false
}

// headingProblems compares the entry's ## headings with its template's
func headingProblems(t EntryType, got []string) []string {
	var out []string
	i := 0
	for _, s := range t.Sections {
		if i < len(got) && strings.EqualFold(got[i], s.Title) {
			i++
			continue
		}
		if s.Optional {
			continue
		}
		if slices.ContainsFunc(got, func(g string) bool { return strings.EqualFold(g, s.Title) }) {
			out = append(out, fmt.Sprintf("## %s is out of order: a %s's headings are %s.", s.Title, t.Name, headingList(t)))
			return out
		}
		out = append(out, fmt.Sprintf("It lacks ## %s: a %s's headings are %s.", s.Title, t.Name, headingList(t)))
		return out
	}
	// the first heading left over is reported (one fix at a time reads best)
	if i < len(got) {
		if _, found := templateSection(t, got[i]); found {
			out = append(out, fmt.Sprintf("## %s is out of order or repeated: a %s's headings are %s.", got[i], t.Name, headingList(t)))
		} else {
			out = append(out, fmt.Sprintf("## %s is not a heading of a %s: use only %s (put more detail under ### inside them, or in another entry).", got[i], t.Name, headingList(t)))
		}
	}
	return out
}

func headingList(t EntryType) string {
	var hs []string
	for _, s := range t.Sections {
		h := s.Title
		if s.Optional {
			h += " (optional)"
		}
		hs = append(hs, h)
	}
	return strings.Join(hs, ", ")
}

func sectionText(titles, texts []string, name string) string {
	for i, t := range titles {
		if strings.EqualFold(t, name) {
			return texts[i]
		}
	}
	return ""
}

func countItems(s string) int {
	n := 0
	for _, l := range strings.Split(s, "\n") {
		if reNumItem.MatchString(l) {
			n++
		}
	}
	return n
}

func tableRows(s string) int {
	n := 0
	for _, l := range strings.Split(s, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "|") && !strings.Contains(strings.ReplaceAll(t, " ", ""), "|---") && !strings.HasPrefix(strings.ReplaceAll(t, " ", ""), "|:-") {
			n++
		}
	}
	return max(0, n-1) // the header row
}

func packProblems(n int, e Entry, t EntryType, titles, texts []string) []Problem {
	var out []Problem
	add := func(check string, block bool, f string, a ...any) {
		out = append(out, Problem{Entry: n, Title: e.Title(), Check: check, Block: block, Text: fmt.Sprintf(f, a...)})
	}
	switch t.Pack {
	case "procedural":
		for _, h := range []string{"Steps", "Actions"} {
			if c := countItems(sectionText(titles, texts, h)); c > 9 {
				add("P2", false, "## %s has %d steps: at most 9 (split the task).", h, c)
			}
		}
	case "rules":
		rules := sectionText(titles, texts, "Rule")
		for _, l := range strings.Split(rules, "\n") {
			l = strings.TrimSpace(l)
			if (strings.HasPrefix(l, "- ") || strings.HasPrefix(l, "* ") || reNumItem.MatchString(l)) && !reModal.MatchString(l) {
				add("RP2", false, "Each rule says must, must not, may or should: %q.", clip(l, 80))
				break
			}
		}
	case "factual":
		for _, h := range []string{"Data", "Attributes"} {
			if r := tableRows(sectionText(titles, texts, h)); r > 30 {
				add("F4", false, "## %s has %d rows: at most 30 (split it).", h, r)
			}
		}
	case "semantic":
		def := strings.ToLower(sectionText(titles, texts, "Definition"))
		if name := strings.ToLower(e.Title()); def != "" && name != "" && strings.Count(def, name) > 1 && len(strings.Fields(def)) < 25 {
			add("S2", false, "The definition repeats %q: define it by a broader thing and what sets it apart.", e.Title())
		}
	case "metadata":
		if t.Name == "data-classification" {
			c := strings.ToLower(sectionText(titles, texts, "Classification"))
			if c != "" && !slices.ContainsFunc(Sensitivities, func(v string) bool { return strings.Contains(c, v) }) {
				add("M1", false, "## Classification names no sensitivity: public, internal, confidential or restricted.")
			}
		}
	case "episodic":
		if v := e.Get("event_date"); v != "" && v != "unknown" && !strings.Contains(e.Body, v) && !strings.Contains(sectionText(titles, texts, "Summary"), v[:min(4, len(v))]) {
			add("E1", false, "The Summary should say when it happened (%s).", v)
		}
	}
	return out
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// Blocking reports whether any problem stops a save.
func Blocking(ps []Problem) bool {
	return slices.ContainsFunc(ps, func(p Problem) bool { return p.Block })
}

// FixMessage is what the AI is told when its entries fail: each problem,
// and the template of each type that failed (only those, as the packs
// advise for small models).
func FixMessage(es []Entry, ps []Problem) string {
	var b strings.Builder
	b.WriteString("Nothing was saved: these knowledge entries do not follow their templates. Fix them and save again.\n")
	types := []string{}
	for _, p := range ps {
		if !p.Block {
			continue
		}
		where := "The answer"
		if p.Entry > 0 {
			where = fmt.Sprintf("Entry %d", p.Entry)
			if p.Title != "" {
				where += " (" + p.Title + ")"
			}
			if t := es[p.Entry-1].Type(); t != "" && !slices.Contains(types, t) {
				if _, ok := LookupType(t); ok {
					types = append(types, t)
				}
			}
		}
		fmt.Fprintf(&b, "- %s: %s [%s]\n", where, p.Text, p.Check)
	}
	if len(types) > 0 {
		b.WriteString("\nThe templates:\n\n")
		for _, t := range types {
			b.WriteString(Template(t) + "\n\n")
		}
	} else if len(es) == 0 {
		b.WriteString("\n" + EntriesGuide())
	}
	return strings.TrimSpace(b.String())
}

// Render writes an entry as its page: the metadata block, the title, the
// page's own index and the sections, each marked with the entry's kind and
// type so the index, search and Confluence pages read it.
func Render(e Entry) string {
	t, _ := LookupType(e.Type())
	kind := t.Kind()
	var b strings.Builder
	front(&b, e, t)
	b.WriteString("\n# " + e.Title() + "\n\n")
	return render(&b, e, t, kind)
}

// Source writes an entry as it is written to be saved (save_knowledge's
// content): its metadata block, then its body, without the page's index
// and markers. ParseEntries reads it back the same.
func Source(e Entry) string {
	t, _ := LookupType(e.Type())
	var b strings.Builder
	front(&b, e, t)
	b.WriteString("\n" + strings.TrimSpace(e.Body) + "\n")
	return b.String()
}

// front writes the metadata block, in the type's field order.
func front(b *strings.Builder, e Entry, t EntryType) {
	b.WriteString("---\n")
	written := map[string]bool{}
	order := fieldOrder(t)
	for _, k := range e.Keys {
		if !slices.Contains(order, k) {
			order = append(order, k)
		}
	}
	for _, k := range order {
		if !e.Has(k) || written[k] {
			continue
		}
		written[k] = true
		if l, isList := e.Lists[k]; isList {
			q := make([]string, len(l))
			for i, v := range l {
				q[i] = yamlScalar(v)
			}
			fmt.Fprintf(b, "%s: [%s]\n", k, strings.Join(q, ", "))
		} else {
			fmt.Fprintf(b, "%s: %s\n", k, yamlScalar(e.Fields[k]))
		}
	}
	b.WriteString("---\n")
}

func render(b *strings.Builder, e Entry, t EntryType, kind string) string {
	// the sections, marked
	keywords := append(slices.Clone(e.List("tags")), e.List("synonyms")...)
	if a := e.Get("acronym"); a != "" {
		keywords = append(keywords, a)
	}
	titles, texts := bodySections(e.Body)
	inFence := false
	for _, l := range strings.Split(e.Body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
		}
		b.WriteString(l + "\n")
		m := reH2.FindStringSubmatch(l)
		if m == nil || inFence {
			continue
		}
		c := Class{Kind: kind, Type: t.Name}
		if strings.EqualFold(m[1], "Summary") {
			c.Summary = firstWords(sectionText(titles, texts, "Summary"), 20)
			c.Keywords = firstN(keywords, 8)
		} else {
			c.Summary = firstWords(e.Title()+": "+strings.ToLower(m[1]), 20)
		}
		b.WriteString(Marker(c) + "\n")
	}
	props := []Prop{{Name: "Type", Value: KindLabel(kind) + " · " + strings.ReplaceAll(t.Name, "-", " ")}}
	for _, k := range []string{"status", "owner", "tags", "updated", "source"} {
		props = append(props, Prop{Name: strings.ToUpper(k[:1]) + k[1:], Value: e.Get(k)})
	}
	for _, k := range PackOf(t.Pack).Required {
		props = append(props, Prop{Name: strings.ToUpper(k[:1]) + strings.ReplaceAll(k[1:], "_", " "), Value: e.Get(k)})
	}
	return strings.TrimSpace(WithIndex(e.Title(), b.String(), props))
}

func firstWords(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.Index(s, ". "); i > 0 {
		s = s[:i+1]
	}
	f := strings.Fields(s)
	if len(f) > n {
		return strings.Join(f[:n], " ") + "…"
	}
	return s
}

// yamlScalar quotes a value when YAML would read it otherwise
func yamlScalar(v string) string {
	if v == "" {
		return `""`
	}
	if reDate.MatchString(v) || reID.MatchString(v) || reTag.MatchString(v) {
		return v
	}
	b, err := yaml.Marshal(v)
	if err != nil {
		return strconv.Quote(v)
	}
	s := strings.TrimSpace(string(b))
	if strings.Contains(s, "\n") {
		return strconv.Quote(v)
	}
	return s
}

// IsEntry reports whether a page is a knowledge entry (it starts with a
// metadata block naming a type).
func IsEntry(md string) bool {
	es, stray, err := ParseEntries(md)
	return err == nil && stray == "" && len(es) == 1 && es[0].Type() != ""
}

// Today is the date the app writes in updated.
func Today() string { return time.Now().Format("2006-01-02") }

// EntriesGuide is the whole of what the AI is given to write entries: the
// way of working, the core rules, the metadata block, how to choose a type,
// each pack's rules and every template.
func EntriesGuide() string {
	var b strings.Builder
	b.WriteString(page("entries"))
	b.WriteString("\n\n## Choosing the type\n\nFirst the kind: take the first question that matches, from the top.\n\n| Order | The content | Kind | Its types |\n|---|---|---|---|\n")
	n := 0
	for _, p := range Packs {
		if p.Name == "connector" {
			continue
		}
		n++
		var ts []string
		for _, t := range EntryTypes {
			if t.Pack == p.Name {
				ts = append(ts, "`"+t.Name+"`")
			}
		}
		fmt.Fprintf(&b, "| %d | %s | %s | %s |\n", n, p.Choose, p.Label, strings.Join(ts, ", "))
	}
	b.WriteString("\nThen the type within that kind:\n\n")
	for _, t := range EntryTypes {
		if t.ByPerson {
			continue
		}
		fmt.Fprintf(&b, "- `%s`: %s\n", t.Name, t.Pick)
	}
	b.WriteString("\nNever write a `connector` entry: a person writes those.\n\n## Each kind's rules and fields\n")
	for _, p := range Packs {
		if p.Name == "connector" {
			continue
		}
		fmt.Fprintf(&b, "\n### %s\n\n", p.Label)
		if len(p.Required) > 0 {
			fmt.Fprintf(&b, "Required fields: %s. ", strings.Join(p.Required, ", "))
		}
		if len(p.Optional) > 0 {
			fmt.Fprintf(&b, "Optional fields: %s.", strings.Join(p.Optional, ", "))
		}
		b.WriteString("\n\n")
		for _, r := range p.Rules {
			b.WriteString("- " + r + "\n")
		}
	}
	b.WriteString("\n## The templates\n\nText in angle brackets is an instruction to replace.\n\n")
	for _, t := range EntryTypes {
		if t.ByPerson {
			continue
		}
		b.WriteString(Template(t.Name) + "\n\n")
	}
	return strings.TrimSpace(b.String())
}
