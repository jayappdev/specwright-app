package core

// The audit record (store.AuditEntry): one trail of approvals and admin
// actions that can be exported. Hub methods that approve or change what
// may run add an entry with h.audit. The Spec side keeps its own record
// in each feature (record.jsonl, committed with the spec); AuditRecord
// shows its approvals beside these, marked "spec", so one export covers
// both.

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/user"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/harness"
	"workflowstudio/internal/store"
	"workflowstudio/internal/trace"
)

// AuditQuery picks entries of the audit record.
type AuditQuery struct {
	AllProjects bool   `json:"allProjects,omitempty"` // otherwise this project's, and app-wide ones
	Since       string `json:"since,omitempty"`       // YYYY-MM-DD
	Kind        string `json:"kind,omitempty"`        // an action's first word: permission, tool, flow, admin, secret…
	Text        string `json:"text,omitempty"`
	Limit       int    `json:"limit,omitempty"` // newest first; 0: 500
}

// AuditView is what the Settings screen shows.
type AuditView struct {
	Entries []store.AuditEntry `json:"entries"` // newest first
	Total   int                `json:"total"`   // matching, before the limit
	Intact  bool               `json:"intact"`  // the record's chain is whole
	Problem string             `json:"problem,omitempty"`
}

// specAuditActions are the Spec record's actions that are approvals.
var specAuditActions = []string{harness.Assigned, harness.Approved, harness.ChangesRequested, harness.Rejected,
	harness.Accepted, harness.Waived, harness.Verified, harness.Declined}

var (
	actorOnce sync.Once
	actorName string
)

// localActor is the person at this computer, as the system knows them.
func localActor() string {
	actorOnce.Do(func() {
		if u, err := user.Current(); err == nil {
			actorName = u.Username
		}
		if actorName == "" {
			actorName = os.Getenv("USER")
		}
	})
	return actorName
}

// audit adds an entry for this project (app-wide when appWide).
func (h *Hub) audit(action, subject, decision, detail, run string, appWide ...bool) {
	e := store.AuditEntry{Actor: localActor(), Action: action, Subject: subject, Decision: decision, Detail: detail, Run: run}
	if len(appWide) == 0 || !appWide[0] {
		e.Workspace = h.Root()
	}
	_ = h.Store.Audit(e)
}

// auditBy is audit with a named person (a queue approver).
func (h *Hub) auditBy(by, action, subject, decision, detail string) {
	e := store.AuditEntry{Actor: localActor(), Action: action, Subject: subject, Decision: decision, Detail: detail, Workspace: h.Root()}
	if by = strings.TrimSpace(by); by != "" && by != e.Actor {
		e.Actor = by + " (at " + e.Actor + ")"
	}
	_ = h.Store.Audit(e)
}

// AuditRecord lists the audit record's entries, newest first.
func (h *Hub) AuditRecord(q AuditQuery) (AuditView, error) {
	all, err := h.Store.AuditEntries()
	if err != nil {
		return AuditView{}, err
	}
	v := AuditView{Intact: true}
	if p := store.VerifyAudit(all); p != "" {
		v.Intact, v.Problem = false, p
	}
	es := h.auditMatch(all, q)
	v.Total = len(es)
	lim := q.Limit
	if lim <= 0 {
		lim = 500
	}
	if len(es) > lim {
		es = es[:lim]
	}
	v.Entries = es
	if v.Entries == nil {
		v.Entries = []store.AuditEntry{}
	}
	return v, nil
}

// auditMatch filters the record, adds the Spec record's approvals and
// sorts newest first.
func (h *Hub) auditMatch(all []store.AuditEntry, q AuditQuery) []store.AuditEntry {
	root := h.Root()
	var since time.Time
	if q.Since != "" {
		since, _ = time.ParseInLocation("2006-01-02", q.Since, time.Local)
	}
	es := slices.Clone(all)
	if root != "" {
		es = append(es, h.specAudit(root)...)
	}
	text := strings.ToLower(strings.TrimSpace(q.Text))
	out := es[:0]
	for _, e := range es {
		switch {
		case !q.AllProjects && e.Workspace != "" && e.Workspace != root:
		case !since.IsZero() && e.At.Before(since):
		case q.Kind != "" && !strings.HasPrefix(e.Action, q.Kind+".") && e.Action != q.Kind && !(q.Kind == "spec" && e.Source == "spec"):
		case text != "" && !strings.Contains(strings.ToLower(strings.Join([]string{e.Actor, e.Action, e.Subject, e.Decision, e.Detail, e.Run}, " ")), text):
		default:
			out = append(out, e)
		}
	}
	// oldest first, keeping the record's own order for entries of the same
	// moment, then newest first
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	slices.Reverse(out)
	return out
}

// specAudit is the approvals in this project's Spec records.
func (h *Hub) specAudit(root string) []store.AuditEntry {
	project := h.specDir()
	if project == "" {
		return nil
	}
	paths := map[string]string{"": harness.Path(project, "")}
	for _, f := range trace.Features(project) {
		paths[f.Name] = harness.Path(project, f.Dir)
	}
	var out []store.AuditEntry
	for feature, p := range paths {
		es, _ := harness.Read(p)
		for _, e := range es {
			if !slices.Contains(specAuditActions, e.Action) {
				continue
			}
			subject := strings.Trim(strings.Join([]string{feature, e.Step, e.Doc, e.Item}, " "), " ")
			if e.Version != "" {
				subject += " v" + e.Version
			}
			detail := e.Description
			if e.Action == harness.Assigned {
				detail = strings.TrimSpace(fmt.Sprintf("responsible %s; approver %s. %s", strings.Join(e.Responsible, ", "), e.Approver, detail))
			}
			out = append(out, store.AuditEntry{At: e.At, Workspace: root, Actor: e.Person, Action: "spec." + e.Action,
				Subject: subject, Detail: detail, Run: e.Run, Source: "spec"})
		}
	}
	return out
}

// WriteAudit writes the entries a query picks (all of them, oldest first)
// to path as CSV or JSON lines.
func (h *Hub) WriteAudit(path string, q AuditQuery, format string) (int, error) {
	if strings.TrimSpace(path) == "" {
		return 0, errors.New("choose where to save the record")
	}
	all, err := h.Store.AuditEntries()
	if err != nil {
		return 0, err
	}
	es := h.auditMatch(all, q)
	slices.Reverse(es)
	var b strings.Builder
	switch format {
	case "jsonl":
		for _, e := range es {
			j, _ := json.Marshal(e)
			b.Write(j)
			b.WriteByte('\n')
		}
	case "csv", "":
		w := csv.NewWriter(&b)
		_ = w.Write([]string{"time", "project", "who", "action", "subject", "decision", "detail", "run", "source", "hash"})
		for _, e := range es {
			_ = w.Write([]string{e.At.Local().Format(time.RFC3339), e.Workspace, csvSafe(e.Actor), e.Action, csvSafe(e.Subject), e.Decision, csvSafe(e.Detail), e.Run, textOr(e.Source, "app"), e.Hash})
		}
		w.Flush()
	default:
		return 0, fmt.Errorf("export as csv or jsonl, not %q", format)
	}
	if err := fsutil.WriteFileAtomic(path, []byte(b.String()), 0o600); err != nil {
		return 0, err
	}
	h.audit("audit.exported", path, "", fmt.Sprintf("%d entries as %s", len(es), textOr(format, "csv")), "")
	return len(es), nil
}

// csvSafe keeps a spreadsheet from reading a cell as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + s
	}
	return s
}
