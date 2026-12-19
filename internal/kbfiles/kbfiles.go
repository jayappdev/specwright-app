// Package kbfiles reads a knowledge base's files: any text file (by its
// content, not a list of extensions), text saved as UTF-16 (Windows tools
// often do), and the text of PDF, Word, Excel and PowerPoint documents
// (Document gives them page by page for the read_document tool). Every file
// left out is counted with its reason, so a source that indexes nothing says
// why. The knowledge bases themselves are in core (knowledge.go).
package kbfiles

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
	"workflowstudio/internal/textutil"
)

// binaryExt are extensions that are never text: left out without reading.
var binaryExt = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true, ".ico": true, ".webp": true, ".tif": true, ".tiff": true, ".heic": true,
	".mp3": true, ".mp4": true, ".mov": true, ".avi": true, ".wav": true, ".m4a": true,
	".zip": true, ".gz": true, ".tgz": true, ".7z": true, ".rar": true, ".tar": true, ".jar": true, ".war": true, ".ear": true,
	".exe": true, ".dll": true, ".so": true, ".dylib": true, ".bin": true, ".class": true, ".o": true, ".a": true, ".pyc": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".eot": true,
	".db": true, ".sqlite": true, ".mdb": true, ".accdb": true, ".pst": true, ".msg": true,
	".doc": true, ".xls": true, ".ppt": true, // the old binary Office formats
}

// Skips counts the files a knowledge base left out, by reason, with a few
// of each as examples.
type Skips struct {
	byReason map[string][]string
	count    map[string]int
}

func (k *Skips) Add(reason, name string) {
	if k.byReason == nil {
		k.byReason, k.count = map[string][]string{}, map[string]int{}
	}
	k.count[reason]++
	if len(k.byReason[reason]) < 5 {
		k.byReason[reason] = append(k.byReason[reason], name)
	}
}

// Len is how many files were left out.
func (k *Skips) Len() int {
	n := 0
	for _, c := range k.count {
		n += c
	}
	return n
}

// Lines: one per reason, "3 files not text (logo.png, app.exe, …)".
func (k *Skips) Lines() []string {
	var reasons []string
	for r := range k.count {
		reasons = append(reasons, r)
	}
	sort.Slice(reasons, func(i, j int) bool { return k.count[reasons[i]] > k.count[reasons[j]] })
	var out []string
	for _, r := range reasons {
		n, ex := k.count[r], strings.Join(k.byReason[r], ", ")
		if n > len(k.byReason[r]) {
			ex += ", …"
		}
		if n == 1 {
			out = append(out, fmt.Sprintf("%s: %s", ex, r))
		} else {
			out = append(out, fmt.Sprintf("%d files %s (%s)", n, r, ex))
		}
	}
	return out
}

// Read reads one file as text; "" with a reason when it is left out.
func Read(p string) (string, string) {
	info, err := os.Stat(p)
	if err != nil {
		return "", "could not be read: " + ShortErr(err)
	}
	if info.Size() > MaxFile {
		return "", "larger than 2 MB"
	}
	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".docx", ".pptx", ".xlsx", ".docm", ".pptm", ".xlsm":
		t, err := officeText(p, ext)
		if err != nil {
			return "", "an Office document that could not be read (" + ShortErr(err) + ")"
		}
		if strings.TrimSpace(t) == "" {
			return "", "an Office document with no text"
		}
		return t, ""
	case ".pdf":
		b, err := os.ReadFile(p)
		if err != nil {
			return "", "could not be read: " + ShortErr(err)
		}
		t, err := PDFText(b)
		if err != nil {
			return "", "a PDF that could not be read (" + ShortErr(err) + ")"
		}
		if strings.TrimSpace(t) == "" {
			return "", "a PDF with no text (scanned pages need OCR first)"
		}
		return t, ""
	}
	if binaryExt[ext] {
		return "", "not text"
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", "could not be read: " + ShortErr(err)
	}
	t, ok := decodeText(b)
	if !ok {
		return "", "not text"
	}
	return t, ""
}

// decodeText turns bytes into text: UTF-8 (a byte-order mark dropped) or
// UTF-16 with its byte-order mark; false for anything else with zero bytes
// in it (binary).
func decodeText(b []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		b = b[3:]
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}), bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		le := b[0] == 0xFF
		b = b[2:]
		u := make([]uint16, len(b)/2)
		for i := range u {
			if le {
				u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
			} else {
				u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
			}
		}
		return string(utf16.Decode(u)), true
	}
	if !IsText(b) {
		return "", false
	}
	if !utf8.Valid(b[:min(len(b), 8192)]) { // Latin-1 and the like: keep what reads
		return strings.ToValidUTF8(string(b), "�"), true
	}
	return string(b), true
}

// ShortErr is the last part of an error, without the path and call
// that led to it ("no such file or directory").
func ShortErr(err error) string {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i >= 0 {
		s = s[i+2:]
	}
	return s
}

// MaxFile is the largest file a knowledge base reads.
const MaxFile = 2 << 20

// IsText: not binary (no NUL in the first 8 KB).
func IsText(b []byte) bool {
	n := min(len(b), 8192)
	for _, c := range b[:n] {
		if c == 0 {
			return false
		}
	}
	return true
}

// ---- Office documents (Office Open XML: a zip of XML parts) ----

// MaxDocument is the largest document Document reads.
const MaxDocument = 64 << 20

// Document reads a PDF, Word, PowerPoint or Excel file as parts (pages,
// slides, sheets), and names its kind ("PDF", "Word", "PowerPoint",
// "Excel"). Any other file is an error that says what to use instead.
func Document(p string) (kind string, parts []Part, err error) {
	info, err := os.Stat(p)
	if err != nil {
		return "", nil, err
	}
	if info.IsDir() {
		return "", nil, errors.New("this is a folder, not a document")
	}
	if info.Size() > MaxDocument {
		return "", nil, fmt.Errorf("the file is %d MB; documents up to %d MB can be read", info.Size()>>20, MaxDocument>>20)
	}
	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".pdf":
		b, err := os.ReadFile(p)
		if err != nil {
			return "", nil, err
		}
		pages, err := PDFPages(b)
		if err != nil {
			return "PDF", nil, err
		}
		for i, t := range pages {
			parts = append(parts, Part{Title: fmt.Sprintf("Page %d", i+1), Text: t})
		}
		return "PDF", parts, nil
	case ".docx", ".docm":
		kind = "Word"
	case ".pptx", ".pptm":
		kind = "PowerPoint"
	case ".xlsx", ".xlsm":
		kind = "Excel"
	case ".doc", ".xls", ".ppt":
		return "", nil, fmt.Errorf("%s is the old binary Office format: save it as %sx and read that", ext, ext)
	default:
		return "", nil, fmt.Errorf("%s files are not documents this reads (PDF, Word, PowerPoint, Excel); read text files with read_file", textutil.FirstNonEmpty(ext, "these"))
	}
	parts, err = officeParts(p, ext)
	if err != nil {
		return kind, nil, fmt.Errorf("could not read it as a %s document: %s", kind, ShortErr(err))
	}
	return kind, parts, nil
}

// Part is one page of a PDF, slide of a presentation or sheet of a
// workbook; a Word document is one part with no title.
type Part struct {
	Title string // "Page 3", "Slide 2", a sheet's name; "" for a Word document
	Text  string
}

// officeText is the text of a Word, PowerPoint or Excel document.
func officeText(p, ext string) (string, error) {
	parts, err := officeParts(p, ext)
	if err != nil {
		return "", err
	}
	return JoinParts(parts), nil
}

// JoinParts is the parts' text, each with its title as a heading ("## Slide
// 2") when there are titles and more than one part, or when they are slides
// or pages. Parts with no text are left out.
func JoinParts(parts []Part) string {
	var out []string
	for _, pt := range parts {
		t := strings.TrimSpace(pt.Text)
		if t == "" {
			continue
		}
		numbered := strings.HasPrefix(pt.Title, "Slide ") || strings.HasPrefix(pt.Title, "Page ")
		if pt.Title != "" && (len(parts) > 1 || numbered) {
			t = "## " + pt.Title + "\n\n" + t
		}
		out = append(out, t)
	}
	return strings.Join(out, "\n\n")
}

func officeParts(p, ext string) ([]Part, error) {
	z, err := zip.OpenReader(p)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	part := func(name string) ([]byte, error) {
		for _, f := range z.File {
			if f.Name == name {
				r, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer r.Close()
				return io.ReadAll(io.LimitReader(r, 64<<20))
			}
		}
		return nil, os.ErrNotExist
	}
	switch ext[:4] {
	case ".doc":
		b, err := part("word/document.xml")
		if err != nil {
			return nil, err
		}
		return []Part{{Text: wordText(b)}}, nil
	case ".ppt":
		var slides []string
		for _, f := range z.File {
			if strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml") {
				slides = append(slides, f.Name)
			}
		}
		sort.Slice(slides, func(i, j int) bool { return slideNum(slides[i]) < slideNum(slides[j]) })
		var out []Part
		for i, s := range slides {
			b, err := part(s)
			if err != nil {
				continue
			}
			out = append(out, Part{Title: fmt.Sprintf("Slide %d", i+1), Text: wordText(b)})
		}
		return out, nil
	default: // .xls
		return excelParts(z.File, part)
	}
}

func slideNum(name string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, "ppt/slides/slide"), ".xml"))
	return n
}

// wordText is the text of a Word or slide part: its paragraphs (w:p, a:p)
// on lines of their own, their runs' text (w:t, a:t) joined, and its tables
// (w:tbl, a:tbl) as Markdown tables, a row per line. A table inside a
// table's cell is kept as text in that cell.
func wordText(b []byte) string {
	d := xml.NewDecoder(bytes.NewReader(b))
	var out, para strings.Builder
	inText := false
	depth := 0          // tables we are inside
	var cell []string   // the paragraphs of the cell being read
	var row []string    // the cells of the row being read
	var rows [][]string // the rows of the table being read
	flushTable := func() {
		if len(rows) == 0 {
			return
		}
		width := 0
		for _, r := range rows {
			width = max(width, len(r))
		}
		for i, r := range rows {
			for len(r) < width {
				r = append(r, "")
			}
			out.WriteString("| " + strings.Join(r, " | ") + " |\n")
			if i == 0 {
				out.WriteString("|" + strings.Repeat(" --- |", width) + "\n")
			}
		}
		out.WriteString("\n")
		rows = nil
	}
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				para.WriteString("\t")
			case "br":
				para.WriteString("\n")
			case "tbl":
				depth++
			case "tc":
				if depth == 1 {
					cell = nil
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				s := strings.TrimSpace(para.String())
				para.Reset()
				switch {
				case s == "":
				case depth > 0:
					cell = append(cell, s)
				default:
					out.WriteString(s + "\n\n")
				}
			case "tc":
				if depth == 1 {
					c := strings.Join(cell, " ")
					c = strings.NewReplacer("|", "\\|", "\n", " ", "\t", " ").Replace(c)
					row = append(row, c)
				}
			case "tr":
				if depth == 1 {
					rows = append(rows, row)
					row = nil
				}
			case "tbl":
				depth--
				if depth == 0 {
					flushTable()
				}
			}
		case xml.CharData:
			if inText {
				para.Write(t)
			}
		}
	}
	if s := strings.TrimSpace(para.String()); s != "" {
		out.WriteString(s)
	}
	return strings.TrimSpace(out.String())
}

// excelParts is each sheet of a workbook as tab-separated rows (the index
// makes a table of a sheet that is one), titled with its name.
func excelParts(files []*zip.File, part func(string) ([]byte, error)) ([]Part, error) {
	var shared []string
	if b, err := part("xl/sharedStrings.xml"); err == nil {
		var sst struct {
			SI []struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"si"`
		}
		if xml.Unmarshal(b, &sst) == nil {
			for _, si := range sst.SI {
				s := si.T
				for _, r := range si.R {
					s += r.T
				}
				shared = append(shared, s)
			}
		}
	}
	sheets, names := sheetOrder(files, part)
	var out []Part
	for _, name := range sheets {
		b, err := part(name)
		if err != nil {
			continue
		}
		var ws struct {
			Rows []struct {
				C []struct {
					R  string `xml:"r,attr"`
					T  string `xml:"t,attr"`
					V  string `xml:"v"`
					IS struct {
						T string `xml:"t"`
					} `xml:"is"`
				} `xml:"c"`
			} `xml:"sheetData>row"`
		}
		if xml.Unmarshal(b, &ws) != nil {
			continue
		}
		var rows []string
		for _, r := range ws.Rows {
			var cells []string
			for _, c := range r.C {
				// a cell's column (A, B, …): empty cells between are kept
				for col := colIndex(c.R); col > len(cells); {
					cells = append(cells, "")
				}
				v := c.V
				switch c.T {
				case "s":
					if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(shared) {
						v = shared[i]
					}
				case "inlineStr":
					v = c.IS.T
				}
				cells = append(cells, strings.NewReplacer("\t", " ", "\n", " ").Replace(v))
			}
			rows = append(rows, strings.Join(cells, "\t"))
		}
		out = append(out, Part{Title: names[name], Text: strings.Join(rows, "\n")})
	}
	return out, nil
}

// sheetOrder is a workbook's sheet parts in the workbook's order, with the
// names people gave them ("Sales"); without a readable workbook part, the
// parts by file name ("sheet1").
func sheetOrder(files []*zip.File, part func(string) ([]byte, error)) ([]string, map[string]string) {
	names := map[string]string{}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	b1, err1 := part("xl/workbook.xml")
	b2, err2 := part("xl/_rels/workbook.xml.rels")
	if err1 == nil && err2 == nil && xml.Unmarshal(b1, &wb) == nil && xml.Unmarshal(b2, &rels) == nil {
		target := map[string]string{}
		for _, r := range rels.Rel {
			t := strings.TrimPrefix(r.Target, "/")
			if !strings.HasPrefix(t, "xl/") {
				t = "xl/" + t
			}
			target[r.ID] = t
		}
		var out []string
		for _, s := range wb.Sheets {
			if t, ok := target[s.ID]; ok && strings.HasPrefix(t, "xl/worksheets/") {
				out = append(out, t)
				names[t] = s.Name
			}
		}
		if len(out) > 0 {
			return out, names
		}
	}
	var out []string
	for _, f := range files {
		if strings.HasPrefix(f.Name, "xl/worksheets/sheet") && strings.HasSuffix(f.Name, ".xml") {
			out = append(out, f.Name)
			names[f.Name] = strings.TrimSuffix(strings.TrimPrefix(f.Name, "xl/worksheets/"), ".xml")
		}
	}
	sort.Slice(out, func(i, j int) bool { return sheetNum(out[i]) < sheetNum(out[j]) })
	return out, names
}

func sheetNum(name string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, "xl/worksheets/sheet"), ".xml"))
	return n
}

// colIndex is a cell reference's column, from 0 ("B7" → 1); -1 without one.
func colIndex(ref string) int {
	n := 0
	seen := false
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		n = n*26 + int(r-'A'+1)
		seen = true
	}
	if !seen {
		return -1
	}
	return n - 1
}

// ExcelSheets names a workbook's sheets, in the workbook's order.
func ExcelSheets(p string) ([]string, error) {
	kind, parts, err := Document(p)
	if err != nil {
		return nil, err
	}
	if kind != "Excel" {
		return nil, errors.New("this is not an Excel workbook")
	}
	out := make([]string, len(parts))
	for i, pt := range parts {
		out[i] = pt.Title
	}
	return out, nil
}

// ExcelRead reads only some of a workbook: the sheets named (all when
// none are) and, in each, the cells in a range such as "A1:F200" ("" for
// all of them). A sheet name is matched without regard to case.
func ExcelRead(p string, sheets []string, cells string) (string, error) {
	kind, parts, err := Document(p)
	if err != nil {
		return "", err
	}
	if kind != "Excel" {
		return "", errors.New("this is not an Excel workbook")
	}
	r, err := ParseRange(cells)
	if err != nil {
		return "", err
	}
	want := map[string]bool{}
	for _, s := range sheets {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			want[s] = true
		}
	}
	var out []Part
	for _, pt := range parts {
		if len(want) > 0 && !want[strings.ToLower(pt.Title)] {
			continue
		}
		pt.Text = r.cut(pt.Text)
		out = append(out, pt)
	}
	if len(out) == 0 {
		return "", errors.New("none of the sheets named is in the workbook")
	}
	return JoinParts(out), nil
}

// Range is a block of cells: rows and columns from 0, -1 for no end.
type Range struct{ Row0, Col0, Row1, Col1 int }

// ParseRange reads "A1:F200", "B:D" (whole columns) or "3:40" (whole
// rows); "" is every cell.
func ParseRange(s string) (Range, error) {
	r := Range{Row1: -1, Col1: -1}
	s = strings.ToUpper(strings.ReplaceAll(s, " ", ""))
	if s == "" {
		return r, nil
	}
	a, b, ok := strings.Cut(s, ":")
	if !ok {
		b = a
	}
	cell := func(c string) (row, col int, err error) {
		i := 0
		for i < len(c) && c[i] >= 'A' && c[i] <= 'Z' {
			i++
		}
		col, row = -1, -1
		if i > 0 {
			col = colIndex(c[:i])
		}
		if i < len(c) {
			n, err := strconv.Atoi(c[i:])
			if err != nil || n < 1 {
				return 0, 0, fmt.Errorf("%q is not a cell range such as A1:F200", s)
			}
			row = n - 1
		}
		if i == 0 && row < 0 {
			return 0, 0, fmt.Errorf("%q is not a cell range such as A1:F200", s)
		}
		return row, col, nil
	}
	r0, c0, err := cell(a)
	if err != nil {
		return r, err
	}
	r1, c1, err := cell(b)
	if err != nil {
		return r, err
	}
	r.Row0, r.Col0, r.Row1, r.Col1 = max(r0, 0), max(c0, 0), r1, c1
	if (r1 >= 0 && r1 < r.Row0) || (c1 >= 0 && c1 < r.Col0) {
		return r, fmt.Errorf("%q ends before it starts", s)
	}
	return r, nil
}

// cut keeps the range's cells of tab-separated rows.
func (r Range) cut(text string) string {
	rows := strings.Split(text, "\n")
	var out []string
	for i, row := range rows {
		if i < r.Row0 || (r.Row1 >= 0 && i > r.Row1) {
			continue
		}
		cells := strings.Split(row, "\t")
		end := len(cells)
		if r.Col1 >= 0 {
			end = min(end, r.Col1+1)
		}
		if r.Col0 >= end {
			out = append(out, "")
			continue
		}
		out = append(out, strings.Join(cells[r.Col0:end], "\t"))
	}
	return strings.Join(out, "\n")
}
