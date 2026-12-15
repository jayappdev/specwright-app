// Package htmlsel finds elements in an HTML page by CSS selector, for the
// html_extract tool: a flow step that takes fields from a page the same way
// every run, with no AI. It covers the selectors people write to pick data
// off a page; what it does not know is an error that names it, never a
// silent "no match".
//
// Supported: type (div, *), #id, .class, attributes ([a], [a=v], [a~=v],
// [a|=v], [a^=v], [a$=v], [a*=v], with an "i" flag), the combinators
// descendant, ">", "+" and "~", groups with ",", and the pseudo-classes
// :first-child, :last-child, :only-child, :nth-child(), :nth-last-child(),
// :first-of-type, :last-of-type, :nth-of-type(), :empty, :not(), :has()
// and :contains("text") (not standard CSS, but what scrapers use).
package htmlsel

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Selector is a parsed selector list.
type Selector struct {
	alts []complexSel
}

type complexSel struct {
	parts []part // left to right; parts[0].comb is unused
}

type part struct {
	comb byte // ' ', '>', '+', '~'
	c    compound
}

type compound struct {
	tag    string // "" or "*" for any
	checks []func(*html.Node) bool
}

// Compile parses a selector list.
func Compile(s string) (*Selector, error) {
	p := &parser{s: s}
	sel, err := p.list()
	if err != nil {
		return nil, fmt.Errorf("selector %q: %v", s, err)
	}
	p.ws()
	if p.i < len(p.s) {
		return nil, fmt.Errorf("selector %q: unexpected %q", s, p.s[p.i:])
	}
	return sel, nil
}

// Match reports whether n matches the selector.
func (s *Selector) Match(n *html.Node) bool {
	if n == nil || n.Type != html.ElementNode {
		return false
	}
	for _, c := range s.alts {
		if c.match(n, len(c.parts)-1) {
			return true
		}
	}
	return false
}

// All is every element under root (root itself excluded) that matches, in
// document order.
func (s *Selector) All(root *html.Node) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if s.Match(c) {
				out = append(out, c)
			}
			walk(c)
		}
	}
	walk(root)
	return out
}

// First is the first match under root, or nil.
func (s *Selector) First(root *html.Node) *html.Node {
	var found *html.Node
	var walk func(*html.Node) bool
	walk = func(n *html.Node) bool {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if s.Match(c) {
				found = c
				return true
			}
			if walk(c) {
				return true
			}
		}
		return false
	}
	walk(root)
	return found
}

func (c complexSel) match(n *html.Node, i int) bool {
	if !c.parts[i].c.match(n) {
		return false
	}
	if i == 0 {
		return true
	}
	switch c.parts[i].comb {
	case '>':
		p := n.Parent
		return p != nil && p.Type == html.ElementNode && c.match(p, i-1)
	case ' ':
		for p := n.Parent; p != nil && p.Type == html.ElementNode; p = p.Parent {
			if c.match(p, i-1) {
				return true
			}
		}
		return false
	case '+':
		p := prevElement(n)
		return p != nil && c.match(p, i-1)
	case '~':
		for p := prevElement(n); p != nil; p = prevElement(p) {
			if c.match(p, i-1) {
				return true
			}
		}
		return false
	}
	return false
}

func (c compound) match(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	if c.tag != "" && c.tag != "*" && !strings.EqualFold(n.Data, c.tag) {
		return false
	}
	for _, f := range c.checks {
		if !f(n) {
			return false
		}
	}
	return true
}

func prevElement(n *html.Node) *html.Node {
	for p := n.PrevSibling; p != nil; p = p.PrevSibling {
		if p.Type == html.ElementNode {
			return p
		}
	}
	return nil
}

func nextElement(n *html.Node) *html.Node {
	for p := n.NextSibling; p != nil; p = p.NextSibling {
		if p.Type == html.ElementNode {
			return p
		}
	}
	return nil
}

// Attr is an element's attribute, and whether it has it.
func Attr(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val, true
		}
	}
	return "", false
}

// Text is an element's text: its text nodes joined, white space collapsed,
// scripts and styles left out, and a space between block elements.
func Text(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			b.WriteString(n.Data)
			return
		case html.ElementNode:
			switch strings.ToLower(n.Data) {
			case "script", "style", "noscript", "template":
				return
			case "br", "p", "div", "li", "tr", "td", "th", "h1", "h2", "h3", "h4", "h5", "h6", "section", "article":
				b.WriteByte(' ')
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "p", "div", "li", "tr", "td", "th", "h1", "h2", "h3", "h4", "h5", "h6":
				b.WriteByte(' ')
			}
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

// --- the parser ---------------------------------------------------------------

type parser struct {
	s string
	i int
}

func (p *parser) ws() bool {
	start := p.i
	for p.i < len(p.s) && strings.IndexByte(" \t\n\r\f", p.s[p.i]) >= 0 {
		p.i++
	}
	return p.i > start
}

func (p *parser) peek() byte {
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *parser) list() (*Selector, error) {
	sel := &Selector{}
	for {
		p.ws()
		c, err := p.complex()
		if err != nil {
			return nil, err
		}
		sel.alts = append(sel.alts, c)
		p.ws()
		if p.peek() != ',' {
			return sel, nil
		}
		p.i++
	}
}

func (p *parser) complex() (complexSel, error) {
	var c complexSel
	comb := byte(' ')
	for {
		comp, err := p.compound()
		if err != nil {
			return c, err
		}
		c.parts = append(c.parts, part{comb: comb, c: comp})
		sawSpace := p.ws()
		switch ch := p.peek(); ch {
		case '>', '+', '~':
			p.i++
			p.ws()
			comb = ch
		case ',', ')', 0:
			return c, nil
		default:
			if !sawSpace {
				return c, fmt.Errorf("unexpected %q", p.s[p.i:])
			}
			comb = ' '
		}
	}
}

func isIdent(ch byte) bool {
	return ch == '-' || ch == '_' || ch >= 0x80 || ch >= '0' && ch <= '9' || ch|0x20 >= 'a' && ch|0x20 <= 'z'
}

func (p *parser) ident() string {
	start := p.i
	for p.i < len(p.s) {
		if p.s[p.i] == '\\' && p.i+1 < len(p.s) {
			p.i += 2
			continue
		}
		if !isIdent(p.s[p.i]) {
			break
		}
		p.i++
	}
	return strings.ReplaceAll(p.s[start:p.i], "\\", "")
}

func (p *parser) compound() (compound, error) {
	var c compound
	if ch := p.peek(); ch == '*' {
		p.i++
		c.tag = "*"
	} else if isIdent(ch) {
		c.tag = p.ident()
	}
	for {
		switch p.peek() {
		case '#':
			p.i++
			id := p.ident()
			if id == "" {
				return c, errors.New("# needs an id")
			}
			c.checks = append(c.checks, func(n *html.Node) bool { v, _ := Attr(n, "id"); return v == id })
		case '.':
			p.i++
			cl := p.ident()
			if cl == "" {
				return c, errors.New(". needs a class name")
			}
			c.checks = append(c.checks, func(n *html.Node) bool {
				v, _ := Attr(n, "class")
				for _, f := range strings.Fields(v) {
					if f == cl {
						return true
					}
				}
				return false
			})
		case '[':
			f, err := p.attr()
			if err != nil {
				return c, err
			}
			c.checks = append(c.checks, f)
		case ':':
			f, err := p.pseudo()
			if err != nil {
				return c, err
			}
			c.checks = append(c.checks, f)
		default:
			if c.tag == "" && len(c.checks) == 0 {
				if p.i >= len(p.s) {
					return c, errors.New("a selector is missing")
				}
				return c, fmt.Errorf("unexpected %q", p.s[p.i:])
			}
			return c, nil
		}
	}
}

func (p *parser) str() (string, error) {
	q := p.peek()
	if q != '"' && q != '\'' {
		v := p.ident()
		if v == "" {
			return "", errors.New("a value is missing")
		}
		return v, nil
	}
	p.i++
	var b strings.Builder
	for p.i < len(p.s) {
		ch := p.s[p.i]
		p.i++
		if ch == '\\' && p.i < len(p.s) {
			b.WriteByte(p.s[p.i])
			p.i++
			continue
		}
		if ch == q {
			return b.String(), nil
		}
		b.WriteByte(ch)
	}
	return "", errors.New("a quoted value is not closed")
}

func (p *parser) attr() (func(*html.Node) bool, error) {
	p.i++ // [
	p.ws()
	name := p.ident()
	if name == "" {
		return nil, errors.New("[ needs an attribute name")
	}
	p.ws()
	if p.peek() == ']' {
		p.i++
		return func(n *html.Node) bool { _, ok := Attr(n, name); return ok }, nil
	}
	op := ""
	if strings.IndexByte("~|^$*", p.peek()) >= 0 {
		op = string(p.peek())
		p.i++
	}
	if p.peek() != '=' {
		return nil, fmt.Errorf("[%s: expected = or ]", name)
	}
	p.i++
	p.ws()
	val, err := p.str()
	if err != nil {
		return nil, fmt.Errorf("[%s: %v", name, err)
	}
	p.ws()
	fold := false
	if ch := p.peek(); ch == 'i' || ch == 'I' {
		fold = true
		p.i++
		p.ws()
	} else if ch == 's' || ch == 'S' {
		p.i++
		p.ws()
	}
	if p.peek() != ']' {
		return nil, fmt.Errorf("[%s: expected ]", name)
	}
	p.i++
	if fold {
		val = strings.ToLower(val)
	}
	return func(n *html.Node) bool {
		v, ok := Attr(n, name)
		if !ok {
			return false
		}
		if fold {
			v = strings.ToLower(v)
		}
		switch op {
		case "":
			return v == val
		case "~":
			for _, f := range strings.Fields(v) {
				if f == val {
					return true
				}
			}
			return false
		case "|":
			return v == val || strings.HasPrefix(v, val+"-")
		case "^":
			return val != "" && strings.HasPrefix(v, val)
		case "$":
			return val != "" && strings.HasSuffix(v, val)
		}
		return val != "" && strings.Contains(v, val) // *
	}, nil
}

func (p *parser) args() (string, error) {
	if p.peek() != '(' {
		return "", errors.New("expected (")
	}
	depth, start := 0, p.i+1
	for ; p.i < len(p.s); p.i++ {
		switch p.s[p.i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				a := p.s[start:p.i]
				p.i++
				return a, nil
			}
		case '"', '\'':
			q := p.s[p.i]
			for p.i++; p.i < len(p.s) && p.s[p.i] != q; p.i++ {
				if p.s[p.i] == '\\' {
					p.i++
				}
			}
		}
	}
	return "", errors.New("( is not closed")
}

func (p *parser) pseudo() (func(*html.Node) bool, error) {
	p.i++ // :
	if p.peek() == ':' {
		return nil, errors.New("pseudo-elements (::) select no element; use @attr or the element's text instead")
	}
	name := strings.ToLower(p.ident())
	switch name {
	case "first-child":
		return func(n *html.Node) bool { return prevElement(n) == nil }, nil
	case "last-child":
		return func(n *html.Node) bool { return nextElement(n) == nil }, nil
	case "only-child":
		return func(n *html.Node) bool { return prevElement(n) == nil && nextElement(n) == nil }, nil
	case "first-of-type":
		return func(n *html.Node) bool { return position(n, true, false) == 1 }, nil
	case "last-of-type":
		return func(n *html.Node) bool { return position(n, true, true) == 1 }, nil
	case "empty":
		return func(n *html.Node) bool {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode || c.Type == html.TextNode && c.Data != "" {
					return false
				}
			}
			return true
		}, nil
	case "nth-child", "nth-last-child", "nth-of-type", "nth-last-of-type":
		a, err := p.args()
		if err != nil {
			return nil, fmt.Errorf(":%s %v", name, err)
		}
		step, off, err := nth(a)
		if err != nil {
			return nil, fmt.Errorf(":%s(%s): %v", name, a, err)
		}
		ofType, last := strings.HasSuffix(name, "of-type"), strings.Contains(name, "last")
		return func(n *html.Node) bool { return nthMatch(position(n, ofType, last), step, off) }, nil
	case "not", "has":
		a, err := p.args()
		if err != nil {
			return nil, fmt.Errorf(":%s %v", name, err)
		}
		inner, err := Compile(a)
		if err != nil {
			return nil, err
		}
		if name == "not" {
			return func(n *html.Node) bool { return !inner.Match(n) }, nil
		}
		return func(n *html.Node) bool { return inner.First(n) != nil }, nil
	case "contains":
		a, err := p.args()
		if err != nil {
			return nil, fmt.Errorf(":contains %v", err)
		}
		q := &parser{s: strings.TrimSpace(a)}
		text, err := q.str()
		if err != nil {
			return nil, fmt.Errorf(":contains(%s): %v", a, err)
		}
		return func(n *html.Node) bool { return strings.Contains(Text(n), text) }, nil
	case "":
		return nil, errors.New(": needs a pseudo-class name")
	}
	return nil, fmt.Errorf(":%s is not supported (supported: first-child, last-child, only-child, nth-child(), nth-last-child(), first-of-type, last-of-type, nth-of-type(), empty, not(), has(), contains())", name)
}

// position is n's 1-based place among its element siblings (of its type),
// counted from the end when last.
func position(n *html.Node, ofType, last bool) int {
	k := 1
	step := prevElement
	if last {
		step = nextElement
	}
	for s := step(n); s != nil; s = step(s) {
		if !ofType || strings.EqualFold(s.Data, n.Data) {
			k++
		}
	}
	return k
}

// nth parses an+b ("odd", "even", "3", "2n+1", "-n+3").
func nth(s string) (a, b int, err error) {
	s = strings.ToLower(strings.ReplaceAll(s, " ", ""))
	switch s {
	case "odd":
		return 2, 1, nil
	case "even":
		return 2, 0, nil
	}
	i := strings.IndexByte(s, 'n')
	if i < 0 {
		b, err = strconv.Atoi(s)
		return 0, b, err
	}
	switch as := s[:i]; as {
	case "", "+":
		a = 1
	case "-":
		a = -1
	default:
		if a, err = strconv.Atoi(as); err != nil {
			return 0, 0, err
		}
	}
	if rest := s[i+1:]; rest != "" {
		if b, err = strconv.Atoi(rest); err != nil {
			return 0, 0, err
		}
	}
	return a, b, nil
}

func nthMatch(pos, a, b int) bool {
	if a == 0 {
		return pos == b
	}
	d := pos - b
	return d%a == 0 && d/a >= 0
}
