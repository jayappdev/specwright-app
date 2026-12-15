package trace

// Superseded and obsolete items (design: docs/design/2026-12-08-spec-
// personas-approvals.md §7). The AI, or a person, proposes that an item is
// superseded by another or obsolete; a person confirms or declines. A
// confirmed item is never deleted: in spec.md its line is struck through
// and tagged, so the documents show it, and every step ignores it.
//
//	- ~~**FR-004**: Orders ship in one parcel.~~ **[OBSOLETE: superseded by FR-012 on 2026-12-08 — CLR-003]**

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/textutil"
)

// Statuses of an item (Item.Status; "" is active).
const (
	Superseded = "superseded"
	Obsolete   = "obsolete"
)

// Proposal states.
const (
	Proposed  = "open"
	Confirmed = "confirmed"
	Declined  = "declined"
)

// Proposal is one item proposed as superseded or obsolete.
type Proposal struct {
	ID           string    `json:"id"` // P-1, P-2…
	Item         string    `json:"item"`
	SupersededBy string    `json:"supersededBy,omitempty"` // "" = obsolete
	Reason       string    `json:"reason"`
	Source       string    `json:"source"` // the step or "you"
	By           string    `json:"by"`     // who proposed it: "AI (clarify)" or a person
	At           time.Time `json:"at"`
	State        string    `json:"state"` // open | confirmed | declined
	DecidedBy    string    `json:"decidedBy,omitempty"`
	DecidedAt    time.Time `json:"decidedAt,omitzero"`
	Note         string    `json:"note,omitempty"`
}

// obsoleteRE: a struck requirement line with its tag. Groups: id, text,
// status (filled by the parser), superseding id, reason.
var obsoleteLineRE = regexp.MustCompile(`^\s*[-*]\s+~~\*\*((?:FR|SC)-\d+):?\*\*:?\s*(.+?)\s*~~\s*\*\*\[OBSOLETE\b:?\s*(.*?)\]\*\*\s*$`)

var supersededRE = regexp.MustCompile(`(?i)superseded by\s+((?:FR|SC)-\d+)`)

// obsoleteLine reads a struck line: id, text, status, superseding id,
// reason (nil when the line is not one).
func obsoleteLine(ln string) []string {
	m := obsoleteLineRE.FindStringSubmatch(ln)
	if m == nil {
		return nil
	}
	status, by, reason := Obsolete, "", m[3]
	if s := supersededRE.FindStringSubmatch(m[3]); s != nil {
		status, by = Superseded, strings.ToUpper(s[1])
	}
	if i := strings.Index(reason, " — "); i >= 0 {
		reason = strings.TrimSpace(reason[i+len(" — "):])
	} else {
		reason = ""
	}
	return []string{m[0], m[1], m[2], status, by, reason}
}

// markedInDoc: the kinds whose status the spec shows (struck lines).
func markedInDoc(kind string) bool { return kind == "requirement" || kind == "criterion" }

// Tag is the tag a struck line carries.
func Tag(status, by, reason string, at time.Time) string {
	t := "OBSOLETE"
	if status == Superseded && by != "" {
		t += ": superseded by " + by
	}
	t += " on " + at.UTC().Format("2006-01-02")
	if r := strings.TrimSpace(strings.ReplaceAll(reason, "]", ")")); r != "" {
		t += " — " + r
	}
	return "**[" + t + "]**"
}

var proposalN = regexp.MustCompile(`^P-(\d+)$`)

// Propose records a proposal. The item must be active, and not already
// proposed; the superseding item, when given, must exist and be active.
func (t *File) Propose(p Proposal) (Proposal, error) {
	p.Item, p.SupersededBy = strings.ToUpper(strings.TrimSpace(p.Item)), strings.ToUpper(strings.TrimSpace(p.SupersededBy))
	it, ok := t.find(p.Item)
	switch {
	case !ok:
		return p, fmt.Errorf("no item %s in this feature", p.Item)
	case !markedInDoc(it.Kind):
		return p, fmt.Errorf("%s is a %s: only requirements (FR) and success criteria (SC) can be marked obsolete", p.Item, it.Kind)
	case !it.Active():
		return p, fmt.Errorf("%s is already %s", p.Item, textutil.FirstNonEmpty(it.Status, "removed"))
	case strings.TrimSpace(p.Reason) == "":
		return p, errors.New("give the reason: the clarification, conflict or change that makes it obsolete")
	}
	if p.SupersededBy != "" {
		if p.SupersededBy == p.Item {
			return p, errors.New("an item cannot supersede itself")
		}
		if by, ok := t.find(p.SupersededBy); !ok || !by.Active() {
			return p, fmt.Errorf("%s does not exist or is not active", p.SupersededBy)
		}
	}
	n := 0
	for _, q := range t.Proposals {
		if q.Item == p.Item && q.State == Proposed {
			return q, fmt.Errorf("%s is already proposed (%s), waiting for a person to confirm", p.Item, q.ID)
		}
		if m := proposalN.FindStringSubmatch(q.ID); m != nil {
			var k int
			fmt.Sscan(m[1], &k)
			n = max(n, k)
		}
	}
	p.ID, p.State = fmt.Sprintf("P-%d", n+1), Proposed
	if p.At.IsZero() {
		p.At = time.Now().UTC().Truncate(time.Second)
	}
	t.Proposals = append(t.Proposals, p)
	return p, nil
}

// DecideProposal confirms or declines an open proposal. Confirming marks
// the item (and returns it); the caller strikes its line in the spec.
func (t *File) DecideProposal(id string, confirm bool, by, note string, at time.Time) (Proposal, Item, error) {
	if strings.TrimSpace(by) == "" {
		return Proposal{}, Item{}, errors.New("say who decides: a person confirms or declines, never the AI")
	}
	for i := range t.Proposals {
		p := &t.Proposals[i]
		if p.ID != id {
			continue
		}
		if p.State != Proposed {
			return *p, Item{}, fmt.Errorf("%s was already %s by %s", p.ID, p.State, p.DecidedBy)
		}
		p.DecidedBy, p.DecidedAt, p.Note = by, at, note
		if !confirm {
			p.State = Declined
			return *p, Item{}, nil
		}
		it, err := t.SetStatus(p.Item, statusOf(p.SupersededBy), p.SupersededBy, p.Reason, by, at)
		if err != nil {
			return *p, Item{}, err
		}
		p.State = Confirmed
		return *p, it, nil
	}
	return Proposal{}, Item{}, fmt.Errorf("no proposal %s", id)
}

func statusOf(supersededBy string) string {
	if supersededBy != "" {
		return Superseded
	}
	return Obsolete
}

// SetStatus marks an item superseded or obsolete.
func (t *File) SetStatus(id, status, supersededBy, reason, by string, at time.Time) (Item, error) {
	for i := range t.Items {
		it := &t.Items[i]
		if it.ID != id {
			continue
		}
		if !it.Active() {
			return *it, fmt.Errorf("%s is already %s", id, textutil.FirstNonEmpty(it.Status, "removed"))
		}
		it.Status, it.SupersededBy, it.Reason, it.StatusBy, it.StatusAt = status, supersededBy, reason, by, at
		return *it, nil
	}
	return Item{}, fmt.Errorf("no item %s", id)
}

func (t *File) find(id string) (Item, bool) {
	for _, it := range t.Items {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

// OpenProposals are the proposals waiting for a decision.
func (t File) OpenProposals() []Proposal {
	var out []Proposal
	for _, p := range t.Proposals {
		if p.State == Proposed {
			out = append(out, p)
		}
	}
	return out
}

// Strike strikes an item's line through in spec.md and tags it, changing
// nothing else. An item whose line is not found is an error.
func Strike(project string, f Feature, it Item) error {
	p := filepath.Join(project, filepath.FromSlash(f.Dir), "spec.md")
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	for i, ln := range lines {
		if obsoleteLineRE.MatchString(ln) {
			continue
		}
		m := reqRE.FindStringSubmatch(strings.TrimRight(ln, "\r"))
		if m == nil || m[1] != it.ID {
			continue
		}
		indent := ln[:len(ln)-len(strings.TrimLeft(ln, " \t"))]
		bullet := strings.TrimLeft(ln, " \t")[:1]
		lines[i] = fmt.Sprintf("%s%s ~~**%s**: %s~~ %s", indent, bullet, it.ID, m[2], Tag(it.Status, it.SupersededBy, it.Reason, it.StatusAt))
		if strings.HasSuffix(ln, "\r") {
			lines[i] += "\r"
		}
		return fsutil.WriteFileAtomic(p, []byte(strings.Join(lines, "\n")), 0o644)
	}
	return fmt.Errorf("%s is not a line of spec.md (\"- **%s**: …\"): strike it through there by hand", it.ID, it.ID)
}
