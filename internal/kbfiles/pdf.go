package kbfiles

// The text of a PDF, page by page, without a PDF library: the objects are
// found by scanning the file (so a damaged cross-reference table does not
// matter), Flate streams are decompressed, object streams are opened, and
// each page's content stream is read for its text operators. Fonts with a
// ToUnicode map are decoded through it; simple fonts without one are read
// as WinAnsi. What it cannot read: scanned pages (images of text, which need
// OCR), encrypted files, and text drawn inside form XObjects.

import (
	"bytes"
	"compress/zlib"
	"encoding/ascii85"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"workflowstudio/internal/pdffonts"
)

// ErrPDFEncrypted is returned for a PDF that needs a password or is
// encrypted with permissions.
var ErrPDFEncrypted = errors.New("the PDF is encrypted: open it and save a copy without a password")

// maxPDFStream is the most a single stream may decompress to: enough for
// any page, small enough that a hostile file cannot fill the memory.
const maxPDFStream = 32 << 20

// maxCMap is the most codes a font's ToUnicode map may give: far more than
// any font has, and a bound on what a crafted map can make us build.
const maxCMap = 1 << 17

type pdfObj struct {
	dict   string // the object's text before "stream" (its dictionary, or the whole object)
	stream []byte // the decoded stream; nil when there is none or it cannot be decoded
}

type pdfFile struct {
	objs map[int]*pdfObj
	raw  []byte
}

var (
	pdfObjRE  = regexp.MustCompile(`(\d+)\s+(\d+)\s+obj\b`)
	pdfRefRE  = regexp.MustCompile(`^\s*(\d+)\s+\d+\s+R`)
	pdfRefsRE = regexp.MustCompile(`(\d+)\s+\d+\s+R`)
	filterRE  = regexp.MustCompile(`/(\w+)`)
	pdfNameRE = regexp.MustCompile(`/([^\s/<>\[\]()]+)\s*(\d+)\s+\d+\s+R`)
)

// PDFPages is the text of each page of a PDF, in page order.
func PDFPages(b []byte) ([]string, error) {
	if !bytes.HasPrefix(bytes.TrimLeft(b, "\x00\r\n\t "), []byte("%PDF")) {
		return nil, errors.New("not a PDF file")
	}
	f := &pdfFile{objs: map[int]*pdfObj{}, raw: b}
	f.scan()
	if bytes.Contains(b, []byte("/Encrypt")) && f.encrypted() {
		return nil, ErrPDFEncrypted
	}
	pages := f.pages()
	if len(pages) == 0 {
		return nil, errors.New("no pages found")
	}
	out := make([]string, len(pages))
	for i, p := range pages {
		out[i] = f.pageText(p)
	}
	return out, nil
}

// PDFText is a PDF's text with a "## Page n" heading before each page that
// has text.
func PDFText(b []byte) (string, error) {
	pages, err := PDFPages(b)
	if err != nil {
		return "", err
	}
	var parts []string
	for i, t := range pages {
		if strings.TrimSpace(t) != "" {
			parts = append(parts, fmt.Sprintf("## Page %d\n\n%s", i+1, t))
		}
	}
	return strings.Join(parts, "\n\n"), nil
}

// scan finds every "n 0 obj … endobj" in the file, then the objects kept
// inside object streams. A later definition of a number replaces an
// earlier one, as an incremental update does.
func (f *pdfFile) scan() {
	b := f.raw
	locs := pdfObjRE.FindAllSubmatchIndex(b, -1)
	for i, l := range locs {
		num, _ := strconv.Atoi(string(b[l[2]:l[3]]))
		start := l[1]
		end := len(b)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		body := b[start:end]
		o := &pdfObj{}
		if s := streamStart(body); s >= 0 {
			o.dict = string(body[:s])
			data := body[s:]
			// the data's length: /Length when it is a plain number that fits,
			// else up to "endstream"
			n := -1
			if v := dictVal(o.dict, "Length"); v != "" && !pdfRefRE.MatchString(v) {
				if x, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && x >= 0 && x <= len(data) {
					n = x
				}
			}
			if n < 0 {
				n = bytes.Index(data, []byte("endstream"))
				if n < 0 {
					n = len(data)
				}
			}
			o.stream = decodeStream(o.dict, data[:n])
		} else {
			if e := bytes.Index(body, []byte("endobj")); e >= 0 {
				body = body[:e]
			}
			o.dict = string(body)
		}
		f.objs[num] = o
	}
	// object streams (PDF 1.5): "num offset" pairs, then the objects
	for _, o := range f.objs {
		if o.stream == nil || nameVal(o.dict, "Type") != "ObjStm" {
			continue
		}
		n, _ := strconv.Atoi(strings.TrimSpace(dictVal(o.dict, "N")))
		first, _ := strconv.Atoi(strings.TrimSpace(dictVal(o.dict, "First")))
		if n <= 0 || first <= 0 || first > len(o.stream) {
			continue
		}
		head := strings.Fields(string(o.stream[:first]))
		type entry struct{ num, off int }
		var es []entry
		for i := 0; i+1 < len(head) && len(es) < n; i += 2 {
			num, e1 := strconv.Atoi(head[i])
			off, e2 := strconv.Atoi(head[i+1])
			if e1 == nil && e2 == nil && first+off <= len(o.stream) {
				es = append(es, entry{num, first + off})
			}
		}
		for i, e := range es {
			end := len(o.stream)
			if i+1 < len(es) && es[i+1].off >= e.off {
				end = es[i+1].off
			}
			if _, ok := f.objs[e.num]; !ok {
				f.objs[e.num] = &pdfObj{dict: string(o.stream[e.off:end])}
			}
		}
	}
}

// streamStart is where an object's stream data starts, or -1.
func streamStart(body []byte) int {
	i := bytes.Index(body, []byte("stream"))
	if i < 0 {
		return -1
	}
	if e := bytes.Index(body, []byte("endobj")); e >= 0 && e < i {
		return -1
	}
	j := i + len("stream")
	if j < len(body) && body[j] == '\r' {
		j++
	}
	if j < len(body) && body[j] == '\n' {
		j++
	}
	return j
}

// decodeStream undoes a stream's filters; nil for a filter it does not
// know (images, mostly).
func decodeStream(dict string, data []byte) []byte {
	filter := dictVal(dict, "Filter")
	if filter == "" {
		return data
	}
	names := filterRE.FindAllStringSubmatch(filter, -1)
	for _, n := range names {
		switch n[1] {
		case "FlateDecode", "Fl":
			r, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				return nil
			}
			out, err := io.ReadAll(io.LimitReader(r, maxPDFStream))
			if err != nil && len(out) == 0 {
				return nil
			}
			data = out
		case "ASCII85Decode", "A85":
			d := bytes.TrimSpace(data)
			d = bytes.TrimPrefix(d, []byte("<~"))
			if i := bytes.Index(d, []byte("~>")); i >= 0 {
				d = d[:i]
			}
			out := make([]byte, 4*len(d)/5+4)
			n, _, err := ascii85.Decode(out, d, true)
			if err != nil {
				return nil
			}
			data = out[:n]
		case "ASCIIHexDecode", "AHx":
			if i := bytes.IndexByte(data, '>'); i >= 0 {
				data = data[:i]
			}
			data = (&pdfLexer{b: append(append([]byte{'<'}, data...), '>')}).hex()
		default:
			return nil
		}
	}
	return data
}

// encrypted: the trailer (or the cross-reference stream) names an Encrypt
// dictionary.
func (f *pdfFile) encrypted() bool {
	if i := bytes.LastIndex(f.raw, []byte("trailer")); i >= 0 && bytes.Contains(f.raw[i:], []byte("/Encrypt")) {
		return true
	}
	for _, o := range f.objs {
		if nameVal(o.dict, "Type") == "XRef" && strings.Contains(o.dict, "/Encrypt") {
			return true
		}
	}
	return false
}

func (f *pdfFile) get(num int) *pdfObj {
	if o, ok := f.objs[num]; ok {
		return o
	}
	return &pdfObj{}
}

// resolve: v itself, or the object it refers to.
func (f *pdfFile) resolve(v string) string {
	if m := pdfRefRE.FindStringSubmatch(v); m != nil {
		n, _ := strconv.Atoi(m[1])
		return f.get(n).dict
	}
	return v
}

// pages lists the page objects in order: through the page tree from the
// catalog, or, when that cannot be followed, every page object by number.
func (f *pdfFile) pages() []int {
	var out []int
	seen := map[int]bool{}
	var walk func(num, depth int)
	walk = func(num, depth int) {
		if seen[num] || depth > 64 {
			return
		}
		seen[num] = true
		d := f.get(num).dict
		switch nameVal(d, "Type") {
		case "Page":
			out = append(out, num)
		default: // Pages, or a node without a type
			for _, m := range pdfRefsRE.FindAllStringSubmatch(dictVal(d, "Kids"), -1) {
				n, _ := strconv.Atoi(m[1])
				walk(n, depth+1)
			}
		}
	}
	for _, num := range f.sorted() {
		if nameVal(f.objs[num].dict, "Type") == "Catalog" {
			if m := pdfRefRE.FindStringSubmatch(dictVal(f.objs[num].dict, "Pages")); m != nil {
				n, _ := strconv.Atoi(m[1])
				walk(n, 0)
			}
			break
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, num := range f.sorted() {
		if nameVal(f.objs[num].dict, "Type") == "Page" {
			out = append(out, num)
		}
	}
	return out
}

func (f *pdfFile) sorted() []int {
	nums := make([]int, 0, len(f.objs))
	for n := range f.objs {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	return nums
}

// inherited is a page's value for key, from the page or the page tree
// above it (Resources is inherited).
func (f *pdfFile) inherited(page int, key string) string {
	d := f.get(page).dict
	for range 32 {
		if v := dictVal(d, key); v != "" {
			return f.resolve(v)
		}
		m := pdfRefRE.FindStringSubmatch(dictVal(d, "Parent"))
		if m == nil {
			return ""
		}
		n, _ := strconv.Atoi(m[1])
		d = f.get(n).dict
	}
	return ""
}

func (f *pdfFile) pageText(page int) string {
	var content []byte
	for _, m := range pdfRefsRE.FindAllStringSubmatch(dictVal(f.get(page).dict, "Contents"), -1) {
		n, _ := strconv.Atoi(m[1])
		if s := f.get(n).stream; s != nil {
			content = append(content, s...)
			content = append(content, '\n')
		}
	}
	fonts := map[string]*pdfFont{}
	res := f.inherited(page, "Resources")
	for _, m := range pdfNameRE.FindAllStringSubmatch(f.resolve(dictVal(res, "Font")), -1) {
		n, _ := strconv.Atoi(m[2])
		fonts[m[1]] = f.font(n)
	}
	return showText(content, fonts)
}

// --- fonts -------------------------------------------------------------------

type pdfFont struct {
	twoByte bool              // codes are two bytes (a Type0 font)
	cmap    map[uint32]string // code → text, from ToUnicode
	widths  []float64         // a simple font's glyph widths (thousandths of the size), from FirstChar
	first   int
}

// width is how far a shown string moves along the line, in thousandths of
// the font size; false when the font does not say.
func (ft *pdfFont) width(b []byte) (float64, bool) {
	if ft == nil || ft.twoByte || len(ft.widths) == 0 {
		return 0, false
	}
	w := 0.0
	for _, c := range b {
		if i := int(c) - ft.first; i >= 0 && i < len(ft.widths) {
			w += ft.widths[i]
		} else {
			return 0, false
		}
	}
	return w, true
}

var (
	bfcharRE  = regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]*)>`)
	bfrangeRE = regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*(<[0-9A-Fa-f]*>|\[[^\]]*\])`)
	hexRE     = regexp.MustCompile(`<([0-9A-Fa-f]*)>`)
)

func (f *pdfFile) font(num int) *pdfFont {
	d := f.get(num).dict
	ft := &pdfFont{twoByte: nameVal(d, "Subtype") == "Type0"}
	if base := nameVal(d, "BaseFont"); !ft.twoByte && dictVal(d, "Widths") == "" {
		// a standard font: its widths are known, not written in the file
		if _, ok := pdffonts.Width(base, 'a'); ok {
			ft.first = 0
			for c := range 256 {
				w, _ := pdffonts.Width(base, byte(c))
				ft.widths = append(ft.widths, float64(w))
			}
		}
	} else if !ft.twoByte {
		ft.first, _ = strconv.Atoi(strings.TrimSpace(dictVal(d, "FirstChar")))
		for _, w := range strings.Fields(strings.Trim(f.resolve(dictVal(d, "Widths")), "[] \n\r")) {
			x, err := strconv.ParseFloat(w, 64)
			if err != nil {
				ft.widths = nil
				break
			}
			ft.widths = append(ft.widths, x)
		}
	}
	m := pdfRefRE.FindStringSubmatch(dictVal(d, "ToUnicode"))
	if m == nil {
		return ft
	}
	n, _ := strconv.Atoi(m[1])
	cm := string(f.get(n).stream)
	ft.cmap = map[uint32]string{}
	for _, sec := range sections(cm, "beginbfchar", "endbfchar") {
		for _, p := range bfcharRE.FindAllStringSubmatch(sec, -1) {
			ft.cmap[hexNum(p[1])] = utf16Hex(p[2])
			if len(p[1]) > 2 {
				ft.twoByte = true
			}
		}
	}
	for _, sec := range sections(cm, "beginbfrange", "endbfrange") {
		for _, p := range bfrangeRE.FindAllStringSubmatch(sec, -1) {
			lo, hi := hexNum(p[1]), hexNum(p[2])
			if len(p[1]) > 2 {
				ft.twoByte = true
			}
			if hi < lo || hi-lo > 0xFFFF {
				continue
			}
			if strings.HasPrefix(p[3], "[") {
				for i, h := range hexRE.FindAllStringSubmatch(p[3], -1) {
					if lo+uint32(i) > hi {
						break
					}
					ft.cmap[lo+uint32(i)] = utf16Hex(h[1])
				}
				continue
			}
			base := []rune(utf16Hex(strings.Trim(p[3], "<>")))
			if len(base) == 0 {
				continue
			}
			for c := lo; c <= hi && len(ft.cmap) < maxCMap; c++ {
				r := append([]rune(nil), base...)
				r[len(r)-1] += rune(c - lo)
				ft.cmap[c] = string(r)
			}
		}
	}
	return ft
}

func sections(s, begin, end string) []string {
	var out []string
	for {
		i := strings.Index(s, begin)
		if i < 0 {
			return out
		}
		s = s[i+len(begin):]
		j := strings.Index(s, end)
		if j < 0 {
			return append(out, s)
		}
		out = append(out, s[:j])
		s = s[j+len(end):]
	}
}

func hexNum(h string) uint32 {
	n, _ := strconv.ParseUint(h, 16, 32)
	return uint32(n)
}

// utf16Hex decodes a ToUnicode value: UTF-16BE in hex.
func utf16Hex(h string) string {
	if len(h)%4 != 0 {
		h = strings.Repeat("0", 4-len(h)%4) + h
	}
	u := make([]uint16, 0, len(h)/4)
	for i := 0; i+4 <= len(h); i += 4 {
		n, _ := strconv.ParseUint(h[i:i+4], 16, 16)
		u = append(u, uint16(n))
	}
	return string(utf16.Decode(u))
}

// decode turns a shown string's bytes into text.
func (ft *pdfFont) decode(b []byte) string {
	var sb strings.Builder
	if ft == nil {
		ft = &pdfFont{}
	}
	if ft.twoByte {
		for i := 0; i+1 < len(b); i += 2 {
			c := uint32(b[i])<<8 | uint32(b[i+1])
			if s, ok := ft.cmap[c]; ok {
				sb.WriteString(s)
			}
		}
		return sb.String()
	}
	for _, c := range b {
		if s, ok := ft.cmap[uint32(c)]; ok {
			sb.WriteString(s)
		} else if len(ft.cmap) == 0 {
			sb.WriteRune(winAnsiRune(c))
		}
	}
	return sb.String()
}

// winAnsiRune: the WinAnsi (Windows-1252) character for a byte.
func winAnsiRune(c byte) rune {
	if c >= 0x80 && c < 0xA0 {
		if r := cp1252[c-0x80]; r != 0 {
			return r
		}
		return ' '
	}
	if c < 0x20 && c != '\t' {
		return ' '
	}
	return rune(c)
}

var cp1252 = [32]rune{'€', 0, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0, 'Ž', 0,
	0, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0, 'ž', 'Ÿ'}

// --- content streams --------------------------------------------------------

// showText runs a content stream's text operators and returns the text, a
// line per text line.
func showText(c []byte, fonts map[string]*pdfFont) string {
	var out strings.Builder
	var line strings.Builder
	var font *pdfFont
	var ops []any // operands: float64, string (name), []byte (string), []any (array)
	// the text line matrix (a b c d e f): where the next text goes. Text
	// on a new baseline starts a new line; text moved along the same
	// baseline is a new word.
	tlm := [6]float64{1, 0, 0, 1, 0, 0}
	leading := 0.0
	moved := false
	lastY, haveY := 0.0, false
	size := 0.0
	curX := 0.0                 // where the next text goes along the line
	endX, haveEnd := 0.0, false // where the last shown text ended, when the font's widths say
	newline := func() {
		if s := strings.TrimRight(line.String(), " "); s != "" {
			out.WriteString(s)
			out.WriteByte('\n')
		}
		line.Reset()
	}
	show := func(b []byte) {
		y, x := tlm[5], curX
		if haveY && math.Abs(y-lastY) > 1 {
			newline()
		} else if moved && line.Len() > 0 && !strings.HasSuffix(line.String(), " ") {
			// a new word, unless the text continues where the last ended
			// (a bold word's full stop): a gap of a fifth of the size or more
			if !haveEnd || x-endX > 0.2*size*math.Abs(tlm[0]) {
				line.WriteByte(' ')
			}
		}
		line.WriteString(font.decode(b))
		if w, ok := font.width(b); ok {
			endX, haveEnd = x+w/1000*size*tlm[0], true
			curX = endX
		} else {
			haveEnd = false
		}
		lastY, haveY, moved = y, true, false
	}
	td := func(tx, ty float64) {
		tlm[4] += tx*tlm[0] + ty*tlm[2]
		tlm[5] += tx*tlm[1] + ty*tlm[3]
		curX, moved = tlm[4], true
	}
	nextLine := func() {
		if leading == 0 {
			newline() // no leading set: still a new line
			haveY = false
		}
		td(0, -leading)
	}
	num := func(i int) float64 {
		if i < 0 || i >= len(ops) {
			return 0
		}
		v, _ := ops[i].(float64)
		return v
	}
	lx := &pdfLexer{b: c}
	for {
		tok, kind := lx.next()
		if kind == tokEOF {
			break
		}
		if kind != tokOp {
			ops = append(ops, tok)
			if len(ops) > 64 {
				ops = ops[len(ops)-64:]
			}
			continue
		}
		op := tok.(string)
		switch op {
		case "Tf":
			if len(ops) >= 2 {
				if name, ok := ops[len(ops)-2].(string); ok {
					font = fonts[name]
				}
				size = num(len(ops) - 1)
			}
		case "Tj":
			if len(ops) > 0 {
				if b, ok := ops[len(ops)-1].([]byte); ok {
					show(b)
				}
			}
		case "'", "\"":
			nextLine()
			if len(ops) > 0 {
				if b, ok := ops[len(ops)-1].([]byte); ok {
					show(b)
				}
			}
		case "TJ":
			if len(ops) > 0 {
				if arr, ok := ops[len(ops)-1].([]any); ok {
					for _, e := range arr {
						switch v := e.(type) {
						case []byte:
							show(v)
						case float64:
							// a large negative adjustment is a gap between words
							if v < -180 && !strings.HasSuffix(line.String(), " ") {
								line.WriteByte(' ')
							}
							curX -= v / 1000 * size * tlm[0]
							endX = curX
						}
					}
				}
			}
		case "Td":
			td(num(len(ops)-2), num(len(ops)-1))
		case "TD":
			leading = -num(len(ops) - 1)
			td(num(len(ops)-2), num(len(ops)-1))
		case "TL":
			leading = num(len(ops) - 1)
		case "T*":
			nextLine()
		case "Tm":
			if len(ops) >= 6 {
				for k := range 6 {
					tlm[k] = num(len(ops) - 6 + k)
				}
			}
			curX, moved = tlm[4], true
		case "BT":
			tlm = [6]float64{1, 0, 0, 1, 0, 0}
			curX, moved = 0, true
		case "BI":
			lx.skipInlineImage()
		}
		ops = ops[:0]
	}
	newline()
	return strings.TrimSpace(out.String())
}

type tokKind int

const (
	tokEOF tokKind = iota
	tokOp
	tokValue
)

type pdfLexer struct {
	b []byte
	i int
}

func isPDFSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func isPDFDelim(c byte) bool {
	return strings.IndexByte("()<>[]{}/%", c) >= 0
}

func (l *pdfLexer) next() (any, tokKind) {
	for l.i < len(l.b) {
		c := l.b[l.i]
		switch {
		case isPDFSpace(c):
			l.i++
		case c == '%':
			for l.i < len(l.b) && l.b[l.i] != '\n' && l.b[l.i] != '\r' {
				l.i++
			}
		case c == '(':
			return l.literal(), tokValue
		case c == '<' && l.i+1 < len(l.b) && l.b[l.i+1] == '<':
			l.i += 2
			l.skipDict()
			return nil, tokValue
		case c == '<':
			return l.hex(), tokValue
		case c == '[':
			l.i++
			var arr []any
			for {
				v, k := l.next()
				if k == tokEOF {
					return arr, tokValue
				}
				if k == tokOp && v == "]" {
					return arr, tokValue
				}
				if k == tokValue && v != nil {
					arr = append(arr, v)
				}
			}
		case c == ']':
			l.i++
			return "]", tokOp
		case c == '/':
			l.i++
			s := l.i
			for l.i < len(l.b) && !isPDFSpace(l.b[l.i]) && !isPDFDelim(l.b[l.i]) {
				l.i++
			}
			return string(l.b[s:l.i]), tokValue
		default:
			s := l.i
			for l.i < len(l.b) && !isPDFSpace(l.b[l.i]) && !isPDFDelim(l.b[l.i]) {
				l.i++
			}
			if l.i == s { // a stray delimiter such as ")" or "}"
				l.i++
				continue
			}
			w := string(l.b[s:l.i])
			if f, err := strconv.ParseFloat(w, 64); err == nil {
				return f, tokValue
			}
			return w, tokOp
		}
	}
	return nil, tokEOF
}

func (l *pdfLexer) skipDict() {
	depth := 1
	for l.i+1 < len(l.b) && depth > 0 {
		switch {
		case l.b[l.i] == '<' && l.b[l.i+1] == '<':
			depth++
			l.i += 2
		case l.b[l.i] == '>' && l.b[l.i+1] == '>':
			depth--
			l.i += 2
		case l.b[l.i] == '(':
			l.literal()
		default:
			l.i++
		}
	}
}

func (l *pdfLexer) literal() []byte {
	l.i++ // (
	var out []byte
	depth := 1
	for l.i < len(l.b) {
		c := l.b[l.i]
		l.i++
		switch c {
		case '(':
			depth++
			out = append(out, c)
		case ')':
			depth--
			if depth == 0 {
				return out
			}
			out = append(out, c)
		case '\\':
			if l.i >= len(l.b) {
				return out
			}
			e := l.b[l.i]
			l.i++
			switch e {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '\r':
				if l.i < len(l.b) && l.b[l.i] == '\n' {
					l.i++
				}
			case '\n':
			default:
				if e >= '0' && e <= '7' {
					v := int(e - '0')
					for k := 0; k < 2 && l.i < len(l.b) && l.b[l.i] >= '0' && l.b[l.i] <= '7'; k++ {
						v = v*8 + int(l.b[l.i]-'0')
						l.i++
					}
					out = append(out, byte(v))
				} else {
					out = append(out, e)
				}
			}
		default:
			out = append(out, c)
		}
	}
	return out
}

func (l *pdfLexer) hex() []byte {
	l.i++ // <
	var digits []byte
	for l.i < len(l.b) && l.b[l.i] != '>' {
		if c := l.b[l.i]; (c >= '0' && c <= '9') || (c|0x20 >= 'a' && c|0x20 <= 'f') {
			digits = append(digits, c)
		}
		l.i++
	}
	l.i++ // >
	if len(digits)%2 == 1 {
		digits = append(digits, '0')
	}
	out := make([]byte, len(digits)/2)
	for i := range out {
		n, _ := strconv.ParseUint(string(digits[2*i:2*i+2]), 16, 8)
		out[i] = byte(n)
	}
	return out
}

// skipInlineImage skips an inline image's data (BI … ID data EI).
func (l *pdfLexer) skipInlineImage() {
	j := bytes.Index(l.b[l.i:], []byte("ID"))
	if j < 0 {
		l.i = len(l.b)
		return
	}
	l.i += j + 2
	for l.i < len(l.b) {
		k := bytes.Index(l.b[l.i:], []byte("EI"))
		if k < 0 {
			l.i = len(l.b)
			return
		}
		l.i += k + 2
		if l.i >= len(l.b) || isPDFSpace(l.b[l.i]) {
			return
		}
	}
}

// --- dictionaries -------------------------------------------------------------

// dictVal is the raw value of /key in a dictionary's text: a reference
// ("5 0 R"), a nested dictionary or array with its brackets, a name or a
// number. Only the top level of the dictionary is searched.
func dictVal(d, key string) string {
	depth := 0
	for i := 0; i < len(d); i++ {
		switch {
		case strings.HasPrefix(d[i:], "<<"):
			depth++
			i++
		case strings.HasPrefix(d[i:], ">>"):
			depth--
			i++
		case d[i] == '(':
			i = skipLiteral(d, i)
		case d[i] == '/' && depth == 1:
			j := i + 1
			for j < len(d) && !isPDFSpace(d[j]) && !isPDFDelim(d[j]) {
				j++
			}
			if d[i+1:j] != key {
				i = j - 1
				continue
			}
			return valueAt(d, j)
		}
	}
	return ""
}

func skipLiteral(d string, i int) int {
	depth := 0
	for ; i < len(d); i++ {
		switch d[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return i
}

// valueAt reads the value that starts at d[i:] (after white space).
func valueAt(d string, i int) string {
	for i < len(d) && isPDFSpace(d[i]) {
		i++
	}
	if i >= len(d) {
		return ""
	}
	if m := pdfRefRE.FindStringIndex(d[i:]); m != nil && m[0] == 0 {
		return strings.TrimSpace(d[i : i+m[1]])
	}
	switch {
	case strings.HasPrefix(d[i:], "<<"):
		depth := 0
		for j := i; j+1 < len(d); j++ {
			if d[j] == '<' && d[j+1] == '<' {
				depth++
				j++
			} else if d[j] == '>' && d[j+1] == '>' {
				depth--
				j++
				if depth == 0 {
					return d[i : j+1]
				}
			}
		}
		return d[i:]
	case d[i] == '[':
		depth := 0
		for j := i; j < len(d); j++ {
			switch d[j] {
			case '[':
				depth++
			case ']':
				depth--
				if depth == 0 {
					return d[i : j+1]
				}
			}
		}
		return d[i:]
	case d[i] == '/':
		j := i + 1
		for j < len(d) && !isPDFSpace(d[j]) && !isPDFDelim(d[j]) {
			j++
		}
		return d[i:j]
	}
	j := i
	for j < len(d) && !isPDFSpace(d[j]) && !isPDFDelim(d[j]) {
		j++
	}
	return d[i:j]
}

// nameVal is a name value without its slash ("Page" for /Type /Page).
func nameVal(d, key string) string {
	return strings.TrimPrefix(dictVal(d, key), "/")
}
