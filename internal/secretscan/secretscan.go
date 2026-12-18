// Package secretscan finds key- and token-shaped strings in text: the
// patterns the run store redacts (Tokens) and, for the secret_scan tool,
// more that are worth a look before a change goes through a gate (private
// keys, cloud keys, passwords in URLs and assignments). A finding is shown
// masked; the value itself never leaves the scan.
package secretscan

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Rule is one kind of secret.
type Rule struct {
	ID   string
	Name string
	re   *regexp.Regexp
	// group is the submatch that holds the secret (0: the whole match).
	group int
	// minEntropy, when set, skips values that look like words, not keys
	// (bits per character).
	minEntropy float64
}

// tokenRules are the prefixed tokens the run store redacts everywhere;
// Tokens is built from them, so the two cannot drift apart.
var tokenRules = []Rule{
	{ID: "anthropic", Name: "Anthropic API key", re: regexp.MustCompile(`sk-ant-[A-Za-z0-9_\-]{8,}`)},
	{ID: "github-pat", Name: "GitHub token", re: regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`)},
	{ID: "github", Name: "GitHub token", re: regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{20,}`)},
	{ID: "slack", Name: "Slack token", re: regexp.MustCompile(`xox[abpr]-[A-Za-z0-9\-]{10,}`)},
	{ID: "aws-key-id", Name: "AWS access key id", re: regexp.MustCompile(`AKIA[0-9A-Z]{16}`)},
	{ID: "bearer", Name: "Bearer token", re: regexp.MustCompile(`(?i:bearer)\s+[A-Za-z0-9._\-]{16,}`)},
}

// Tokens matches every token rule; the run store replaces its matches.
var Tokens = func() *regexp.Regexp {
	var alts []string
	for _, r := range tokenRules {
		alts = append(alts, r.re.String())
	}
	return regexp.MustCompile("(" + strings.Join(alts, "|") + ")")
}()

var scanRules = []Rule{
	{ID: "private-key", Name: "Private key", re: regexp.MustCompile(`-----BEGIN (?:[A-Z]+ )*PRIVATE KEY(?: BLOCK)?-----`)},
	{ID: "openai", Name: "OpenAI API key", re: regexp.MustCompile(`\bsk-(?:proj-|svcacct-)?[A-Za-z0-9_\-]{32,}`), minEntropy: 3.5},
	{ID: "google", Name: "Google API key", re: regexp.MustCompile(`\bAIza[0-9A-Za-z_\-]{35}\b`)},
	{ID: "stripe", Name: "Stripe live key", re: regexp.MustCompile(`\b(?:sk|rk)_live_[0-9A-Za-z]{20,}`)},
	{ID: "gitlab", Name: "GitLab token", re: regexp.MustCompile(`\bglpat-[0-9A-Za-z_\-]{20,}`)},
	{ID: "npm", Name: "npm token", re: regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}\b`)},
	{ID: "azure-storage", Name: "Azure storage key", re: regexp.MustCompile(`AccountKey=([A-Za-z0-9+/]{86}==)`), group: 1},
	{ID: "aws-secret", Name: "AWS secret access key", re: regexp.MustCompile(`(?i)aws[_\-.]?(?:secret)[_\-.]?(?:access)?[_\-.]?key["']?\s*[:=]\s*["']?([A-Za-z0-9/+]{40})\b`), group: 1, minEntropy: 4},
	{ID: "jwt", Name: "JSON web token", re: regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]{10,}\.eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}`)},
	{ID: "url-password", Name: "Password in a URL", re: regexp.MustCompile(`\b[a-zA-Z][a-zA-Z0-9+.\-]{1,20}://[^/\s:@'"]{1,64}:([^/\s:@'"]{4,128})@[^\s'"]`), group: 1},
	{ID: "assignment", Name: "Password or key in a setting",
		re:    regexp.MustCompile(`(?i)\b(?:password|passwd|pwd|secret|api[_\-]?key|apikey|access[_\-]?token|auth[_\-]?token|client[_\-]?secret|private[_\-]?key|secret[_\-]?key)\b["']?\s*(?::=|=|:)\s*["']([^"'\s]{8,200})["']`),
		group: 1, minEntropy: 3},
}

// Rules is every rule a scan uses, tokens first.
var Rules = append(append([]Rule{}, tokenRules...), scanRules...)

// Finding is one possible secret.
type Finding struct {
	Rule   string `json:"rule"`
	Name   string `json:"name"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	// Masked shows the start of the value and its length, never all of it.
	Masked string `json:"masked"`
}

// Ignore markers: a line holding one is skipped, for a test key or an
// example that only looks like a secret.
var ignoreRE = regexp.MustCompile(`(?i)secret-scan:\s*ignore|gitleaks:allow`)

// Line finds the secrets in one line (line is its number, for the
// findings).
func Line(text string, line int) []Finding {
	if len(text) < 8 || ignoreRE.MatchString(text) {
		return nil
	}
	type span struct{ from, to int }
	var taken []span
	overlaps := func(a, b int) bool {
		for _, s := range taken {
			if a < s.to && b > s.from {
				return true
			}
		}
		return false
	}
	var out []Finding
	for _, r := range Rules {
		for _, m := range r.re.FindAllStringSubmatchIndex(text, -1) {
			from, to := m[0], m[1]
			vf, vt := m[2*r.group], m[2*r.group+1]
			if vf < 0 || overlaps(from, to) {
				continue
			}
			v := text[vf:vt]
			if r.ID == "bearer" {
				v = strings.TrimSpace(v[len("bearer"):])
			}
			if placeholder(v) || (r.minEntropy > 0 && entropy(v) < r.minEntropy) {
				continue
			}
			taken = append(taken, span{from, to})
			out = append(out, Finding{Rule: r.ID, Name: r.Name, Line: line, Column: vf + 1, Masked: Mask(v)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Column < out[j].Column })
	return out
}

// Text finds the secrets in a text, line by line.
func Text(s string) []Finding {
	var out []Finding
	for i, l := range strings.Split(s, "\n") {
		out = append(out, Line(strings.TrimSuffix(l, "\r"), i+1)...)
	}
	return out
}

// Mask shows enough of a value to find it, and its length: "ghp_…
// (40 characters)". A private key's header is shown as it is.
func Mask(v string) string {
	if strings.HasPrefix(v, "-----BEGIN") {
		return v
	}
	n := len([]rune(v))
	keep := 4
	if n < 12 {
		keep = 2
	}
	return string([]rune(v)[:keep]) + "… (" + strconv.Itoa(n) + " characters)"
}

var placeholderWords = []string{"example", "changeme", "change_me", "your", "dummy", "placeholder", "redacted", "xxxx", "****", "....", "<", "${", "{{", "%s", "env(", "process.env", "getenv", "fake", "sample", "test-", "-test", "not-a-real", "notreal"}

// placeholder says a value is a stand-in, not a secret: "${DB_PASSWORD}",
// "<your key>", "changeme", one character repeated.
func placeholder(v string) bool {
	l := strings.ToLower(v)
	switch l {
	case "password", "passwd", "pass", "pwd", "secret", "admin", "root", "guest", "postgres", "user":
		return true
	}
	for _, w := range placeholderWords {
		if strings.Contains(l, w) {
			return true
		}
	}
	return strings.Count(v, v[:1]) == len(v)
}

// entropy is the Shannon entropy of v in bits per character: about 4.5 or
// more for random keys, below 3 for words.
func entropy(v string) float64 {
	if v == "" {
		return 0
	}
	freq := map[rune]float64{}
	n := 0.0
	for _, c := range v {
		freq[c]++
		n++
	}
	h := 0.0
	for _, f := range freq {
		p := f / n
		h -= p * math.Log2(p)
	}
	return h
}

// redactRules are the high-confidence scan rules the run store also
// redacts, beside Tokens: shapes that are almost never anything but a
// secret, so masking them in saved runs, chats and search costs nothing.
var redactRules = []string{"openai", "google", "stripe", "gitlab", "npm", "azure-storage", "jwt", "url-password"}

// basicAuth: an Authorization header's Basic credential (user:password in
// base64), and the values of cookie headers. Only as headers: "basic
// configuration" in prose is no secret.
var basicAuth = regexp.MustCompile(`(?i)(\bauthorization:\s*basic\s+)[A-Za-z0-9+/]{8,}={0,2}|(\b(?:set-)?cookie:[ \t]*)[^\r\n]+`)

// Redact replaces every token-shaped string and high-confidence secret in
// s with "[REDACTED]". For rules whose secret is a part of the match (the
// password of a URL), only that part is replaced.
func Redact(s string) string {
	s = Tokens.ReplaceAllString(s, "[REDACTED]")
	s = basicAuth.ReplaceAllString(s, "${1}${2}[REDACTED]")
	for _, r := range scanRules {
		if !slices.Contains(redactRules, r.ID) || !r.re.MatchString(s) {
			continue
		}
		if r.group == 0 {
			s = r.re.ReplaceAllStringFunc(s, func(m string) string {
				if r.minEntropy > 0 && entropy(m) < r.minEntropy {
					return m
				}
				return "[REDACTED]"
			})
			continue
		}
		s = r.re.ReplaceAllStringFunc(s, func(m string) string {
			sub := r.re.FindStringSubmatchIndex(m)
			if len(sub) <= 2*r.group+1 || sub[2*r.group] < 0 {
				return m
			}
			return m[:sub[2*r.group]] + "[REDACTED]" + m[sub[2*r.group+1]:]
		})
	}
	return s
}
