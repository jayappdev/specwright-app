package builtin

// redact_pii: mask personal data before text reaches an AI step: e-mail
// addresses, phone numbers, card numbers (Luhn-checked), IBANs (checked),
// IP addresses, US social security numbers, and the names and terms the
// caller lists. The same value always gets the same placeholder
// ([EMAIL_1]), so the AI can still tell people apart. With mapping_path the
// placeholders and the original values are written to a workspace file, so
// a later step can put them back (op restore); without it they are gone.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"workflowstudio/internal/fsutil"
)

// PIIKinds are what redact_pii can mask, in the order it looks.
var PIIKinds = []string{"email", "card", "iban", "ssn", "ip", "phone", "names"}

var (
	emailRE   = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	cardRE    = regexp.MustCompile(`\b\d(?:[ -]?\d){12,18}\b`)
	ibanRE    = regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]){11,30}\b`)
	ssnRE     = regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`)
	ipRE      = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	phoneRE   = regexp.MustCompile(`(?:\+\d{1,3}[ .\-]?)?(?:\(\d{1,4}\)[ .\-]?)?\d{2,4}(?:[ .\-]\d{2,5}){1,4}|\+\d{8,15}\b`)
	piiDateRE = regexp.MustCompile(`^\d{4}[-./]\d{1,2}[-./]\d{1,2}$|^\d{1,2}[-./]\d{1,2}[-./]\d{2,4}$`)
	digitRE   = regexp.MustCompile(`\d`)
	placeRE   = regexp.MustCompile(`\[(EMAIL|CARD|IBAN|SSN|IP|PHONE|NAME|TERM)_\d+\]`)
)

func luhn(digits string) bool {
	sum, alt := 0, false
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if alt {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
	}
	return sum%10 == 0
}

func ibanOK(s string) bool {
	s = strings.ReplaceAll(s, " ", "")
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	r := s[4:] + s[:4]
	rem := 0
	for _, c := range r {
		switch {
		case c >= '0' && c <= '9':
			rem = (rem*10 + int(c-'0')) % 97
		case c >= 'A' && c <= 'Z':
			n := int(c-'A') + 10
			rem = (rem*100 + n) % 97
		default:
			return false
		}
	}
	return rem == 1
}

func ipOK(s string) bool {
	for _, p := range strings.Split(s, ".") {
		n := 0
		for _, c := range p {
			n = n*10 + int(c-'0')
		}
		if n > 255 || (len(p) > 1 && p[0] == '0') {
			return false
		}
	}
	return true
}

func phoneOK(s string) bool {
	n := len(digitRE.FindAllString(s, -1))
	return n >= 8 && n <= 15 && !piiDateRE.MatchString(strings.TrimSpace(s))
}

// piiMasker gives each value one placeholder.
type piiMasker struct {
	byValue map[string]string
	mapping map[string]string // placeholder → value
	counts  map[string]int    // distinct values masked in this text, by kind
	seen    map[string]int    // the highest number used, by kind
	found   map[string]bool   // placeholders used in this text
}

// newPIIMasker starts from an earlier mapping, so its placeholders keep
// their meaning and new ones continue the numbering.
func newPIIMasker(old map[string]string) *piiMasker {
	m := &piiMasker{byValue: map[string]string{}, mapping: map[string]string{}, counts: map[string]int{}, seen: map[string]int{}}
	for p, v := range old {
		sm := placeRE.FindStringSubmatch(p)
		if sm == nil {
			continue
		}
		kind := strings.ToLower(sm[1])
		n := 0
		fmt.Sscanf(p[len(sm[1])+2:], "%d", &n)
		m.seen[kind] = max(m.seen[kind], n)
		m.byValue[kind+"\x00"+piiKey(kind, v)] = p
		m.mapping[p] = v
	}
	return m
}

// piiKey is how values are told apart: names whatever their case.
func piiKey(kind, v string) string {
	if kind == "name" || kind == "term" {
		return strings.ToLower(v)
	}
	return v
}

func (m *piiMasker) place(kind, value string) string {
	key := kind + "\x00" + piiKey(kind, value)
	if p, ok := m.byValue[key]; ok {
		if _, counted := m.found[p]; !counted {
			m.found[p] = true
			m.counts[kind]++
		}
		return p
	}
	m.seen[kind]++
	p := fmt.Sprintf("[%s_%d]", strings.ToUpper(kind), m.seen[kind])
	m.byValue[key] = p
	m.mapping[p] = value
	m.found[p] = true
	m.counts[kind]++
	return p
}

func (m *piiMasker) replace(text string, re *regexp.Regexp, kind string, ok func(string) bool) string {
	return re.ReplaceAllStringFunc(text, func(v string) string {
		if placeRE.MatchString(v) || (ok != nil && !ok(v)) {
			return v
		}
		return m.place(kind, v)
	})
}

// maskPII masks text; kinds limits what is looked for.
func maskPII(text string, kinds map[string]bool, names, terms []string, old map[string]string) (string, *piiMasker) {
	m := newPIIMasker(old)
	m.found = map[string]bool{}
	if kinds["email"] {
		text = m.replace(text, emailRE, "email", nil)
	}
	for kind, list := range map[string][]string{"name": names, "term": terms} {
		if !kinds["names"] || len(list) == 0 {
			continue
		}
		// longest first, so "Ada Lovelace" goes before "Ada"
		sort.Slice(list, func(i, j int) bool { return len(list[i]) > len(list[j]) })
		var alts []string
		for _, n := range list {
			if n = strings.TrimSpace(n); n != "" {
				alts = append(alts, regexp.QuoteMeta(n))
			}
		}
		if len(alts) == 0 {
			continue
		}
		re := regexp.MustCompile(`(?i)\b(?:` + strings.Join(alts, "|") + `)\b`)
		text = m.replace(text, re, kind, nil)
	}
	if kinds["card"] {
		text = m.replace(text, cardRE, "card", func(v string) bool {
			d := strings.Join(digitRE.FindAllString(v, -1), "")
			return len(d) >= 13 && len(d) <= 19 && luhn(d)
		})
	}
	if kinds["iban"] {
		text = m.replace(text, ibanRE, "iban", ibanOK)
	}
	if kinds["ssn"] {
		text = m.replace(text, ssnRE, "ssn", nil)
	}
	if kinds["ip"] {
		text = m.replace(text, ipRE, "ip", ipOK)
	}
	if kinds["phone"] {
		text = m.replace(text, phoneRE, "phone", phoneOK)
	}
	return text, m
}

func redactPII(_ context.Context, b *Box, a args) (string, error) {
	text := a.str("text")
	if p := strings.TrimSpace(a.str("path")); p != "" {
		if text != "" {
			return "", errors.New("give text or path, not both")
		}
		abs, _, err := b.resolve(p)
		if err != nil {
			return "", err
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return "", err
		}
		if len(data) > 20<<20 {
			return "", errors.New("the file is over 20 MB")
		}
		text = string(data)
	}
	mapPath := strings.TrimSpace(a.str("mapping_path"))
	if strings.EqualFold(strings.TrimSpace(a.str("op")), "restore") {
		if mapPath == "" {
			return "", errors.New("restore needs mapping_path: the file redact_pii wrote")
		}
		abs, _, err := b.resolve(mapPath)
		if err != nil {
			return "", err
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return "", fmt.Errorf("mapping: %v", err)
		}
		var mapping map[string]string
		if err := json.Unmarshal(data, &mapping); err != nil {
			return "", fmt.Errorf("mapping: not a redact_pii mapping: %v", err)
		}
		return placeRE.ReplaceAllStringFunc(text, func(p string) string {
			if v, ok := mapping[p]; ok {
				return v
			}
			return p
		}), nil
	}
	kinds := map[string]bool{}
	if ks := a.strs("kinds"); len(ks) > 0 {
		for _, k := range ks {
			k = strings.ToLower(strings.TrimSpace(k))
			if !slices.Contains(PIIKinds, k) {
				return "", fmt.Errorf("kinds: %q is not one of %s", k, strings.Join(PIIKinds, ", "))
			}
			kinds[k] = true
		}
	} else {
		for _, k := range PIIKinds {
			kinds[k] = true
		}
	}
	names, terms := a.strs("names"), a.strs("terms")
	// an earlier mapping: the same values keep their placeholders
	old, mapAbs := map[string]string{}, ""
	if mapPath != "" {
		abs, rel, err := b.resolve(mapPath)
		if err != nil {
			return "", err
		}
		if data, err := os.ReadFile(abs); err == nil {
			if err := json.Unmarshal(data, &old); err != nil {
				return "", fmt.Errorf("%s is there but is not a redact_pii mapping", rel)
			}
		}
		mapAbs = abs
	}
	masked, m := maskPII(text, kinds, names, terms, old)
	if mapAbs != "" {
		_ = os.MkdirAll(filepath.Dir(mapAbs), 0o755)
		bs, _ := json.MarshalIndent(m.mapping, "", "  ")
		if err := fsutil.WriteFileAtomic(mapAbs, bs, 0o600); err != nil {
			return "", err
		}
	}
	if out := strings.TrimSpace(a.str("out_path")); out != "" {
		abs, _, err := b.resolve(out)
		if err != nil {
			return "", err
		}
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(masked), 0o644); err != nil {
			return "", err
		}
	}
	if strings.EqualFold(a.str("format"), "json") {
		return toJSON(map[string]any{"text": masked, "counts": m.counts, "masked": len(m.found)}), nil
	}
	return masked, nil
}
