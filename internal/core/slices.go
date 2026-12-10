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
// (verify-S<n>.md or compare-S<n>.md).

// Slice is one slice of the work.
type Slice struct {
	N       int    `json:"n"`
	Name    string `json:"name"`
	Detail  string `json:"detail,omitempty"`
	Done    bool   `json:"done"`              // ticked in slices.md
	Check   string `json:"check,omitempty"`   // its check's file
	Verdict string `json:"verdict,omitempty"` // VERIFIED, MATCH…
	Passed  bool   `json:"passed"`
}

// "- [x] S3 Orders module: scope …" (the name ends at the first ':' or
// ' - ')
var sliceLineRE = regexp.MustCompile(`(?m)^\s*[-*]\s*\[( |x|X)\]\s*\**S(\d+)\**[.:)]?\s*(.*)$`)

func readSlices(dir string) []Slice {
	b, err := os.ReadFile(filepath.Join(dir, "slices.md"))
	if err != nil {
		return nil
	}
	var out []Slice
	seen := map[int]bool{}
	for _, m := range sliceLineRE.FindAllStringSubmatch(string(b), -1) {
		n, _ := strconv.Atoi(m[2])
		if seen[n] {
			continue
		}
		seen[n] = true
		s := Slice{N: n, Done: m[1] != " "}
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
			break
		}
		out = append(out, s)
	}
	return out
}
