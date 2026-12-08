package trace

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// FileName is a feature's trace, next to its spec (committed with it).
const FileName = "trace.json"

// Constitution is the project constitution's document name in the index.
const Constitution = "constitution.md"

const constitutionPath = ".specify/memory/constitution.md"

// maxDocBytes: larger files are not indexed (generated contracts, dumps).
const maxDocBytes = 1 << 20

// Feature is one Spec Kit feature folder (specs/<name>/).
type Feature struct {
	Name    string `json:"name"`    // "001-portfolio-valuation"
	Dir     string `json:"dir"`     // relative to the project: "specs/001-portfolio-valuation"
	Current bool   `json:"current"` // the feature Spec Kit is working on (.specify/feature.json)
}

// Features lists a Spec Kit project's features (folders under specs/ with
// a spec.md), the current one marked.
func Features(project string) []Feature {
	cur := currentDir(project)
	ents, _ := os.ReadDir(filepath.Join(project, "specs"))
	var out []Feature
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(project, "specs", e.Name(), "spec.md")); err != nil {
			continue
		}
		dir := "specs/" + e.Name()
		out = append(out, Feature{Name: e.Name(), Dir: dir, Current: dir == cur})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func currentDir(project string) string {
	b, err := os.ReadFile(filepath.Join(project, ".specify", "feature.json"))
	if err != nil {
		return ""
	}
	var f struct {
		Dir string `json:"feature_directory"`
	}
	_ = json.Unmarshal(b, &f)
	return strings.TrimSuffix(filepath.ToSlash(f.Dir), "/")
}

// Pick finds a feature by name ("" = the current one, else the last).
func Pick(project, name string) (Feature, error) {
	fs := Features(project)
	if len(fs) == 0 {
		return Feature{}, errors.New("this project has no feature yet: run Specify first")
	}
	name = strings.TrimSpace(strings.TrimPrefix(name, "specs/"))
	for _, f := range fs {
		if name == "" && f.Current || name != "" && (f.Name == name || strings.HasPrefix(f.Name, name)) {
			return f, nil
		}
	}
	if name != "" {
		names := make([]string, len(fs))
		for i, f := range fs {
			names[i] = f.Name
		}
		return Feature{}, errors.New("no feature " + name + " (features: " + strings.Join(names, ", ") + ")")
	}
	return fs[len(fs)-1], nil
}

// Doc is one indexed document of a feature.
type Doc struct {
	Name     string    `json:"name"` // relative to the feature folder; the constitution is "constitution.md"
	Path     string    `json:"path"` // relative to the project
	Sections []Section `json:"sections"`
	Tokens   int       `json:"tokens"`
	Modified time.Time `json:"modified"`
	Text     string    `json:"-"`
}

// docExt are the files of a feature that are indexed.
var docExt = map[string]bool{".md": true, ".yaml": true, ".yml": true, ".json": true, ".txt": true, ".graphql": true, ".proto": true}

// docFile is a feature document found on disk, not read yet.
type docFile struct {
	Name, Path string
	Size       int64
	Modified   time.Time
}

// listDocs finds a feature's documents (spec, plan, research, data model,
// quickstart, tasks, contracts, checklists…) and the constitution, by
// their file information only: nothing is read. trace.json is not one.
func listDocs(project string, f Feature) []docFile {
	var out []docFile
	add := func(name, rel string) {
		st, err := os.Stat(filepath.Join(project, filepath.FromSlash(rel)))
		if err != nil || st.IsDir() || st.Size() > maxDocBytes {
			return
		}
		out = append(out, docFile{Name: name, Path: rel, Size: st.Size(), Modified: st.ModTime()})
	}
	root := filepath.Join(project, filepath.FromSlash(f.Dir))
	_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if e.IsDir() {
			if rel != "." && strings.HasPrefix(e.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == FileName || strings.HasPrefix(rel, "traceability.") || !docExt[strings.ToLower(filepath.Ext(rel))] {
			return nil
		}
		add(rel, f.Dir+"/"+rel)
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool { return docOrder(out[i].Name) < docOrder(out[j].Name) })
	add(Constitution, constitutionPath)
	return out
}

// readDoc reads one document and cuts it into sections (false: not text).
func readDoc(project string, df docFile) (Doc, bool) {
	b, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(df.Path)))
	if err != nil || bytes.IndexByte(b, 0) >= 0 {
		return Doc{}, false
	}
	d := Doc{Name: df.Name, Path: df.Path, Text: string(b), Modified: df.Modified, Sections: Split(df.Name, string(b))}
	for _, s := range d.Sections {
		d.Tokens += s.Tokens
	}
	return d, true
}

// Docs reads all of a feature's documents, each cut into sections (the
// index, index.go, reads only the ones that changed).
func Docs(project string, f Feature) []Doc {
	var out []Doc
	for _, df := range listDocs(project, f) {
		if d, ok := readDoc(project, df); ok {
			out = append(out, d)
		}
	}
	return out
}

// docOrder puts the documents in Spec Kit's order: spec, plan, research,
// data model, contracts, quickstart, tasks, checklists, the rest.
func docOrder(name string) string {
	for i, p := range []string{"spec.md", "plan.md", "research.md", "data-model.md", "contracts/", "quickstart.md", "tasks.md", "checklists/"} {
		if name == p || strings.HasPrefix(name, p) {
			return string(rune('a'+i)) + name
		}
	}
	return "z" + name
}

// ---- requirements ----

// Item is one indexed item of a feature: a requirement (FR) or success
// criterion (SC) now; design, tasks and tests come later (M2+).
type Item struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // requirement | criterion | clarification | design | task
	Text    string `json:"text"`
	Hash    string `json:"hash"`
	Section string `json:"section,omitempty"` // where it is: "spec.md › Requirements › Functional Requirements"
	Line    int    `json:"line,omitempty"`
	Pattern string `json:"pattern,omitempty"` // its EARS pattern (requirements)
	Doc     string `json:"doc,omitempty"`     // the document it is in, when not spec.md
	// Links are the items it points to: a design element the requirements
	// it satisfies; a task its [FR-…] and [DES-…] tags
	Links []string `json:"links,omitempty"`
	Title string   `json:"title,omitempty"` // a design element's name
	Phase string   `json:"phase,omitempty"` // a task's phase heading in tasks.md
	Done  bool     `json:"done,omitempty"`  // a task ticked [X]
	Test  bool     `json:"test,omitempty"`  // a task that writes or runs tests
	// Parallel: a task marked [P] (it touches other files than the rest,
	// and needs none of them): it may run alongside other [P] tasks
	Parallel bool `json:"parallel,omitempty"`
	// Code: the files a task changed, as its runs reported them (spec_report)
	Code []string `json:"code,omitempty"`
	// Phases: where the item stands in each phase ("implement": …)
	Phases map[string]*Phase `json:"phases,omitempty"`
	// Status: "" (active), superseded (another item replaces it) or
	// obsolete (no longer valid). A person confirms it (obsolete.go); the
	// item stays listed, struck through in the spec, and every step ignores it.
	Status       string    `json:"status,omitempty"`
	SupersededBy string    `json:"supersededBy,omitempty"`
	Reason       string    `json:"reason,omitempty"`
	StatusAt     time.Time `json:"statusAt,omitzero"`
	StatusBy     string    `json:"statusBy,omitempty"`
	// Version counts its wordings (1 = as first written); Prior keeps the
	// earlier ones, each obsolete from the time it was replaced
	Version int     `json:"version,omitempty"`
	Prior   []Prior `json:"prior,omitempty"`
	// when it came, last changed, went (it stays listed, marked)
	Added   time.Time `json:"added"`
	Changed time.Time `json:"changed,omitzero"`
	Removed time.Time `json:"removed,omitzero"`
	// the EARS check, worked out each time (not saved)
	EARS *EARS `json:"ears,omitempty"`
}

// Prior is an earlier wording of an item: obsolete since Until.
type Prior struct {
	Version int       `json:"version"`
	Text    string    `json:"text"`
	Hash    string    `json:"hash"`
	Until   time.Time `json:"until"`
}

// Active: the item is neither removed, superseded nor obsolete.
func (it Item) Active() bool { return it.Removed.IsZero() && it.Status == "" }

// reqRE: "- **FR-012**: text" (also "**FR-012:**" and "* ").
var reqRE = regexp.MustCompile(`^\s*[-*]\s+\*\*((?:FR|SC)-\d+):?\*\*:?\s*(.+?)\s*$`)

// systemRE: the spec's "**System name**: VALUATION SERVICE" line (the
// EARS template asks for it).
var systemRE = regexp.MustCompile(`(?im)^\s*[-*]?\s*\*\*System name\*\*:?\s*(?:THE\s+)?(.+?)\s*$`)

// SystemName is the name the spec gives the system ("" = THE SYSTEM).
func SystemName(spec string) string {
	m := systemRE.FindStringSubmatch(spec)
	if m == nil || strings.HasPrefix(m[1], "[") {
		return ""
	}
	return strings.Trim(m[1], "*` ")
}

// Requirements reads the requirements (FR) and success criteria (SC) of a
// spec, each with its EARS check (requirements only).
func Requirements(spec Doc) []Item {
	system := SystemName(spec.Text)
	var out []Item
	seen := map[string]bool{}
	lines := strings.Split(strings.ReplaceAll(spec.Text, "\r\n", "\n"), "\n")
	for i, ln := range lines {
		m := reqRE.FindStringSubmatch(ln)
		var status, by, reason string
		if o := obsoleteLine(ln); o != nil {
			m, status, by, reason = o[:3], o[3], o[4], o[5]
		}
		if m == nil || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		it := Item{ID: m[1], Kind: "requirement", Text: m[2], Hash: hashOf(m[2]), Line: i + 1, Status: status, SupersededBy: by, Reason: reason}
		if strings.HasPrefix(m[1], "SC-") {
			it.Kind = "criterion"
		}
		for _, s := range spec.Sections {
			if s.Line <= i+1 {
				it.Section = s.Title()
			}
		}
		if it.Kind == "requirement" {
			e := Lint(it.Text, system)
			it.EARS, it.Pattern = &e, e.Pattern
		}
		out = append(out, it)
	}
	return out
}

// ---- trace.json ----

// File is a feature's trace.json.
type File struct {
	Version int    `json:"version"`
	Feature string `json:"feature"`
	Items   []Item `json:"items"`
	// Proposals: items proposed as superseded or obsolete, waiting for a
	// person to confirm or decline them, and the decisions (obsolete.go)
	Proposals []Proposal `json:"proposals,omitempty"`
}

// Load reads a feature's trace.json (empty when there is none).
func Load(project string, f Feature) (File, error) {
	t := File{Version: 1, Feature: f.Name}
	b, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(f.Dir), FileName))
	if errors.Is(err, os.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal(b, &t); err != nil {
		return t, errors.New(f.Dir + "/" + FileName + " is not valid JSON: " + err.Error())
	}
	return t, nil
}

// Merge brings a trace up to date with the items read now: new ones are
// added, changed ones marked, gone ones kept and marked removed (never
// dropped silently). It reports whether anything changed.
func Merge(t *File, now []Item, at time.Time) bool {
	changed := false
	old := map[string]int{}
	for i, it := range t.Items {
		old[it.ID] = i
	}
	present := map[string]bool{}
	for _, it := range now {
		present[it.ID] = true
		i, ok := old[it.ID]
		if !ok {
			it.Added, it.EARS, it.Version = at, nil, 1
			if it.Status != "" {
				it.StatusAt = at
			}
			t.Items = append(t.Items, it)
			changed = true
			continue
		}
		o := &t.Items[i]
		if markedInDoc(it.Kind) && o.Status != it.Status {
			// struck through or put back by hand in the spec
			o.Status, o.SupersededBy, o.Reason, o.StatusAt = it.Status, it.SupersededBy, it.Reason, at
			if it.Status == "" {
				o.StatusBy = ""
			}
			changed = true
		}
		if o.Hash != it.Hash || !o.Removed.IsZero() {
			if o.Hash != it.Hash {
				reopen(o, at) // done work on the old text is queued again (design §3.6)
				// the earlier wording is kept, obsolete from now
				v := max(o.Version, 1)
				o.Prior = append(o.Prior, Prior{Version: v, Text: o.Text, Hash: o.Hash, Until: at})
				o.Version = v + 1
			}
			o.Text, o.Hash, o.Changed, o.Removed = it.Text, it.Hash, at, time.Time{}
			changed = true
		}
		if o.Section != it.Section || o.Line != it.Line || o.Pattern != it.Pattern || o.Kind != it.Kind || o.Doc != it.Doc ||
			strings.Join(o.Links, " ") != strings.Join(it.Links, " ") || o.Title != it.Title || o.Phase != it.Phase || o.Done != it.Done || o.Test != it.Test || o.Parallel != it.Parallel {
			o.Section, o.Line, o.Pattern, o.Kind, o.Doc = it.Section, it.Line, it.Pattern, it.Kind, it.Doc
			o.Links, o.Title, o.Phase, o.Done, o.Test, o.Parallel = it.Links, it.Title, it.Phase, it.Done, it.Test, it.Parallel
			changed = true
		}
	}
	for i := range t.Items {
		if !present[t.Items[i].ID] && t.Items[i].Removed.IsZero() {
			t.Items[i].Removed = at
			changed = true
		}
	}
	sort.SliceStable(t.Items, func(i, j int) bool { return idLess(t.Items[i].ID, t.Items[j].ID) })
	return changed
}

// idLess orders ids by kind (FR, SC, DES, tasks), then by number.
func idLess(a, b string) bool {
	pa, na := idParts(a)
	pb, nb := idParts(b)
	if pa != pb {
		return kindRank(pa) < kindRank(pb)
	}
	if len(na) != len(nb) {
		return len(na) < len(nb)
	}
	return na < nb
}

var idPartsRE = regexp.MustCompile(`^([A-Za-z]+)-?(\d+)$`)

func idParts(id string) (string, string) {
	if m := idPartsRE.FindStringSubmatch(id); m != nil {
		return strings.ToUpper(m[1]), m[2]
	}
	return id, ""
}

// Save writes a feature's trace.json (items without their EARS check:
// that is worked out from the spec each time).
func Save(project string, f Feature, t File) error {
	items := make([]Item, len(t.Items))
	for i, it := range t.Items {
		it.EARS = nil
		items[i] = it
	}
	t.Items, t.Version, t.Feature = items, 1, f.Name
	b, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(project, filepath.FromSlash(f.Dir), FileName)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// FixCase puts the EARS keywords of requirements ids (all, when empty) in
// capitals in spec.md, changing nothing else. It gives the ids it fixed.
func FixCase(project string, f Feature, ids []string) ([]string, error) {
	p := filepath.Join(project, filepath.FromSlash(f.Dir), "spec.md")
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	lines := strings.Split(string(b), "\n")
	var fixed []string
	for i, ln := range lines {
		m := reqRE.FindStringSubmatchIndex(ln)
		if m == nil {
			continue
		}
		id := ln[m[2]:m[3]]
		if !strings.HasPrefix(id, "FR-") || len(want) > 0 && !want[id] {
			continue
		}
		text := ln[m[4]:m[5]]
		if c := Capitalise(text); c != text {
			lines[i] = ln[:m[4]] + c + ln[m[5]:]
			fixed = append(fixed, id)
		}
	}
	if len(fixed) == 0 {
		return nil, nil
	}
	return fixed, os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o644)
}

// kindRank orders ids FR, SC, CLR, DES, then tasks.
func kindRank(prefix string) string {
	switch {
	case prefix == "FR":
		return "0"
	case prefix == "SC":
		return "1"
	case prefix == "CLR":
		return "15"
	case prefix == "DES":
		return "2"
	case prefix == "T":
		return "3"
	}
	return "4" + prefix
}

// HasDoc reports whether a feature has a document (relative to its folder).
func HasDoc(project string, f Feature, name string) bool {
	st, err := os.Stat(filepath.Join(project, filepath.FromSlash(f.Dir), filepath.FromSlash(name)))
	return err == nil && !st.IsDir()
}
