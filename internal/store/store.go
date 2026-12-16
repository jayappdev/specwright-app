// Package store keeps run history (one JSONL file of events per run, and
// the history database: db.go), the usage ledger, and replays recorded
// runs. Everything written is redacted
// first: token-shaped strings and known secret values never reach disk.
package store

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/secretscan"
)

// Run is the summary row of one recorded run.
type Run struct {
	ID        string    `json:"id"`
	Workspace string    `json:"workspace"`
	Workflow  string    `json:"workflow"`
	Step      string    `json:"step"`
	Agent     string    `json:"agent"`
	Model     string    `json:"model,omitempty"`
	State     string    `json:"state"`
	Reason    string    `json:"reason,omitempty"`
	Started   time.Time `json:"started"`
	Ended     time.Time `json:"ended,omitzero"`
	Events    int       `json:"events"`
	Usage     Usage     `json:"usage"`
	// Kind is workflow, playground or flow; Title and Ask describe the run;
	// Parents are the runs it continues from; Results is the workspace
	// folder its results were written to.
	Kind    string   `json:"kind,omitempty"`
	Title   string   `json:"title,omitempty"`
	Ask     string   `json:"ask,omitempty"`
	Parents []string `json:"parents,omitempty"`
	// Job: the background job (Condense) the run is one request of
	Job     string `json:"job,omitempty"`
	Results string `json:"results,omitempty"`
	// Owner is the process running it while it is live: a run whose
	// owner is still alive (another Flow Studio window) is not interrupted
	// when this app starts (MarkInterrupted).
	Owner int `json:"owner,omitempty"`
	// Archived runs are hidden from the Playground and History lists until
	// restored (by hand, or automatically after some days); Group is a
	// label the user gives runs to keep them together.
	// Trigger: what started the run when no one pressed Run ("scheduled"),
	// and the trigger's name
	Trigger     string    `json:"trigger,omitempty"`
	TriggerName string    `json:"triggerName,omitempty"`
	Archived    bool      `json:"archived,omitempty"`
	ArchivedAt  time.Time `json:"archivedAt,omitzero"`
	Group       string    `json:"group,omitempty"`
}

// GetRun reads one run's summary row.
func (s *Store) GetRun(id string) (Run, error) {
	if r, ok := s.dbGetRun(id); ok {
		return r, nil
	}
	b, err := os.ReadFile(s.metaPath(id))
	if err != nil {
		return Run{}, err
	}
	var r Run
	err = json.Unmarshal(b, &r)
	return r, err
}

// Usage is what one run consumed.
type Usage struct {
	InputTokens     int     `json:"input_tokens"`
	OutputTokens    int     `json:"output_tokens"`
	CachedTokens    int     `json:"cached_tokens"`
	PremiumRequests int     `json:"premium_requests"`
	ModelCalls      int     `json:"model_calls"`
	CostUSD         float64 `json:"cost_usd"`
	ToolCalls       int     `json:"tool_calls"`
	ToolErrors      int     `json:"tool_errors"`
	FilesCreated    int     `json:"files_created"`
	FilesModified   int     `json:"files_modified"`
	DurationMS      int64   `json:"duration_ms"`
}

// Add accumulates o into u.
func (u *Usage) Add(o Usage) {
	u.InputTokens += o.InputTokens
	u.OutputTokens += o.OutputTokens
	u.CachedTokens += o.CachedTokens
	u.PremiumRequests += o.PremiumRequests
	u.ModelCalls += o.ModelCalls
	u.CostUSD += o.CostUSD
	u.ToolCalls += o.ToolCalls
	u.ToolErrors += o.ToolErrors
	u.FilesCreated += o.FilesCreated
	u.FilesModified += o.FilesModified
	u.DurationMS += o.DurationMS
}

// LedgerEntry is one line of usage.jsonl.
type LedgerEntry struct {
	At        time.Time `json:"at"`
	RunID     string    `json:"run_id"`
	Workspace string    `json:"workspace"`
	Workflow  string    `json:"workflow"`
	Step      string    `json:"step"`
	Agent     string    `json:"agent"`
	Model     string    `json:"model,omitempty"`
	State     string    `json:"state"`
	// MinutesSaved is the manual work a successful flow run replaced:
	// MinutesEach × Units. MinutesFrom says where MinutesEach came from:
	// "owner" (the flow's owner set it) or "estimate" (from its steps);
	// empty in entries written before it was recorded.
	MinutesSaved int    `json:"minutes_saved,omitempty"`
	MinutesEach  int    `json:"minutes_each,omitempty"`
	Units        int    `json:"units,omitempty"` // passes × items
	MinutesFrom  string `json:"minutes_from,omitempty"`
	// ReviewMinutes: of MinutesSaved, the time people spend checking the
	// output (the flow's review minutes × Units); net = saved − review
	ReviewMinutes int `json:"review_minutes,omitempty"`
	Usage
}

// Store is rooted at a directory (default: the user config dir).
type Store struct {
	ledgerCache ledgerCache         // the parsed usage ledger (dbLedgerEntries)
	files       map[string]*os.File // open event files of running runs (runFile); under mu
	// closed: Close ran. Events still queued on the bus then are dropped,
	// not written: writing one reopened its run's file and left it open,
	// and Windows cannot delete a folder with an open file in it.
	closed bool        // under mu
	search searchQueue // events waiting to be indexed (queueSearch)
	dir    string
	mu     sync.Mutex
	red    *Redactor
	// db: the history database (nil when it could not be opened: the
	// files alone then, as before); dbErr why not
	db    *sql.DB
	dbErr error

	errMu      sync.Mutex
	onWriteErr func(op string, err error)
}

// SetOnWriteError registers f to be told about every failed write of run
// history (SaveRun, Append, Ledger). Callers treat history as best effort and
// carry on after a failure; this hook makes sure the failure is not silent.
func (s *Store) SetOnWriteError(f func(op string, err error)) {
	s.errMu.Lock()
	s.onWriteErr = f
	s.errMu.Unlock()
}

func (s *Store) reportWrite(op string, err error) error {
	if err == nil {
		return nil
	}
	s.errMu.Lock()
	f := s.onWriteErr
	s.errMu.Unlock()
	if f != nil {
		f(op, err)
	}
	return err
}

// Open creates (if needed) and opens a store at dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "runs"), 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, red: NewRedactor()}
	if db, err := openDB(dir); err != nil {
		s.dbErr = err
	} else {
		s.db = db
		if err := s.importFiles(); err != nil {
			s.dbErr = fmt.Errorf("importing the history into the database: %w", err)
		}
	}
	return s, nil
}

// DBError says why the history database is not in use (nil when it is).
func (s *Store) DBError() error { return s.dbErr }

// DefaultDir is the app's data folder: ~/.flowwright/data, or where an
// earlier version kept it (<user config dir>/codegen) until an admin moves
// it (internal/apphome).
func DefaultDir() string { return apphome.DataDir() }

// Dir returns the store root.
func (s *Store) Dir() string { return s.dir }

// Redactor returns the redactor applied to everything written.
func (s *Store) Redactor() *Redactor { return s.red }

func (s *Store) runPath(id string) string  { return filepath.Join(s.dir, "runs", safe(id)+".jsonl") }
func (s *Store) metaPath(id string) string { return filepath.Join(s.dir, "runs", safe(id)+".json") }

func safe(id string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, id)
}

// SaveRun writes the run summary.
func (s *Store) SaveRun(r Run) error { return s.reportWrite("save run "+r.ID, s.saveRun(r)) }

func (s *Store) saveRun(r Run) error {
	if liveState(r.State) && r.Owner == 0 {
		r.Owner = os.Getpid()
	}
	// fields written by others (the results writer) survive a later save
	// that does not know them
	if old, err := s.GetRun(r.ID); err == nil {
		if r.Results == "" {
			r.Results = old.Results
		}
		if r.Kind == "" {
			r.Kind = old.Kind
		}
		if r.Title == "" {
			r.Title = old.Title
		}
		if r.Ask == "" {
			r.Ask = old.Ask
		}
		if len(r.Parents) == 0 {
			r.Parents = old.Parents
		}
		// the user's archive flag and group belong to the run, not to the save
		if !r.Archived && old.Archived {
			r.Archived, r.ArchivedAt = true, old.ArchivedAt
		}
		if r.Group == "" {
			r.Group = old.Group
		}
	}
	// one marshal, unindented, for the file and the database (P10)
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := fsutil.WriteFileAtomic(s.metaPath(r.ID), b, 0o600); err != nil {
		return err
	}
	return s.dbPutRunJSON(r, b)
}

// SetRunMeta archives or restores a run (archived != nil) and sets its
// group (group != nil; "" removes it).
func (s *Store) SetRunMeta(id string, archived *bool, group *string) error {
	r, err := s.GetRun(id)
	if err != nil {
		return err
	}
	if archived != nil {
		r.Archived = *archived
		r.ArchivedAt = time.Time{}
		if r.Archived {
			r.ArchivedAt = time.Now().UTC()
		}
	}
	if group != nil {
		r.Group = strings.TrimSpace(*group)
	}
	// one marshal, unindented, for the file and the database (P10)
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := fsutil.WriteFileAtomic(s.metaPath(r.ID), b, 0o600); err != nil {
		return err
	}
	return s.dbPutRunJSON(r, b)
}

// DeleteRun deletes a run for good: its record, its events and its place
// in history search. The usage ledger keeps what the run cost.
func (s *Store) DeleteRun(id string) error {
	if _, err := s.GetRun(id); err != nil {
		return err
	}
	s.flushSearch() // nothing of it may be indexed after it is deleted
	if s.db != nil {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, q := range []string{`DELETE FROM runs WHERE id=?`, `DELETE FROM search WHERE run_id=?`} {
			if _, err := tx.Exec(q, id); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeRunFile(id)
	for _, p := range []string{s.runPath(id), s.metaPath(id)} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// Append records one event of a run.
func (s *Store) Append(e bus.Event) error {
	return s.reportWrite("record an event of run "+e.RunID, s.appendEvent(e))
}

func (s *Store) appendEvent(e bus.Event) error {
	if e.RunID == "" {
		return nil
	}
	if !e.Redacted { // off the bus, it already was (P9)
		s.red.Event(&e)
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	f, err := s.runFile(e.RunID)
	if err != nil {
		return err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		s.closeRunFile(e.RunID)
		return err
	}
	if e.Type == "run.end" {
		s.closeRunFile(e.RunID)
	}
	s.queueSearch(e)
	return nil
}

// maxOpenRunFiles: how many runs' event files stay open between appends.
const maxOpenRunFiles = 32

// runFile is the open event file of a run, opened on its first event and
// kept until the run ends: each event reopened it before (P9). s.mu held.
func (s *Store) runFile(id string) (*os.File, error) {
	if f := s.files[id]; f != nil {
		return f, nil
	}
	if len(s.files) >= maxOpenRunFiles {
		for k := range s.files {
			s.closeRunFile(k)
		}
	}
	f, err := os.OpenFile(s.runPath(id), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if s.files == nil {
		s.files = map[string]*os.File{}
	}
	s.files[id] = f
	return f, nil
}

// closeRunFile closes a run's event file if it is open. s.mu held.
func (s *Store) closeRunFile(id string) {
	if f := s.files[id]; f != nil {
		_ = f.Close()
		delete(s.files, id)
	}
}

// Events reads every event recorded for a run.
func (s *Store) Events(runID string) ([]bus.Event, error) {
	f, err := os.Open(s.runPath(runID))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []bus.Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		var e bus.Event
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	return out, sc.Err()
}

// Workspaces lists the folders runs were made in, the most recently used
// first, without reading the runs themselves (P14).
func (s *Store) Workspaces() ([]string, error) {
	if s.db != nil {
		rows, err := s.db.Query(`SELECT workspace FROM runs WHERE workspace <> '' GROUP BY workspace ORDER BY MAX(started) DESC`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var w string
			if rows.Scan(&w) == nil {
				out = append(out, w)
			}
		}
		return out, rows.Err()
	}
	runs, err := s.Runs("", 0)
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	for _, r := range runs {
		if r.Workspace != "" && !seen[r.Workspace] {
			seen[r.Workspace] = true
			out = append(out, r.Workspace)
		}
	}
	return out, nil
}

// Runs lists recorded runs, newest first, optionally for one workspace.
func (s *Store) Runs(workspace string, limit int) ([]Run, error) {
	if s.db != nil {
		return s.dbRuns(workspace, limit)
	}
	ents, err := os.ReadDir(filepath.Join(s.dir, "runs"))
	if err != nil {
		return nil, err
	}
	var out []Run
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.dir, "runs", e.Name()))
		if err != nil {
			continue
		}
		var r Run
		if json.Unmarshal(b, &r) != nil {
			continue
		}
		if workspace != "" && r.Workspace != workspace {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.After(out[j].Started) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func liveState(st string) bool { return st == "running" || st == "paused" || st == "idle" }

// MarkInterrupted flags runs that were still live when the app last quit.
func (s *Store) MarkInterrupted() int {
	runs, _ := s.Runs("", 0)
	n := 0
	for _, r := range runs {
		if liveState(r.State) {
			if r.Owner != 0 && r.Owner != os.Getpid() && appAlive(r.Owner) {
				continue // another Flow Studio window is running it
			}
			if s.EndRun(r, "interrupted", "the app closed during the run", nil) == nil {
				n++
			}
		}
	}
	return n
}

// Orphaned reports whether r is recorded as live but no Flow Studio runs it
// any more: the process that ran it is gone, or it is this one and
// live(r.ID) is false (the run stopped without saving its end). A run
// younger than grace is not judged: it may be starting.
func Orphaned(r Run, live func(string) bool, grace time.Duration) bool {
	if !liveState(r.State) {
		return false
	}
	if r.Owner != 0 && r.Owner != os.Getpid() {
		return !appAlive(r.Owner)
	}
	return !live(r.ID) && time.Since(r.Started) >= grace
}

// EndRun records the end of a run that cannot record it itself: its state
// and reason, and a run.end event, without which its views show it running.
// publish, when given, also sends the event to open views (it numbers it).
func (s *Store) EndRun(r Run, state, reason string, publish func(bus.Event) bus.Event) error {
	r.State, r.Reason, r.Ended = state, reason, time.Now()
	if err := s.SaveRun(r); err != nil {
		return err
	}
	evs, _ := s.Events(r.ID)
	if n := len(evs); n > 0 && evs[n-1].Type == "run.end" {
		return nil
	}
	e := bus.Event{TS: time.Now(), RunID: r.ID, Step: r.Step, Type: "run.end", Summary: "Run " + state + ": " + reason,
		Data: map[string]any{"state": state, "reason": reason}}
	if publish != nil {
		e = publish(e)
	} else if n := len(evs); n > 0 {
		e.Seq = evs[n-1].Seq + 1
	}
	return s.Append(e)
}

// Ledger appends a usage entry.
func (s *Store) Ledger(e LedgerEntry) error {
	return s.reportWrite("record usage of run "+e.RunID, s.ledger(e))
}

func (s *Store) ledger(e LedgerEntry) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(s.dir, "usage.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err = f.Write(append(b, '\n')); err != nil {
		return err
	}
	return s.dbLedger(e)
}

// LedgerEntries reads the whole usage ledger.
func (s *Store) LedgerEntries() ([]LedgerEntry, error) {
	if s.db != nil {
		return s.dbLedgerEntries()
	}
	return s.fileLedger()
}

func (s *Store) fileLedger() ([]LedgerEntry, error) {
	f, err := os.Open(filepath.Join(s.dir, "usage.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []LedgerEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e LedgerEntry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	return out, sc.Err()
}

// Replay re-emits a recorded run with its original pacing divided by speed
// (speed <= 0 means as fast as possible).
func (s *Store) Replay(ctx context.Context, runID string, speed float64, emit func(bus.Event)) error {
	evs, err := s.Events(runID)
	if err != nil {
		return err
	}
	for i, e := range evs {
		if i > 0 && speed > 0 {
			d := time.Duration(float64(e.TS.Sub(evs[i-1].TS)) / speed)
			if d > 2*time.Second {
				d = 2 * time.Second
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d):
			}
		}
		emit(e)
	}
	return nil
}

// Redactor removes token-shaped strings and registered secret values,
// with their common encodings (redact.go).
type Redactor struct {
	mu      sync.RWMutex
	secrets map[string]struct{}
	forms   []string       // every masked form, longest first
	wrapped *regexp.Regexp // the forms with a line break anywhere inside
}

// tokenRE: token-shaped strings, the same rules secret_scan reports.
var tokenRE = secretscan.Tokens

// NewRedactor returns a redactor with only the built-in patterns.
func NewRedactor() *Redactor { return &Redactor{secrets: map[string]struct{}{}} }

// Add registers secret values (values shorter than 4 chars are ignored).
func (r *Redactor) Add(vals ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	added := false
	for _, v := range vals {
		if _, ok := r.secrets[v]; len(v) >= 4 && !ok {
			r.secrets[v] = struct{}{}
			added = true
		}
	}
	if added {
		r.forms, r.wrapped = secretForms(r.secrets)
	}
}

// String redacts one string.
func (r *Redactor) String(s string) string {
	s = tokenRE.ReplaceAllString(s, "[REDACTED]")
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, v := range r.forms {
		if strings.Contains(s, v) {
			s = strings.ReplaceAll(s, v, "[REDACTED]")
		}
	}
	if r.wrapped != nil && strings.ContainsAny(s, "\r\n") && mayHoldWrapped(s, r.forms) {
		s = r.wrapped.ReplaceAllString(s, "[REDACTED]")
	}
	return s
}

// Event redacts the summary and every string in Data, recursively.
func (r *Redactor) Event(e *bus.Event) {
	e.Summary = r.String(e.Summary)
	if e.Data != nil {
		nd := make(map[string]any, len(e.Data))
		for k, v := range e.Data {
			nd[k] = r.value(v)
		}
		e.Data = nd
	}
}

func (r *Redactor) value(v any) any {
	switch t := v.(type) {
	case string:
		return r.String(t)
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, x := range t {
			m[k] = r.value(x)
		}
		return m
	case []any:
		a := make([]any, len(t))
		for i, x := range t {
			a[i] = r.value(x)
		}
		return a
	case []string:
		a := make([]string, len(t))
		for i, x := range t {
			a[i] = r.String(x)
		}
		return a
	}
	return v
}
