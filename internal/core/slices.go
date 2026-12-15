package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/workflow"
)

// The slice board (Modernize, Migrate): the slices slices.md lists, in
// order, each with whether it is done (ticked) and what its check found
// (verify-S<n>.md or compare-S<n>.md). Slices are grouped by capability
// ("## C1 Money type" above them): the check commits a capability once
// its last slice passes, and records the commit ("Commit: <hash>").

// Slice is one slice of the work.
type Slice struct {
	N       int    `json:"n"`
	Name    string `json:"name"`
	Detail  string `json:"detail,omitempty"`
	Done    bool   `json:"done"`              // ticked in slices.md
	Check   string `json:"check,omitempty"`   // its check's file
	Verdict string `json:"verdict,omitempty"` // VERIFIED, MATCH…
	Passed  bool   `json:"passed"`
	// Capability is the heading the slice is under ("C1 Money type"), or
	// "" when slices.md has none
	Capability string `json:"capability,omitempty"`
	Commit     string `json:"commit,omitempty"` // the capability's commit, from its check
	// Aside: its check failed and it was set aside to revisit later
	// ("Revisit: later" in its check, setAsideLine); Next slice goes on
	// past it until it is revisited
	Aside bool `json:"aside,omitempty"`
}

// setAsideLine marks a failed slice's check as set aside to revisit.
const setAsideLine = "Revisit: later"

// "- [x] S3 Orders module: scope …" (the name ends at the first ':' or
// ' - ')
var sliceLineRE = regexp.MustCompile(`^\s*[-*]\s*\[( |x|X)\]\s*\**S(\d+)\**[.:)]?\s*(.*)$`)

// "## C2 Discount rules" (or "### C2: …"): the capability of the slices
// under it
var capabilityRE = regexp.MustCompile(`^#{2,4}\s+\**(C\d+)\**[.:)]?\s*(.*)$`)

// "Commit: 4f2a9c1" (or **Commit:** `4f2a9c1…`) in a slice's check
var commitRE = regexp.MustCompile(`(?mi)^\W*commit\W*:?\W*([0-9a-f]{7,40})\b`)

func readSlices(dir string) []Slice {
	b, err := os.ReadFile(filepath.Join(dir, "slices.md"))
	if err != nil {
		return nil
	}
	var out []Slice
	seen := map[int]bool{}
	capability := ""
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimRight(line, "\r")
		if c := capabilityRE.FindStringSubmatch(line); c != nil {
			capability = strings.TrimSpace(c[1] + " " + strings.TrimSpace(strings.Trim(c[2], "*")))
			continue
		}
		m := sliceLineRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		if seen[n] {
			continue
		}
		seen[n] = true
		s := Slice{N: n, Done: m[1] != " ", Capability: capability}
		rest := strings.TrimSpace(strings.Trim(m[3], "*"))
		s.Name, s.Detail = rest, ""
		for _, sep := range []string{": ", " - ", " — "} {
			if a, d, ok := strings.Cut(rest, sep); ok {
				s.Name, s.Detail = strings.TrimSpace(strings.Trim(a, "*")), strings.TrimSpace(d)
				break
			}
		}
		for _, f := range []string{fmt.Sprintf("compare-S%d.md", n), fmt.Sprintf("verify-S%d.md", n)} {
			c, err := os.ReadFile(filepath.Join(dir, f))
			if err != nil {
				continue
			}
			s.Check = f
			if v := verdictRE.FindAllStringSubmatch(string(c), -1); len(v) > 0 {
				s.Verdict = v[len(v)-1][1]
				s.Passed = !strings.HasPrefix(s.Verdict, "NOT") && s.Verdict != "MISMATCH"
			}
			if c := commitRE.FindStringSubmatch(string(c)); c != nil {
				s.Commit = c[1]
			}
			s.Aside = !s.Passed && strings.Contains(string(c), setAsideLine)
			break
		}
		out = append(out, s)
	}
	return out
}

// SliceProgress is how far a sliced track's work under way has got
// (slices.md in its folder): for the Run page and the Next slice button.
type SliceProgress struct {
	Folder string  `json:"folder,omitempty"` // changes/NNN-<name>, "" before Plan slices made one
	Slices []Slice `json:"slices"`
	Done   int     `json:"done"`   // ticked
	Passed int     `json:"passed"` // checked and passed
	Left   int     `json:"left"`
	Next   *Slice  `json:"next,omitempty"` // the first not ticked
	// Work is the slice Next slice works on (sliceToWork), and Why says
	// why: "fix" (its check failed), "finish" (done, not checked yet) or
	// "next"
	Work *Slice `json:"work,omitempty"`
	Why  string `json:"why,omitempty"`
	// Aside: the failed slices set aside to revisit
	Aside []Slice `json:"aside,omitempty"`
}

// sliceToWork picks the slice Next slice works on. Next slice ticks a
// slice before Verify slice checks it, so "the first not ticked" skipped
// a slice whose check failed, and a rerun of Next slice (Request changes)
// started the next slice instead of finishing its own: the person ran the
// same slice again and again. In order:
//   - "fix": the first slice whose check failed, ticked or not (Next slice
//     leaves a slice it could not finish unticked), unless it was set
//     aside to revisit later;
//   - "finish": the last slice ticked, when it has no check yet (Next
//     slice did it, Verify slice has not run);
//   - "next": the first slice not ticked.
func sliceToWork(ss []Slice) (*Slice, string) {
	last := -1
	for i, s := range ss {
		// ticked or not: a slice Next slice could not finish (it does not
		// compile) is not ticked, and its check failed; taken as the next
		// slice, it was started again and again
		if s.Check != "" && !s.Passed && !s.Aside {
			return &ss[i], "fix"
		}
		if s.Done {
			last = i
		}
	}
	if last >= 0 && ss[last].Check == "" {
		return &ss[last], "finish"
	}
	for i, s := range ss {
		if !s.Done && !s.Aside {
			return &ss[i], "next"
		}
	}
	return nil, ""
}

// SliceProgress reads the slices of the work under way; an empty result
// for a track not done in slices, or before slices.md exists.
func (h *Hub) SliceProgress() (SliceProgress, error) {
	root, err := h.need()
	if err != nil {
		return SliceProgress{}, err
	}
	h.mu.RLock()
	track, project := workflow.TrackOf(h.wf.ID), h.profile.SpecProject
	h.mu.RUnlock()
	t := workflow.TrackByID(track)
	var p SliceProgress
	if t == nil || t.SliceFrom == "" {
		return p, nil
	}
	dir := filepath.Join(root, filepath.FromSlash(project))
	folder := currentWork(dir, t.Folder)
	if folder == "" {
		return p, nil
	}
	p.Folder = t.Folder + "/" + folder
	p.Slices = readSlices(filepath.Join(dir, t.Folder, folder))
	for i := range p.Slices {
		s := &p.Slices[i]
		switch {
		case s.Done:
			p.Done++
			if s.Passed {
				p.Passed++
			}
		case s.Aside: // not finished, set aside: not left either
		default:
			p.Left++
			if p.Next == nil {
				n := *s
				p.Next = &n
			}
		}
	}
	for _, s := range p.Slices {
		if s.Aside {
			p.Aside = append(p.Aside, s)
		}
	}
	if w, why := sliceToWork(p.Slices); w != nil {
		c := *w
		p.Work, p.Why = &c, why
	}
	return p, nil
}

// SetSliceAside sets slice n's failed check aside to revisit later (Next
// slice goes on past it), or takes it back (aside false: Next slice fixes
// it next). n 0 with aside false revisits every slice set aside.
func (h *Hub) SetSliceAside(n int, aside bool) (SliceProgress, error) {
	p, err := h.SliceProgress()
	if err != nil {
		return p, err
	}
	if p.Folder == "" {
		return p, errors.New("no slices yet")
	}
	root, _ := h.need()
	h.mu.RLock()
	dir := filepath.Join(root, filepath.FromSlash(h.profile.SpecProject), filepath.FromSlash(p.Folder))
	h.mu.RUnlock()
	found := false
	for _, s := range p.Slices {
		if n != 0 && s.N != n {
			continue
		}
		if n == 0 && !s.Aside {
			continue
		}
		found = true
		if s.Check == "" || s.Passed {
			return p, fmt.Errorf("S%d has no failed check to set aside", s.N)
		}
		if err := markAside(filepath.Join(dir, s.Check), aside); err != nil {
			return p, err
		}
	}
	if !found && n != 0 {
		return p, fmt.Errorf("no slice S%d in slices.md", n)
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed"})
	return h.SliceProgress()
}

// markAside adds or removes setAsideLine in a slice's check file.
func markAside(path string, aside bool) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var keep []string
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		if strings.TrimSpace(l) != setAsideLine {
			keep = append(keep, l)
		}
	}
	if aside {
		keep = append(keep, "", setAsideLine)
	}
	return os.WriteFile(path, []byte(strings.Join(keep, "\n")+"\n"), 0o644)
}
