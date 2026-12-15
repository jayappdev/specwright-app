// Package texttpl fills a text template with JSON data, for the
// template_render tool: a report or message with a fixed layout, made
// without an AI step. The syntax is the one flow templates use
// ({{this.x}}, {{#each this.list}}, {{parent.…}}, {{root.…}},
// {{this_index}}), with the usual Handlebars blocks added:
//
//	{{name}} {{this.total}}         a value (escaped for HTML templates)
//	{{{notes}}}                     a value as it is, never escaped
//	{{#each lines}} … {{/each}}     once per element; {{else}} when empty
//	{{#if paid}} … {{else}} … {{/if}}
//	{{#unless paid}} … {{/unless}}
//	{{! a comment }}
//
// A name without "this." is looked up in the current element, then in the
// levels above it. A block tag alone on its line takes the whole line with
// it, so a Markdown template keeps no empty lines where the blocks were.
package texttpl

import (
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
)

// Escape says how values are written: as they are, escaped for HTML, or
// as text inside a Word document's <w:t> element.
type Escape int

const (
	EscapeNone Escape = iota
	EscapeHTML
	// EscapeWord escapes {{{raw}}} values too, since raw XML could break
	// the document, and turns line breaks and tabs into Word's own.
	EscapeWord
)

var wordBreaks = strings.NewReplacer(
	"\r\n", `</w:t><w:br/><w:t xml:space="preserve">`,
	"\n", `</w:t><w:br/><w:t xml:space="preserve">`,
	"\t", `</w:t><w:tab/><w:t xml:space="preserve">`,
)

// Result is a filled template and the values it named that the data did
// not have (often a typo in the template). A block's name may be absent:
// that is false, or an empty list.
type Result struct {
	Text    string
	Missing []string
	// TooLong is set when the text passed the limit given to Render and
	// was cut there.
	TooLong bool
}

type node struct {
	kind     string // text, var, raw, each, if, unless
	text     string // text, or the path
	children []*node
	elseKids []*node
	line     int
}

// Template is a parsed template.
type Template struct {
	nodes []*node
}

// Parse reads a template; an unclosed or stray block is an error with its
// line.
func Parse(src string) (*Template, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	toks = standalone(toks)
	p := &tparser{toks: toks}
	nodes, end, err := p.block("")
	if err != nil {
		return nil, err
	}
	if end != nil {
		return nil, fmt.Errorf("line %d: {{%s}} without its opening block", end.line, end.text)
	}
	return &Template{nodes: nodes}, nil
}

// Render fills the template with data (any JSON value).
func (t *Template) Render(data any, esc Escape) Result {
	return t.RenderMax(data, esc, 0)
}

// RenderMax is Render that stops once the text passes max bytes (0: no
// limit), so a loop inside a loop over a large list cannot fill memory.
func (t *Template) RenderMax(data any, esc Escape, max int) Result {
	r := &renderer{esc: esc, max: max, missing: map[string]bool{}}
	var b strings.Builder
	r.nodes(&b, t.nodes, &scope{this: data, root: data})
	res := Result{Text: b.String(), TooLong: r.over}
	for m := range r.missing {
		res.Missing = append(res.Missing, m)
	}
	sort.Strings(res.Missing)
	return res
}

// --- lexing ------------------------------------------------------------------

type token struct {
	kind string // text, var, raw, open, else, close, comment
	text string // the text, a path, or a block's name and path
	line int
}

func lex(src string) ([]token, error) {
	var out []token
	line := 1
	for len(src) > 0 {
		i := strings.Index(src, "{{")
		if i < 0 {
			out = append(out, token{"text", src, line})
			break
		}
		if i > 0 {
			out = append(out, token{"text", src[:i], line})
			line += strings.Count(src[:i], "\n")
		}
		src = src[i:]
		raw := strings.HasPrefix(src, "{{{")
		closer := "}}"
		start := 2
		if raw {
			closer, start = "}}}", 3
		}
		j := strings.Index(src[start:], closer)
		if j < 0 {
			return nil, fmt.Errorf("line %d: %q is not closed with %s", line, clip(src, 20), closer)
		}
		inner := strings.TrimSpace(src[start : start+j])
		whole := src[:start+j+len(closer)]
		tok := token{line: line}
		switch {
		case raw:
			tok.kind, tok.text = "raw", inner
		case strings.HasPrefix(inner, "!"):
			tok.kind = "comment"
		case strings.HasPrefix(inner, "#"):
			tok.kind, tok.text = "open", strings.TrimSpace(inner[1:])
		case strings.HasPrefix(inner, "/"):
			tok.kind, tok.text = "close", strings.TrimSpace(inner[1:])
		case inner == "else":
			tok.kind = "else"
		default:
			tok.kind, tok.text = "var", inner
		}
		if (tok.kind == "var" || tok.kind == "raw") && tok.text == "" {
			return nil, fmt.Errorf("line %d: an empty {{ }}", line)
		}
		out = append(out, tok)
		line += strings.Count(whole, "\n")
		src = src[len(whole):]
	}
	return out, nil
}

// standalone drops the line around a block tag that stands alone on it:
// the white space before it on its line and the line break after it.
func standalone(toks []token) []token {
	isBlock := func(t token) bool {
		return t.kind == "open" || t.kind == "close" || t.kind == "else" || t.kind == "comment"
	}
	blank := func(s string) bool { return strings.Trim(s, " \t\r") == "" }
	// Decide on the original text first: stripping one tag's line must not
	// change whether the next tag stands alone.
	alone := make([]bool, len(toks))
	for i, t := range toks {
		if !isBlock(t) {
			continue
		}
		before := i == 0
		if i > 0 && toks[i-1].kind == "text" {
			prev := toks[i-1].text
			k := strings.LastIndexByte(prev, '\n')
			before = blank(prev[k+1:]) && (k >= 0 || i-1 == 0)
		}
		after := i == len(toks)-1
		if i+1 < len(toks) && toks[i+1].kind == "text" {
			next := toks[i+1].text
			if k := strings.IndexByte(next, '\n'); k >= 0 {
				after = blank(next[:k])
			} else {
				after = blank(next) && i+1 == len(toks)-1
			}
		}
		alone[i] = before && after
	}
	for i := range toks {
		if !alone[i] {
			continue
		}
		if i > 0 {
			k := strings.LastIndexByte(toks[i-1].text, '\n')
			toks[i-1].text = toks[i-1].text[:k+1]
		}
		if i+1 < len(toks) && toks[i+1].kind == "text" {
			nt := toks[i+1].text
			if k := strings.IndexByte(nt, '\n'); k >= 0 {
				toks[i+1].text = nt[k+1:]
			} else {
				toks[i+1].text = ""
			}
		}
	}
	return toks
}

// --- parsing -----------------------------------------------------------------

type tparser struct {
	toks []token
	i    int
}

// block reads nodes until the close or else of the block named name (""
// at the top), returning that token.
func (p *tparser) block(name string) ([]*node, *token, error) {
	var out []*node
	for p.i < len(p.toks) {
		t := p.toks[p.i]
		p.i++
		switch t.kind {
		case "text":
			if t.text != "" {
				out = append(out, &node{kind: "text", text: t.text})
			}
		case "comment":
		case "var", "raw":
			out = append(out, &node{kind: t.kind, text: t.text, line: t.line})
		case "else", "close":
			if name == "" {
				if t.kind == "else" {
					return nil, nil, fmt.Errorf("line %d: {{else}} outside a block", t.line)
				}
				return out, &t, nil
			}
			return out, &t, nil
		case "open":
			kind, path, _ := strings.Cut(t.text, " ")
			path = strings.TrimSpace(path)
			switch kind {
			case "each", "if", "unless":
			default:
				return nil, nil, fmt.Errorf("line %d: {{#%s}} is not a block (use #each, #if or #unless)", t.line, kind)
			}
			if path == "" {
				return nil, nil, fmt.Errorf("line %d: {{#%s}} needs a name, e.g. {{#%s this.lines}}", t.line, kind, kind)
			}
			n := &node{kind: kind, text: path, line: t.line}
			kids, end, err := p.block(kind)
			if err != nil {
				return nil, nil, err
			}
			n.children = kids
			if end != nil && end.kind == "else" {
				if n.elseKids, end, err = p.block(kind); err != nil {
					return nil, nil, err
				}
				if end != nil && end.kind == "else" {
					return nil, nil, fmt.Errorf("line %d: a second {{else}} in {{#%s}}", end.line, kind)
				}
			}
			if end == nil {
				return nil, nil, fmt.Errorf("line %d: {{#%s %s}} is not closed with {{/%s}}", t.line, kind, path, kind)
			}
			if end.text != kind {
				return nil, nil, fmt.Errorf("line %d: {{/%s}} closes {{#%s}} (line %d); expected {{/%s}}", end.line, end.text, kind, t.line, kind)
			}
			out = append(out, n)
		}
	}
	return out, nil, nil
}

// --- rendering ---------------------------------------------------------------

type scope struct {
	this   any
	index  int // 1-based inside an each block
	parent *scope
	root   any
}

type renderer struct {
	esc     Escape
	max     int
	over    bool
	missing map[string]bool
}

func (r *renderer) nodes(b *strings.Builder, ns []*node, s *scope) {
	for _, n := range ns {
		if r.max > 0 && b.Len() > r.max {
			r.over = true
			return
		}
		switch n.kind {
		case "text":
			b.WriteString(n.text)
		case "var", "raw":
			v, ok := r.lookup(n.text, s)
			if !ok {
				r.missing[n.text] = true
				continue
			}
			str := valueText(v)
			switch {
			case r.esc == EscapeWord:
				str = wordBreaks.Replace(html.EscapeString(str))
			case n.kind == "var" && r.esc == EscapeHTML:
				str = html.EscapeString(str)
			}
			b.WriteString(str)
		case "if", "unless":
			// Absent is false here, the usual way to leave a part out.
			v, _ := r.lookup(n.text, s)
			if truthy(v) == (n.kind == "if") {
				r.nodes(b, n.children, s)
			} else {
				r.nodes(b, n.elseKids, s)
			}
		case "each":
			v, _ := r.lookup(n.text, s)
			list, isList := v.([]any)
			if !isList && v != nil {
				if m, isObj := v.(map[string]any); isObj {
					list = objectEntries(m)
				} else {
					list = []any{v}
				}
			}
			if len(list) == 0 {
				r.nodes(b, n.elseKids, s)
				continue
			}
			for i, e := range list {
				r.nodes(b, n.children, &scope{this: e, index: i + 1, parent: s, root: s.root})
			}
		}
	}
}

// objectEntries makes an object a list of {key, value}, by key.
func objectEntries(m map[string]any) []any {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]any, len(keys))
	for i, k := range keys {
		out[i] = map[string]any{"key": k, "value": m[k]}
	}
	return out
}

// lookup finds a path: this, this.a.b, parent.…, root.…, this_index, or a
// name looked up from the current level outwards.
func (r *renderer) lookup(path string, s *scope) (any, bool) {
	switch path {
	case "this", ".":
		return s.this, true
	case "this_index", "@index":
		return s.index, s.index > 0
	case "this_first", "@first":
		return s.index == 1, s.index > 0
	}
	parts := strings.Split(path, ".")
	switch parts[0] {
	case "this":
		return dig(s.this, parts[1:])
	case "root":
		return dig(s.root, parts[1:])
	case "parent":
		cur := s
		for len(parts) > 0 && parts[0] == "parent" {
			if cur.parent == nil {
				return nil, false
			}
			cur, parts = cur.parent, parts[1:]
		}
		if len(parts) == 0 {
			return cur.this, true
		}
		return dig(cur.this, parts)
	}
	for cur := s; cur != nil; cur = cur.parent {
		if v, ok := dig(cur.this, parts); ok {
			return v, true
		}
	}
	return nil, false
}

func dig(v any, parts []string) (any, bool) {
	for _, p := range parts {
		switch x := v.(type) {
		case map[string]any:
			var ok bool
			if v, ok = x[p]; !ok {
				return nil, false
			}
		case []any:
			i, err := strconv.Atoi(p)
			if p == "length" {
				v = len(x)
				continue
			}
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			v = x[i]
		default:
			return nil, false
		}
	}
	return v, true
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	case int:
		return x != 0
	case json.Number:
		f, _ := x.Float64()
		return f != 0
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

// valueText writes a value: text as it is, numbers as JSON writes them,
// lists and objects as compact JSON, null as nothing.
func valueText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case json.Number:
		return x.String()
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
