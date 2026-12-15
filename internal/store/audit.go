package store

// The audit record: approvals (permission answers, flow review decisions,
// tools approved) and admin actions (admin keys, managed tools, standing
// permissions, saved secrets' names), one JSON line each in audit.jsonl in
// the app's data folder. It is add-only, and each entry carries the hash
// of the one before it, so an entry changed or removed later breaks the
// chain (VerifyAudit says where). Values are redacted like run events;
// secret values never reach it, only their names.

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// AuditEntry is one approval or admin action.
type AuditEntry struct {
	At        time.Time `json:"at"`
	Workspace string    `json:"workspace,omitempty"` // the project it concerns ("" for app-wide actions)
	Actor     string    `json:"actor,omitempty"`     // who did it: the computer's user, or a named approver
	Action    string    `json:"action"`              // e.g. permission.answered, tool.approved
	Subject   string    `json:"subject,omitempty"`   // what it was about: a tool, a flow, a key
	Decision  string    `json:"decision,omitempty"`  // allow, deny, accept, stop…
	Detail    string    `json:"detail,omitempty"`
	Run       string    `json:"run,omitempty"`
	Source    string    `json:"source,omitempty"` // "" (this record) or "spec" (a feature's record.jsonl)
	Prev      string    `json:"prev,omitempty"`   // the hash of the entry before
	Hash      string    `json:"hash,omitempty"`
}

const auditFile = "audit.jsonl"

// entryHash is the hash of an entry without its own hash.
func entryHash(e AuditEntry) string {
	e.Hash = ""
	b, _ := json.Marshal(e)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Audit adds an entry to the audit record.
func (s *Store) Audit(e AuditEntry) error {
	return s.reportWrite("record "+e.Action, s.audit(e))
}

func (s *Store) audit(e AuditEntry) error {
	if e.At.IsZero() {
		e.At = time.Now()
	}
	e.At = e.At.UTC().Truncate(time.Millisecond)
	e.Source = ""
	if s.red != nil {
		e.Subject, e.Detail = s.red.String(e.Subject), s.red.String(e.Detail)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(s.dir, auditFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	// the last entry's hash, read from the file each time: the background
	// runner may have added entries since
	if e.Prev, err = lastAuditHash(f); err != nil {
		return err
	}
	e.Hash = entryHash(e)
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if _, err = f.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return err
}

// lastAuditHash reads the hash of a record's last entry from its end.
func lastAuditHash(f *os.File) (string, error) {
	st, err := f.Stat()
	if err != nil || st.Size() == 0 {
		return "", err
	}
	n := min(st.Size(), 64*1024)
	buf := make([]byte, n)
	if _, err := f.ReadAt(buf, st.Size()-n); err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	lines := bytes.Split(bytes.TrimRight(buf, "\n"), []byte("\n"))
	var e AuditEntry
	if err := json.Unmarshal(lines[len(lines)-1], &e); err != nil {
		return "", fmt.Errorf("the audit record's last line cannot be read: %v", err)
	}
	return e.Hash, nil
}

// AuditEntries reads the whole audit record, oldest first.
func (s *Store) AuditEntries() ([]AuditEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readAudit()
}

func (s *Store) readAudit() ([]AuditEntry, error) {
	f, err := os.Open(filepath.Join(s.dir, auditFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []AuditEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4<<20)
	for sc.Scan() {
		var e AuditEntry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	return out, sc.Err()
}

// VerifyAudit checks the record's chain: "" when it is whole, otherwise
// where it breaks.
func VerifyAudit(es []AuditEntry) string {
	prev := ""
	for i, e := range es {
		if e.Prev != prev {
			return fmt.Sprintf("entry %d (%s, %s) does not follow the one before: an entry was removed or changed", i+1, e.At.Format(time.RFC3339), e.Action)
		}
		if entryHash(e) != e.Hash {
			return fmt.Sprintf("entry %d (%s, %s) was changed after it was written", i+1, e.At.Format(time.RFC3339), e.Action)
		}
		prev = e.Hash
	}
	return ""
}
