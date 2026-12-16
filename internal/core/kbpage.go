package core

// A condensed page as one text (Knowledge › View › Condensed copy › Edit
// the whole page), and the AI's proposal for its sections ("Redo the
// sections with AI"). Both change how the page is cut into sections:
// split one, merge two, move or rename them, in one go.
//
//   - You edit the page without its markers: they are internal. Each "##"
//     heading keeps its section's classification by its title, so a
//     section you move or whose text you change keeps its kind and type;
//     a new or renamed one gets the app's guess, which you correct on its
//     card.
//   - The AI's proposal comes with its own markers (From): using it, or
//     editing it first, keeps the AI's classification of its sections.
//   - Saving goes through rewriteCondensed, as a section's edit does: the
//     page's index, the contents and search follow, and the page counts
//     as edited, so condensing again keeps it.

import (
	"errors"
	"fmt"
	"strings"

	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/textutil"
)

// KBPage is a condensed page as you edit it whole.
type KBPage struct {
	Doc   string `json:"doc"`
	Part  string `json:"part,omitempty"` // a long document's part
	Text  string `json:"text"`           // Markdown, without its index and markers
	Stamp string `json:"stamp"`          // the page as it is now, to refuse a stale save
}

// KBPageSave is a page as you save it whole.
type KBPageSave struct {
	KB    string `json:"kb"`
	Doc   string `json:"doc"`
	Stamp string `json:"stamp"`
	Text  string `json:"text"`
	// From: the AI's proposal (KBResection.From), whose sections'
	// classifications come before the page's own
	From string `json:"from,omitempty"`
}

// KBResection is the AI's new cut of a page into sections, not saved yet.
type KBResection struct {
	Doc      string      `json:"doc"`
	Text     string      `json:"text"`  // as you would edit it (no markers)
	From     string      `json:"from"`  // the same with its markers: pass it back to save
	Stamp    string      `json:"stamp"` // the page it was made from
	Sections []KBSection `json:"sections"`
	// Lost: numbers, IDs, names and links of the page as it was that the
	// proposal no longer has
	Lost []string `json:"lost,omitempty"`
	Run  string   `json:"run,omitempty"`
}

// readPage reads a condensed page whole (its own index taken out)
func readPage(root string, d CondensedDoc) (string, error) {
	head, secs, _, err := pageSections(root, d)
	if err != nil {
		return "", err
	}
	return strings.Join(append([]string{head}, secs...), "\n\n"), nil
}

// KBPage gives a condensed page to edit whole.
func (h *Hub) KBPage(id, doc string) (KBPage, error) {
	root, st, i, err := h.condensedFor(id, doc)
	if err != nil {
		return KBPage{}, err
	}
	d := st.Docs[i]
	md, err := readPage(root, d)
	if err != nil {
		return KBPage{}, err
	}
	p := KBPage{Doc: d.Name, Text: strings.TrimSpace(kbskill.StripMarkers(md)), Stamp: sectionStamp(md)}
	if d.Doc != "" {
		_, p.Part, _ = strings.Cut(d.Title, " › ")
	}
	return p, nil
}

// SaveKBPage saves a condensed page you edited whole and returns the
// document's sections as they are now.
func (h *Hub) SaveKBPage(p KBPageSave) ([]KBSection, error) {
	if strings.TrimSpace(p.Text) == "" {
		return nil, errors.New("the page is empty: remove its sections one by one instead, or condense it again")
	}
	kbSectionMu.Lock()
	defer kbSectionMu.Unlock()
	root, st, i, err := h.condensedFor(p.KB, p.Doc)
	if err != nil {
		return nil, err
	}
	d := st.Docs[i]
	md, err := readPage(root, d)
	if err != nil {
		return nil, err
	}
	if sectionStamp(md) != p.Stamp {
		return nil, errors.New("the page changed since you opened it: open it again")
	}
	marks := markersByHeading(md)
	for k, v := range markersByHeading(p.From) { // the proposal's come first
		marks[k] = v
	}
	text := putMarkers(strings.ReplaceAll(p.Text, "\r\n", "\n"), marks)
	if _, secs, _ := splitPage(text); len(secs) == 0 {
		return nil, errors.New("the page needs at least one section: start each with a ## heading")
	}
	if err := h.rewriteCondensed(root, &st, i, text); err != nil {
		return nil, err
	}
	return h.KBSections(p.KB, textutil.FirstNonEmpty(d.Doc, d.Name))
}

// headingKey: a heading's title as markers are matched by it
func headingKey(t string) string { return strings.ToLower(strings.Join(strings.Fields(t), " ")) }

// markersByHeading: each heading's marker (the comment right under it),
// by its title
func markersByHeading(md string) map[string]string {
	out := map[string]string{}
	head, inFence := "", false
	for _, l := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") {
			inFence, head = !inFence, ""
			continue
		}
		if inFence {
			continue
		}
		if m := reSecHeading.FindStringSubmatch(l); m != nil {
			head = headingKey(m[2])
			continue
		}
		if t == "" {
			continue
		}
		if head != "" && reMarkerLine.MatchString(l) {
			if _, seen := out[head]; !seen {
				out[head] = t
			}
		}
		head = ""
	}
	return out
}

// putMarkers puts a marker under each heading that has none and whose
// title has one in marks
func putMarkers(md string, marks map[string]string) string {
	lines := strings.Split(md, "\n")
	var out []string
	inFence := false
	for i, l := range lines {
		out = append(out, l)
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
			continue
		}
		m := reSecHeading.FindStringSubmatch(l)
		if m == nil || inFence || len(m[1]) < 2 {
			continue
		}
		mk, ok := marks[headingKey(m[2])]
		if !ok {
			continue
		}
		next := ""
		for _, n := range lines[i+1:] {
			if strings.TrimSpace(n) != "" {
				next = n
				break
			}
		}
		if !reMarkerLine.MatchString(next) {
			out = append(out, mk)
		}
	}
	return strings.Join(out, "\n")
}

// resectionPrompt: a page cut into sections again
const resectionPrompt = `Reorganize one page of a knowledge base into better sections.

%s

Rules:
- Follow the knowledge skill above. Keep the page's "# " title line as it is. Each section is a "##" heading with its marker on the line right after it, and "###" for its parts.
- Choose the sections a reader would look for: one topic per section. Split a section that mixes topics, merge sections that repeat one, give each a title a reader would search for, and put them in the order a reader needs them.
- Keep every fact of the page: every number, amount, percentage, date, limit, name, ID, code, command, SQL, path and URL, written exactly as it is. Move text; do not drop it, and add nothing that is not on the page.
- Reply with the whole page's Markdown only, its title first: no preamble, no notes about what you did.%s

THE PAGE AS IT IS NOW:
<<<
%s
>>>`

// ResectionKBPage has the AI cut a condensed page into sections again,
// with your note on how. Nothing is saved: you use it (SaveKBPage with
// its From), edit it first, or leave it.
func (h *Hub) ResectionKBPage(id, doc, note string) (KBResection, error) {
	root, st, i, err := h.condensedFor(id, doc)
	if err != nil {
		return KBResection{}, err
	}
	d := st.Docs[i]
	md, err := readPage(root, d)
	if err != nil {
		return KBResection{}, err
	}
	extra := ""
	if n := strings.TrimSpace(note); n != "" {
		extra = "\n- How the person wants it organized: " + n
	}
	kb := id
	for _, k := range h.loadKBs(root) {
		if k.ID == id {
			kb = k.Name
		}
	}
	name := textutil.FirstNonEmpty(d.Title, d.Doc, d.Name)
	ask := "Redo the sections of " + name
	if extra != "" {
		ask += ": " + textutil.ClipLine(strings.TrimSpace(note), 120)
	}
	out, run, _, err := condenseCall(h, h.ctx, fmt.Sprintf(resectionPrompt, kbskill.Prompt(), extra, md), sideCall{
		Title: "Redo the sections of a page of " + kb, Ask: ask,
		Model: h.cheapModel(""), Ledger: ledgerKnowledge, LedgerStep: kb, Job: "Redo the sections of a page of " + kb})
	if err != nil {
		return KBResection{}, err
	}
	page := kbskill.Normalize(d.Name, kbskill.StripIndex(cleanCondensed(out)))
	head, secs, level := splitPage(page)
	if len(secs) == 0 {
		return KBResection{}, errors.New("the AI gave back no sections: try again, or edit the page yourself")
	}
	if !strings.HasPrefix(strings.TrimSpace(head), "# ") { // keep the page's title
		if oh, _, _ := splitPage(md); strings.TrimSpace(oh) != "" {
			page = strings.TrimSpace(oh) + "\n\n" + strings.Join(secs, "\n\n")
		}
	}
	r := KBResection{Doc: d.Name, From: page, Text: strings.TrimSpace(kbskill.StripMarkers(page)), Stamp: sectionStamp(md), Run: run,
		Lost: showMissing(condenseMissing(md, page))}
	for j, s := range secs {
		k, _ := parseSection(d.Name, s, level)
		k.Doc, k.Index = d.Name, j
		r.Sections = append(r.Sections, k)
	}
	return r, nil
}
