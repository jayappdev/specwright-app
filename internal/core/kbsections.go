package core

// A knowledge base's condensed copy, section by section (Knowledge › View
// › Condensed copy): you read each section, edit it, remove it, or have
// the AI write it again from the original. A change rewrites the page's
// own index ("On this page"), the knowledge base's contents and its
// search index, so what the AI reads and what lists it never disagree.
//
//   - A section is a "##" topic with its "###" parts (the knowledge
//     skill's format); a page without "##" headings is cut at its first
//     heading level instead. What comes before the first section (the
//     title, the page's own marker) is kept as it is.
//   - The section's classification (kind, type, summary, keywords) lives
//     in a marker comment under its heading. You edit it as fields, never
//     as the comment: the body you see and edit has no markers, and its
//     subsections keep theirs.
//   - Every change names the section by its place and a stamp of its text,
//     so an edit made on a page that changed meanwhile is refused instead
//     of landing on the wrong section.
//   - The AI's redo is a proposal: nothing is saved until you use it.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/textutil"
)

// KBSection is one section of a condensed page.
type KBSection struct {
	Doc   string `json:"doc"`            // the condensed page it is in (a long document's part)
	Part  string `json:"part,omitempty"` // that part's heading, for a long document
	Index int    `json:"index"`          // its place in the page, from 0
	Level int    `json:"level"`          // its heading level (2 for "##")
	Title string `json:"title"`
	// Anchor: its link target in the page
	Anchor   string   `json:"anchor"`
	Kind     string   `json:"kind"`
	Type     string   `json:"type"`
	Summary  string   `json:"summary,omitempty"`
	Keywords []string `json:"keywords,omitempty"`
	// Guessed: it has no marker; its kind and type are the app's guess
	Guessed bool `json:"guessed,omitempty"`
	// Body: its text under the heading, without markers
	Body  string `json:"body"`
	Stamp string `json:"stamp"` // its text as it is now, to refuse a stale change
}

// KBSectionEdit is a section as you save it. Index and Stamp name the
// section changed; Index -1 adds a new section to Doc, at At (its place,
// from 0) or, without At, at the end.
type KBSectionEdit struct {
	KB       string   `json:"kb"`
	Doc      string   `json:"doc"`
	Index    int      `json:"index"`
	At       *int     `json:"at,omitempty"`
	Stamp    string   `json:"stamp"`
	Title    string   `json:"title"`
	Kind     string   `json:"kind"`
	Type     string   `json:"type"`
	Summary  string   `json:"summary"`
	Keywords []string `json:"keywords"`
	Body     string   `json:"body"`
}

// KBSectionRedo is the AI's new version of a section, not saved yet.
type KBSectionRedo struct {
	Section KBSection `json:"section"`
	// Lost: numbers, IDs, names and links of the section as it was that
	// the new version no longer has
	Lost []string `json:"lost,omitempty"`
	Run  string   `json:"run,omitempty"` // the Ask AI run that wrote it
	// Draft: the new version as the AI wrote it, to improve it further
	// (RedoKBSection's draft)
	Draft string `json:"draft,omitempty"`
}

var kbSectionMu sync.Mutex // one change to a condensed page at a time

var (
	reSecHeading = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
	reMarkerLine = regexp.MustCompile(`^\s*<!--\s*kb:.*-->\s*$`)
)

// splitPage cuts a page (its own index already removed) into what comes
// before its sections and the sections, each with its heading line. The
// section level is the highest heading level below the title.
func splitPage(md string) (head string, secs []string, level int) {
	lines := strings.Split(md, "\n")
	level = 7
	inFence := false
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
		}
		if m := reSecHeading.FindStringSubmatch(l); m != nil && !inFence && len(m[1]) > 1 {
			level = min(level, len(m[1]))
		}
	}
	if level == 7 {
		return strings.TrimRight(md, "\n"), nil, 0
	}
	var cur []string
	var heads []string
	started := false
	inFence = false
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
		}
		if m := reSecHeading.FindStringSubmatch(l); m != nil && !inFence && len(m[1]) > 1 && len(m[1]) <= level {
			if started {
				secs = append(secs, strings.TrimRight(strings.Join(cur, "\n"), "\n"))
			} else {
				heads = cur
			}
			cur, started = nil, true
		}
		cur = append(cur, l)
	}
	if started {
		secs = append(secs, strings.TrimRight(strings.Join(cur, "\n"), "\n"))
	} else {
		heads = cur
	}
	return strings.TrimRight(strings.Join(heads, "\n"), "\n"), secs, level
}

func sectionStamp(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:6])
}

// parseSection reads a section's heading, its own marker and its body
// (the subsections' markers taken out, kept by their heading's title)
func parseSection(doc, sec string, level int) (KBSection, map[string]string) {
	lines := strings.Split(sec, "\n")
	out := KBSection{Level: level, Stamp: sectionStamp(sec)}
	if m := reSecHeading.FindStringSubmatch(lines[0]); m != nil {
		out.Title = m[2]
		out.Level = len(m[1])
	}
	out.Anchor = kbskill.Anchor(out.Title)
	subs := map[string]string{}
	var body []string
	// a marker belongs to the heading right above it (blank lines aside)
	own, seenText, prevHead, inFence := false, false, "", false
	for _, l := range lines[1:] {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") {
			inFence = !inFence
		}
		if !inFence && reMarkerLine.MatchString(l) {
			if !own && !seenText {
				own = true
				if c, ok := kbskill.ParseMarker(l); ok {
					out.Kind, out.Type, out.Summary, out.Keywords = c.Kind, c.Type, c.Summary, c.Keywords
				}
				continue
			}
			if prevHead != "" {
				subs[prevHead] = t
				continue
			}
		}
		if m := reSecHeading.FindStringSubmatch(l); m != nil && !inFence {
			prevHead, seenText = m[2], true
		} else if t != "" {
			prevHead, seenText = "", true
		}
		body = append(body, l)
	}
	if out.Kind == "" { // no marker: the guess the index shows
		if hs := kbskill.Outline(doc, sec); len(hs) > 0 {
			out.Kind, out.Type, out.Summary, out.Keywords = hs[0].Class.Kind, hs[0].Class.Type, hs[0].Class.Summary, hs[0].Class.Keywords
		}
		out.Guessed = true
	}
	out.Body = strings.Trim(strings.Join(body, "\n"), "\n")
	return out, subs
}

// composeSection writes a section back: heading, marker, body, each
// subsection's marker put back under its heading
func composeSection(e KBSectionEdit, level int, subs map[string]string) string {
	c := kbskill.Class{Kind: e.Kind, Type: e.Type, Summary: strings.TrimSpace(e.Summary), Keywords: e.Keywords}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", strings.Repeat("#", level), strings.TrimSpace(e.Title))
	b.WriteString(kbskill.Marker(c) + "\n")
	lines := strings.Split(strings.Trim(e.Body, "\n"), "\n")
	inFence := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
		}
		if i == 0 && strings.TrimSpace(l) != "" {
			b.WriteString("\n")
		}
		b.WriteString(l + "\n")
		if m := reSecHeading.FindStringSubmatch(l); m != nil && !inFence {
			if mk, ok := subs[m[2]]; ok && (i+1 >= len(lines) || !reMarkerLine.MatchString(lines[i+1])) {
				b.WriteString(mk + "\n")
			}
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// validEdit checks a section as you save it
func validEdit(e *KBSectionEdit) error {
	e.Title = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(e.Title), "#"))
	if e.Title == "" {
		return errors.New("give the section a title")
	}
	if strings.Contains(e.Title, "\n") {
		return errors.New("a title is one line")
	}
	if !kbskill.ValidKind(e.Kind) {
		return errors.New("choose whether the section is business or technical")
	}
	if !kbskill.ValidType(e.Kind, e.Type) {
		return fmt.Errorf("%q is not a type of %s knowledge", e.Type, e.Kind)
	}
	var kw []string
	for _, k := range e.Keywords {
		kw = append(kw, kbskill.SplitList(k)...)
	}
	e.Keywords = kw
	return nil
}

// condensedFor finds a condensed page of a knowledge base, refusing while
// it is being condensed (the job writes the same files)
func (h *Hub) condensedFor(id, doc string) (string, CondenseState, int, error) {
	root, err := h.need()
	if err != nil {
		return "", CondenseState{}, -1, err
	}
	condenseMu.Lock()
	running := condenseJobs[root+"\x00"+id] != nil
	condenseMu.Unlock()
	if running {
		return "", CondenseState{}, -1, errors.New("the knowledge base is being condensed: change its sections once that is done")
	}
	st := loadCondensed(root, id)
	for i, d := range st.Docs {
		if d.Name == doc {
			if d.File == "" {
				return "", st, -1, fmt.Errorf("%s has no condensed copy", doc)
			}
			return root, st, i, nil
		}
	}
	return "", st, -1, fmt.Errorf("%s is not condensed yet", doc)
}

// pageSections reads one condensed page's sections
func pageSections(root string, d CondensedDoc) (head string, secs []string, level int, err error) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(d.File)))
	if err != nil {
		return "", nil, 0, err
	}
	head, secs, level = splitPage(kbskill.StripIndex(strings.ReplaceAll(string(b), "\r\n", "\n")))
	return head, secs, level, nil
}

// KBSections lists a document's sections in its condensed copy: a long
// document's parts one after the other.
func (h *Hub) KBSections(id, name string) ([]KBSection, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	var out []KBSection
	found := false
	for _, d := range loadCondensed(root, id).Docs {
		if (d.Name != name && d.Doc != name) || d.File == "" {
			continue
		}
		found = true
		_, secs, level, err := pageSections(root, d)
		if err != nil {
			return nil, err
		}
		_, part, _ := strings.Cut(d.Title, " › ")
		for i, s := range secs {
			k, _ := parseSection(d.Name, s, level)
			k.Doc, k.Index = d.Name, i
			if d.Doc != "" {
				k.Part = part
			}
			out = append(out, k)
		}
	}
	if !found {
		return nil, fmt.Errorf("%s is not condensed yet", name)
	}
	return out, nil
}

// SaveKBSection saves a section you edited (or adds one, with Index -1)
// and returns the document's sections as they are now.
func (h *Hub) SaveKBSection(e KBSectionEdit) ([]KBSection, error) {
	if err := validEdit(&e); err != nil {
		return nil, err
	}
	return h.changeSection(e.KB, e.Doc, e.Index, e.Stamp, func(secs []string, level int) ([]string, error) {
		if e.Index == -1 {
			at := len(secs)
			if e.At != nil && *e.At >= 0 && *e.At < len(secs) {
				at = *e.At
			}
			return slices.Insert(secs, at, composeSection(e, max(level, 2), nil)), nil
		}
		_, subs := parseSection(e.Doc, secs[e.Index], level)
		secs[e.Index] = composeSection(e, level, subs)
		return secs, nil
	})
}

// RemoveKBSection takes a section out of its page; the page's index and
// the contents lose it too.
func (h *Hub) RemoveKBSection(id, doc string, index int, stamp string) ([]KBSection, error) {
	if index < 0 {
		return nil, errors.New("choose the section to remove")
	}
	return h.changeSection(id, doc, index, stamp, func(secs []string, _ int) ([]string, error) {
		return append(secs[:index], secs[index+1:]...), nil
	})
}

// MoveKBSection moves a section to another place (to, from 0) in its
// page; the page's index and the contents follow its new order.
func (h *Hub) MoveKBSection(id, doc string, index int, stamp string, to int) ([]KBSection, error) {
	if index < 0 {
		return nil, errors.New("choose the section to move")
	}
	return h.changeSection(id, doc, index, stamp, func(secs []string, _ int) ([]string, error) {
		if to < 0 || to >= len(secs) {
			return nil, errors.New("it cannot move further: it is already first or last in its page")
		}
		s := secs[index]
		secs = slices.Delete(secs, index, index+1)
		return slices.Insert(secs, to, s), nil
	})
}

func (h *Hub) changeSection(id, doc string, index int, stamp string, change func([]string, int) ([]string, error)) ([]KBSection, error) {
	kbSectionMu.Lock()
	defer kbSectionMu.Unlock()
	root, st, i, err := h.condensedFor(id, doc)
	if err != nil {
		return nil, err
	}
	d := st.Docs[i]
	head, secs, level, err := pageSections(root, d)
	if err != nil {
		return nil, err
	}
	if index != -1 {
		if index < 0 || index >= len(secs) || sectionStamp(secs[index]) != stamp {
			return nil, errors.New("this section changed since you opened it: open it again")
		}
	}
	if secs, err = change(secs, level); err != nil {
		return nil, err
	}
	parts := append([]string{head}, secs...)
	if err := h.rewriteCondensed(root, &st, i, strings.Join(parts, "\n\n")); err != nil {
		return nil, err
	}
	return h.KBSections(id, textutil.FirstNonEmpty(d.Doc, d.Name))
}

// rewriteCondensed writes a condensed page you changed: unmarked headings
// get a marker (guessed), the page its own index again, then the
// knowledge base's state, contents and search index.
// The page as it was is kept first (kbversions.go).
func (h *Hub) rewriteCondensed(root string, st *CondenseState, i int, md string) error {
	keepVersion(root, st.KB, st.Docs[i], "edit")
	return h.writeCondensed(root, st, i, md)
}

// writeCondensed writes a condensed page and what follows from it, without
// keeping a version
func (h *Hub) writeCondensed(root string, st *CondenseState, i int, md string) error {
	d := &st.Docs[i]
	page := kbskill.Normalize(d.Name, md)
	if !strings.HasPrefix(strings.TrimSpace(page), "# ") {
		title := d.Title
		if _, part, ok := strings.Cut(d.Title, " › "); ok {
			title = part
		}
		page = "# " + title + "\n\n" + page
	}
	n := kbskill.Counts(kbskill.Outline(d.Name, page))
	props := []kbskill.Prop{
		{Name: "Condensed from", Value: textutil.FirstNonEmpty(d.Doc, d.Name)},
		{Name: "Holds", Value: kbskill.KindsLabel(n)},
		{Name: "Sections", Value: fmt.Sprintf("%d business, %d technical", n[kbskill.Business], n[kbskill.Technical])},
	}
	page = strings.TrimSpace(kbskill.WithIndex(d.Name, page, props))
	if err := fsutil.WriteFileAtomic(filepath.Join(root, filepath.FromSlash(d.File)), []byte(page+"\n"), 0o644); err != nil {
		return err
	}
	d.Size, d.Edited = len(page), time.Now()
	// what the original has that the page no longer does: shown for review
	if srcs, _, err := h.condenseSources(st.KB); err == nil {
		for _, s := range srcs {
			if s.name == d.Name {
				d.Missing = showMissing(condenseMissing(s.text, page))
			}
		}
	}
	if err := saveCondensed(root, *st); err != nil {
		return err
	}
	return h.indexCondensed(root, st.KB, st.Docs, st.Summary)
}

// sectionRedoPrompt: one section written again from the original
const sectionRedoPrompt = `Write one section of a knowledge base page again, from the original document it was condensed from.

%s

Rules:
- Follow the knowledge skill above. Keep the section's topic: %q. Write it as one "%s" section, with its marker on the line right after its heading, and "%s" for its parts.
- Take its facts from the original document: keep every number, amount, percentage, date, limit, name, ID, code, command, SQL, path and URL it has on this topic, written exactly as there. Add nothing that is not in the original.
- Leave out what other sections of the page already cover: %s.
- Reply with the section's Markdown only, its heading first: no preamble, no notes about what you did.%s

%s
<<<
%s
>>>

THE ORIGINAL DOCUMENT: %s
<<<
%s
>>>`

// redoOriginalMax: characters of the original shown to the AI
const redoOriginalMax = 60000

// RedoKBSection has the AI write a section again from the original, with
// your note on what to change; with draft (an earlier KBSectionRedo's),
// it improves that new version instead of starting again. Nothing is
// saved: you use it or not.
func (h *Hub) RedoKBSection(id, doc string, index int, stamp, note, draft string) (KBSectionRedo, error) {
	root, st, i, err := h.condensedFor(id, doc)
	if err != nil {
		return KBSectionRedo{}, err
	}
	d := st.Docs[i]
	_, secs, level, err := pageSections(root, d)
	if err != nil {
		return KBSectionRedo{}, err
	}
	if index < 0 || index >= len(secs) || sectionStamp(secs[index]) != stamp {
		return KBSectionRedo{}, errors.New("this section changed since you opened it: open it again")
	}
	cur, _ := parseSection(d.Name, secs[index], level)
	var orig string
	srcs, _, err := h.condenseSources(id)
	if err != nil {
		return KBSectionRedo{}, err
	}
	for _, s := range srcs {
		if s.name == d.Name {
			orig = s.text
		}
	}
	if strings.TrimSpace(orig) == "" {
		return KBSectionRedo{}, errors.New("the original is no longer in the knowledge base: index it again first")
	}
	if len(orig) > redoOriginalMax {
		orig = orig[:redoOriginalMax] + "\n…"
	}
	var others []string
	for j, s := range secs {
		if j != index {
			o, _ := parseSection(d.Name, s, level)
			others = append(others, fmt.Sprintf("%q", o.Title))
		}
	}
	if len(others) == 0 {
		others = []string{"nothing (it is the page's only section)"}
	}
	extra := ""
	if n := strings.TrimSpace(note); n != "" {
		extra = "\n- What the person wants changed: " + n
	}
	mark := strings.Repeat("#", level)
	base, label := kbskill.StripMarkers(secs[index]), "THE SECTION AS IT IS NOW:"
	if strings.TrimSpace(draft) != "" {
		base, label = kbskill.StripMarkers(draft), "THE NEW VERSION YOU WROTE BEFORE (improve it as the person asks; keep what they did not ask to change):"
	}
	prompt := fmt.Sprintf(sectionRedoPrompt, kbskill.Prompt(), cur.Title, mark, mark+"#", strings.Join(others, ", "), extra,
		label, base, textutil.FirstNonEmpty(d.Doc, d.Name), orig)
	kb := id
	for _, k := range h.loadKBs(root) {
		if k.ID == id {
			kb = k.Name
		}
	}
	ask := fmt.Sprintf("Write the section “%s” of %s again", cur.Title, textutil.FirstNonEmpty(d.Doc, d.Name))
	if extra != "" {
		ask += ": " + textutil.ClipLine(strings.TrimSpace(note), 120)
	}
	out, run, _, err := condenseCall(h, h.ctx, prompt, sideCall{Title: "Redo a section of " + kb, Ask: ask,
		Model: h.cheapModel(""), Ledger: ledgerKnowledge, LedgerStep: kb, Job: "Redo a section of " + kb})
	if err != nil {
		return KBSectionRedo{}, err
	}
	md := cleanCondensed(out)
	_, got, _ := splitPage(md)
	if len(got) == 0 {
		return KBSectionRedo{}, errors.New("the AI gave back no section: try again, or edit it yourself")
	}
	// one section is asked for: more is folded under the first's heading
	text := strings.Join(got, "\n\n")
	sec, _ := parseSection(d.Name, text, level)
	if len(got) > 1 {
		first, _ := parseSection(d.Name, got[0], level)
		rest := strings.Join(got[1:], "\n\n")
		sec = first
		sec.Body = strings.Trim(first.Body+"\n\n"+kbskill.StripMarkers(headingsDown(rest)), "\n")
	}
	sec.Doc, sec.Index, sec.Level, sec.Stamp, sec.Part = d.Name, index, level, stamp, cur.Part
	if sec.Kind == "" || sec.Guessed {
		sec.Kind, sec.Type, sec.Guessed = cur.Kind, cur.Type, false
	}
	return KBSectionRedo{Section: sec, Lost: showMissing(condenseMissing(secs[index], sec.Body+" "+sec.Title)), Run: run, Draft: text}, nil
}

// headingsDown: headings one level down (a second section the AI wrote becomes
// a part of the first)
func headingsDown(md string) string {
	lines := strings.Split(md, "\n")
	inFence := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
		}
		if !inFence && reSecHeading.MatchString(l) && !strings.HasPrefix(l, "######") {
			lines[i] = "#" + l
		}
	}
	return strings.Join(lines, "\n")
}
