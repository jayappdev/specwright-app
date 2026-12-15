// Package schemacheck checks JSON data against a JSON Schema and lists
// every failure with where it is and what is wrong, in plain words
// ("rows/3/price: should be a number, not text"), for the validate_data
// tool: a gate after an AI step, so a bad answer fails early.
//
// It covers the keywords people write by hand (draft 2020-12, and the
// draft-07 spellings of the same): type, enum, const, properties,
// required, additionalProperties, patternProperties, propertyNames,
// min/maxProperties, dependentRequired, items, prefixItems, contains,
// min/maxItems, uniqueItems, the number and string limits, pattern,
// format (date, date-time, time, email, uri, uuid, ipv4, ipv6), allOf,
// anyOf, oneOf, not, if/then/else and $ref inside the schema ($defs,
// definitions or any JSON pointer). Other keywords are ignored, as JSON
// Schema says; a $ref to another file is an error.
package schemacheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/mail"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Failure is one way the data does not fit.
type Failure struct {
	// Path is where, as a JSON pointer without the leading slash
	// ("rows/3/price"); "" is the whole value.
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (f Failure) String() string {
	if f.Path == "" {
		return "(the whole value): " + f.Message
	}
	return f.Path + ": " + f.Message
}

// Checker is a parsed schema.
type Checker struct {
	root any
	res  map[string]*regexp.Regexp
	mu   sync.Mutex
}

// New reads a schema (JSON text). A schema that is not an object or a
// boolean, or a $ref that cannot be found, is an error.
func New(schema []byte) (*Checker, error) {
	var root any
	if err := json.Unmarshal(schema, &root); err != nil {
		return nil, fmt.Errorf("the schema is not JSON: %v", err)
	}
	switch root.(type) {
	case map[string]any, bool:
	default:
		return nil, errors.New("the schema must be a JSON object")
	}
	c := &Checker{root: root, res: map[string]*regexp.Regexp{}}
	if err := c.checkRefs(root, 0); err != nil {
		return nil, err
	}
	return c, nil
}

// checkRefs finds every $ref up front, so a broken one is an error in the
// schema rather than a failure of the data.
func (c *Checker) checkRefs(s any, depth int) error {
	if depth > 200 {
		return errors.New("the schema is nested too deeply")
	}
	switch x := s.(type) {
	case map[string]any:
		if r, ok := x["$ref"].(string); ok {
			if _, err := c.ref(r); err != nil {
				return err
			}
		}
		if p, ok := x["pattern"].(string); ok {
			if _, err := c.regexp(p); err != nil {
				return fmt.Errorf("pattern %q: %v", p, err)
			}
		}
		for _, v := range x {
			if err := c.checkRefs(v, depth+1); err != nil {
				return err
			}
		}
	case []any:
		for _, v := range x {
			if err := c.checkRefs(v, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Checker) ref(r string) (any, error) {
	if !strings.HasPrefix(r, "#") {
		return nil, fmt.Errorf("$ref %q points outside the schema; only references inside it (#/$defs/…) are followed", r)
	}
	cur := c.root
	ptr := strings.TrimPrefix(r, "#")
	if ptr == "" {
		return cur, nil
	}
	for _, part := range strings.Split(strings.TrimPrefix(ptr, "/"), "/") {
		part, _ = url.PathUnescape(part)
		part = strings.NewReplacer("~1", "/", "~0", "~").Replace(part)
		switch x := cur.(type) {
		case map[string]any:
			v, ok := x[part]
			if !ok {
				return nil, fmt.Errorf("$ref %q: the schema has no %q", r, part)
			}
			cur = v
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(x) {
				return nil, fmt.Errorf("$ref %q: no item %q", r, part)
			}
			cur = x[i]
		default:
			return nil, fmt.Errorf("$ref %q: cannot go into %q", r, part)
		}
	}
	return cur, nil
}

func (c *Checker) regexp(p string) (*regexp.Regexp, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if re, ok := c.res[p]; ok {
		return re, nil
	}
	re, err := regexp.Compile(p)
	if err != nil {
		return nil, err
	}
	c.res[p] = re
	return re, nil
}

// Check lists the failures of data (a value from json.Unmarshal), at most
// max of them (0: all).
func (c *Checker) Check(data any, max int) []Failure {
	r := &run{c: c, max: max}
	r.check(c.root, data, nil, 0)
	sort.SliceStable(r.out, func(i, j int) bool { return pathLess(r.out[i].Path, r.out[j].Path) })
	return r.out
}

// pathLess orders paths field by field, list positions as numbers, so
// item 10 comes after item 2 and the whole value comes first.
func pathLess(a, b string) bool {
	if a == "" || b == "" {
		return a == "" && b != ""
	}
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		x, errA := strconv.Atoi(as[i])
		y, errB := strconv.Atoi(bs[i])
		if errA == nil && errB == nil {
			return x < y
		}
		return as[i] < bs[i]
	}
	return len(as) < len(bs)
}

type run struct {
	c    *Checker
	max  int
	out  []Failure
	mute int // inside anyOf, oneOf, not and if, failures are counted, not kept
}

func (r *run) fail(path []string, format string, args ...any) {
	if r.mute > 0 {
		r.out = append(r.out, Failure{})
		return
	}
	if r.max > 0 && len(r.out) >= r.max {
		return
	}
	r.out = append(r.out, Failure{Path: strings.Join(path, "/"), Message: fmt.Sprintf(format, args...)})
}

func (r *run) full() bool { return r.mute == 0 && r.max > 0 && len(r.out) >= r.max }

// fits says whether v fits s, without keeping the failures.
func (r *run) fits(s, v any, path []string, depth int) bool {
	before := len(r.out)
	r.mute++
	r.check(s, v, path, depth)
	r.mute--
	ok := len(r.out) == before
	r.out = r.out[:before]
	return ok
}

func at(path []string, k string) []string {
	p := make([]string, len(path), len(path)+1)
	copy(p, path)
	return append(p, strings.NewReplacer("~", "~0", "/", "~1").Replace(k))
}

func (r *run) check(schema, v any, path []string, depth int) {
	if depth > 100 || r.full() {
		return
	}
	s, ok := schema.(map[string]any)
	if !ok {
		if b, isBool := schema.(bool); isBool && !b {
			r.fail(path, "is not allowed here")
		}
		return
	}
	if ref, ok := s["$ref"].(string); ok {
		if target, err := r.c.ref(ref); err == nil {
			r.check(target, v, path, depth+1)
		}
	}
	if !r.checkType(s, v, path) {
		return // the other keywords would only repeat the type failure
	}
	if e, ok := s["enum"].([]any); ok {
		found := false
		for _, x := range e {
			if equal(x, v) {
				found = true
				break
			}
		}
		if !found {
			r.fail(path, "is %s; should be one of %s", show(v), list(e))
		}
	}
	if cst, ok := s["const"]; ok && !equal(cst, v) {
		r.fail(path, "is %s; should be %s", show(v), show(cst))
	}
	switch x := v.(type) {
	case map[string]any:
		r.object(s, x, path, depth)
	case []any:
		r.array(s, x, path, depth)
	case string:
		r.str(s, x, path)
	case float64:
		r.number(s, x, path)
	case json.Number:
		f, _ := x.Float64()
		r.number(s, f, path)
	}
	r.logic(s, v, path, depth)
}

func (r *run) checkType(s map[string]any, v any, path []string) bool {
	var want []string
	switch t := s["type"].(type) {
	case string:
		want = []string{t}
	case []any:
		for _, x := range t {
			if str, ok := x.(string); ok {
				want = append(want, str)
			}
		}
	default:
		return true
	}
	got := typeOf(v)
	for _, w := range want {
		if w == got || (w == "number" && got == "integer") {
			return true
		}
	}
	names := make([]string, len(want))
	for i, w := range want {
		names[i] = typeWord(w)
	}
	r.fail(path, "should be %s, not %s", strings.Join(names, " or "), typeWord(got)+showShort(v))
	return false
}

func (r *run) object(s map[string]any, o map[string]any, path []string, depth int) {
	if req, ok := s["required"].([]any); ok {
		for _, k := range req {
			if name, ok := k.(string); ok {
				if _, has := o[name]; !has {
					r.fail(path, "%q is missing", name)
				}
			}
		}
	}
	if n, ok := num(s["minProperties"]); ok && float64(len(o)) < n {
		r.fail(path, "has %d fields; should have at least %g", len(o), n)
	}
	if n, ok := num(s["maxProperties"]); ok && float64(len(o)) > n {
		r.fail(path, "has %d fields; should have at most %g", len(o), n)
	}
	if dr, ok := s["dependentRequired"].(map[string]any); ok {
		for k, needs := range dr {
			if _, has := o[k]; !has {
				continue
			}
			if l, ok := needs.([]any); ok {
				for _, n := range l {
					if name, ok := n.(string); ok {
						if _, has := o[name]; !has {
							r.fail(path, "%q is missing (needed with %q)", name, k)
						}
					}
				}
			}
		}
	}
	props, _ := s["properties"].(map[string]any)
	pats, _ := s["patternProperties"].(map[string]any)
	names := s["propertyNames"]
	keys := make([]string, 0, len(o))
	for k := range o {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		val := o[k]
		p := at(path, k)
		matched := false
		if ps, ok := props[k]; ok {
			matched = true
			r.check(ps, val, p, depth+1)
		}
		for pat, ps := range pats {
			if re, err := r.c.regexp(pat); err == nil && re.MatchString(k) {
				matched = true
				r.check(ps, val, p, depth+1)
			}
		}
		if names != nil && !r.fits(names, k, p, depth+1) {
			r.fail(p, "is not an allowed field name")
		}
		if !matched {
			if ap, ok := s["additionalProperties"]; ok {
				if b, isBool := ap.(bool); isBool {
					if !b {
						r.fail(path, "has %q, which is not allowed (allowed: %s)", k, keyList(props))
					}
				} else {
					r.check(ap, val, p, depth+1)
				}
			}
		}
	}
}

func (r *run) array(s map[string]any, a []any, path []string, depth int) {
	if n, ok := num(s["minItems"]); ok && float64(len(a)) < n {
		r.fail(path, "has %d %s; should have at least %g", len(a), items(len(a)), n)
	}
	if n, ok := num(s["maxItems"]); ok && float64(len(a)) > n {
		r.fail(path, "has %d %s; should have at most %g", len(a), items(len(a)), n)
	}
	if u, _ := s["uniqueItems"].(bool); u {
		for i := 0; i < len(a); i++ {
			for j := 0; j < i; j++ {
				if equal(a[i], a[j]) {
					r.fail(at(path, strconv.Itoa(i)), "repeats item %d", j)
					break
				}
			}
		}
	}
	first := 0
	if pre, ok := s["prefixItems"].([]any); ok {
		for i := 0; i < len(pre) && i < len(a); i++ {
			r.check(pre[i], a[i], at(path, strconv.Itoa(i)), depth+1)
		}
		first = len(pre)
	}
	switch it := s["items"].(type) {
	case []any: // draft-07: a list is prefixItems
		for i := 0; i < len(it) && i < len(a); i++ {
			r.check(it[i], a[i], at(path, strconv.Itoa(i)), depth+1)
		}
		if ai, ok := s["additionalItems"]; ok {
			for i := len(it); i < len(a); i++ {
				r.check(ai, a[i], at(path, strconv.Itoa(i)), depth+1)
			}
		}
	case nil:
	default:
		for i := first; i < len(a) && !r.full(); i++ {
			r.check(it, a[i], at(path, strconv.Itoa(i)), depth+1)
		}
	}
	if cs, ok := s["contains"]; ok {
		n := 0
		for i, x := range a {
			if r.fits(cs, x, at(path, strconv.Itoa(i)), depth+1) {
				n++
			}
		}
		lo, hasLo := num(s["minContains"])
		if !hasLo {
			lo = 1
		}
		if float64(n) < lo {
			r.fail(path, "has %d matching %s; should have at least %g", n, items(n), lo)
		}
		if hi, ok := num(s["maxContains"]); ok && float64(n) > hi {
			r.fail(path, "has %d matching %s; should have at most %g", n, items(n), hi)
		}
	}
}

func (r *run) str(s map[string]any, x string, path []string) {
	n := utf8.RuneCountInString(x)
	if m, ok := num(s["minLength"]); ok && float64(n) < m {
		if n == 0 {
			r.fail(path, "is empty; should have at least %s", chars(m))
		} else {
			r.fail(path, "has %s; should have at least %g", chars(float64(n)), m)
		}
	}
	if m, ok := num(s["maxLength"]); ok && float64(n) > m {
		r.fail(path, "has %s; should have at most %g", chars(float64(n)), m)
	}
	if p, ok := s["pattern"].(string); ok {
		if re, err := r.c.regexp(p); err == nil && !re.MatchString(x) {
			r.fail(path, "is %s; should match %s", show(x), p)
		}
	}
	if f, ok := s["format"].(string); ok {
		if msg := badFormat(f, x); msg != "" {
			r.fail(path, "is %s; should be %s", show(x), msg)
		}
	}
}

func (r *run) number(s map[string]any, x float64, path []string) {
	if m, ok := num(s["minimum"]); ok && x < m {
		r.fail(path, "is %s; should be at least %g", fmtNum(x), m)
	}
	if m, ok := num(s["maximum"]); ok && x > m {
		r.fail(path, "is %s; should be at most %g", fmtNum(x), m)
	}
	switch m := s["exclusiveMinimum"].(type) {
	case float64:
		if x <= m {
			r.fail(path, "is %s; should be more than %g", fmtNum(x), m)
		}
	case bool: // draft-04 spelling
		if mn, ok := num(s["minimum"]); m && ok && x == mn {
			r.fail(path, "is %s; should be more than %g", fmtNum(x), mn)
		}
	}
	switch m := s["exclusiveMaximum"].(type) {
	case float64:
		if x >= m {
			r.fail(path, "is %s; should be less than %g", fmtNum(x), m)
		}
	case bool:
		if mx, ok := num(s["maximum"]); m && ok && x == mx {
			r.fail(path, "is %s; should be less than %g", fmtNum(x), mx)
		}
	}
	if m, ok := num(s["multipleOf"]); ok && m > 0 {
		q := x / m
		if math.Abs(q-math.Round(q)) > 1e-9 {
			r.fail(path, "is %s; should be a multiple of %g", fmtNum(x), m)
		}
	}
}

func (r *run) logic(s map[string]any, v any, path []string, depth int) {
	if all, ok := s["allOf"].([]any); ok {
		for _, sub := range all {
			r.check(sub, v, path, depth+1)
		}
	}
	if anyOf, ok := s["anyOf"].([]any); ok {
		ok := false
		for _, sub := range anyOf {
			if r.fits(sub, v, path, depth+1) {
				ok = true
				break
			}
		}
		if !ok {
			r.fail(path, "fits none of the %d allowed forms%s", len(anyOf), closest(r, anyOf, v, path, depth))
		}
	}
	if oneOf, ok := s["oneOf"].([]any); ok {
		n := 0
		for _, sub := range oneOf {
			if r.fits(sub, v, path, depth+1) {
				n++
			}
		}
		switch {
		case n == 0:
			r.fail(path, "fits none of the %d allowed forms%s", len(oneOf), closest(r, oneOf, v, path, depth))
		case n > 1:
			r.fail(path, "fits %d of the allowed forms; should fit exactly one", n)
		}
	}
	if not, ok := s["not"]; ok && r.fits(not, v, path, depth+1) {
		r.fail(path, "is %s, which is not allowed", typeWord(typeOf(v))+showShort(v))
	}
	if cond, ok := s["if"]; ok {
		if r.fits(cond, v, path, depth+1) {
			if then, ok := s["then"]; ok {
				r.check(then, v, path, depth+1)
			}
		} else if els, ok := s["else"]; ok {
			r.check(els, v, path, depth+1)
		}
	}
}

// closest says why v failed the form it came nearest to, so "fits none of
// the forms" comes with a reason.
func closest(r *run, forms []any, v any, path []string, depth int) string {
	best, bestN := []Failure(nil), -1
	for _, f := range forms {
		sub := &run{c: r.c, max: 3}
		sub.check(f, v, path, depth+1)
		if bestN < 0 || len(sub.out) < bestN {
			best, bestN = sub.out, len(sub.out)
		}
	}
	if len(best) == 0 {
		return ""
	}
	return " (nearest: " + best[0].String() + ")"
}

var (
	dateRE  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	timeRE  = regexp.MustCompile(`^\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})?$`)
	uuidRE  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	emailRE = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

// badFormat says what x should look like when it does not have the
// format, or "" when it does (or the format is not one checked).
func badFormat(f, x string) string {
	switch f {
	case "date":
		if _, err := time.Parse("2006-01-02", x); err != nil || !dateRE.MatchString(x) {
			return "a date like 2026-12-31"
		}
	case "date-time":
		if _, err := time.Parse(time.RFC3339, x); err != nil {
			return "a date and time like 2026-12-31T09:30:00Z"
		}
	case "time":
		if !timeRE.MatchString(x) {
			return "a time like 09:30:00"
		}
	case "email":
		if _, err := mail.ParseAddress(x); err != nil || !emailRE.MatchString(x) {
			return "an e-mail address"
		}
	case "uri", "url":
		if u, err := url.Parse(x); err != nil || u.Scheme == "" {
			return "an address with a scheme, like https://example.com"
		}
	case "uuid":
		if !uuidRE.MatchString(x) {
			return "a UUID"
		}
	case "ipv4":
		if ip := net.ParseIP(x); ip == nil || ip.To4() == nil || strings.Contains(x, ":") {
			return "an IPv4 address"
		}
	case "ipv6":
		if ip := net.ParseIP(x); ip == nil || !strings.Contains(x, ":") {
			return "an IPv6 address"
		}
	}
	return ""
}

func typeOf(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case float64:
		if x == math.Trunc(x) && !math.IsInf(x, 0) {
			return "integer"
		}
		return "number"
	case json.Number:
		if _, err := x.Int64(); err == nil {
			return "integer"
		}
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return fmt.Sprintf("%T", v)
}

func typeWord(t string) string {
	switch t {
	case "string":
		return "text"
	case "integer":
		return "a whole number"
	case "number":
		return "a number"
	case "boolean":
		return "true or false"
	case "array":
		return "a list"
	case "object":
		return "an object"
	case "null":
		return "null"
	}
	return t
}

// showShort is a value after its type word: text and numbers are shown,
// lists and objects are not.
func showShort(v any) string {
	switch v.(type) {
	case string, float64, json.Number, bool:
		return " " + show(v)
	}
	return ""
}

func show(v any) string {
	b, _ := json.Marshal(v)
	s := string(b)
	if len(s) > 60 {
		s = s[:57] + "…"
	}
	return s
}

func list(vs []any) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = show(v)
	}
	if len(parts) > 12 {
		parts = append(parts[:12], "…")
	}
	return strings.Join(parts, ", ")
}

func keyList(props map[string]any) string {
	if len(props) == 0 {
		return "none"
	}
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, ", ")
}

func chars(n float64) string {
	if n == 1 {
		return "1 character"
	}
	return fmtNum(n) + " characters"
}

func items(n int) string {
	if n == 1 {
		return "item"
	}
	return "items"
}

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

func fmtNum(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }

// equal compares JSON values; 1 and 1.0 are equal.
func equal(a, b any) bool {
	fa, aNum := num(a)
	fb, bNum := num(b)
	if aNum && bNum {
		return fa == fb
	}
	return reflect.DeepEqual(a, b)
}
