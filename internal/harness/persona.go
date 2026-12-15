package harness

// Personas (design §1): who does a step's work. A persona is data, a
// Markdown file with a little front matter; it never names the steps it
// runs (the harness's Rules do) and cannot change what the harness
// enforces. Built-in personas ship with the app; a project's own file of
// the same id (.codegen/personas/<id>.md) replaces one.

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"workflowstudio/internal/apphome"
	"workflowstudio/internal/fsutil"
)

//go:embed personas/*.md
var builtinFS embed.FS

// Persona is one persona.
type Persona struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version int    `json:"version"`
	// Knowledge: knowledge bases searched for the persona's steps, as context
	Knowledge []string `json:"knowledge"`
	// Standards: knowledge bases of standards the persona must follow:
	// always searched, and enforced by the harness (Plan's compliance table)
	Standards []string `json:"standards"`
	Body      string   `json:"body"` // the instructions
	Text      string   `json:"text"` // the whole file
	Hash      string   `json:"hash"` // of the file, to tell edits apart in the record
	Source    string   `json:"source"`
	// Leads and Supports: the steps it leads and reviews (from the
	// harness's rules, not the file)
	Leads    []string `json:"leads"`
	Supports []string `json:"supports"`
	// TrackLeads: the existing-project tracks' steps it leads (set by the
	// app; those steps go by command, not the harness's rules)
	TrackLeads []TrackStepLead `json:"trackLeads,omitempty"`
	Builtin    bool            `json:"builtin"` // a built-in persona exists with this id
	// Warnings: what may be wrong with it (LintPersona, and its knowledge
	// bases), set by the app when it lists the personas
	Warnings []string `json:"warnings,omitempty"`
}

// TrackStepLead is a track step a persona leads: its command, its titles
// and the tracks that have it (Discover is in four).
type TrackStepLead struct {
	Cmd    string   `json:"cmd"`
	Title  string   `json:"title"`
	Tracks []string `json:"tracks"`
}

// Persona sources.
const (
	BuiltIn = "built-in"
	Project = "project"
)

// Ref is how the record names a persona: id@version and its hash.
func (p Persona) Ref() string { return fmt.Sprintf("%s@%d", p.ID, p.Version) }

// PersonaDir is a project's personas folder.
func PersonaDir(root string) string { return apphome.ProjectDir(root, "personas") }

var idRE = regexp.MustCompile(`^[a-z][a-z0-9-]{1,40}$`)

// ParsePersona reads a persona file. Unknown settings are errors, so a
// setting the app does not apply is never silently ignored.
func ParsePersona(text string) (Persona, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	p := Persona{Text: text, Knowledge: []string{}, Standards: []string{}}
	h := sha256.Sum256([]byte(text))
	p.Hash = hex.EncodeToString(h[:4])
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return p, errors.New("a persona starts with its settings between --- lines (id, name, version)")
	}
	fm, body, ok := strings.Cut(rest, "\n---")
	if !ok {
		return p, errors.New("the settings have no closing --- line")
	}
	p.Body = strings.TrimSpace(strings.TrimPrefix(body, "\n"))
	for n, ln := range strings.Split(fm, "\n") {
		if i := strings.Index(ln, " #"); i >= 0 {
			ln = ln[:i]
		}
		if strings.HasPrefix(strings.TrimSpace(ln), "#") || strings.TrimSpace(ln) == "" {
			continue
		}
		k, v, ok := strings.Cut(ln, ":")
		if !ok {
			return p, fmt.Errorf("settings line %d is not \"name: value\"", n+1)
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		switch k {
		case "id":
			p.ID = CurrentID(v)
		case "name":
			p.Name = v
		case "version":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return p, errors.New("version is a whole number, 1 or more")
			}
			p.Version = n
		case "knowledge":
			p.Knowledge = list(v)
		case "standards":
			p.Standards = list(v)
		default:
			return p, fmt.Errorf("unknown setting %q: a persona has id, name, version, knowledge and standards", k)
		}
	}
	switch {
	case !idRE.MatchString(p.ID):
		return p, errors.New("id is lowercase letters, digits and dashes, e.g. architect")
	case p.Name == "":
		return p, errors.New("give the persona a name")
	case p.Version == 0:
		return p, errors.New("give the persona a version (1 to start)")
	case p.Body == "":
		return p, errors.New("write the persona's instructions under the settings")
	}
	return p, nil
}

// list reads "[a, b]" (or "a, b").
func list(v string) []string {
	v = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(v), "["), "]")
	out := []string{}
	for _, s := range strings.Split(v, ",") {
		if s = strings.Trim(strings.TrimSpace(s), `"'`); s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func builtins() map[string]Persona {
	out := map[string]Persona{}
	ents, _ := builtinFS.ReadDir("personas")
	for _, e := range ents {
		b, _ := builtinFS.ReadFile("personas/" + e.Name())
		p, err := ParsePersona(string(b))
		if err != nil {
			panic("built-in persona " + e.Name() + ": " + err.Error())
		}
		p.Source, p.Builtin = BuiltIn, true
		out[p.ID] = p
	}
	return out
}

// LoadPersonas lists the personas: the built-ins, replaced by the
// project's own of the same id, and the project's others. A project file
// that does not parse is an error naming it.
func LoadPersonas(root string) ([]Persona, error) {
	all := builtins()
	ents, err := os.ReadDir(PersonaDir(root))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var errs []string
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(PersonaDir(root), e.Name()))
		if err != nil {
			return nil, err
		}
		name := strings.TrimSuffix(e.Name(), ".md")
		if n := CurrentID(name); n != name {
			if _, err := os.Stat(filepath.Join(PersonaDir(root), n+".md")); err == nil {
				continue // saved again under its new id
			}
		}
		p, err := ParsePersona(string(b))
		if err == nil && p.ID != CurrentID(name) {
			err = fmt.Errorf("its id is %s: name the file %s.md", p.ID, p.ID)
		}
		if err != nil {
			errs = append(errs, apphome.ProjectDirName+"/personas/"+e.Name()+": "+err.Error())
			continue
		}
		_, p.Builtin = all[p.ID]
		p.Source = Project
		all[p.ID] = p
	}
	out := make([]Persona, 0, len(all))
	for _, p := range all {
		p.Leads, p.Supports = []string{}, []string{}
		for _, r := range Rules {
			if r.Lead == p.ID {
				p.Leads = append(p.Leads, r.Step)
			}
			if slices.Contains(r.Support, p.ID) {
				p.Supports = append(p.Supports, r.Step)
			}
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return roleOrder(out[i].ID) < roleOrder(out[j].ID) })
	if len(errs) > 0 {
		return out, errors.New(strings.Join(errs, "; "))
	}
	return out, nil
}

func roleOrder(id string) string {
	for i, r := range Roles {
		if r.ID == id {
			return fmt.Sprintf("%02d", i)
		}
	}
	return "99" + id
}

// PersonaOf is a step's lead persona (ok false when there is none: the
// step runs without one).
func PersonaOf(root, step string) (Persona, bool, error) {
	r, _ := Rule(step)
	if r.Lead == "" {
		return Persona{}, false, nil
	}
	ps, err := LoadPersonas(root)
	for _, p := range ps {
		if p.ID == r.Lead {
			return p, true, err
		}
	}
	return Persona{}, false, err
}

// SavePersona writes a project's persona file. The version must not go
// down; an edit that keeps the version of a built-in is refused, so the
// record can tell them apart.
func SavePersona(root, text string) (Persona, error) {
	p, err := ParsePersona(text)
	if err != nil {
		return p, err
	}
	if b, ok := builtins()[p.ID]; ok && p.Version <= b.Version && p.Hash != b.Hash {
		return p, fmt.Errorf("raise the version above the built-in's %d when you change it, so the record shows which wording was used", b.Version)
	}
	path := filepath.Join(PersonaDir(root), p.ID+".md")
	if old, err := os.ReadFile(path); err == nil {
		if o, err := ParsePersona(string(old)); err == nil && o.Hash != p.Hash && p.Version <= o.Version {
			return p, fmt.Errorf("raise the version above %d when you change it, so the record shows which wording was used", o.Version)
		}
	}
	if err := os.MkdirAll(PersonaDir(root), 0o755); err != nil {
		return p, err
	}
	if err := fsutil.WriteFileAtomic(path, []byte(p.Text), 0o644); err != nil {
		return p, err
	}
	for _, o := range oldIDs(p.ID) { // the file under its old id is replaced
		_ = os.Remove(filepath.Join(PersonaDir(root), o+".md"))
	}
	return p, nil
}

// ResetPersona removes a project's own file of a built-in persona.
func ResetPersona(root, id string) error {
	if _, ok := builtins()[id]; !ok {
		return fmt.Errorf("%s is not a built-in persona", id)
	}
	for _, o := range oldIDs(id) {
		_ = os.Remove(filepath.Join(PersonaDir(root), o+".md"))
	}
	err := os.Remove(filepath.Join(PersonaDir(root), id+".md"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Persona list settings that name knowledge bases.
const (
	KnowledgeKey = "knowledge"
	StandardsKey = "standards"
)

// WithKnowledge is a persona's file with one of its knowledge-base lists
// (knowledge or standards) set to ids, and its version raised by one, so
// the record tells the wordings apart. A comment on the line is kept.
func WithKnowledge(p Persona, key string, ids []string) (string, error) {
	if key != KnowledgeKey && key != StandardsKey {
		return "", fmt.Errorf("%q is not a knowledge-base setting: use knowledge or standards", key)
	}
	fm, body, ok := strings.Cut(strings.TrimPrefix(p.Text, "---\n"), "\n---")
	if !ok {
		return "", errors.New("the persona has no settings")
	}
	val := "[" + strings.Join(ids, ", ") + "]"
	lines := strings.Split(fm, "\n")
	set := false
	for i, ln := range lines {
		k, _, _ := strings.Cut(ln, ":")
		switch strings.TrimSpace(k) {
		case "version":
			lines[i] = fmt.Sprintf("version: %d", p.Version+1)
		case key:
			comment := ""
			if j := strings.Index(ln, " #"); j >= 0 {
				comment = "  " + strings.TrimSpace(ln[j:])
			}
			lines[i], set = key+": "+val+comment, true
		}
	}
	if !set {
		lines = append(lines, key+": "+val)
	}
	return "---\n" + strings.Join(lines, "\n") + "\n---" + body, nil
}
