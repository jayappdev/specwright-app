package core

// Condensing writes knowledge entries (kbskill entrytypes.go): each
// document of a knowledge base becomes the entries its topics make, one
// topic each, in its type's template. They are checked like every entry the
// AI writes; what fails a blocking check, or leaves out the document's
// facts, goes back once with what to fix. Each entry is a condensed page of
// its own, grouped under its document the way a long document's parts
// already are (CondensedDoc.Doc).

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
)

// condenseEntriesRules: what a condensed document is written as
const condenseEntriesRules = `Rules:
- Write the document as knowledge entries, following the knowledge entries skill above exactly: plan its topics, choose each one's type, write each with its type's template.
- Keep every fact: each number, amount, percentage, date, limit, name, ID, code, command, SQL, path and URL, every condition and every exception, written exactly as in the document, in the entry it belongs to.
- Remove only repetition, filler and boilerplate (greetings, navigation, repeated notices). Add nothing that is not in the document.
- Each entry's source is the document's name: %s
- Today is %s.`

const condenseEntriesPrompt = `Rewrite one document of a knowledge base as knowledge entries, concise and precise, losing nothing.

%s

THE KNOWLEDGE ENTRIES SKILL

%s

` + "%s" + `
- Reply with the entries only, one after another: no preamble, no notes about what you did.

DOCUMENT: %s
<<<
%s
>>>`

const condenseEntriesBatchPrompt = `Rewrite each document of a knowledge base below as knowledge entries, concise and precise, losing nothing. Each document on its own: an entry never mixes two documents.

%s

THE KNOWLEDGE ENTRIES SKILL

%s

Rules:
- Write each document as knowledge entries, following the knowledge entries skill above exactly.
- Keep every fact, written exactly as in the document, in the entry it belongs to. Remove only repetition, filler and boilerplate. Add nothing that is not in the document.
- Each entry's source is its document's name, as given after "=== DOCUMENT <n>:".
- Today is %s.
- Reply with each document's entries after a line "=== DOCUMENT <its number>", in order, and nothing else: no preamble, no notes.

%s`

const condenseEntriesFix = `These knowledge entries were written from the document below, and the app's checks found problems. Write all of the document's entries again with the problems fixed. Keep everything else as it is.

%s
%s
THE ENTRIES AS THEY ARE NOW:
%s

THE DOCUMENT: %s
<<<
%s
>>>

Reply with all the entries only, one after another, each starting with its "---" metadata block.`

// entriesFor reads a reply's entries for a document, puts right what the
// app supplies and checks them.
func entriesFor(md, source string) ([]kbskill.Entry, []kbskill.Problem) {
	es, stray, err := kbskill.ParseEntries(md)
	if err != nil {
		return nil, []kbskill.Problem{{Check: "B1", Block: true, Text: err.Error()}}
	}
	o := kbskill.CheckOptions{Today: kbskill.Today(), Source: source, Known: map[string]bool{}}
	es = kbskill.Repair(es, o)
	return es, kbskill.Check(es, stray, o)
}

var reTempID = regexp.MustCompile(`^new-(\d+)$`)

// renumber moves a part's temporary ids past those of the parts before it
// (each part of a long document starts at new-1), its links with them.
func renumber(es []kbskill.Entry, from int) []kbskill.Entry {
	if from == 0 {
		return es
	}
	move := func(id string) string {
		if m := reTempID.FindStringSubmatch(id); m != nil {
			n, _ := strconv.Atoi(m[1])
			return "new-" + strconv.Itoa(n+from)
		}
		return id
	}
	for i := range es {
		es[i].Set("id", move(es[i].Fields["id"]))
		for _, k := range []string{"related", "depends_on", "supersedes", "broader", "narrower"} {
			if l := es[i].List(k); len(l) > 0 {
				for j := range l {
					l[j] = move(l[j])
				}
				es[i].SetList(k, l)
			}
		}
	}
	return es
}

// rawEntries writes entries back as one text (their metadata blocks and
// bodies), for a fix request or for the next step
func rawEntries(es []kbskill.Entry) string {
	var parts []string
	for _, e := range es {
		parts = append(parts, strings.TrimSpace(kbskill.Render(e)))
	}
	return strings.Join(parts, "\n\n")
}

// fixEntries asks once for entries that fail a blocking check, or that
// leave out the document's facts, to be written again; it keeps the new
// ones when they are better. It returns the entries as text, what they
// still leave out, and an error when they still do not follow their
// templates.
func (h *Hub) fixEntries(ctx context.Context, ai aiFunc, s condenseSource, es []kbskill.Entry, ps []kbskill.Problem, total *store.Usage) (string, []string, error) {
	md := rawEntries(es)
	missing := condenseMissing(s.text, md)
	if !kbskill.Blocking(ps) && len(missing) == 0 {
		return md, nil, nil
	}
	if ctx.Err() != nil {
		return "", nil, ctx.Err()
	}
	if ai.plan != nil {
		ai.plan(1) // one more request than planned
	}
	var fix, left string
	if kbskill.Blocking(ps) {
		fix = kbskill.FixMessage(es, ps) + "\n"
	}
	if len(missing) > 0 {
		left = "THE ENTRIES LEAVE OUT these items of the document, word for word: put each back, with what the document says about it, in the entry it belongs to (a new entry when none fits):\n- " + strings.Join(missing, "\n- ") + "\n"
	}
	text := s.text
	if len(text) > condenseChunk {
		text = aroundItems(text, missing, condensePutBackMax)
	}
	out, u, err := ai.call(fmt.Sprintf(condenseEntriesFix, fix, left, md, s.title, text), "Condense "+s.title+": fix its entries")
	total.Add(u)
	if err == nil && strings.TrimSpace(out) != "" {
		es2, ps2 := entriesFor(cleanCondensed(out), s.title)
		md2 := rawEntries(es2)
		blocks := func(ps []kbskill.Problem) int {
			n := 0
			for _, p := range ps {
				if p.Block {
					n++
				}
			}
			return n
		}
		if len(es2) > 0 && blocks(ps2) <= blocks(ps) && (blocks(ps2) < blocks(ps) || len(condenseMissing(s.text, md2)) < len(missing)) {
			ps, md = ps2, md2
		}
	}
	missing = condenseMissing(s.text, md)
	if kbskill.Blocking(ps) {
		for _, p := range ps {
			if p.Block {
				where := ""
				if p.Title != "" {
					where = p.Title + ": "
				}
				return md, missing, fmt.Errorf("its entries do not follow their templates (%s%s)", where, p.Text)
			}
		}
	}
	return md, missing, nil
}

// condenseDocEntries condenses one document (in parts when long) into
// entries.
func (h *Hub) condenseDocEntries(ctx context.Context, ai aiFunc, s condenseSource) (string, []string, store.Usage, error) {
	var total store.Usage
	var all []kbskill.Entry
	var ps []kbskill.Problem
	chunks := splitChunks(s.text, condenseChunk)
	for i, chunk := range chunks {
		if ctx.Err() != nil {
			return "", nil, total, ctx.Err()
		}
		ask, title := "Condense "+s.title, s.title
		if len(chunks) > 1 {
			ask = fmt.Sprintf("Condense %s, part %d of %d", s.title, i+1, len(chunks))
			title = fmt.Sprintf("%s (part %d of %d)", s.title, i+1, len(chunks))
		}
		rules := fmt.Sprintf(condenseEntriesRules, s.title, kbskill.Today())
		md, u, err := ai.call(fmt.Sprintf(condenseEntriesPrompt, kbskill.Prompt(), kbskill.EntriesGuide(), rules, title, chunk), ask)
		total.Add(u)
		if err != nil {
			return "", nil, total, err
		}
		es, _ := entriesFor(cleanCondensed(md), s.title)
		all = append(all, renumber(es, len(all))...)
	}
	if len(all) == 0 {
		return "", nil, total, errors.New("the AI gave no entries back")
	}
	ps = kbskill.Check(all, "", kbskill.CheckOptions{Known: map[string]bool{}})
	md, missing, err := h.fixEntries(ctx, ai, s, all, ps, &total)
	return md, showMissing(missing), total, err
}

// condenseBatchEntries condenses several short documents in one request,
// each into its own entries; a document the reply lacks is condensed on
// its own.
func (h *Hub) condenseBatchEntries(ctx context.Context, ai aiFunc, un condenseUnit, save func(condenseSource, string, []string, store.Usage, error)) {
	var b strings.Builder
	titles := make([]string, len(un))
	for i, s := range un {
		fmt.Fprintf(&b, "=== DOCUMENT %d: %s\n<<<\n%s\n>>>\n\n", i+1, s.title, s.text)
		titles[i] = s.title
	}
	out, u, err := ai.call(fmt.Sprintf(condenseEntriesBatchPrompt, kbskill.Prompt(), kbskill.EntriesGuide(), kbskill.Today(), b.String()),
		fmt.Sprintf("Condense %d documents: %s", len(un), strings.Join(titles, ", ")))
	parts := map[int]string{}
	if err == nil {
		parts = splitBatch(out)
	}
	for i, s := range un {
		if ctx.Err() != nil {
			return
		}
		es, ps := entriesFor(cleanCondensed(parts[i+1]), s.title)
		if len(es) == 0 { // not in the reply: on its own
			md, missing, u2, err := h.condenseDocEntries(ctx, ai, s)
			u2.Add(u)
			u = store.Usage{}
			save(s, md, missing, u2, err)
			continue
		}
		md, missing, err := h.fixEntries(ctx, ai, s, es, ps, &u)
		save(s, md, showMissing(missing), u, err)
		u = store.Usage{} // the calls' usage, counted once
	}
}

// writeCondensedEntries gives a document's entries their ids (those its
// earlier entries had, by title, else new ones), writes each as a page in
// the document's folder under docs/, and returns their condensed
// versions; the earlier entries' files that are not written again go.
func writeCondensedEntries(root, docsDir string, s condenseSource, md string, missing []string, prev []CondensedDoc, used map[string]bool) ([]CondensedDoc, error) {
	es, _, err := kbskill.ParseEntries(md)
	if err != nil {
		return nil, err
	}
	if len(es) == 0 {
		return nil, errors.New("no entries")
	}
	entryIDMu.Lock()
	defer entryIDMu.Unlock()
	next := nextEntryID(root, savedEntries(root))
	byTitle := map[string]string{}
	for _, d := range prev {
		if d.Entry != "" {
			_, t, _ := strings.Cut(d.Title, " › ")
			byTitle[strings.ToLower(t)] = d.Entry
		}
	}
	ids := make([]string, len(es))
	assigned := map[string]string{}
	for i, e := range es {
		if id, ok := byTitle[strings.ToLower(e.Title())]; ok && !slices.Contains(ids, id) {
			ids[i] = id
		} else {
			ids[i] = fmt.Sprintf("kb-%04d", next)
			next++
		}
		assigned[strings.TrimSpace(e.Fields["id"])] = ids[i]
	}
	if err := fsutil.WriteFileAtomic(filepath.Join(root, filepath.FromSlash(entryIDFile)), []byte(strconv.Itoa(next-1)+"\n"), 0o644); err != nil {
		return nil, err
	}
	doc := textutil.FirstNonEmpty(s.doc, s.name)
	folder := strings.TrimSuffix(condenseFileName(doc, map[string]bool{}), ".md")
	var out []CondensedDoc
	written := map[string]bool{}
	for i := range es {
		e := &es[i]
		e.Set("id", ids[i])
		for _, k := range []string{"related", "depends_on", "supersedes", "broader", "narrower"} {
			if l := e.List(k); len(l) > 0 {
				for j, v := range l {
					if p, ok := assigned[v]; ok {
						l[j] = p
					}
				}
				e.SetList(k, l)
			}
		}
		name := flow.Slug(e.Title())
		if len(name) > 50 {
			name = strings.TrimRight(name[:50], "-")
		}
		rel := docsDir + folder + "/" + ids[i] + "-" + textutil.FirstNonEmpty(name, "entry") + ".md"
		page := kbskill.Render(*e)
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(abs, []byte(page+"\n"), 0o644); err != nil {
			return nil, err
		}
		used[strings.TrimPrefix(rel, docsDir)] = true
		written[rel] = true
		d := CondensedDoc{Name: s.name + "#" + ids[i], Title: s.title + " › " + e.Title(), File: rel, Stamp: s.stamp, Size: len(page),
			Doc: doc, Part: s.part*1000 + i + 1, Source: s.name, Entry: ids[i], Format: condenseFormat}
		if i == 0 { // the document's size and what it left out, once
			d.Bytes, d.Missing = len(s.text), missing
		}
		out = append(out, d)
	}
	for _, d := range prev {
		if d.File != "" && !written[d.File] {
			_ = os.Remove(filepath.Join(root, filepath.FromSlash(d.File)))
		}
	}
	return out, nil
}
