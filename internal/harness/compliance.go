package harness

// Standards compliance: plan.md's table of the enterprise standards that
// apply, and whether the design complies or departs. The harness refuses
// Plan's approval without it, and while any departure has no waiver
// approved by the named waiver approver.
//
//	## Standards compliance
//
//	| Standard | Status | Reason | Design elements |
//	| --- | --- | --- | --- |
//	| EA-API-01 REST APIs are versioned | complies | /v1 in every path | DES-002 |
//	| EA-DB-03 Approved databases only | departs | Time-series store needed for … | DES-004 |

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

// ComplianceHeading is the section the table is in.
const ComplianceHeading = "Standards compliance"

// Statuses of a standard in the table.
const (
	Complies      = "complies"
	Departs       = "departs"
	NotApplicable = "not applicable"
)

// Actions of the record for waivers.
const (
	WaiverApproved = "waiver-approved"
	WaiverRejected = "waiver-rejected"
)

// Compliance is one row of the table.
type Compliance struct {
	Standard string `json:"standard"`
	Status   string `json:"status"` // complies | departs | not applicable
	Reason   string `json:"reason"`
	Design   string `json:"design,omitempty"`
	// Hash of the standard and the reason: a waiver covers this departure
	// as written; a new reason needs a new waiver
	Hash string `json:"hash"`
	// Waiver: the waiver approved for a departure (nil: none yet)
	Waiver *Entry `json:"waiver,omitempty"`
}

var (
	compHeadRE = regexp.MustCompile(`(?mi)^##+\s+Standards compliance\s*$`)
	nextHeadRE = regexp.MustCompile(`(?m)^##+\s`)
	sepRowRE   = regexp.MustCompile(`^\|?\s*:?-{3,}`)
)

// ParseCompliance reads plan.md's Standards compliance table. found is
// false when the section is missing.
func ParseCompliance(plan string) (rows []Compliance, found bool) {
	plan = strings.ReplaceAll(plan, "\r\n", "\n")
	loc := compHeadRE.FindStringIndex(plan)
	if loc == nil {
		return nil, false
	}
	sec := plan[loc[1]:]
	if n := nextHeadRE.FindStringIndex(sec); n != nil {
		sec = sec[:n[0]]
	}
	header := true
	for _, ln := range strings.Split(sec, "\n") {
		ln = strings.TrimSpace(ln)
		if !strings.HasPrefix(ln, "|") {
			continue
		}
		if sepRowRE.MatchString(ln) {
			continue
		}
		cells := cellsOf(ln)
		if header {
			header = false
			if len(cells) > 0 && strings.EqualFold(cells[0], "standard") {
				continue
			}
		}
		if len(cells) < 3 || cells[0] == "" {
			continue
		}
		c := Compliance{Standard: cells[0], Status: status(cells[1]), Reason: cells[2]}
		if len(cells) > 3 {
			c.Design = cells[3]
		}
		h := sha256.Sum256([]byte(strings.ToLower(strings.Join(strings.Fields(c.Standard+" | "+c.Reason), " "))))
		c.Hash = hex.EncodeToString(h[:6])
		rows = append(rows, c)
	}
	return rows, true
}

func cellsOf(ln string) []string {
	ln = strings.TrimSuffix(strings.TrimPrefix(ln, "|"), "|")
	ln = strings.ReplaceAll(ln, `\|`, "\x00")
	var out []string
	for _, c := range strings.Split(ln, "|") {
		out = append(out, strings.TrimSpace(strings.ReplaceAll(c, "\x00", "|")))
	}
	return out
}

func status(s string) string {
	s = strings.ToLower(strings.Trim(strings.TrimSpace(s), "*_`"))
	switch {
	case strings.HasPrefix(s, "depart"), strings.HasPrefix(s, "deviat"), strings.HasPrefix(s, "non"):
		return Departs
	case strings.HasPrefix(s, "n/a"), strings.HasPrefix(s, "not applicable"):
		return NotApplicable
	case strings.HasPrefix(s, "compl"):
		return Complies
	}
	return s
}

// WithWaivers sets each departure's waiver from the record: the last
// waiver decision for its standard, when it covers the reason as written.
func WithWaivers(rows []Compliance, es []Entry) []Compliance {
	for i := range rows {
		rows[i].Waiver = nil
		if rows[i].Status != Departs {
			continue
		}
		for _, e := range es {
			if e.Step == "plan" && e.Item == rows[i].Standard && (e.Action == WaiverApproved || e.Action == WaiverRejected) {
				e := e
				if e.Hash == rows[i].Hash {
					rows[i].Waiver = &e
				} else {
					rows[i].Waiver = nil // an earlier reason's waiver
				}
			}
		}
	}
	return rows
}

// ComplianceProblems are what keep Plan from being approved: no table,
// rows whose status is not one of the three, departures without an
// approved waiver.
func ComplianceProblems(rows []Compliance, found bool) []string {
	if !found {
		return []string{"plan.md has no \"## Standards compliance\" table: the Architect must list each enterprise standard that applies, and whether the design complies or departs"}
	}
	if len(rows) == 0 {
		return []string{"plan.md's Standards compliance table is empty"}
	}
	var out []string
	for _, r := range rows {
		switch r.Status {
		case Complies, NotApplicable:
		case Departs:
			if r.Waiver == nil || r.Waiver.Action != WaiverApproved {
				out = append(out, r.Standard+": departs, and has no approved waiver")
			}
		default:
			out = append(out, r.Standard+": status \""+r.Status+"\" is not complies, departs or not applicable")
		}
	}
	return out
}
