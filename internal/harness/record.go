package harness

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Actions of the record.
const (
	Assigned         = "assigned"          // the step's responsible people and approver were named
	Created          = "created"           // a document's first version
	Changed          = "changed"           // a document or item changed
	Removed          = "removed"           // an item left the documents
	Reviewed         = "reviewed"          // a supporting persona reviewed a draft
	Approved         = "approved"          // a named person approved a step or document
	ChangesRequested = "changes-requested" // a named person asked for changes
	Rejected         = "rejected"          // a named person rejected a step
	Published        = "published"         // sent to Confluence (later)
	Proposed         = "proposed"          // an item proposed as superseded or obsolete
	Declined         = "declined"          // a proposal declined
	SupersededAct    = "superseded"        // an item confirmed superseded
	ObsoleteAct      = "obsolete"          // an item confirmed obsolete
	Accepted         = "accepted"          // a queue item accepted
	Waived           = "waived"            // a queue item waived
	Verified         = "verified"          // a requirement signed off by QA
	Consulted        = "consulted"         // a run's persona, and the knowledge bases its prompt drew on
	PersonaChanged   = "persona-changed"   // a persona saved, its knowledge bases set, or reset to the built-in
	Answered         = "answered"          // a person answered a step's open question
)

// Entry is one event of the record. The record is add-only: entries are
// never changed or removed.
type Entry struct {
	At      time.Time `json:"at"`
	Version string    `json:"version,omitempty"` // the document's version
	Step    string    `json:"step,omitempty"`
	Persona string    `json:"persona,omitempty"` // the step's lead persona
	// PersonaVersion: the persona's id@version and hash, on the entries of
	// a run and its approval
	PersonaVersion string `json:"personaVersion,omitempty"`
	Person         string `json:"person,omitempty"` // who did it ("AI" for a run's own changes)
	Item           string `json:"item,omitempty"`   // FR-012, T014…
	Action         string `json:"action"`
	Description    string `json:"description,omitempty"`
	Run            string `json:"run,omitempty"`
	Doc            string `json:"doc,omitempty"`
	Hash           string `json:"hash,omitempty"` // the document's hash (Doc) or the item's
	// Assigned (and kept on an approval): the step's people
	Responsible []string `json:"responsible,omitempty"`
	Approver    string   `json:"approver,omitempty"`
	Waiver      string   `json:"waiver,omitempty"` // Plan: who approves waivers ("" = the approver)
}

// FileName is a feature's record, next to its spec and trace.json
// (committed with them: it is part of the audit trail).
const FileName = "record.jsonl"

// Path is the record for a feature folder (relative to the project), or
// the project's own (the constitution's) when dir is "".
func Path(project, dir string) string {
	if dir == "" {
		return filepath.Join(project, ".specify", "memory", FileName)
	}
	return filepath.Join(project, filepath.FromSlash(dir), FileName)
}

var mu sync.Mutex

// Append adds entries to a record.
func Append(path string, es ...Entry) error {
	if len(es) == 0 {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, e := range es {
		if e.At.IsZero() {
			e.At = time.Now().UTC().Truncate(time.Second)
		}
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		if _, err := f.Write(append(b, '\n')); err != nil {
			return err
		}
	}
	return nil
}

// Read reads a record, oldest first (none when there is no file). A line
// that is not valid JSON is an error: the record is never repaired silently.
func Read(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := []Entry{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for n := 1; sc.Scan(); n++ {
		ln := strings.TrimSpace(sc.Text())
		if ln == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(ln), &e); err != nil {
			return out, fmt.Errorf("%s line %d is not valid JSON: %v", filepath.Base(path), n, err)
		}
		if e.Persona != "" { // a persona renamed since
			if n := CurrentID(e.Persona); n != e.Persona {
				e.PersonaVersion = strings.Replace(e.PersonaVersion, e.Persona+"@", n+"@", 1)
				e.Persona = n
			}
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// ---- assignments ----

// Assignment is who is responsible for a step and who approves it.
type Assignment struct {
	Step        string    `json:"step"`
	Responsible []string  `json:"responsible"`
	Approver    string    `json:"approver"`
	Waiver      string    `json:"waiver,omitempty"`
	At          time.Time `json:"at,omitzero"`
	By          string    `json:"by,omitempty"`
}

// AssignmentOf is a step's latest assignment (empty when none).
func AssignmentOf(es []Entry, step string) Assignment {
	a := Assignment{Step: step, Responsible: []string{}}
	for _, e := range es {
		if e.Action == Assigned && e.Step == step {
			a.Responsible, a.Approver, a.Waiver, a.At, a.By = append([]string{}, e.Responsible...), e.Approver, e.Waiver, e.At, e.Person
		}
	}
	return a
}

// ---- documents and versions ----

// Doc is where a document stands: its version, and its last approval.
type Doc struct {
	Doc     string `json:"doc"`
	Version string `json:"version"` // "" = not recorded yet
	Hash    string `json:"hash,omitempty"`
	// the last approval
	ApprovedVersion string    `json:"approvedVersion,omitempty"`
	ApprovedBy      string    `json:"approvedBy,omitempty"`
	ApprovedAt      time.Time `json:"approvedAt,omitzero"`
	ApprovedHash    string    `json:"approvedHash,omitempty"`
	// Stale: changed since it was approved; it must be approved again
	Stale bool `json:"stale"`
}

type ver struct{ major, minor int }

func (v ver) String() string { return fmt.Sprintf("%d.%d", v.major, v.minor) }

// DocOf replays a document's entries: 0.1, 0.2… while drafting; 1.0 when
// first approved; 1.1, 1.2… for each later change, each approved again.
func DocOf(es []Entry, doc string) Doc { return replay(es, doc, nil) }

// replay replays a document's entries, calling approved (when set) with
// each approval and the version it approved.
func replay(es []Entry, doc string, approvedFn func(version string, e Entry)) Doc {
	d := Doc{Doc: doc}
	var v ver
	approved := false // the current version is approved
	for _, e := range es {
		if e.Doc != doc || e.Item != "" {
			continue
		}
		switch e.Action {
		case Created, Changed:
			if e.Hash == d.Hash && d.Version != "" {
				continue
			}
			v.minor++
			approved = false
			d.Version, d.Hash = v.String(), e.Hash
		case Approved:
			if !approved && v.major == 0 {
				v = ver{1, 0}
			}
			approved = true
			d.Version, d.Hash = v.String(), firstNonEmpty(e.Hash, d.Hash)
			d.ApprovedVersion, d.ApprovedBy, d.ApprovedAt, d.ApprovedHash = d.Version, e.Person, e.At, d.Hash
			if approvedFn != nil {
				approvedFn(d.Version, e)
			}
		}
	}
	d.Stale = d.ApprovedHash != "" && d.Hash != d.ApprovedHash
	return d
}

// NextVersion is the version a change to the document would get.
func NextVersion(d Doc) string {
	var v ver
	fmt.Sscanf(d.Version, "%d.%d", &v.major, &v.minor)
	v.minor++
	return v.String()
}

// ApprovalVersion is the version an approval now would give.
func ApprovalVersion(d Doc) string {
	if d.ApprovedVersion == "" {
		return "1.0"
	}
	return d.Version
}

// ---- hashing ----

var (
	controlRE  = regexp.MustCompile(`(?m)^## Document control\s*$`)
	nextH2RE   = regexp.MustCompile(`(?m)^## `)
	checkboxRE = regexp.MustCompile(`(?m)^(\s*[-*]\s+)\[[xX ]\]`)
)

// DocHash is a document's hash for approvals: its Document control section
// (which approvals write) and its task check boxes (which Implement ticks)
// are left out, as are differences in spacing.
func DocHash(text string) string {
	text = strings.ReplaceAll(withoutControl(text), "\r\n", "\n")
	text = checkboxRE.ReplaceAllString(text, "$1[ ]")
	h := sha256.Sum256([]byte(strings.Join(strings.Fields(text), " ")))
	return hex.EncodeToString(h[:8])
}

func withoutControl(text string) string {
	loc := controlRE.FindStringIndex(text)
	if loc == nil {
		return text
	}
	rest := text[loc[1]:]
	if n := nextH2RE.FindStringIndex(rest); n != nil {
		return text[:loc[0]] + rest[n[0]:]
	}
	return strings.TrimRight(text[:loc[0]], "\n") + "\n"
}

// ControlTable is the Document control section for a document: one row
// per approved version, and the current draft when it is not approved.
func ControlTable(es []Entry, doc string) string {
	var b strings.Builder
	b.WriteString("## Document control\n\n")
	b.WriteString("_Written by Workflow Studio when a version is approved; edit the record, not this table._\n\n")
	b.WriteString("| Version | Date | Persona | Author | Approver | Summary |\n| --- | --- | --- | --- | --- | --- |\n")
	cell := func(s string) string {
		s = strings.ReplaceAll(strings.ReplaceAll(s, "|", `\|`), "\n", " ")
		if s == "" {
			return "—"
		}
		return s
	}
	d := replay(es, doc, func(v string, e Entry) {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", v, e.At.UTC().Format("2006-01-02"), cell(RoleName(e.Persona)),
			cell(strings.Join(e.Responsible, ", ")), cell(e.Person), cell(e.Description))
	})
	if d.Version != "" && d.Version != d.ApprovedVersion {
		fmt.Fprintf(&b, "| %s | %s | — | — | — | Draft, not approved |\n", d.Version, time.Now().UTC().Format("2006-01-02"))
	}
	return b.String()
}

// WithControl gives a document's text with its Document control section
// replaced (or added at the end).
func WithControl(text, table string) string {
	body := strings.TrimRight(withoutControl(text), "\n")
	return body + "\n\n" + strings.TrimRight(table, "\n") + "\n"
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}
