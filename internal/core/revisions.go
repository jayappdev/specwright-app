package core

// Revising a work's documents after the fact, from a chat about it
// (workrecord.go): the AI proposes (propose_revision), a person applies or
// declines it in the app. Applying writes the document only if it has not
// changed since the proposal, keeps the text it replaced in the
// proposal, records the change in the work's record (a new version of the
// document: a Feature document approved before must be approved again) and
// names the documents written after it, which may now be out of date.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/harness"
)

const revisionsDir = apphome.ProjectDirName + "/revisions"

// Revision is a proposed change to a work's document.
type Revision struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	Work   string    `json:"work"` // the work's folder, workspace-relative
	Kind   string    `json:"kind"` // the work's kind
	Doc    string    `json:"doc"`  // the document, workspace-relative
	Reason string    `json:"reason"`
	Run    string    `json:"run,omitempty"` // the chat that proposed it
	Before string    `json:"before"`        // the document's text when proposed
	After  string    `json:"after"`
	State  string    `json:"state"` // pending | applied | declined
	By     string    `json:"by,omitempty"`
	When   time.Time `json:"when,omitzero"`
	// Later: the work's documents written after this one, to check
	Later []string `json:"later,omitempty"`
}

// RevisionEdit replaces one exact passage.
type RevisionEdit struct {
	Old string `json:"old"`
	New string `json:"new"`
}

func revisionPath(root, id string) string {
	return filepath.Join(root, filepath.FromSlash(revisionsDir), id+".json")
}

// ProposeRevision answers propose_revision: it checks the edits apply and
// keeps the proposal for a person to decide. Nothing is written to the
// document.
func (h *Hub) ProposeRevision(ref, doc, reason string, edits []RevisionEdit, text string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(reason) == "" {
		return "", errors.New("say why the document should change (reason)")
	}
	w, err := h.resolveWork(ref)
	if err != nil {
		return "", err
	}
	docRel := strings.Trim(filepath.ToSlash(strings.TrimSpace(doc)), "/")
	if !strings.HasPrefix(docRel, w.Ref+"/") {
		docRel = w.Ref + "/" + docRel
	}
	abs := filepath.Join(root, filepath.FromSlash(docRel))
	in, err := filepath.Rel(w.abs, abs)
	if err != nil || strings.HasPrefix(in, "..") {
		return "", fmt.Errorf("%s is not one of %s's documents", doc, w.Ref)
	}
	if filepath.Base(abs) == harness.FileName {
		return "", errors.New("the record is add-only: it is never revised")
	}
	switch strings.ToLower(filepath.Ext(abs)) {
	case ".md", ".json", ".yaml", ".yml":
	default:
		return "", errors.New("only the work's documents (Markdown, JSON, YAML) can be revised here; code changes go through a workflow step")
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return "", fmt.Errorf("%s: %w (to add a document, ask the person to run the step that writes it)", docRel, err)
	}
	before := string(b)
	after := before
	switch {
	case len(edits) > 0:
		for i, e := range edits {
			if e.Old == "" {
				return "", fmt.Errorf("edit %d: old is empty", i+1)
			}
			if n := strings.Count(after, e.Old); n != 1 {
				return "", fmt.Errorf("edit %d: its old text is in %s %d times; it must be there exactly once (give more of the text around it)", i+1, path.Base(docRel), n)
			}
			after = strings.Replace(after, e.Old, e.New, 1)
		}
	case text != "":
		after = text
	default:
		return "", errors.New("give edits (old and new text) or the whole new text")
	}
	if after == before {
		return "", errors.New("the revision changes nothing")
	}
	if strings.HasSuffix(abs, ".json") && !json.Valid([]byte(after)) {
		return "", errors.New("the revised JSON is not valid")
	}
	r := Revision{ID: "rev-" + randHex(4), At: time.Now(), Work: w.Ref, Kind: w.Kind, Doc: docRel, Reason: strings.TrimSpace(reason),
		Before: before, After: after, State: "pending"}
	if a := h.activeRun(); a != nil {
		r.Run = a.Session.ID
	}
	if err := saveRevision(root, r); err != nil {
		return "", err
	}
	h.Bus.Publish(bus.Event{Type: "revision.proposed", Summary: "A revision of " + path.Base(docRel) + " waits for you: " + r.Reason})
	return fmt.Sprintf("Proposed %s: %s (%s). It is NOT applied: the person reviews the change in the app and applies or declines it. Do not edit the file yourself; tell the person what you proposed and why.", r.ID, docRel, changedLines(before, after)), nil
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func saveRevision(root string, r Revision) error {
	p := revisionPath(root, r.ID)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

func loadRevision(root, id string) (Revision, error) {
	var r Revision
	if strings.ContainsAny(id, `/\.`) {
		return r, fmt.Errorf("no revision %q", id)
	}
	b, err := os.ReadFile(revisionPath(root, id))
	if err != nil {
		return r, fmt.Errorf("no revision %q", id)
	}
	return r, json.Unmarshal(b, &r)
}

// changedLines says how many lines a revision changes.
func changedLines(before, after string) string {
	a, b := strings.Split(before, "\n"), strings.Split(after, "\n")
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	j := 0
	for j < len(a)-i && j < len(b)-i && a[len(a)-1-j] == b[len(b)-1-j] {
		j++
	}
	return fmt.Sprintf("%d line(s) out, %d in", len(a)-i-j, len(b)-i-j)
}

// Revisions lists the proposals: pending first, then the last decided
// (newest first); work limits them to one work.
func (h *Hub) Revisions(work string) ([]Revision, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	fs, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(revisionsDir), "*.json"))
	var out []Revision
	for _, f := range fs {
		r, err := loadRevision(root, strings.TrimSuffix(filepath.Base(f), ".json"))
		if err != nil || work != "" && r.Work != work {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].State == "pending") != (out[j].State == "pending") {
			return out[i].State == "pending"
		}
		return out[i].At.After(out[j].At)
	})
	n := 0
	for i, r := range out {
		if r.State != "pending" {
			if n++; n > 20 {
				out = out[:i]
				break
			}
		}
	}
	return out, nil
}

// ApplyRevision writes a pending revision, as by (git's user.name when
// empty), and records it.
func (h *Hub) ApplyRevision(id, by string) (Revision, error) {
	root, err := h.need()
	if err != nil {
		return Revision{}, err
	}
	r, err := loadRevision(root, id)
	if err != nil {
		return r, err
	}
	if r.State != "pending" {
		return r, fmt.Errorf("%s was %s already", r.ID, r.State)
	}
	abs := filepath.Join(root, filepath.FromSlash(r.Doc))
	cur, err := os.ReadFile(abs)
	if err != nil {
		return r, err
	}
	if string(cur) != r.Before {
		return r, fmt.Errorf("%s changed since the revision was proposed: decline it and ask again", path.Base(r.Doc))
	}
	if err := os.WriteFile(abs, []byte(r.After), 0o644); err != nil {
		return r, err
	}
	if by = strings.TrimSpace(by); by == "" {
		by = h.me()
	}
	r.State, r.By, r.When = "applied", by, time.Now()
	r.Later = laterDocs(root, r)
	h.recordRevision(r)
	if err := saveRevision(root, r); err != nil {
		return r, err
	}
	if r.Kind == "baseline" {
		go h.indexBaseline() // the baseline's knowledge base, and the code map read afresh
	}
	h.Bus.Publish(bus.Event{Type: "revision.decided", Summary: "Revised " + path.Base(r.Doc) + ": " + r.Reason})
	return r, nil
}

// DeclineRevision declines a pending revision.
func (h *Hub) DeclineRevision(id, by string) (Revision, error) {
	root, err := h.need()
	if err != nil {
		return Revision{}, err
	}
	r, err := loadRevision(root, id)
	if err != nil {
		return r, err
	}
	if r.State != "pending" {
		return r, fmt.Errorf("%s was %s already", r.ID, r.State)
	}
	if by = strings.TrimSpace(by); by == "" {
		by = h.me()
	}
	r.State, r.By, r.When = "declined", by, time.Now()
	if err := saveRevision(root, r); err != nil {
		return r, err
	}
	h.Bus.Publish(bus.Event{Type: "revision.decided", Summary: "Declined a revision of " + path.Base(r.Doc)})
	return r, nil
}

// recordRevision: the revision in the work's record, as a new version of
// the document by the person who applied it (a Feature document approved
// before is then out of date until approved again).
func (h *Hub) recordRevision(r Revision) {
	w, err := h.resolveWork(r.Work)
	if err != nil {
		return
	}
	rec := filepath.Join(w.abs, harness.FileName)
	docName := filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(r.Doc, r.Work), "/"))
	step := ""
	if w.Kind == "feature" {
		for _, rule := range harness.Rules {
			if rule.Doc != "" && rule.Doc == docName {
				step = rule.Step
				break
			}
		}
	}
	es, _ := harness.Read(rec)
	d := harness.DocOf(es, docName)
	desc := "Revised after the fact: " + r.Reason
	if r.Run != "" {
		desc += " (proposed in chat " + r.Run + ")"
	}
	_ = harness.Append(rec, harness.Entry{Version: harness.NextVersion(d), Step: step, Person: r.By, Action: harness.Changed, Doc: docName,
		Hash: harness.DocHash(r.After), Run: r.Run, Description: desc})
}

// laterDocs: the work's documents written after the revised one (its
// steps come later), which it may have made out of date.
func laterDocs(root string, r Revision) []string {
	order := []string{"constitution.md", "spec.md", "research.md", "data-model.md", "plan.md", "tasks.md", // Feature
		"current-state.md", "requirements.md", "conventions.md", "index.md", "glossary.md", // the baseline
		"report.md", "change.md", "repro.md", "cause.md", "characterize.md", "inventory.md", "mapping.md", "plan.md", "impact.json", "tasks.md", "slices.md", "cutover.md", "fix.md", "verify.md"}
	name := path.Base(r.Doc)
	at := -1
	for i, n := range order {
		if n == name {
			at = i
		}
	}
	if at < 0 {
		return nil
	}
	dir := path.Dir(r.Doc)
	var out []string
	seen := map[string]bool{}
	for _, n := range order[at+1:] {
		if seen[n] {
			continue
		}
		seen[n] = true
		if fileExists(filepath.Join(root, filepath.FromSlash(path.Join(dir, n)))) {
			out = append(out, n)
		}
	}
	return out
}
