// Package xlsx reads and writes Excel workbooks (.xlsx) without a
// spreadsheet program: values with their types (numbers, text, booleans,
// dates, formulas) from any sheet or range, and new workbooks from rows,
// with a bold, frozen header row, a filter and fitted column widths.
//
// It covers what flows need from a workbook (data in, a report out), not
// Excel's formatting: reading ignores styles other than date formats, and
// writing starts a new file.
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

// Limits of the format, and of what is read into memory.
const (
	MaxRows      = 1048576
	MaxCols      = 16384
	MaxCellText  = 32767
	maxPartBytes = 200 << 20 // one part, unzipped
)

// Cell is one cell's value: float64, string, bool, time.Time, or nil for
// an empty cell. Formula is the formula without "=", when it has one.
type Cell struct {
	Value   any
	Formula string
}

// Sheet is one sheet's cells, by row and column (0-based).
type Sheet struct {
	Name  string
	Rows  int // the rows and columns that hold cells
	Cols  int
	Cells map[[2]int]Cell
}

// Get is the cell at row r, column c (0-based).
func (s *Sheet) Get(r, c int) Cell { return s.Cells[[2]int{r, c}] }

// Workbook is a workbook's sheets, in order.
type Workbook struct {
	Sheets []*Sheet
}

// Sheet finds a sheet by name, case ignored.
func (w *Workbook) Sheet(name string) *Sheet {
	for _, s := range w.Sheets {
		if strings.EqualFold(s.Name, name) {
			return s
		}
	}
	return nil
}

// Read reads a workbook. only, when not empty, reads just the sheets
// whose names it holds (lower case), to save time on large workbooks.
func Read(r io.ReaderAt, size int64, only map[string]bool) (*Workbook, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, errors.New("not an Excel workbook (.xlsx): " + err.Error())
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[strings.TrimPrefix(f.Name, "/")] = f
	}
	part := func(name string) ([]byte, error) {
		f := files[name]
		if f == nil {
			return nil, fmt.Errorf("the workbook has no %s", name)
		}
		if f.UncompressedSize64 > maxPartBytes {
			return nil, fmt.Errorf("%s is too large to read (%d MB)", name, f.UncompressedSize64>>20)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, maxPartBytes))
	}
	if files["xl/workbook.xml"] == nil {
		if files["word/document.xml"] != nil || files["ppt/presentation.xml"] != nil {
			return nil, errors.New("this is a Word or PowerPoint file, not an Excel workbook")
		}
		return nil, errors.New("not an Excel workbook (.xlsx): it has no xl/workbook.xml")
	}
	if files["xl/workbook.bin"] != nil {
		return nil, errors.New("this is a binary workbook (.xlsb): save it as .xlsx")
	}

	wbXML, err := part("xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	var wb struct {
		Pr struct {
			Date1904 string `xml:"date1904,attr"`
		} `xml:"workbookPr"`
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(wbXML, &wb); err != nil {
		return nil, fmt.Errorf("the workbook part cannot be read: %v", err)
	}
	date1904 := wb.Pr.Date1904 == "1" || wb.Pr.Date1904 == "true"
	targets := map[string]string{}
	if b, err := part("xl/_rels/workbook.xml.rels"); err == nil {
		var rels struct {
			Rel []struct {
				ID     string `xml:"Id,attr"`
				Target string `xml:"Target,attr"`
			} `xml:"Relationship"`
		}
		if xml.Unmarshal(b, &rels) == nil {
			for _, r := range rels.Rel {
				t := r.Target
				if strings.HasPrefix(t, "/") {
					t = strings.TrimPrefix(t, "/")
				} else {
					t = "xl/" + strings.TrimPrefix(t, "./")
				}
				targets[r.ID] = t
			}
		}
	}
	shared, err := readShared(part)
	if err != nil {
		return nil, err
	}
	dateStyle := readDateStyles(part)

	out := &Workbook{}
	for i, s := range wb.Sheets {
		target := targets[s.ID]
		if target == "" {
			target = fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		}
		sh := &Sheet{Name: s.Name, Cells: map[[2]int]Cell{}}
		out.Sheets = append(out.Sheets, sh)
		if len(only) > 0 && !only[strings.ToLower(s.Name)] {
			continue
		}
		raw, err := part(target)
		if err != nil {
			continue // a chart sheet, or a part that is missing
		}
		if err := readSheet(raw, sh, shared, dateStyle, date1904); err != nil {
			return nil, fmt.Errorf("sheet %q: %v", s.Name, err)
		}
	}
	return out, nil
}

func readShared(part func(string) ([]byte, error)) ([]string, error) {
	b, err := part("xl/sharedStrings.xml")
	if err != nil {
		return nil, nil // a workbook with no text
	}
	var out []string
	dec := xml.NewDecoder(bytes.NewReader(b))
	var cur strings.Builder
	inSI, inT, skip := false, false, 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("the shared text cannot be read: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				inSI = true
				cur.Reset()
			case "rPh", "phoneticPr": // reading aids for East Asian text, not the text
				skip++
			case "t":
				inT = inSI && skip == 0
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "si":
				out = append(out, cur.String())
				inSI = false
			case "rPh", "phoneticPr":
				skip--
			case "t":
				inT = false
			}
		case xml.CharData:
			if inT {
				cur.Write(t)
			}
		}
	}
	return out, nil
}

// readDateStyles says which cell styles (by index) show a date or time.
func readDateStyles(part func(string) ([]byte, error)) map[int]bool {
	out := map[int]bool{}
	b, err := part("xl/styles.xml")
	if err != nil {
		return out
	}
	var st struct {
		NumFmts []struct {
			ID   int    `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmts>numFmt"`
		Xfs []struct {
			NumFmt int `xml:"numFmtId,attr"`
		} `xml:"cellXfs>xf"`
	}
	if xml.Unmarshal(b, &st) != nil {
		return out
	}
	custom := map[int]bool{}
	for _, f := range st.NumFmts {
		custom[f.ID] = isDateFormat(f.Code)
	}
	for i, x := range st.Xfs {
		id := x.NumFmt
		if d, ok := custom[id]; ok {
			out[i] = d
		} else {
			out[i] = (id >= 14 && id <= 22) || (id >= 45 && id <= 47) || (id >= 27 && id <= 36) || (id >= 50 && id <= 58)
		}
	}
	return out
}

// isDateFormat: a number format that shows a date or time ("yyyy-mm-dd",
// "h:mm"), not one that only has those letters in quoted text or in
// [Red]-style brackets.
func isDateFormat(code string) bool {
	var plain strings.Builder
	inQuote, inBracket := false, false
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case c == '"':
			inQuote = !inQuote
		case inQuote:
		case c == '\\' || c == '_' || c == '*':
			i++ // the next character is literal or padding
		case c == '[':
			inBracket = true
			// [h], [mm] and [ss] are elapsed time
			if j := strings.IndexByte(code[i:], ']'); j > 0 {
				in := strings.ToLower(code[i+1 : i+j])
				if strings.Trim(in, "hms") == "" && in != "" {
					plain.WriteString(in)
				}
			}
		case c == ']':
			inBracket = false
		case inBracket:
		default:
			plain.WriteByte(c)
		}
	}
	p := strings.ToLower(plain.String())
	if strings.Contains(p, "general") && !strings.ContainsAny(strings.ReplaceAll(p, "general", ""), "dmyhs") {
		return false
	}
	return strings.ContainsAny(p, "dmyhs")
}

func readSheet(raw []byte, sh *Sheet, shared []string, dateStyle map[int]bool, date1904 bool) error {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	row := -1
	var (
		inCell              bool
		ref, typ            string
		style               int
		val, formula, inStr strings.Builder
		where               string // which child's text is being read: v, f or is
		col                 int
	)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				if r, err := strconv.Atoi(attr(t, "r")); err == nil && r > 0 {
					row = r - 1
				} else {
					row++
				}
				col = -1
			case "c":
				inCell = true
				ref, typ = attr(t, "r"), attr(t, "t")
				style, _ = strconv.Atoi(attr(t, "s"))
				val.Reset()
				formula.Reset()
				inStr.Reset()
				if r, c, ok := ParseRef(ref); ok {
					row, col = r, c
				} else {
					col++
				}
			case "v":
				where = "v"
			case "f":
				where = "f"
			case "t":
				if inCell {
					where = "is"
				}
			case "rPh":
				where = "skip"
			}
		case xml.CharData:
			if !inCell {
				continue
			}
			switch where {
			case "v":
				val.Write(t)
			case "f":
				formula.Write(t)
			case "is":
				inStr.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v", "f", "t", "rPh":
				where = ""
			case "c":
				inCell = false
				if row < 0 || col < 0 || row >= MaxRows || col >= MaxCols {
					continue
				}
				cell := Cell{Formula: formula.String(), Value: cellValue(typ, val.String(), inStr.String(), shared, dateStyle[style], date1904)}
				if cell.Value == nil && cell.Formula == "" {
					continue
				}
				sh.Cells[[2]int{row, col}] = cell
				if row+1 > sh.Rows {
					sh.Rows = row + 1
				}
				if col+1 > sh.Cols {
					sh.Cols = col + 1
				}
			}
		}
	}
	return nil
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func cellValue(typ, v, inline string, shared []string, isDate, date1904 bool) any {
	switch typ {
	case "s":
		if i, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && i >= 0 && i < len(shared) {
			return shared[i]
		}
		return nil
	case "inlineStr":
		return inline
	case "str":
		return v
	case "b":
		return strings.TrimSpace(v) == "1" || strings.EqualFold(strings.TrimSpace(v), "true")
	case "e":
		return v // #N/A, #DIV/0! …
	case "d":
		if tm, err := time.Parse(time.RFC3339, v); err == nil {
			return tm
		}
		if tm, err := time.Parse("2006-01-02T15:04:05", v); err == nil {
			return tm
		}
		return v
	}
	if strings.TrimSpace(v) == "" {
		return nil
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return v
	}
	if isDate {
		return SerialTime(f, date1904)
	}
	return f
}

// SerialTime turns Excel's day number into a time (UTC). Excel counts
// 1900 as a leap year, so days from 1 March 1900 are one ahead.
func SerialTime(f float64, date1904 bool) time.Time {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if date1904 {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	} else if f < 61 {
		base = base.AddDate(0, 0, 1)
	}
	days := math.Floor(f)
	ms := math.Round((f - days) * 86400000)
	return base.AddDate(0, 0, int(days)).Add(time.Duration(ms) * time.Millisecond)
}

// TimeSerial is SerialTime the other way (1900 system).
func TimeSerial(t time.Time) float64 {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	d := t.Sub(base).Hours() / 24
	if d < 61 {
		d--
	}
	return d
}

// ColName is a 0-based column's letters: 0 → A, 26 → AA.
func ColName(c int) string {
	s := ""
	for c++; c > 0; c = (c - 1) / 26 {
		s = string(rune('A'+(c-1)%26)) + s
	}
	return s
}

// ParseRef reads "B12" (or "$B$12") as 0-based row 11, column 1.
func ParseRef(ref string) (row, col int, ok bool) {
	ref = strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(ref)), "$", "")
	i := 0
	col = 0
	for i < len(ref) && ref[i] >= 'A' && ref[i] <= 'Z' {
		col = col*26 + int(ref[i]-'A'+1)
		i++
		if col > MaxCols {
			return 0, 0, false
		}
	}
	if i == 0 || i == len(ref) {
		return 0, 0, false
	}
	r, err := strconv.Atoi(ref[i:])
	if err != nil || r < 1 || r > MaxRows {
		return 0, 0, false
	}
	return r - 1, col - 1, true
}

// Range is a rectangle of cells, 0-based and inclusive; -1 in To means
// "to the end of the sheet".
type Range struct {
	FromRow, FromCol, ToRow, ToCol int
}

// ParseRange reads "A1:D20", "B5", "A:D" (whole columns) or "2:10" (whole
// rows).
func ParseRange(s string) (Range, error) {
	s = strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(s)), "$", "")
	if i := strings.LastIndexByte(s, '!'); i >= 0 {
		s = s[i+1:]
	}
	if s == "" {
		return Range{0, 0, -1, -1}, nil
	}
	a, b, isRange := strings.Cut(s, ":")
	if !isRange {
		b = a
	}
	letters := func(x string) bool { return x != "" && strings.Trim(x, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == "" }
	digits := func(x string) bool { return x != "" && strings.Trim(x, "0123456789") == "" }
	switch {
	case letters(a) && letters(b):
		_, c1, ok1 := ParseRef(a + "1")
		_, c2, ok2 := ParseRef(b + "1")
		if ok1 && ok2 && c1 <= c2 {
			return Range{0, c1, -1, c2}, nil
		}
	case digits(a) && digits(b):
		r1, err1 := strconv.Atoi(a)
		r2, err2 := strconv.Atoi(b)
		if err1 == nil && err2 == nil && r1 >= 1 && r1 <= r2 && r2 <= MaxRows {
			return Range{r1 - 1, 0, r2 - 1, -1}, nil
		}
	default:
		r1, c1, ok1 := ParseRef(a)
		r2, c2, ok2 := ParseRef(b)
		if ok1 && ok2 {
			if r1 > r2 {
				r1, r2 = r2, r1
			}
			if c1 > c2 {
				c1, c2 = c2, c1
			}
			return Range{r1, c1, r2, c2}, nil
		}
	}
	return Range{}, fmt.Errorf("%q is not a range (A1:D20, B5, A:D or 2:10)", s)
}

// Clip fits a range to a sheet's used cells.
func (r Range) Clip(s *Sheet) Range {
	if r.ToRow < 0 || r.ToRow >= s.Rows {
		r.ToRow = s.Rows - 1
	}
	if r.ToCol < 0 || r.ToCol >= s.Cols {
		r.ToCol = s.Cols - 1
	}
	return r
}

// String writes a range as A1:D20.
func (r Range) String() string {
	if r.ToRow < r.FromRow || r.ToCol < r.FromCol {
		return ColName(r.FromCol) + strconv.Itoa(r.FromRow+1)
	}
	return ColName(r.FromCol) + strconv.Itoa(r.FromRow+1) + ":" + ColName(r.ToCol) + strconv.Itoa(r.ToRow+1)
}
