// Package memory keeps what Chatflows remember between sessions
// (docs/design/2026-12-02-chatflow-memory.md): one SQLite file per project,
// .codegen/memory.db, git-ignored with the rest of .codegen.
//
// Retrieval is meant to stay light whatever the history: queries filter by
// the Chatflow's family first (an index), use FTS5 only on a few key words,
// and always have a LIMIT. Raw chat messages are never searched here.
package memory

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // the "sqlite" database/sql driver (with FTS5)

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/sqlitex"
)

// File is the memory database, relative to the project.
const File = apphome.ProjectDirName + "/memory.db"

// Kinds of memory.
const (
	Preference = "preference" // a lasting wish or correction from the person
	Recipe     = "recipe"     // a question, and what answered it
	Action     = "action"     // a Chatflow tool run, with its arguments
	Suggestion = "suggestion" // a follow-up the person clicked
	Question   = "question"   // a question the person asked (frequent ones become starters)
	Args       = "args"       // a session's (non-secret) inputs
)

// Statuses.
const (
	Kept      = "kept"
	Guessed   = "guessed"
	Forgotten = "forgotten"
	// Stale: a saved query that no longer runs ("needs a check"): not offered
	// or suggested until it runs again or the person keeps it
	Stale = "stale"
)

// Memory is one thing remembered.
type Memory struct {
	ID      string `json:"id"`
	Flow    string `json:"flow"`
	Family  string `json:"family"`
	Session string `json:"session"`
	Kind    string `json:"kind"`
	Topic   string `json:"topic,omitempty"`
	Area    string `json:"area,omitempty"`
	ArgsSig string `json:"argsSig,omitempty"`
	Text    string `json:"text"`
	Detail  string `json:"detail,omitempty"` // a recipe's SQL, a tool's or a session's arguments (JSON)
	// Labels are the person's own tags; Tags, all the tags it is found by
	// (made from its keys and Labels: fam_…, kind_…, arg_…, area_…, topic_…, tag_…)
	Labels   []string  `json:"labels,omitempty"`
	Tags     string    `json:"tags,omitempty"`
	Status   string    `json:"status"`
	Pinned   bool      `json:"pinned,omitempty"`
	Uses     int       `json:"uses"`
	Created  time.Time `json:"created"`
	LastUsed time.Time `json:"lastUsed"`
}

// DB is a project's memory.
type DB struct {
	mu sync.Mutex
	db *sql.DB
}

// the full-text index: topic, text and tags. tokenchars '_' keeps a tag
// (arg_year_2026) one word.
const (
	ftsTable  = `CREATE VIRTUAL TABLE IF NOT EXISTS memories_fts USING fts5(topic, text, tags, content='memories', content_rowid='rowid', tokenize="porter unicode61 tokenchars '_'")`
	ftsInsert = `CREATE TRIGGER IF NOT EXISTS memories_ai AFTER INSERT ON memories BEGIN
		INSERT INTO memories_fts(rowid, topic, text, tags) VALUES (new.rowid, new.topic, new.text, new.tags); END`
	ftsDelete = `CREATE TRIGGER IF NOT EXISTS memories_ad AFTER DELETE ON memories BEGIN
		INSERT INTO memories_fts(memories_fts, rowid, topic, text, tags) VALUES ('delete', old.rowid, old.topic, old.text, old.tags); END`
	ftsUpdate = `CREATE TRIGGER IF NOT EXISTS memories_au AFTER UPDATE OF topic, text, tags ON memories BEGIN
		INSERT INTO memories_fts(memories_fts, rowid, topic, text, tags) VALUES ('delete', old.rowid, old.topic, old.text, old.tags);
		INSERT INTO memories_fts(rowid, topic, text, tags) VALUES (new.rowid, new.topic, new.text, new.tags); END`
)

// schemaVersion: 2 added tags (and labels) to memories and the index
const schemaVersion = 2

var schema = []string{
	`CREATE TABLE IF NOT EXISTS memories(
		id        TEXT PRIMARY KEY,
		flow      TEXT NOT NULL,
		family    TEXT NOT NULL,
		session   TEXT NOT NULL DEFAULT '',
		kind      TEXT NOT NULL,
		mkey      TEXT NOT NULL,
		topic     TEXT NOT NULL DEFAULT '',
		area      TEXT NOT NULL DEFAULT '',
		args_sig  TEXT NOT NULL DEFAULT '',
		text      TEXT NOT NULL,
		detail    TEXT NOT NULL DEFAULT '',
		labels    TEXT NOT NULL DEFAULT '',
		tags      TEXT NOT NULL DEFAULT '',
		status    TEXT NOT NULL DEFAULT 'kept',
		pinned    INTEGER NOT NULL DEFAULT 0,
		uses      INTEGER NOT NULL DEFAULT 1,
		created   TEXT NOT NULL,
		last_used TEXT NOT NULL)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS memories_key ON memories(family, kind, mkey)`,
	`CREATE INDEX IF NOT EXISTS memories_find ON memories(family, kind, status, last_used)`,
	ftsTable,
	ftsInsert,
	ftsDelete,
	ftsUpdate,
	`CREATE TABLE IF NOT EXISTS summaries(
		session           TEXT PRIMARY KEY,
		flow              TEXT NOT NULL,
		family            TEXT NOT NULL,
		args_sig          TEXT NOT NULL DEFAULT '',
		summary           TEXT NOT NULL,
		topics            TEXT NOT NULL DEFAULT '',
		open_questions    TEXT NOT NULL DEFAULT '',
		compacted_through TEXT NOT NULL DEFAULT '',
		updated           TEXT NOT NULL)`,
	`CREATE INDEX IF NOT EXISTS summaries_find ON summaries(family, updated)`,
	// families whose memory is off (nothing learned, nothing sent)
	`CREATE TABLE IF NOT EXISTS off(family TEXT PRIMARY KEY)`,
}

// Open opens (making it the first time) the project's memory.
func Open(root string) (*DB, error) {
	path := filepath.Join(root, filepath.FromSlash(File))
	_ = sqlitex.Adopt(path) // saved before the path was escaped
	db, err := sql.Open("sqlite", sqlitex.DSN(path, "_pragma=busy_timeout(3000)&_pragma=journal_mode(WAL)"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer; the queries are small
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("memory: %v", err)
	}
	for _, q := range schema {
		if _, err := db.Exec(q); err != nil {
			db.Close()
			return nil, fmt.Errorf("memory: %v", err)
		}
	}
	if _, err := db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		db.Close()
		return nil, err
	}
	return &DB{db: db}, nil
}

// migrate brings a version 1 file (step 1: no tags) up to date: the new
// columns, every memory's tags, and the index made again with them.
func migrate(db *sql.DB) error {
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	var n int
	_ = db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'memories'`).Scan(&n)
	if n == 0 || v >= schemaVersion {
		return nil // new (made below), or up to date
	}
	for _, q := range []string{
		`ALTER TABLE memories ADD COLUMN labels TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE memories ADD COLUMN tags TEXT NOT NULL DEFAULT ''`,
		`DROP TRIGGER IF EXISTS memories_ai`, `DROP TRIGGER IF EXISTS memories_ad`, `DROP TRIGGER IF EXISTS memories_au`,
		`DROP TABLE IF EXISTS memories_fts`,
	} {
		if _, err := db.Exec(q); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	rows, err := db.Query(`SELECT id, family, kind, area, args_sig, topic, labels FROM memories`)
	if err != nil {
		return err
	}
	var all []Memory
	for rows.Next() {
		var m Memory
		var labels string
		if err := rows.Scan(&m.ID, &m.Family, &m.Kind, &m.Area, &m.ArgsSig, &m.Topic, &labels); err != nil {
			rows.Close()
			return err
		}
		m.Labels = splitLabels(labels)
		all = append(all, m)
	}
	rows.Close()
	for _, m := range all {
		if _, err := db.Exec(`UPDATE memories SET tags = ? WHERE id = ?`, TagsOf(m), m.ID); err != nil {
			return err
		}
	}
	for _, q := range []string{ftsTable, ftsInsert, ftsDelete, ftsUpdate, `INSERT INTO memories_fts(memories_fts) VALUES ('rebuild')`} {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

// Close closes it.
func (d *DB) Close() error {
	if d == nil {
		return nil
	}
	return d.db.Close()
}

var spaceRE = regexp.MustCompile(`\s+`)

// key: what makes two memories the same (repeats are merged)
func key(m Memory) string {
	k := strings.ToLower(spaceRE.ReplaceAllString(strings.TrimSpace(m.Text), " "))
	if m.Kind == Action || m.Kind == Args {
		k += "|" + m.Detail
	}
	if len(k) > 500 {
		k = k[:500]
	}
	return k
}

// Remember saves a memory, or, when the same one is there, counts it as
// used again (a guess seen again in a later session becomes kept, and its tags gain the new
// ones). A forgotten memory is not learned again. It returns the memory's id.
func (d *DB) Remember(m Memory) (string, error) {
	if d == nil || strings.TrimSpace(m.Text) == "" || m.Family == "" || m.Kind == "" {
		return "", nil
	}
	if m.Status == "" {
		m.Status = Kept
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tags := TagsOf(m)
	d.mu.Lock()
	defer d.mu.Unlock()
	tx, err := d.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id, status, had, last string
	err = tx.QueryRow(`SELECT id, status, tags, session FROM memories WHERE family = ? AND kind = ? AND mkey = ?`, m.Family, m.Kind, key(m)).Scan(&id, &status, &had, &last)
	switch {
	case err == sql.ErrNoRows:
		id = m.ID
		if id == "" {
			id = newID()
		}
		_, err = tx.Exec(`INSERT INTO memories(id, flow, family, session, kind, mkey, topic, area, args_sig, text, detail, labels, tags, status, pinned, uses, created, last_used)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			id, m.Flow, m.Family, m.Session, m.Kind, key(m), m.Topic, m.Area, m.ArgsSig, m.Text, m.Detail, strings.Join(m.Labels, ","), tags, m.Status, m.Pinned, now, now)
	case err != nil:
		return "", err
	default:
		next := status
		switch {
		case status == Forgotten:
		case m.Status == Kept, status == Guessed && m.Session != last: // a guess seen again in a later session
			next = Kept
		}
		_, err = tx.Exec(`UPDATE memories SET uses = uses + 1, last_used = ?, session = ?, flow = ?, status = ?, tags = ? WHERE id = ?`,
			now, m.Session, m.Flow, next, mergeTags(had, tags), id)
	}
	if err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// --- tags ------------------------------------------------------------------------

var tagRE = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// tagWord: a value as part of a tag: lower case, other characters as _
func tagWord(s string) string {
	t := strings.Trim(tagRE.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "_"), "_")
	if len(t) > 40 {
		t = t[:40]
	}
	return t
}

// TagsOf: the tags a memory is found by: its family and kind, each argument
// on its own (arg_year_2026), its area or tool, its topic's words, and the
// person's own labels (tag_…).
func TagsOf(m Memory) string {
	var out []string
	add := func(prefix, v string) {
		if w := tagWord(v); w != "" {
			out = append(out, prefix+"_"+w)
		}
	}
	add("fam", m.Family)
	add("kind", m.Kind)
	for _, kv := range strings.Split(m.ArgsSig, ";") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			add("arg", k+"_"+v)
			add("argk", k)
		}
	}
	if tool, ok := strings.CutPrefix(m.Area, "tool:"); ok {
		add("tool", tool)
	} else {
		add("area", m.Area)
	}
	for _, w := range Keywords(m.Topic) {
		add("topic", w)
	}
	for _, l := range m.Labels {
		add("tag", l)
	}
	return mergeTags("", strings.Join(out, " "))
}

// mergeTags: two tag lists as one, without repeats
func mergeTags(a, b string) string {
	seen := map[string]bool{}
	var out []string
	for _, t := range append(strings.Fields(a), strings.Fields(b)...) {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return strings.Join(out, " ")
}

func splitLabels(s string) []string {
	var out []string
	for _, l := range strings.Split(s, ",") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

const cols = `id, flow, family, session, kind, topic, area, args_sig, text, detail, labels, tags, status, pinned, uses, created, last_used`

func scan(rows *sql.Rows) ([]Memory, error) {
	defer rows.Close()
	var out []Memory
	for rows.Next() {
		var m Memory
		var created, used, labels string
		if err := rows.Scan(&m.ID, &m.Flow, &m.Family, &m.Session, &m.Kind, &m.Topic, &m.Area, &m.ArgsSig, &m.Text, &m.Detail, &labels, &m.Tags, &m.Status, &m.Pinned, &m.Uses, &created, &used); err != nil {
			return nil, err
		}
		m.Labels = splitLabels(labels)
		m.Created, _ = time.Parse(time.RFC3339Nano, created)
		m.LastUsed, _ = time.Parse(time.RFC3339Nano, used)
		out = append(out, m)
	}
	return out, rows.Err()
}

// Top lists a family's memories of one kind that are not forgotten: pinned
// first, then the most used, then the most recent. minUses leaves out the
// ones used fewer times.
func (d *DB) Top(family, kind string, minUses, n int) ([]Memory, error) {
	if d == nil {
		return nil, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.db.Query(`SELECT `+cols+` FROM memories WHERE family = ? AND kind = ? AND status != 'forgotten' AND uses >= ?
		ORDER BY pinned DESC, uses DESC, last_used DESC LIMIT ?`, family, kind, max(1, minUses), max(1, n))
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

// List lists all of a family's memories (forgotten ones too), newest first.
func (d *DB) List(family string, n int) ([]Memory, error) {
	if d == nil {
		return nil, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.db.Query(`SELECT `+cols+` FROM memories WHERE family = ? ORDER BY last_used DESC LIMIT ?`, family, max(1, n))
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are as at be by can could do does for from how i in is it me my of on or our please show tell that the their them there these this to us was we what when where which who why will with you your give list get find`) {
		stop[w] = true
	}
}

var wordRE = regexp.MustCompile(`[\p{L}\p{N}]{2,}`)

// Keywords: at most 8 words of a question worth searching for, stop words
// and repeats left out.
func Keywords(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range wordRE.FindAllString(strings.ToLower(text), -1) {
		if stop[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
		if len(out) == 8 {
			break
		}
	}
	return out
}

// Query is a search of one family's memories: tags that must all be there
// (arg_year_2026, kind_recipe, …), kinds of which one must be, and free
// text of which a key word must match (prefix match, best first).
type Query struct {
	Tags  []string
	Kinds []string
	Text  string
	Limit int
}

// reserved query keys (anything else is an argument: year:2026)
var queryKeys = map[string]string{"kind": "kind", "tool": "tool", "area": "area", "topic": "topic", "tag": "tag", "arg": "argk"}

// ParseQuery reads a search as people type it: key:value words are tags
// (kind:recipe, tool:Query sales, topic:revenue, tag:q4, or an argument:
// year:2026), the rest is free text.
func ParseQuery(s string) Query {
	var q Query
	var text []string
	for _, w := range strings.Fields(s) {
		k, v, ok := strings.Cut(w, ":")
		if !ok || k == "" || v == "" {
			text = append(text, w)
			continue
		}
		k = strings.ToLower(k)
		switch {
		case k == "kind":
			q.Kinds = append(q.Kinds, strings.ToLower(v))
		case queryKeys[k] != "":
			if t := tagWord(v); t != "" {
				q.Tags = append(q.Tags, queryKeys[k]+"_"+t)
			}
		default:
			if t := tagWord(k + "_" + v); t != "" {
				q.Tags = append(q.Tags, "arg_"+t)
			}
		}
	}
	q.Text = strings.Join(text, " ")
	return q
}

// Find runs a query over one family's memories that are not forgotten, in
// one indexed lookup, with a limit. With neither tags nor key words it
// finds the most used.
func (d *DB) Find(family string, q Query) ([]Memory, error) {
	if d == nil {
		return nil, nil
	}
	n := q.Limit
	if n <= 0 {
		n = 20
	}
	words := Keywords(q.Text)
	if len(q.Tags) == 0 && len(words) == 0 {
		var out []Memory
		for _, k := range append([]string{}, q.Kinds...) {
			ms, err := d.Top(family, k, 1, n)
			if err != nil {
				return nil, err
			}
			out = append(out, ms...)
		}
		if len(q.Kinds) == 0 {
			return d.List(family, n)
		}
		return out, nil
	}
	quote := func(t string) string { return `"` + strings.ReplaceAll(t, `"`, "") + `"` }
	parts := []string{"tags:" + quote("fam_"+tagWord(family))}
	for _, t := range q.Tags {
		parts = append(parts, "tags:"+quote(t))
	}
	if len(q.Kinds) > 0 {
		var ks []string
		for _, k := range q.Kinds {
			ks = append(ks, "tags:"+quote("kind_"+tagWord(k)))
		}
		parts = append(parts, "("+strings.Join(ks, " OR ")+")")
	}
	if len(words) > 0 {
		var ws []string
		for _, w := range words {
			ws = append(ws, "{topic text}:"+quote(w)+"*")
		}
		parts = append(parts, "("+strings.Join(ws, " OR ")+")")
	}
	query := `SELECT m.` + strings.ReplaceAll(cols, ", ", ", m.") + ` FROM memories_fts f JOIN memories m ON m.rowid = f.rowid
		WHERE memories_fts MATCH ? AND m.family = ? AND m.status != 'forgotten'
		ORDER BY bm25(memories_fts), m.pinned DESC, m.uses DESC LIMIT ?`
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.db.Query(query, strings.Join(parts, " AND "), family, n)
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

// Search finds a family's memories of the given kinds that match a text's
// key words, best first, at most n. A text with no key words finds nothing.
func (d *DB) Search(family, text string, kinds []string, n int) ([]Memory, error) {
	if len(Keywords(text)) == 0 || len(kinds) == 0 {
		return nil, nil
	}
	return d.Find(family, Query{Text: text, Kinds: kinds, Limit: n})
}

// Get reads one memory.
func (d *DB) Get(id string) (Memory, error) {
	if d == nil {
		return Memory{}, errors.New("no memory")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.db.Query(`SELECT `+cols+` FROM memories WHERE id = ?`, id)
	if err != nil {
		return Memory{}, err
	}
	ms, err := scan(rows)
	if err != nil {
		return Memory{}, err
	}
	if len(ms) == 0 {
		return Memory{}, sql.ErrNoRows
	}
	return ms[0], nil
}

// Off reports whether a family's memory is off: nothing is learned from
// its sessions or sent to its AI (what it holds stays, to see or clear).
func (d *DB) Off(family string) bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var n int
	_ = d.db.QueryRow(`SELECT count(*) FROM off WHERE family = ?`, family).Scan(&n)
	return n > 0
}

// SetOff turns a family's memory off or on.
func (d *DB) SetOff(family string, off bool) error {
	if d == nil {
		return errors.New("no memory")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var err error
	if off {
		_, err = d.db.Exec(`INSERT OR IGNORE INTO off(family) VALUES (?)`, family)
	} else {
		_, err = d.db.Exec(`DELETE FROM off WHERE family = ?`, family)
	}
	return err
}

// Clear deletes everything a family remembers, its session summaries
// included (not what applies to every Chatflow). It returns how many
// memories and summaries went.
func (d *DB) Clear(family string) (int, error) {
	if d == nil {
		return 0, errors.New("no memory")
	}
	if family == "" || family == Everywhere {
		return 0, errors.New("name the Chatflow")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	tx, err := d.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n := 0
	for _, q := range []string{`DELETE FROM memories WHERE family = ?`, `DELETE FROM summaries WHERE family = ?`} {
		r, err := tx.Exec(q, family)
		if err != nil {
			return 0, err
		}
		k, _ := r.RowsAffected()
		n += int(k)
	}
	return n, tx.Commit()
}

// Everywhere is the family of what applies to every Chatflow of the
// project (a preference the person chose to use in all of them).
const Everywhere = "*"

// Move gives a memory to another family (Everywhere, or a Chatflow's): the
// same one already there absorbs it (its uses add up). It returns the id
// the memory has now.
func (d *DB) Move(id, family, flow string) (string, error) {
	if d == nil {
		return "", errors.New("no memory")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	tx, err := d.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var kind, mkey, old, tags, status string
	var uses int
	if err := tx.QueryRow(`SELECT kind, mkey, family, tags, status, uses FROM memories WHERE id = ?`, id).Scan(&kind, &mkey, &old, &tags, &status, &uses); err != nil {
		return "", err
	}
	if old == family {
		return id, nil
	}
	var there, thereStatus string
	switch err := tx.QueryRow(`SELECT id, status FROM memories WHERE family = ? AND kind = ? AND mkey = ?`, family, kind, mkey).Scan(&there, &thereStatus); {
	case err == nil: // merged with the one there
		next := thereStatus
		if status == Kept && thereStatus == Guessed {
			next = Kept
		}
		if _, err := tx.Exec(`UPDATE memories SET uses = uses + ?, status = ?, last_used = max(last_used, (SELECT last_used FROM memories WHERE id = ?)) WHERE id = ?`, uses, next, id, there); err != nil {
			return "", err
		}
		if _, err := tx.Exec(`DELETE FROM memories WHERE id = ?`, id); err != nil {
			return "", err
		}
		id = there
	case err == sql.ErrNoRows:
		var kept []string
		for _, t := range strings.Fields(tags) {
			if !strings.HasPrefix(t, "fam_") {
				kept = append(kept, t)
			}
		}
		if w := tagWord(family); w != "" {
			kept = append(kept, "fam_"+w)
		}
		if _, err := tx.Exec(`UPDATE memories SET family = ?, flow = ?, tags = ? WHERE id = ?`, family, flow, strings.Join(kept, " "), id); err != nil {
			return "", err
		}
	default:
		return "", err
	}
	return id, tx.Commit()
}

// Has: the id of the memory with this text in a family, or ""
func (d *DB) Has(family, kind, text string) string {
	if d == nil {
		return ""
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var id string
	_ = d.db.QueryRow(`SELECT id FROM memories WHERE family = ? AND kind = ? AND mkey = ? AND status != 'forgotten'`, family, kind, key(Memory{Kind: kind, Text: text})).Scan(&id)
	return id
}

// Set changes a memory: its status, its pin, or its text.
func (d *DB) Set(id string, status *string, pinned *bool, text *string) error {
	if d == nil {
		return errors.New("no memory")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if status != nil {
		if *status != Kept && *status != Guessed && *status != Forgotten && *status != Stale {
			return fmt.Errorf("status is kept, guessed, stale or forgotten")
		}
		if _, err := d.db.Exec(`UPDATE memories SET status = ? WHERE id = ?`, *status, id); err != nil {
			return err
		}
	}
	if pinned != nil {
		if _, err := d.db.Exec(`UPDATE memories SET pinned = ? WHERE id = ?`, *pinned, id); err != nil {
			return err
		}
	}
	if text != nil && strings.TrimSpace(*text) != "" {
		// new words, a new key: the same text said again is merged with it
		var kind, detail string
		if err := d.db.QueryRow(`SELECT kind, detail FROM memories WHERE id = ?`, id).Scan(&kind, &detail); err != nil {
			return err
		}
		t := strings.TrimSpace(*text)
		if _, err := d.db.Exec(`UPDATE memories SET text = ?, mkey = ? WHERE id = ?`, t, key(Memory{Kind: kind, Text: t, Detail: detail}), id); err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				return errors.New("the same is already remembered")
			}
			return err
		}
	}
	return nil
}

// ArgsSig: a session's arguments as one comparable string (non-secret
// inputs only, sorted, values trimmed and cut short); "" for none.
func ArgsSig(inputs map[string]string) string {
	var ks []string
	for k, v := range inputs {
		if strings.TrimSpace(v) != "" {
			ks = append(ks, k)
		}
	}
	sort.Strings(ks)
	var parts []string
	for _, k := range ks {
		v := strings.TrimSpace(inputs[k])
		if len(v) > 60 {
			v = v[:60]
		}
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, ";")
}

var idSeq struct {
	sync.Mutex
	n int
}

func newID() string {
	idSeq.Lock()
	idSeq.n++
	n := idSeq.n
	idSeq.Unlock()
	return fmt.Sprintf("m%s%04d", time.Now().UTC().Format("20060102150405.000000"), n%10000)
}

// BySession lists what one session added of a kind and status (its guessed
// preferences, which the compaction settles), oldest first.
func (d *DB) BySession(family, session, kind, status string, n int) ([]Memory, error) {
	if d == nil {
		return nil, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.db.Query(`SELECT `+cols+` FROM memories WHERE family = ? AND session = ? AND kind = ? AND status = ?
		ORDER BY created LIMIT ?`, family, session, kind, status, max(1, n))
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

// --- summaries ---------------------------------------------------------------------

// Summary is what one session was about, written when it is compacted.
type Summary struct {
	Session string   `json:"session"`
	Flow    string   `json:"flow"`
	Family  string   `json:"family"`
	ArgsSig string   `json:"argsSig,omitempty"`
	Summary string   `json:"summary"`
	Topics  []string `json:"topics,omitempty"`
	Open    []string `json:"openQuestions,omitempty"`
	// Through is the last message the summary covers; a session that goes
	// on is compacted again from there
	Through string    `json:"compactedThrough"`
	Updated time.Time `json:"updated"`
}

// PutSummary saves a session's summary (replacing the one before).
func (d *DB) PutSummary(s Summary) error {
	if d == nil {
		return errors.New("no memory")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.db.Exec(`INSERT INTO summaries(session, flow, family, args_sig, summary, topics, open_questions, compacted_through, updated)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(session) DO UPDATE SET flow = excluded.flow, family = excluded.family, args_sig = excluded.args_sig,
			summary = excluded.summary, topics = excluded.topics, open_questions = excluded.open_questions,
			compacted_through = excluded.compacted_through, updated = excluded.updated`,
		s.Session, s.Flow, s.Family, s.ArgsSig, s.Summary, strings.Join(s.Topics, "\n"), strings.Join(s.Open, "\n"), s.Through,
		time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

const sumCols = `session, flow, family, args_sig, summary, topics, open_questions, compacted_through, updated`

func scanSummaries(rows *sql.Rows) ([]Summary, error) {
	defer rows.Close()
	var out []Summary
	for rows.Next() {
		var s Summary
		var topics, open, updated string
		if err := rows.Scan(&s.Session, &s.Flow, &s.Family, &s.ArgsSig, &s.Summary, &topics, &open, &s.Through, &updated); err != nil {
			return nil, err
		}
		s.Topics, s.Open = lines(topics), lines(open)
		s.Updated, _ = time.Parse(time.RFC3339Nano, updated)
		out = append(out, s)
	}
	return out, rows.Err()
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// GetSummary is a session's summary (ok false when it has none yet).
func (d *DB) GetSummary(session string) (Summary, bool, error) {
	if d == nil {
		return Summary{}, false, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.db.Query(`SELECT `+sumCols+` FROM summaries WHERE session = ?`, session)
	if err != nil {
		return Summary{}, false, err
	}
	ss, err := scanSummaries(rows)
	if err != nil || len(ss) == 0 {
		return Summary{}, false, err
	}
	return ss[0], true, nil
}

// Summaries lists a family's latest summaries, those with the same
// arguments first (an index on family and updated, and a LIMIT).
func (d *DB) Summaries(family, argsSig string, n int) ([]Summary, error) {
	if d == nil {
		return nil, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.db.Query(`SELECT `+sumCols+` FROM (SELECT * FROM summaries WHERE family = ? ORDER BY updated DESC LIMIT 50)
		ORDER BY (args_sig = ? AND args_sig != '') DESC, updated DESC LIMIT ?`, family, argsSig, max(1, n))
	if err != nil {
		return nil, err
	}
	return scanSummaries(rows)
}
