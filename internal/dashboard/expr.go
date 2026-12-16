package dashboard

// Conditions in dashboards: a layer's "show only when", a colour rule, an
// alert's "any row matches", a card's status. They are short expressions
// over one row's columns, as a person writes them:
//
//	status = 'down'
//	temp > limit
//	temp >= limit - 1 and room != 'lab'
//	not (open < 3 or team = "Search")
//	name contains 'pay'
//
// Numbers compare as numbers ("1,200" and "45%" too), everything else as
// text, ignoring case. A name that is not a column is read as text, so
// status = down works without quotes.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Expr is a parsed condition or value.
type Expr struct{ n node }

type node interface{ eval(row map[string]any) any }

type (
	litNode struct{ v any }
	colNode struct{ name string }
	notNode struct{ x node }
	binNode struct {
		op   string
		l, r node
	}
)

func (n litNode) eval(map[string]any) any { return n.v }

func (n colNode) eval(row map[string]any) any {
	if v, ok := row[n.name]; ok {
		return v
	}
	if strings.HasPrefix(n.name, "row.") {
		if v, ok := row[strings.TrimPrefix(n.name, "row.")]; ok {
			return v
		}
	}
	return n.name // not a column: the word itself
}

func (n notNode) eval(row map[string]any) any { return !truth(n.x.eval(row)) }

func (n binNode) eval(row map[string]any) any {
	switch n.op {
	case "and":
		return truth(n.l.eval(row)) && truth(n.r.eval(row))
	case "or":
		return truth(n.l.eval(row)) || truth(n.r.eval(row))
	}
	a, b := n.l.eval(row), n.r.eval(row)
	switch n.op {
	case "+", "-", "*", "/":
		x, okx := Num(a)
		y, oky := Num(b)
		if !okx || !oky {
			if n.op == "+" {
				return cellText(a) + cellText(b)
			}
			return math.NaN()
		}
		switch n.op {
		case "+":
			return x + y
		case "-":
			return x - y
		case "*":
			return x * y
		}
		if y == 0 {
			return math.NaN()
		}
		return x / y
	case "contains":
		return strings.Contains(strings.ToLower(cellText(a)), strings.ToLower(cellText(b)))
	}
	c, ok := cmp(a, b)
	switch n.op {
	case "=":
		return ok && c == 0
	case "!=":
		return !ok || c != 0
	case ">":
		return ok && c > 0
	case ">=":
		return ok && c >= 0
	case "<":
		return ok && c < 0
	case "<=":
		return ok && c <= 0
	}
	return false
}

// cmp compares two values: as numbers when both are, else as text.
func cmp(a, b any) (int, bool) {
	x, okx := Num(a)
	y, oky := Num(b)
	if okx && oky {
		if math.IsNaN(x) || math.IsNaN(y) {
			return 0, false
		}
		switch {
		case x < y:
			return -1, true
		case x > y:
			return 1, true
		}
		return 0, true
	}
	if a == nil || b == nil {
		if a == nil && b == nil {
			return 0, true
		}
		return 0, false
	}
	return strings.Compare(strings.ToLower(cellText(a)), strings.ToLower(cellText(b))), true
}

func truth(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		s := strings.ToLower(strings.TrimSpace(x))
		return s != "" && s != "false" && s != "no" && s != "0"
	}
	return true
}

// Holds says whether the condition holds for row (an empty condition does).
func (e *Expr) Holds(row map[string]any) bool {
	if e == nil || e.n == nil {
		return true
	}
	return truth(e.n.eval(row))
}

// Value is the expression's value for row (a number, text or yes/no).
func (e *Expr) Value(row map[string]any) any {
	if e == nil || e.n == nil {
		return nil
	}
	return e.n.eval(row)
}

// ParseExpr reads a condition or value ("" gives an empty one, which holds).
func ParseExpr(s string) (*Expr, error) {
	p := &parser{toks: lex(s)}
	if len(p.toks) == 0 {
		return &Expr{}, nil
	}
	n, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.i < len(p.toks) {
		return nil, fmt.Errorf("%q: did not expect %q", s, p.toks[p.i].s)
	}
	return &Expr{n: n}, nil
}

type tok struct {
	kind string // num | str | word | op | ( | )
	s    string
}

func lex(s string) []tok {
	var out []tok
	r := []rune(s)
	for i := 0; i < len(r); {
		c := r[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case c == '(' || c == ')':
			out = append(out, tok{string(c), string(c)})
			i++
		case c == '\'' || c == '"':
			j := i + 1
			for j < len(r) && r[j] != c {
				j++
			}
			out = append(out, tok{"str", string(r[i+1 : min(j, len(r))])})
			i = j + 1
		case strings.ContainsRune("=!<>", c):
			j := i + 1
			if j < len(r) && r[j] == '=' {
				j++
			}
			op := string(r[i:j])
			if op == "==" {
				op = "="
			}
			if op == "!" {
				op = "not"
			}
			out = append(out, tok{"op", op})
			i = j
		case strings.ContainsRune("+-*/", c):
			out = append(out, tok{"op", string(c)})
			i++
		case unicode.IsDigit(c) || (c == '.' && i+1 < len(r) && unicode.IsDigit(r[i+1])):
			j := i
			for j < len(r) && (unicode.IsDigit(r[j]) || r[j] == '.' || r[j] == ',') {
				j++
			}
			out = append(out, tok{"num", strings.ReplaceAll(string(r[i:j]), ",", "")})
			i = j
		default:
			j := i
			for j < len(r) && (unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) || r[j] == '_' || r[j] == '.' || (r[j] == '-' && j+1 < len(r) && (unicode.IsLetter(r[j+1]) || unicode.IsDigit(r[j+1])) && j > i)) {
				j++
			}
			if j == i {
				j = i + 1 // a character that means nothing: its own token, refused by the parser
			}
			w := string(r[i:j])
			switch strings.ToLower(w) {
			case "and", "or", "not", "contains":
				out = append(out, tok{"op", strings.ToLower(w)})
			case "&&":
				out = append(out, tok{"op", "and"})
			default:
				out = append(out, tok{"word", w})
			}
			i = j
		}
	}
	return out
}

type parser struct {
	toks []tok
	i    int
}

func (p *parser) peek() tok {
	if p.i < len(p.toks) {
		return p.toks[p.i]
	}
	return tok{}
}

func (p *parser) or() (node, error) {
	l, err := p.and()
	for err == nil && p.peek().kind == "op" && p.peek().s == "or" {
		p.i++
		var r node
		if r, err = p.and(); err == nil {
			l = binNode{"or", l, r}
		}
	}
	return l, err
}

func (p *parser) and() (node, error) {
	l, err := p.cmp()
	for err == nil && p.peek().kind == "op" && p.peek().s == "and" {
		p.i++
		var r node
		if r, err = p.cmp(); err == nil {
			l = binNode{"and", l, r}
		}
	}
	return l, err
}

func (p *parser) cmp() (node, error) {
	l, err := p.sum()
	if err != nil {
		return nil, err
	}
	switch t := p.peek(); {
	case t.kind == "op" && (t.s == "=" || t.s == "!=" || t.s == ">" || t.s == ">=" || t.s == "<" || t.s == "<=" || t.s == "contains"):
		p.i++
		r, err := p.sum()
		if err != nil {
			return nil, err
		}
		return binNode{t.s, l, r}, nil
	}
	return l, nil
}

func (p *parser) sum() (node, error) {
	l, err := p.unary()
	for err == nil && p.peek().kind == "op" && strings.Contains("+-*/", p.peek().s) && p.peek().s != "" {
		op := p.peek().s
		p.i++
		var r node
		if r, err = p.unary(); err == nil {
			l = binNode{op, l, r}
		}
	}
	return l, err
}

func (p *parser) unary() (node, error) {
	t := p.peek()
	switch {
	case t.kind == "op" && t.s == "not":
		p.i++
		x, err := p.unary()
		return notNode{x}, err
	case t.kind == "op" && t.s == "-":
		p.i++
		x, err := p.unary()
		return binNode{"-", litNode{0.0}, x}, err
	case t.kind == "(":
		p.i++
		n, err := p.or()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != ")" {
			return nil, fmt.Errorf("a ( has no )")
		}
		p.i++
		return n, nil
	case t.kind == "num":
		p.i++
		f, err := strconv.ParseFloat(t.s, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a number", t.s)
		}
		return litNode{f}, nil
	case t.kind == "str":
		p.i++
		return litNode{t.s}, nil
	case t.kind == "word":
		p.i++
		switch strings.ToLower(t.s) {
		case "true", "yes":
			return litNode{true}, nil
		case "false", "no":
			return litNode{false}, nil
		}
		return colNode{t.s}, nil
	case t.kind == "":
		return nil, fmt.Errorf("the condition ends too soon")
	}
	return nil, fmt.Errorf("did not expect %q", t.s)
}
