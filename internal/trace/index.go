package trace

// The index: a feature's documents, cut into sections, in one SQLite file
// (.codegen/trace/<feature>/index.db; rebuilt from the documents, never
// committed). Every spec_index answer is a query on it:
//
//   - only documents whose size or time changed are read and cut again; an
//     unchanged file is not even opened;
//   - a section is found by its heading and read by its place, without
//     the rest of its document;
//   - search is full-text (FTS5, stemmed, the heading counting most) and
//     gives each hit's place, size and a short excerpt, so the AI reads a
//     whole section only once it has chosen one;
//   - an item (FR-012, T021) gives the sections that mention it, from a
//     table of mentions; requirements keep their EARS check.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the "sqlite" database/sql driver (with FTS5)

	"workflowstudio/internal/sqlitex"
	"workflowstudio/internal/textutil"
)

// IndexFile is the index's file name in its folder.
const IndexFile = "index.db"

// indexVersion changes when the schema or the cutting changes: an index
// of another version is rebuilt.
const indexVersion = "5"

// Index is a feature's open index.
type Index struct {
	db      *sql.DB
	project string
	f       Feature
}

// Open opens (or creates) a feature's index in folder dir.
func Open(dir, project string, f Feature) (*Index, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", sqlitex.DSN(filepath.Join(dir, IndexFile), "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	x := &Index{db: db, project: project, f: f}
	if err := x.schema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("the spec index: %v", err)
	}
	return x, nil
}

// Close closes the index.
func (x *Index) Close() error { return x.db.Close() }

func (x *Index) schema() error {
	var v string
	_ = x.db.QueryRow(`SELECT value FROM meta WHERE key = 'version'`).Scan(&v)
	if v != "" && v != indexVersion {
		for _, t := range []string{"meta", "docs", "sections", "mentions", "items", "sections_fts"} {
			if _, err := x.db.Exec(`DROP TABLE IF EXISTS ` + t); err != nil {
				return err
			}
		}
	}
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE IF NOT EXISTS docs (name TEXT PRIMARY KEY, path TEXT, size INTEGER, modified INTEGER, tokens INTEGER, sections INTEGER, ord TEXT)`,
		`CREATE TABLE IF NOT EXISTS sections (id INTEGER PRIMARY KEY, doc TEXT, ord INTEGER, level INTEGER, line INTEGER, place TEXT, heading TEXT, text TEXT, tokens INTEGER, subtree INTEGER, items TEXT)`,
		`CREATE INDEX IF NOT EXISTS sections_doc ON sections (doc, ord)`,
		`CREATE TABLE IF NOT EXISTS mentions (item TEXT, section INTEGER)`,
		`CREATE INDEX IF NOT EXISTS mentions_item ON mentions (item)`,
		`CREATE TABLE IF NOT EXISTS items (id TEXT PRIMARY KEY, kind TEXT, text TEXT, hash TEXT, place TEXT, line INTEGER, pattern TEXT, ears TEXT, system TEXT, doc TEXT, links TEXT, title TEXT, phase TEXT, done INTEGER, test INTEGER, parallel INTEGER, status TEXT, superseded_by TEXT, reason TEXT)`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS sections_fts USING fts5(sid UNINDEXED, heading, place, text, tokenize='porter unicode61')`,
		`INSERT OR REPLACE INTO meta VALUES ('version', '` + indexVersion + `')`,
	} {
		if _, err := x.db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

// SyncStats says what a Sync did.
type SyncStats struct {
	Read    int // documents read and cut again (new or changed)
	Kept    int // unchanged: not opened
	Removed int
}

// Sync brings the index up to date with the documents on disk: a document
// is read again only when its size or time changed.
func (x *Index) Sync() (SyncStats, error) {
	var st SyncStats
	have := map[string][2]int64{}
	rows, err := x.db.Query(`SELECT name, size, modified FROM docs`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var n string
		var s, m int64
		if rows.Scan(&n, &s, &m) == nil {
			have[n] = [2]int64{s, m}
		}
	}
	rows.Close()
	seen := map[string]bool{}
	for i, df := range listDocs(x.project, x.f) {
		seen[df.Name] = true
		ord := fmt.Sprintf("%03d", i)
		if h, ok := have[df.Name]; ok && h[0] == df.Size && h[1] == df.Modified.UnixNano() {
			_, _ = x.db.Exec(`UPDATE docs SET ord = ? WHERE name = ?`, ord, df.Name)
			st.Kept++
			continue
		}
		d, ok := readDoc(x.project, df)
		if !ok {
			continue
		}
		if err := x.put(d, df, ord); err != nil {
			return st, err
		}
		st.Read++
	}
	for n := range have {
		if !seen[n] {
			if err := x.drop(n); err != nil {
				return st, err
			}
			st.Removed++
		}
	}
	return st, nil
}

func (x *Index) drop(name string) error {
	tx, err := x.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if err := dropIn(tx, name); err != nil {
		return err
	}
	return tx.Commit()
}

func dropIn(tx *sql.Tx, name string) error {
	for _, q := range []string{
		`DELETE FROM sections_fts WHERE sid IN (SELECT id FROM sections WHERE doc = ?)`,
		`DELETE FROM mentions WHERE section IN (SELECT id FROM sections WHERE doc = ?)`,
		`DELETE FROM sections WHERE doc = ?`,
		`DELETE FROM docs WHERE name = ?`,
	} {
		if _, err := tx.Exec(q, name); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`DELETE FROM items WHERE doc = ?`, name)
	return err
}

// put replaces one document's sections (and, for spec.md, the items).
func (x *Index) put(d Doc, df docFile, ord string) error {
	tx, err := x.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if err := dropIn(tx, d.Name); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO docs VALUES (?, ?, ?, ?, ?, ?, ?)`, d.Name, d.Path, df.Size, df.Modified.UnixNano(), d.Tokens, len(d.Sections), ord); err != nil {
		return err
	}
	for i, s := range d.Sections {
		res, err := tx.Exec(`INSERT INTO sections (doc, ord, level, line, place, heading, text, tokens, subtree, items) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			d.Name, i, s.Level, s.Line, strings.Join(s.Path, " › "), s.Heading(), s.Text, s.Tokens, s.Subtree, strings.Join(s.Items, " "))
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if _, err := tx.Exec(`INSERT INTO sections_fts (sid, heading, place, text) VALUES (?, ?, ?, ?)`, id, s.Heading(), d.Name+" "+strings.Join(s.Path, " "), s.Text); err != nil {
			return err
		}
		for _, it := range s.Items {
			if _, err := tx.Exec(`INSERT INTO mentions VALUES (?, ?)`, it, id); err != nil {
				return err
			}
		}
	}
	// its items: requirements (spec.md), design elements (any document),
	// tasks (tasks.md)
	system := ""
	var items []Item
	switch d.Name {
	case "spec.md":
		system = SystemName(d.Text)
		items = append(Requirements(d), Clarifications(d)...)
	case "tasks.md":
		items = Tasks(d)
	}
	items = append(items, Designs(d)...)
	for _, it := range items {
		ej := []byte("null")
		if it.EARS != nil {
			ej, _ = json.Marshal(it.EARS)
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO items VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, it.ID, it.Kind, it.Text, it.Hash, it.Section, it.Line,
			it.Pattern, string(ej), system, d.Name, strings.Join(it.Links, " "), it.Title, it.Phase, it.Done, it.Test, it.Parallel, it.Status, it.SupersededBy, it.Reason); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---- reading ----

// DocInfo is one indexed document.
type DocInfo struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Tokens   int       `json:"tokens"`
	Sections int       `json:"sections"`
	Modified time.Time `json:"modified"`
}

// Docs lists the indexed documents in Spec Kit's order.
func (x *Index) Docs() ([]DocInfo, error) {
	rows, err := x.db.Query(`SELECT name, path, tokens, sections, modified FROM docs ORDER BY ord`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DocInfo
	for rows.Next() {
		var d DocInfo
		var m int64
		if err := rows.Scan(&d.Name, &d.Path, &d.Tokens, &d.Sections, &m); err != nil {
			return nil, err
		}
		d.Modified = time.Unix(0, m)
		out = append(out, d)
	}
	return out, rows.Err()
}

// Total is the tokens of all the documents.
func (x *Index) Total() int {
	var n sql.NullInt64
	_ = x.db.QueryRow(`SELECT sum(tokens) FROM docs`).Scan(&n)
	return int(n.Int64)
}

// Items are the spec's requirements and success criteria, with their EARS
// check, and the spec's system name.
func (x *Index) Items() ([]Item, string, error) {
	rows, err := x.db.Query(`SELECT id, kind, text, hash, place, line, pattern, ears, system, doc, links, title, phase, done, test, parallel, status, superseded_by, reason FROM items`)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var out []Item
	system := ""
	for rows.Next() {
		var it Item
		var ej, sys, links string
		if err := rows.Scan(&it.ID, &it.Kind, &it.Text, &it.Hash, &it.Section, &it.Line, &it.Pattern, &ej, &sys, &it.Doc, &links, &it.Title, &it.Phase, &it.Done, &it.Test, &it.Parallel, &it.Status, &it.SupersededBy, &it.Reason); err != nil {
			return nil, "", err
		}
		if sys != "" {
			system = sys
		}
		if it.Doc == "spec.md" {
			it.Doc = ""
		}
		it.Links = strings.Fields(links)
		if ej != "null" && ej != "" {
			var e EARS
			if json.Unmarshal([]byte(ej), &e) == nil {
				it.EARS = &e
			}
		}
		out = append(out, it)
	}
	sortItems(out)
	return out, system, rows.Err()
}

func sortItems(items []Item) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && idLess(items[j].ID, items[j-1].ID); j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

// docName finds a document by its name, path or a short form ("plan").
func (x *Index) docName(name string) (string, error) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "./")
	ds, err := x.Docs()
	if err != nil {
		return "", err
	}
	for _, try := range []func(d DocInfo) bool{
		func(d DocInfo) bool { return d.Name == name || d.Path == name },
		func(d DocInfo) bool {
			return strings.EqualFold(d.Name, name) || strings.EqualFold(strings.TrimSuffix(d.Name, ".md"), name)
		},
		func(d DocInfo) bool { return strings.HasSuffix(d.Path, "/"+name) },
	} {
		for _, d := range ds {
			if try(d) {
				return d.Name, nil
			}
		}
	}
	names := make([]string, len(ds))
	for i, d := range ds {
		names[i] = d.Name
	}
	return "", fmt.Errorf("no document %q in %s (documents: %s)", name, x.f.Name, strings.Join(names, ", "))
}

type secRow struct {
	ord, level, tokens, subtree int
	place, heading, items       string
}

// headings are a document's sections without their text.
func (x *Index) headings(doc string) ([]secRow, error) {
	rows, err := x.db.Query(`SELECT ord, level, tokens, subtree, place, heading, items FROM sections WHERE doc = ? ORDER BY ord`, doc)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []secRow
	for rows.Next() {
		var r secRow
		if err := rows.Scan(&r.ord, &r.level, &r.tokens, &r.subtree, &r.place, &r.heading, &r.items); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Outline lists the documents (or one, doc) with their headings, each
// heading's size and the items it mentions. No section text is read.
func (x *Index) Outline(doc string) (string, error) {
	ds, err := x.Docs()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if doc != "" {
		n, err := x.docName(doc)
		if err != nil {
			return "", err
		}
		for _, d := range ds {
			if d.Name == n {
				ds = []DocInfo{d}
			}
		}
	} else {
		total := 0
		for _, d := range ds {
			total += d.Tokens
		}
		fmt.Fprintf(&b, "Feature %s (%s): %d documents, about %s tokens in all. Read a part with doc and heading, an item with item, or search with query.\n", x.f.Name, x.f.Dir, len(ds), k(total))
	}
	for _, d := range ds {
		fmt.Fprintf(&b, "\n## %s (%s tokens)\n", d.Name, k(d.Tokens))
		hs, err := x.headings(d.Name)
		if err != nil {
			return "", err
		}
		for _, s := range hs {
			if s.level == 0 {
				continue
			}
			fmt.Fprintf(&b, "%s- %s (%s", strings.Repeat("  ", max(0, s.level-1)), s.heading, k(s.tokens))
			if s.subtree > s.tokens {
				fmt.Fprintf(&b, "; %s with its subsections", k(s.subtree))
			}
			b.WriteString(")")
			if ids := strings.Fields(s.items); len(ids) > 0 {
				more := ""
				if len(ids) > 12 {
					ids, more = ids[:12], fmt.Sprintf(" +%d", len(strings.Fields(s.items))-12)
				}
				fmt.Fprintf(&b, " · %s%s", strings.Join(ids, " "), more)
			}
			b.WriteString("\n")
		}
	}
	return b.String(), nil
}

// Section is one section of doc with its subsections (the whole document
// when heading is empty), cut at maxChars characters (saying so). It also
// gives its tokens.
func (x *Index) Section(doc, heading string, maxChars int) (string, int, error) {
	n, err := x.docName(doc)
	if err != nil {
		return "", 0, err
	}
	hs, err := x.headings(n)
	if err != nil {
		return "", 0, err
	}
	from, to, title := 0, len(hs)-1, n
	if strings.TrimSpace(heading) != "" {
		ss := make([]Section, len(hs))
		for i, h := range hs {
			ss[i] = Section{Level: h.level, Path: strings.Split(h.place, " › ")}
			if h.level == 0 {
				ss[i].Path = nil
			}
		}
		i, ok := Find(ss, heading)
		if !ok {
			var names []string
			for _, h := range hs {
				if h.level > 0 && h.level <= 3 {
					names = append(names, h.heading)
				}
			}
			return "", 0, fmt.Errorf("no heading %q in %s (headings: %s)", heading, n, strings.Join(names, "; "))
		}
		from, to, title = hs[i].ord, hs[i].ord, n+" › "+hs[i].place
		for j := i + 1; j < len(hs) && hs[j].level > hs[i].level; j++ {
			to = hs[j].ord
		}
	}
	rows, err := x.db.Query(`SELECT text FROM sections WHERE doc = ? AND ord BETWEEN ? AND ? ORDER BY ord`, n, from, to)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()
	var parts []string
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil {
			parts = append(parts, t)
		}
	}
	return clip(title, strings.Join(parts, "\n\n"), maxChars)
}

// Item is one item: its text, EARS pattern and findings, and every section
// that mentions it, with the line that does.
func (x *Index) Item(id string) (string, int, error) {
	id = strings.ToUpper(strings.TrimSpace(id))
	var b strings.Builder
	found := false
	items, _, err := x.Items()
	if err != nil {
		return "", 0, err
	}
	var from []string // items that point to it
	for _, it := range items {
		if slices.Contains(it.Links, id) {
			from = append(from, itemLabel(it))
		}
	}
	for _, it := range items {
		if it.ID != id {
			continue
		}
		found = true
		title := ""
		if it.Title != "" {
			title = it.Title + ": "
		}
		fmt.Fprintf(&b, "%s (%s): %s%s\n", it.ID, it.Kind, title, it.Text)
		if it.Kind == "task" {
			fmt.Fprintf(&b, "Phase: %s · %s\n", it.Phase, map[bool]string{true: "done", false: "not done"}[it.Done])
		}
		if len(it.Links) > 0 {
			fmt.Fprintf(&b, "Points to: %s\n", strings.Join(it.Links, ", "))
		}
		if it.EARS != nil {
			fmt.Fprintf(&b, "EARS pattern: %s\n", textutil.FirstNonEmpty(it.Pattern, "none recognised"))
			for _, f := range it.EARS.Findings {
				fmt.Fprintf(&b, "- %s: %s\n", f.Level, f.Message)
			}
		}
	}
	rows, err := x.db.Query(`SELECT s.doc, s.place, s.text FROM mentions m JOIN sections s ON s.id = m.section JOIN docs d ON d.name = s.doc WHERE m.item = ? ORDER BY d.ord, s.ord`, id)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()
	var refs []string
	for rows.Next() {
		var doc, place, text string
		if rows.Scan(&doc, &place, &text) != nil {
			continue
		}
		found = true
		line := ""
		for _, ln := range strings.Split(text, "\n") {
			if strings.Contains(ln, id) {
				line = strings.TrimSpace(ln)
				break
			}
		}
		if len(line) > 300 {
			line = line[:300] + "…"
		}
		refs = append(refs, "- "+strings.Join([]string{doc, place}, " › ")+": "+line)
	}
	if !found {
		return "", 0, fmt.Errorf("no item %s in this feature", id)
	}
	if len(from) > 0 {
		b.WriteString("Linked from: " + strings.Join(from, "; ") + "\n")
	}
	if len(refs) > 0 {
		b.WriteString("\nMentioned in:\n" + strings.Join(refs, "\n") + "\n")
	}
	return b.String(), Tokens(b.String()), nil
}

var wordRE = regexp.MustCompile(`[\p{L}\p{N}]+`)

// Search finds the sections that best match words (FTS5, stemmed; a match
// in a heading counts most) and gives each one's place, size and a short
// excerpt around the match: read one whole with Section.
func (x *Index) Search(q string, limit int) (string, int, error) {
	seen := map[string]bool{}
	var terms []string
	for _, w := range wordRE.FindAllString(strings.ToLower(q), -1) {
		if seen[w] || stopWords[w] || len(w) < 2 && !strings.ContainsAny(w, "0123456789") {
			continue
		}
		seen[w] = true
		terms = append(terms, `"`+w+`"`)
		if len(terms) == 16 {
			break
		}
	}
	if len(terms) == 0 {
		return "", 0, errors.New("give some words to search for")
	}
	if limit <= 0 {
		limit = 8
	}
	rows, err := x.db.Query(`SELECT s.doc, s.place, s.tokens, s.subtree, s.items,
		snippet(sections_fts, 3, '«', '»', '…', 24)
		FROM sections_fts JOIN sections s ON s.id = sections_fts.sid
		WHERE sections_fts MATCH ? ORDER BY bm25(sections_fts, 0, 4.0, 1.5, 1.0) LIMIT ?`, strings.Join(terms, " OR "), limit)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()
	var b strings.Builder
	n := 0
	for rows.Next() {
		var doc, place, items, snip string
		var tokens, subtree int
		if rows.Scan(&doc, &place, &tokens, &subtree, &items, &snip) != nil {
			continue
		}
		if n == 0 {
			fmt.Fprintf(&b, "Sections of %s for %q, best first (read one with doc and heading):\n", x.f.Name, q)
		}
		n++
		size := k(tokens)
		if subtree > tokens {
			size += "; " + k(subtree) + " with its subsections"
		}
		fmt.Fprintf(&b, "\n%d. %s › %s (%s tokens)", n, doc, textutil.FirstNonEmpty(place, "(start)"), size)
		if items != "" {
			ids := strings.Fields(items)
			if len(ids) > 8 {
				ids = append(ids[:8], "…")
			}
			fmt.Fprintf(&b, " · %s", strings.Join(ids, " "))
		}
		fmt.Fprintf(&b, "\n   %s\n", strings.Join(strings.Fields(snip), " "))
	}
	if n == 0 {
		return fmt.Sprintf("Nothing in %s matches %q. Try other words, or the outline (no arguments).", x.f.Name, q), 0, nil
	}
	return b.String(), Tokens(b.String()), nil
}

var stopWords = map[string]bool{"the": true, "and": true, "for": true, "with": true, "that": true, "this": true, "what": true, "from": true, "are": true, "was": true, "how": true, "which": true, "when": true, "where": true, "who": true, "all": true, "any": true, "not": true, "but": true, "can": true, "has": true, "have": true, "its": true, "of": true, "in": true, "on": true, "to": true, "is": true, "be": true, "a": true, "an": true, "or": true, "it": true, "as": true, "at": true, "by": true, "do": true, "does": true}

// itemLabel names an item in a list: "DES-003 PriceSource port", "T012 (done)".
func itemLabel(it Item) string {
	switch it.Kind {
	case "design":
		return it.ID + " " + it.Title
	case "task":
		l := it.ID
		if it.Test {
			l += " (test)"
		}
		if it.Done {
			l += " (done)"
		}
		return l
	}
	return it.ID
}
