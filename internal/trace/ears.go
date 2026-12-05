package trace

// The EARS check (design §3.2): every requirement follows precondition →
// trigger → system response, in one of the patterns
//
//	THE SYSTEM SHALL <response>                          ubiquitous
//	WHEN <trigger>, THE SYSTEM SHALL <response>          event
//	WHILE <state>, THE SYSTEM SHALL <response>           state
//	WHERE <feature>, THE SYSTEM SHALL <response>         optional
//	IF <condition>, THEN THE SYSTEM SHALL <response>     unwanted
//	clauses combined in order (WHERE, WHILE, WHEN / IF … THEN), or a
//	timing clause (WITHIN 500 ms of …), before THE SYSTEM SHALL      complex
//
// with the keywords in capitals. It is deterministic: no AI.

import (
	"regexp"
	"strings"
)

// Patterns, as the lint names them.
const (
	Ubiquitous = "ubiquitous"
	Event      = "event"
	State      = "state"
	Optional   = "optional"
	Unwanted   = "unwanted"
	Complex    = "complex"
)

// Finding is one thing the EARS check found in a requirement.
type Finding struct {
	Code    string `json:"code"`  // no-shall, many-shall, no-pattern, order, if-then, where-empty, empty-response, case, vague, within, shall-not, clarify, system-name
	Level   string `json:"level"` // error | warning
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"` // "case": the requirement with its keywords in capitals
}

// EARS is what the check made of a requirement.
type EARS struct {
	Pattern  string    `json:"pattern,omitempty"` // "" when none was recognised
	System   string    `json:"system,omitempty"`  // the subject: "SYSTEM", "VALUATION SERVICE"
	Clauses  []string  `json:"clauses,omitempty"` // the keywords before it, in order: WHERE, WHILE, WHEN, IF, WITHIN
	Response string    `json:"response,omitempty"`
	Findings []Finding `json:"findings,omitempty"`
}

// Errors counts the findings at level error.
func (e EARS) Errors() int {
	n := 0
	for _, f := range e.Findings {
		if f.Level == "error" {
			n++
		}
	}
	return n
}

var (
	shallRE   = regexp.MustCompile(`(?i)\bshall\b`)
	theRE     = regexp.MustCompile(`(?i)\bthe\b`)
	thenEndRE = regexp.MustCompile(`(?i)\bthen\s*$`)
	clauseRE  = regexp.MustCompile(`(?i)(?:^|,\s*)(where|while|when|if|within)\b`)
	thenRE    = regexp.MustCompile(`(?i)\bthen\b`)
	unitRE    = regexp.MustCompile(`(?i)\d+(?:[.,]\d+)?\s*(?:ms|milliseconds?|µs|s|secs?|seconds?|mins?|minutes?|h|hrs?|hours?|days?|weeks?|%)\b`)
	clarifyRE = regexp.MustCompile(`(?i)\[NEEDS CLARIFICATION[^\]]*\]`)
	vagueRE   = regexp.MustCompile(`(?i)\b(fast|quickly|slow|user[- ]friendly|easy|easily|intuitive|appropriate(?:ly)?|as needed|as appropriate|if possible|where possible|etc\.?|and/or|efficient(?:ly)?|robust|flexible|adequate(?:ly)?|sufficient(?:ly)?|reasonable|seamless(?:ly)?|minimal|optimal|state[- ]of[- ]the[- ]art)\b`)
	// the keywords that must be in capitals
	keywordRE = regexp.MustCompile(`(?i)(^|,\s*|\s)(where|while|when|if|then|within)\b`)
)

var clauseRank = map[string]int{"WHERE": 1, "WHILE": 2, "WHEN": 3, "IF": 3}

// Lint checks one requirement's text against EARS. system is the name the
// spec gives the system ("" = only THE SYSTEM).
func Lint(text, system string) EARS {
	var e EARS
	add := func(code, level, msg string) {
		e.Findings = append(e.Findings, Finding{Code: code, Level: level, Message: msg})
	}
	t := strings.TrimSpace(text)
	if m := clarifyRE.FindString(t); m != "" {
		add("clarify", "error", "Open question: "+m+".")
	}
	if n := len(shallRE.FindAllString(t, -1)); n == 0 {
		add("no-shall", "error", "No SHALL: say what the system shall do (THE SYSTEM SHALL …).")
		return e
	} else if n > 1 {
		add("many-shall", "error", "More than one SHALL: one requirement, one response. Split it.")
	}
	sj, ok := subjectOf(t)
	if !ok {
		add("no-pattern", "error", "No “THE <system> SHALL”: write THE SYSTEM SHALL <response>, after any WHERE / WHILE / WHEN / IF clauses.")
		return e
	}
	then := sj.then
	e.System = strings.ToUpper(strings.Join(strings.Fields(t[sj.nameFrom:sj.nameTo]), " "))
	e.Response = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(t[sj.end:]), "."))
	prefix := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(t[:sj.start]), ","))

	// the clauses before the subject, in order
	if prefix != "" {
		starts := clauseRE.FindAllStringSubmatchIndex(prefix, -1)
		if len(starts) == 0 || strings.TrimSpace(prefix[:starts[0][0]]) != "" {
			add("no-pattern", "error", "It starts with neither THE SYSTEM SHALL nor WHERE, WHILE, WHEN, IF or WITHIN.")
		}
		last := 0
		for i, s := range starts {
			kw := strings.ToUpper(prefix[s[2]:s[3]])
			end := len(prefix)
			if i+1 < len(starts) {
				end = starts[i+1][0]
			}
			body := strings.TrimSpace(prefix[s[3]:end])
			e.Clauses = append(e.Clauses, kw)
			if r := clauseRank[kw]; r > 0 {
				if r < last {
					add("order", "error", "Clauses out of order: "+kw+" comes before the "+lastKw(e.Clauses[:len(e.Clauses)-1])+" clause (WHERE, then WHILE, then WHEN or IF).")
				}
				last = max(last, r)
			}
			switch kw {
			case "WHERE":
				if len(strings.Fields(body)) < 2 {
					add("where-empty", "error", "WHERE names no feature: WHERE <the feature or module> is included, …")
				}
			case "WITHIN":
				if !unitRE.MatchString(body) {
					add("within", "warning", "WITHIN has no number and unit: WITHIN 500 ms of …")
				}
			}
		}
		if contains(e.Clauses, "IF") && !then && !thenRE.MatchString(prefix) {
			add("if-then", "error", "IF without THEN: IF <condition>, THEN THE SYSTEM SHALL <response>.")
		}
	}
	switch {
	case len(e.Clauses) == 0 && prefix == "":
		e.Pattern = Ubiquitous
	case len(e.Clauses) == 1:
		e.Pattern = map[string]string{"WHEN": Event, "WHILE": State, "WHERE": Optional, "IF": Unwanted, "WITHIN": Complex}[e.Clauses[0]]
	case len(e.Clauses) > 1:
		e.Pattern = Complex
	}
	if hasErr(e.Findings, "no-pattern") {
		e.Pattern = ""
	}

	resp := strings.ToUpper(e.Response)
	if strings.TrimSpace(e.Response) == "" {
		add("empty-response", "error", "Nothing after SHALL: say what the system does.")
	} else if strings.HasPrefix(resp, "NOT ") {
		add("shall-not", "warning", "Only SHALL NOT: an unwanted-behaviour requirement (IF …, THEN THE SYSTEM SHALL …) is usually clearer and testable.")
	}
	if ws := vagueRE.FindAllString(t, -1); len(ws) > 0 {
		add("vague", "warning", "Vague wording: “"+strings.Join(uniqueLower(ws), "”, “")+"”. Say how much, how fast or which.")
	}
	if system != "" && e.System != "SYSTEM" && e.System != strings.ToUpper(system) {
		add("system-name", "warning", "The system is called THE "+strings.ToUpper(system)+" (or THE SYSTEM) in this spec, not THE "+e.System+".")
	}
	if fixed := Capitalise(t); fixed != t {
		e.Findings = append(e.Findings, Finding{Code: "case", Level: "error", Message: "EARS keywords must be in capitals (WHEN … THE SYSTEM SHALL …).", Fix: fixed})
	}
	return e
}

// Capitalise puts a requirement's EARS keywords in capitals: the clause
// keywords, THEN, and THE <system> SHALL (NOT). Nothing else changes.
func Capitalise(t string) string {
	sj, ok := subjectOf(t)
	if !ok {
		return t
	}
	head := keywordRE.ReplaceAllStringFunc(t[:sj.start], strings.ToUpper)
	subj := strings.ToUpper(t[sj.start:sj.end])
	tail := t[sj.end:]
	if strings.HasPrefix(strings.ToLower(tail), " not ") {
		tail = " NOT " + tail[5:]
	}
	return head + subj + tail
}

// subject is where "[THEN] THE <system> SHALL" is in a requirement.
type subject struct {
	start, end       int // "[THEN] THE … SHALL"
	nameFrom, nameTo int // the system's name
	then             bool
}

// subjectOf finds the subject: the first SHALL, and the last THE before it
// in the same clause (no comma between them), so a trigger without a comma
// ("WHEN the user saves THE SYSTEM SHALL …") is not taken for the name.
func subjectOf(t string) (subject, bool) {
	sh := shallRE.FindStringIndex(t)
	if sh == nil {
		return subject{}, false
	}
	before := t[:sh[0]]
	clause := strings.LastIndexAny(before, ",;")
	the := theRE.FindAllStringIndex(before[clause+1:], -1)
	if len(the) == 0 {
		return subject{}, false
	}
	k := len(the) - 1 // the last THE: "WHEN the user saves the file, the system shall" names "system"
	at := clause + 1 + the[k][0]
	s := subject{start: at, end: sh[1], nameFrom: clause + 1 + the[k][1], nameTo: sh[0]}
	if m := thenEndRE.FindStringIndex(t[:at]); m != nil {
		s.start, s.then = m[0], true
	}
	if strings.TrimSpace(t[s.nameFrom:s.nameTo]) == "" {
		return subject{}, false
	}
	return s, true
}

func lastKw(cs []string) string {
	for i := len(cs) - 1; i >= 0; i-- {
		if clauseRank[cs[i]] > 0 {
			return cs[i]
		}
	}
	return ""
}

func hasErr(fs []Finding, code string) bool {
	for _, f := range fs {
		if f.Code == code {
			return true
		}
	}
	return false
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func uniqueLower(ws []string) []string {
	seen := map[string]bool{}
	for _, w := range ws {
		seen[strings.ToLower(w)] = true
	}
	return sortedKeys(seen)
}
