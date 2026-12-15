package builtin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"workflowstudio/internal/textutil"
)

// --- read_outline / read_symbol ---------------------------------------------
//
// An outline lists a file's classes, functions, methods and other
// definitions with their line ranges, so an agent can read the one function
// it means to change instead of a whole long file. It is found from the
// text with a few rules per family of languages, not by a compiler: it
// works for any project without its toolchain, and is right for ordinary
// code, not for every trick a language allows.

// symbol is one definition in a file.
type symbol struct {
	Kind       string // func, method, class, type, heading…
	Name       string // its name; a Go method's is Receiver.Name
	Sig        string // its first line, trimmed
	Start, End int    // 1-based lines, inclusive (End includes the closing brace)
	Depth      int    // 0 at the top of the file
	Parent     string // the enclosing symbol's qualified name, if any
	parentKind string
	loose      bool // found only by the method-shaped rule (see braceOutline)
}

// Qualified is the name with its parents, as read_symbol accepts it:
// Outer.Inner.method.
func (s symbol) Qualified() string {
	if s.Parent == "" {
		return s.Name
	}
	return s.Parent + "." + s.Name
}

// outlineLang is the family of rules a file's extension calls for.
func outlineLang(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "go"
	case ".py", ".pyi":
		return "python"
	case ".rb":
		return "ruby"
	case ".md", ".markdown":
		return "markdown"
	case ".rs":
		return "rust"
	case ".java", ".kt", ".kts", ".cs", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts",
		".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".swift", ".php", ".scala", ".dart", ".groovy", ".gradle":
		return "brace"
	}
	return ""
}

// outline finds the definitions in a file's lines.
func outline(lang string, lines []string) []symbol {
	var syms []symbol
	switch lang {
	case "go", "brace", "rust":
		syms = braceOutline(lang, lines)
		nest(syms)
		// A line shaped like a method's start is one only at the top of
		// the file or right inside a class; inside a function it is a call
		// with a callback (useEffect(() => {, setTimeout(…, {).
		kept := syms[:0]
		for _, s := range syms {
			if !s.loose || s.Depth == 0 || classKinds[s.parentKind] {
				kept = append(kept, s)
			}
		}
		syms = kept
	case "python":
		syms = indentOutline(lines, pyDefRE, false)
	case "ruby":
		syms = indentOutline(lines, rbDefRE, true)
	case "markdown":
		syms = markdownOutline(lines)
	}
	nest(syms)
	return syms
}

// nest sets each symbol's depth and parent from the ranges (syms in order
// of their first line).
func nest(syms []symbol) {
	var open []int
	for i := range syms {
		for len(open) > 0 && syms[open[len(open)-1]].End < syms[i].Start {
			open = open[:len(open)-1]
		}
		syms[i].Depth, syms[i].Parent, syms[i].parentKind = len(open), "", ""
		if len(open) > 0 {
			p := syms[open[len(open)-1]]
			syms[i].Parent, syms[i].parentKind = p.Qualified(), p.Kind
		}
		open = append(open, i)
	}
}

var (
	goFuncRE   = regexp.MustCompile(`^func\s+(?:\(\s*(?:[A-Za-z_]\w*\s+)?\*?\s*([A-Za-z_]\w*)[^)]*\)\s*)?([A-Za-z_]\w*)`)
	goTypeRE   = regexp.MustCompile(`^type\s+([A-Za-z_]\w*)\b(?:\[[^\]]*\])?\s*(struct|interface)?`)
	goValueRE  = regexp.MustCompile(`^(var|const)\s+([A-Za-z_]\w*)\b`)
	classRE    = regexp.MustCompile(`\b(class|interface|enum|struct|record|trait|object|namespace|module|protocol|extension|union)\s+([A-Za-z_$][\w$]*)`)
	rustImplRE = regexp.MustCompile(`^\s*(?:unsafe\s+)?impl\b(?:\s*<[^{]*?>)?\s+(?:[\w:<>, &']+?\s+for\s+)?([A-Za-z_]\w*)`)
	funcRE     = regexp.MustCompile(`\b(function|fn|fun|func|def)\s*\*?\s+([A-Za-z_$][\w$]*)`)
	arrowRE    = regexp.MustCompile(`^\s*(?:export\s+)?(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*(?::[^=]+)?=\s*(?:async\s+)?(?:function\b|\([^)]*\)\s*(?::\s*[^=]+)?=>|[A-Za-z_$][\w$]*\s*=>)`)
	methodRE   = regexp.MustCompile(`^\s*(?:(?:public|private|protected|internal|static|final|abstract|override|virtual|async|synchronized|export|default|readonly|sealed|open|suspend|inline|extern|unsafe|get|set|pub(?:\([^)]*\))?)\s+)*(?:[\w<>\[\],.?:*&]+\s+)?([A-Za-z_$][\w$]*)\s*(?:<[^>()]*>)?\s*\(`)
	pyDefRE    = regexp.MustCompile(`^(\s*)(?:async\s+)?(def|class)\s+([A-Za-z_]\w*)`)
	rbDefRE    = regexp.MustCompile(`^(\s*)(def|class|module)\s+((?:self\.)?[\w:]+[?!=]?)`)
	headingRE  = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
)

// classKinds are the kinds whose bodies hold methods.
var classKinds = map[string]bool{"class": true, "interface": true, "enum": true, "struct": true, "record": true, "trait": true, "object": true,
	"namespace": true, "module": true, "protocol": true, "extension": true, "union": true, "impl": true}

// notMethods are words that look like a call or a method's start but are
// statements.
var notMethods = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "catch": true, "return": true, "new": true,
	"else": true, "do": true, "try": true, "throw": true, "foreach": true, "using": true, "lock": true, "when": true, "match": true,
	"sizeof": true, "typeof": true, "await": true, "yield": true, "delete": true, "super": true, "this": true, "elif": true, "with": true}

// scanned is what a pass over a brace language's text found outside
// comments and strings: the braces and semicolons, and which lines start
// inside a comment or a string (no definition starts there).
type scanned struct {
	marks   []mark
	inside  []bool // line i (0-based) starts in a comment or string
	closeOf map[int]int
}

type mark struct {
	c    byte
	line int // 0-based
}

// scanBraces runs over the text once, minding comments and strings, and
// pairs each { with its }.
func scanBraces(lang string, lines []string) scanned {
	sc := scanned{inside: make([]bool, len(lines)), closeOf: map[int]int{}}
	const (
		code = iota
		block
		str
	)
	state, quote := code, byte(0)
	var stack []int
	for i, l := range lines {
		sc.inside[i] = state != code
		for j := 0; j < len(l); j++ {
			c := l[j]
			switch state {
			case block:
				if c == '*' && j+1 < len(l) && l[j+1] == '/' {
					state, j = code, j+1
				}
				continue
			case str:
				if c == '\\' {
					j++
				} else if c == quote {
					state = code
				}
				continue
			}
			switch c {
			case '/':
				if j+1 < len(l) && l[j+1] == '/' {
					j = len(l)
				} else if j+1 < len(l) && l[j+1] == '*' {
					state, j = block, j+1
				}
			case '#':
				if lang == "brace" && strings.HasPrefix(strings.TrimSpace(l), "#") {
					j = len(l) // C preprocessor lines, PHP and shell-like comments
				}
			case '"', '`':
				state, quote = str, c
			case '\'':
				// Rust lifetimes ('a) and Go runes: a quote is a string only
				// when it closes soon after
				if k := strings.IndexByte(l[j+1:], '\''); k >= 0 && (lang != "rust" || k <= 2 || l[j+1] == '\\') {
					j += k + 1
				}
			case '{':
				stack = append(stack, len(sc.marks))
				sc.marks = append(sc.marks, mark{'{', i})
			case '}':
				if n := len(stack); n > 0 {
					sc.closeOf[stack[n-1]] = i
					stack = stack[:n-1]
				}
				sc.marks = append(sc.marks, mark{'}', i})
			case ';':
				sc.marks = append(sc.marks, mark{';', i})
			}
		}
		if state == str && quote != '`' {
			state = code // an unclosed quote does not run past its line
		}
	}
	return sc
}

// callWithText tells a call whose first argument is a string, such as
// describe("…", () => {, from a method's definition.
func callWithText(line, upToParen string) bool {
	rest := strings.TrimSpace(line[strings.Index(line, upToParen)+len(upToParen):])
	return rest != "" && strings.ContainsRune("\"'`", rune(rest[0]))
}

// braceOutline finds definitions in Go and the C-like languages; a
// definition runs to the brace that closes its body.
func braceOutline(lang string, lines []string) []symbol {
	sc := scanBraces(lang, lines)
	type found struct {
		line       int
		kind, name string
		needBody   bool // a method-like line only counts with a body
	}
	var defs []found
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if sc.inside[i] || t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "*") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "@") {
			continue
		}
		if lang == "go" {
			if m := goFuncRE.FindStringSubmatch(l); m != nil {
				if m[1] != "" {
					defs = append(defs, found{i, "method", m[1] + "." + m[2], false})
				} else {
					defs = append(defs, found{i, "func", m[2], false})
				}
			} else if m := goTypeRE.FindStringSubmatch(l); m != nil {
				defs = append(defs, found{i, textutil.FirstNonEmpty(m[2], "type"), m[1], false})
			} else if m := goValueRE.FindStringSubmatch(l); m != nil {
				defs = append(defs, found{i, m[1], m[2], false})
			}
			continue
		}
		if lang == "rust" {
			if m := rustImplRE.FindStringSubmatch(l); m != nil {
				defs = append(defs, found{i, "impl", m[1], false})
				continue
			}
		}
		if m := classRE.FindStringSubmatch(l); m != nil && !strings.Contains(l[:strings.Index(l, m[0])], "(") {
			defs = append(defs, found{i, m[1], m[2], false})
			continue
		}
		if m := funcRE.FindStringSubmatch(l); m != nil {
			defs = append(defs, found{i, "func", m[2], false})
			continue
		}
		if m := arrowRE.FindStringSubmatch(l); m != nil {
			defs = append(defs, found{i, "func", m[1], false})
			continue
		}
		if m := methodRE.FindStringSubmatch(l); m != nil && !notMethods[m[1]] && !strings.HasSuffix(t, ";") && !strings.HasPrefix(t, ".") && !strings.Contains(t, "=") && !callWithText(l, m[0]) {
			defs = append(defs, found{i, "method", m[1], true})
		}
	}
	var syms []symbol
	mi := 0
	for d, f := range defs {
		limit := len(lines) // the body must open before the next definition starts
		if d+1 < len(defs) {
			limit = defs[d+1].line
		}
		limit = max(min(limit, f.line+25), f.line+1)
		for mi < len(sc.marks) && sc.marks[mi].line < f.line {
			mi++
		}
		end, body := f.line, false
		for k := mi; k < len(sc.marks) && sc.marks[k].line < limit; k++ {
			m := sc.marks[k]
			if m.c == '{' {
				if c, ok := sc.closeOf[k]; ok {
					end = c
				} else {
					end = len(lines) - 1
				}
				body = true
			}
			break // the first brace or semicolon after the start decides
		}
		if f.needBody && !body {
			continue
		}
		sig := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(lines[f.line]), "{"))
		syms = append(syms, symbol{Kind: f.kind, Name: f.name, Sig: textutil.Clip(sig, 140), Start: f.line + 1, End: end + 1, loose: f.needBody})
	}
	return syms
}

// indentOutline finds definitions in languages where a body is indented
// under its first line (Python; Ruby, whose body also ends with "end").
func indentOutline(lines []string, re *regexp.Regexp, endKeyword bool) []symbol {
	var syms []symbol
	indent := func(l string) int { return len(l) - len(strings.TrimLeft(l, " \t")) }
	for i, l := range lines {
		m := re.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		in := len(m[1])
		end := i
		for k := i + 1; k < len(lines); k++ {
			t := strings.TrimSpace(lines[k])
			if t == "" || (!endKeyword && strings.HasPrefix(t, "#") && indent(lines[k]) > in) {
				continue
			}
			if indent(lines[k]) <= in {
				if endKeyword && (t == "end" || strings.HasPrefix(t, "end ") || strings.HasPrefix(t, "end#")) {
					end = k
				}
				if !endKeyword && (strings.HasPrefix(t, ")") || strings.HasPrefix(t, "]")) {
					end = k // a signature over several lines closes at the definition's indent
					continue
				}
				break
			}
			end = k
		}
		start := i
		for start > 0 && strings.HasPrefix(strings.TrimSpace(lines[start-1]), "@") && indent(lines[start-1]) == in {
			start-- // Python decorators belong to what they decorate
		}
		kind := m[2]
		if kind == "def" {
			kind = "func"
			if in > 0 {
				kind = "method"
			}
		}
		syms = append(syms, symbol{Kind: kind, Name: m[3], Sig: textutil.Clip(strings.TrimSpace(l), 140), Start: start + 1, End: end + 1})
	}
	return syms
}

// markdownOutline lists a document's headings; a section runs to the next
// heading of the same or a higher level.
func markdownOutline(lines []string) []symbol {
	type h struct{ line, level int }
	var hs []h
	fence := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			continue
		}
		if !fence {
			if m := headingRE.FindStringSubmatch(l); m != nil {
				hs = append(hs, h{i, len(m[1])})
			}
		}
	}
	var syms []symbol
	for k, x := range hs {
		end := len(lines) - 1
		for _, y := range hs[k+1:] {
			if y.level <= x.level {
				end = y.line - 1
				break
			}
		}
		for end > x.line && strings.TrimSpace(lines[end]) == "" {
			end--
		}
		title := headingRE.FindStringSubmatch(lines[x.line])[2]
		syms = append(syms, symbol{Kind: "h" + fmt.Sprint(x.level), Name: title, Sig: strings.TrimSpace(lines[x.line]), Start: x.line + 1, End: end + 1})
	}
	return syms
}

// loadOutline reads a workspace file and outlines it.
func loadOutline(b *Box, path string) (rel string, lines []string, syms []symbol, err error) {
	abs, rel, err := b.resolve(path)
	if err != nil {
		return "", nil, nil, err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return rel, nil, nil, fmt.Errorf("%s does not exist", rel)
	}
	if fi.IsDir() {
		return rel, nil, nil, fmt.Errorf("%s is a directory; use list_directory", rel)
	}
	if fi.Size() > maxFileEdit {
		return rel, nil, nil, fmt.Errorf("%s is larger than 8 MB", rel)
	}
	lang := outlineLang(rel)
	if lang == "" {
		return rel, nil, nil, fmt.Errorf("no outline for %s files; use read_file with start_line/end_line", textutil.FirstNonEmpty(filepath.Ext(rel), "these"))
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return rel, nil, nil, err
	}
	if isBinary(data) {
		return rel, nil, nil, fmt.Errorf("%s is a binary file", rel)
	}
	lines = splitLines(strings.ReplaceAll(string(data), "\r\n", "\n"))
	return rel, lines, outline(lang, lines), nil
}

func readOutline(_ context.Context, b *Box, a args) (string, error) {
	paths := a.strs("paths")
	if p := a.str("path"); p != "" {
		paths = append([]string{p}, paths...)
	}
	if len(paths) == 0 {
		return "", errors.New(`give "path" (or "paths" for several files)`)
	}
	maxDepth := a.num("max_depth", 0, 0, 20)
	var out strings.Builder
	for i, p := range paths {
		if i > 0 {
			out.WriteString("\n")
		}
		rel, lines, syms, err := loadOutline(b, p)
		if err != nil {
			if len(paths) == 1 {
				return "", err
			}
			fmt.Fprintf(&out, "== %s: %v\n", p, err)
			continue
		}
		fmt.Fprintf(&out, "== %s (%s, %s)\n", rel, plural(len(lines), "line", "lines"), plural(len(syms), "definition", "definitions"))
		if len(syms) == 0 {
			out.WriteString("(no definitions found; use read_file)\n")
			continue
		}
		w := len(fmt.Sprint(len(lines)))
		for _, s := range syms {
			if maxDepth > 0 && s.Depth >= maxDepth {
				continue
			}
			rng := fmt.Sprintf("%*d-%-*d", w, s.Start, w, s.End)
			fmt.Fprintf(&out, "%s %s%-7s %s\n", rng, strings.Repeat("  ", s.Depth), s.Kind, s.Sig)
		}
		if out.Len() > maxReadBytes {
			out.WriteString("… outline cut; give max_depth=1 or one file at a time\n")
			break
		}
	}
	out.WriteString("\nRead one with read_symbol (path, symbol) or read_file with start_line/end_line.\n")
	return out.String(), nil
}

// matchSymbols finds the definitions a name means: its qualified name
// (Store.Save), else its last part, else the same ignoring letter case.
func matchSymbols(syms []symbol, want string) []symbol {
	var hits []symbol
	for _, try := range []func(s symbol) bool{
		func(s symbol) bool { return s.Qualified() == want || s.Name == want },
		func(s symbol) bool { return strings.HasSuffix(s.Qualified(), "."+want) },
		func(s symbol) bool {
			return strings.EqualFold(s.Qualified(), want) || strings.EqualFold(s.Name, want) || strings.HasSuffix(strings.ToLower(s.Qualified()), "."+strings.ToLower(want))
		},
	} {
		for _, s := range syms {
			if try(s) {
				hits = append(hits, s)
			}
		}
		if len(hits) > 0 {
			return hits
		}
	}
	return nil
}

// docStart moves a definition's first line up over the comments and
// annotations right above it, which say what it is for.
func docStart(lines []string, start int) int {
	i := start - 1 // 0-based line of the definition
	for i > 0 {
		t := strings.TrimSpace(lines[i-1])
		if t == "" || !(strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "*") ||
			strings.HasPrefix(t, "#") || strings.HasPrefix(t, "@") || strings.HasPrefix(t, "///") || strings.HasPrefix(t, "[")) {
			break
		}
		if strings.HasPrefix(t, "#") && headingRE.MatchString(t) {
			break // a Markdown heading is not a comment
		}
		i--
	}
	return i + 1
}

func readSymbol(_ context.Context, b *Box, a args) (string, error) {
	p, err := a.need("path")
	if err != nil {
		return "", err
	}
	want, err := a.need("symbol")
	if err != nil {
		return "", err
	}
	rel, lines, syms, err := loadOutline(b, p)
	if err != nil {
		return "", err
	}
	hits := matchSymbols(syms, want)
	if len(hits) == 0 {
		var names []string
		for _, s := range syms {
			if s.Depth <= 1 {
				names = append(names, s.Qualified())
			}
		}
		return "", fmt.Errorf("no definition %q in %s. It has: %s. (find_usages finds a symbol in other files.)", want, rel, textutil.Clip(strings.Join(names, ", "), 1500))
	}
	var out strings.Builder
	budget := maxReadBytes
	for i, s := range hits {
		if i == 3 {
			fmt.Fprintf(&out, "\n… %d more named %q; give the qualified name (Parent.Name)\n", len(hits)-3, want)
			break
		}
		if i > 0 {
			out.WriteString("\n")
		}
		start := s.Start
		if _, set := a["include_docs"]; !set || a.flag("include_docs") {
			start = docStart(lines, s.Start)
		}
		end := min(s.End, start+maxReadLines-1)
		fmt.Fprintf(&out, "== %s: %s %s (lines %d-%d of %d)\n", rel, s.Kind, s.Qualified(), start, end, len(lines))
		w := len(fmt.Sprint(end))
		for n := start; n <= end; n++ {
			l := fmt.Sprintf("%*d | %s\n", w, n, lines[n-1])
			if budget -= len(l); budget < 0 {
				end = n - 1
				break
			}
			out.WriteString(l)
		}
		if end < s.End {
			fmt.Fprintf(&out, "… %s more; call read_file with start_line=%d end_line=%d\n", plural(s.End-end, "line", "lines"), end+1, s.End)
			break
		}
	}
	return out.String(), nil
}
