package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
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
}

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
			break
		}
		out = append(out, s)
	}
	return out
}
