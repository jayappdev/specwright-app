package harness

// Reviews: a step's supporting personas review its work in runs of their
// own (read-only), after the lead's run and before a person approves it.
// Each review gives ranked findings; an open CRITICAL finding stops the
// approval until the approver dismisses it with a reason (recorded) or asks
// for changes. The reviews live next to the record, in reviews.json.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Severities, most severe first.
const (
	Critical = "CRITICAL"
	High     = "HIGH"
	Medium   = "MEDIUM"
	Low      = "LOW"
)

// Severities in order.
var Severities = []string{Critical, High, Medium, Low}

// Review states.
const (
	ReviewRunning     = "running"
	ReviewDone        = "done"
	ReviewFailed      = "failed"
	ReviewInterrupted = "interrupted" // the app stopped while it ran
)

// FindingDismissed: the approver set a finding aside, with a reason.
const FindingDismissed = "finding-dismissed"

// Finding is one thing a review found.
type Finding struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Where    string `json:"where,omitempty"`
	Finding  string `json:"finding"`
	Why      string `json:"why,omitempty"`
	Fix      string `json:"fix,omitempty"`
	Owner    string `json:"owner,omitempty"` // who should fix it (a role)
	// Dismissed: set aside by the step's approver
	Dismissed *Dismissal `json:"dismissed,omitempty"`
}

// Dismissal is who set a finding aside, and why.
type Dismissal struct {
	By     string    `json:"by"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// Review is one supporting persona's review of a step's work.
type Review struct {
	ID             string    `json:"id"`
	Step           string    `json:"step"`
	Persona        string    `json:"persona"`
	PersonaName    string    `json:"personaName"`
	PersonaVersion string    `json:"personaVersion,omitempty"` // Ref() and hash, as in the record
	Run            string    `json:"run,omitempty"`            // the lead's run it reviewed
	At             time.Time `json:"at"`
	Ended          time.Time `json:"ended,omitempty"`
	State          string    `json:"state"`
	Summary        string    `json:"summary,omitempty"`
	Findings       []Finding `json:"findings"`
	Error          string    `json:"error,omitempty"`
}

// Counts are a review's open findings by severity.
func (r Review) Counts() map[string]int {
	c := map[string]int{}
	for _, f := range r.Findings {
		if f.Dismissed == nil {
			c[f.Severity]++
		}
	}
	return c
}

// CountText is "1 CRITICAL, 2 MEDIUM" ("no findings" when none are open).
func (r Review) CountText() string {
	c := r.Counts()
	var parts []string
	for _, s := range Severities {
		if c[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c[s], s))
		}
	}
	if len(parts) == 0 {
		return "no open findings"
	}
	return strings.Join(parts, ", ")
}

// ReviewsPath is where a record's reviews are kept (next to it).
func ReviewsPath(record string) string {
	return filepath.Join(filepath.Dir(record), "reviews.json")
}

// LoadReviews reads the reviews (none when the file does not exist).
func LoadReviews(path string) ([]Review, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []Review{}, nil
	}
	if err != nil {
		return nil, err
	}
	var rs []Review
	if err := json.Unmarshal(b, &rs); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return rs, nil
}

// UpdateReviews changes the reviews under a lock and saves them.
func UpdateReviews(path string, change func([]Review) ([]Review, error)) ([]Review, error) {
	mu.Lock()
	defer mu.Unlock()
	rs, err := LoadReviews(path)
	if err != nil {
		return nil, err
	}
	if rs, err = change(rs); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(rs, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return nil, err
	}
	return rs, os.Rename(tmp, path)
}

// LatestReviews are a step's latest review by each persona, in the order
// the reviews started.
func LatestReviews(rs []Review, step string) []Review {
	last := map[string]int{}
	for i, r := range rs {
		if r.Step == step {
			last[r.Persona] = i
		}
	}
	out := []Review{}
	for i, r := range rs {
		if r.Step == step && last[r.Persona] == i {
			out = append(out, r)
		}
	}
	return out
}

// Blocking is why a step's latest reviews stop its approval: a review
// still running, or an open CRITICAL finding.
func Blocking(latest []Review) []string {
	var out []string
	for _, r := range latest {
		if r.State == ReviewRunning {
			out = append(out, "the "+r.PersonaName+" review is still running")
			continue
		}
		for _, f := range r.Findings {
			if f.Severity == Critical && f.Dismissed == nil {
				out = append(out, f.ID+" ("+r.PersonaName+") is CRITICAL: ask for changes, or dismiss it with a reason")
			}
		}
	}
	return out
}

// reviewPrefix gives each persona's findings their own ids (DEV-001).
var reviewPrefix = map[string]string{
	ProductOwner: "PO", Architect: "ARC", Developer: "DEV", DevOps: "OPS", TechDocumentor: "DOC", Reviewer: "REV", QAEngineer: "QA",
}

var fenceRE = regexp.MustCompile("(?s)```(?:json|findings)?[ \\t]*\\n(.*?)```")

// ParseFindings reads a review's answer: its last fenced JSON block,
// {"summary": "...", "findings": [...]} (or the findings alone). Severities
// are normalized (unknown ones count as MEDIUM) and ids given per persona,
// most severe first.
func ParseFindings(persona, text string) (string, []Finding, error) {
	ms := fenceRE.FindAllStringSubmatch(text, -1)
	if len(ms) == 0 {
		return "", nil, errors.New("the review gave no findings block")
	}
	body := strings.TrimSpace(ms[len(ms)-1][1])
	var out struct {
		Summary  string    `json:"summary"`
		Findings []Finding `json:"findings"`
	}
	if strings.HasPrefix(body, "[") {
		if err := json.Unmarshal([]byte(body), &out.Findings); err != nil {
			return "", nil, fmt.Errorf("the findings block is not valid JSON: %w", err)
		}
	} else if err := json.Unmarshal([]byte(body), &out); err != nil {
		return "", nil, fmt.Errorf("the findings block is not valid JSON: %w", err)
	}
	fs := out.Findings[:0]
	for _, f := range out.Findings {
		f.Severity = strings.ToUpper(strings.TrimSpace(f.Severity))
		if !slices.Contains(Severities, f.Severity) {
			f.Severity = Medium
		}
		f.Finding = strings.TrimSpace(f.Finding)
		f.Dismissed = nil
		if f.Finding != "" {
			fs = append(fs, f)
		}
	}
	slices.SortStableFunc(fs, func(a, b Finding) int {
		return slices.Index(Severities, a.Severity) - slices.Index(Severities, b.Severity)
	})
	prefix := firstOr(reviewPrefix[persona], "R")
	for i := range fs {
		fs[i].ID = fmt.Sprintf("%s-%03d", prefix, i+1)
	}
	if fs == nil {
		fs = []Finding{}
	}
	return strings.TrimSpace(out.Summary), fs, nil
}

func firstOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}
