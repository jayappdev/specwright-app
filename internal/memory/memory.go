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
)

// File is the memory database, relative to the project.
const File = ".codegen/memory.db"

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
)

// Memory is one thing remembered.
type Memory struct {
	ID       string    `json:"id"`
	Flow     string    `json:"flow"`
	Family   string    `json:"family"`
	Session  string    `json:"session"`
	Kind     string    `json:"kind"`
	Topic    string    `json:"topic,omitempty"`
	Area     string    `json:"area,omitempty"`
	ArgsSig  string    `json:"argsSig,omitempty"`
	Text     string    `json:"text"`
	Detail   string    `json:"detail,omitempty"` // a recipe's SQL, a tool's or a session's arguments (JSON)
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
		status    TEXT NOT NULL DEFAULT 'kept',
		pinned    INTEGER NOT NULL DEFAULT 0,
		uses      INTEGER NOT NULL DEFAULT 1,
		created   TEXT NOT NULL,
		last_used TEXT NOT NULL)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS memories_key ON memories(family, kind, mkey)`,
	`CREATE INDEX IF NOT EXISTS memories_find ON memories(family, kind, status, last_used)`,
	`CREATE VIRTUAL TABLE IF NOT EXISTS memories_fts USING fts5(topic, text, content='memories', content_rowid='rowid', tokenize='porter unicode61')`,
	`CREATE TRIGGER IF NOT EXISTS memories_ai AFTER INSERT ON memories BEGIN
		INSERT INTO memories_fts(rowid, topic, text) VALUES (new.rowid, new.topic, new.text); END`,
	`CREATE TRIGGER IF NOT EXISTS memories_ad AFTER DELETE ON memories BEGIN
		INSERT INTO memories_fts(memories_fts, rowid, topic, text) VALUES ('delete', old.rowid, old.topic, old.text); END`,
	`CREATE TRIGGER IF NOT EXISTS memories_au AFTER UPDATE OF topic, text ON memories BEGIN
		INSERT INTO memories_fts(memories_fts, rowid, topic, text) VALUES ('delete', old.rowid, old.topic, old.text);
		INSERT INTO memories_fts(rowid, topic, text) VALUES (new.rowid, new.topic, new.text); END`,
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
}

// Open opens (making it the first time) the project's memory.
func Open(root string) (*DB, error) {
	path := filepath.Join(root, filepath.FromSlash(File))
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(3000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer; the queries are small
	for _, q := range schema {
		if _, err := db.Exec(q); err != nil {
			db.Close()
			return nil, fmt.Errorf("memory: %v", err)
		}
	}
	return &DB{db: db}, nil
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
// used again (and a guess seen again becomes kept). A forgotten memory is
// not learned again.
func (d *DB) Remember(m Memory) error {
	if d == nil || strings.TrimSpace(m.Text) == "" || m.Family == "" || m.Kind == "" {
		return nil
	}
	if m.Status == "" {
		m.Status = Kept
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if m.ID == "" {
		m.ID = newID()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.db.Exec(`INSERT INTO memories(id, flow, family, session, kind, mkey, topic, area, args_sig, text, detail, status, pinned, uses, created, last_used)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)
		ON CONFLICT(family, kind, mkey) DO UPDATE SET
			uses = uses + 1, last_used = excluded.last_used, session = excluded.session, flow = excluded.flow,
			status = CASE WHEN memories.status = 'forgotten' THEN 'forgotten'
			              WHEN memories.status = 'guessed' OR excluded.status = 'kept' THEN 'kept'
			              ELSE memories.status END`,
		m.ID, m.Flow, m.Family, m.Session, m.Kind, key(m), m.Topic, m.Area, m.ArgsSig, m.Text, m.Detail, m.Status, m.Pinned, now, now)
	return err
}

const cols = `id, flow, family, session, kind, topic, area, args_sig, text, detail, status, pinned, uses, created, last_used`

func scan(rows *sql.Rows) ([]Memory, error) {
	defer rows.Close()
	var out []Memory
	for rows.Next() {
		var m Memory
		var created, used string
		if err := rows.Scan(&m.ID, &m.Flow, &m.Family, &m.Session, &m.Kind, &m.Topic, &m.Area, &m.ArgsSig, &m.Text, &m.Detail, &m.Status, &m.Pinned, &m.Uses, &created, &used); err != nil {
			return nil, err
		}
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

// Search finds a family's memories of the given kinds that match a text's
// key words (prefix match), best first, at most n. A text with no key
// words finds nothing.
func (d *DB) Search(family, text string, kinds []string, n int) ([]Memory, error) {
	words := Keywords(text)
	if d == nil || len(words) == 0 || len(kinds) == 0 {
		return nil, nil
	}
	var terms []string
	for _, w := range words {
		terms = append(terms, `"`+w+`"*`)
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(kinds)), ",")
	q := `SELECT m.` + strings.ReplaceAll(cols, ", ", ", m.") + ` FROM memories_fts f JOIN memories m ON m.rowid = f.rowid
		WHERE memories_fts MATCH ? AND m.family = ? AND m.status != 'forgotten' AND m.kind IN (` + ph + `)
		ORDER BY bm25(memories_fts), m.pinned DESC, m.uses DESC LIMIT ?`
	params := []any{strings.Join(terms, " OR "), family}
	for _, k := range kinds {
		params = append(params, k)
	}
	params = append(params, max(1, n))
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.db.Query(q, params...)
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

// Set changes a memory: its status, its pin, or its text.
func (d *DB) Set(id string, status *string, pinned *bool, text *string) error {
	if d == nil {
		return errors.New("no memory")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if status != nil {
		if *status != Kept && *status != Guessed && *status != Forgotten {
			return fmt.Errorf("status is kept, guessed or forgotten")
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
		if _, err := d.db.Exec(`UPDATE memories SET text = ? WHERE id = ?`, strings.TrimSpace(*text), id); err != nil {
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
