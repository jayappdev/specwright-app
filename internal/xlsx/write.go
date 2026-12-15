package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// NewSheet is a sheet to write: a header row (may be empty) and rows of
// values (float64 and other numbers, string, bool, time.Time, nil). A
// Formula value is written as a formula.
type NewSheet struct {
	Name   string
	Header []string
	Rows   [][]any
}

// Formula is a cell's formula, without "=".
type Formula string

// Cell styles in the written workbook's styles part.
const (
	styleNone = iota
	styleHeader
	styleDate
	styleDateTime
)

// Write writes a new workbook with the sheets.
func Write(w io.Writer, sheets []NewSheet) error {
	if len(sheets) == 0 {
		return fmt.Errorf("a workbook needs at least one sheet")
	}
	names := map[string]bool{}
	for i := range sheets {
		n, err := SheetName(sheets[i].Name, i)
		if err != nil {
			return err
		}
		if names[strings.ToLower(n)] {
			return fmt.Errorf("two sheets are called %q", n)
		}
		names[strings.ToLower(n)] = true
		sheets[i].Name = n
		if len(sheets[i].Rows)+1 > MaxRows {
			return fmt.Errorf("sheet %q has %d rows; a sheet holds at most %d", n, len(sheets[i].Rows), MaxRows-1)
		}
	}
	zw := zip.NewWriter(w)
	add := func(name, body string) error {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, body)
		return err
	}
	var ct, rels, wbSheets strings.Builder
	for i := range sheets {
		fmt.Fprintf(&ct, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i+1)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i+1, i+1)
		fmt.Fprintf(&wbSheets, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, esc(sheets[i].Name), i+1, i+1)
	}
	n := len(sheets)
	parts := []struct{ name, body string }{
		{"[Content_Types].xml", xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` + ct.String() + `<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/></Types>`},
		{"_rels/.rels", xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/></Relationships>`},
		{"docProps/app.xml", xmlHead + `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>Workflow Studio</Application></Properties>`},
		{"xl/workbook.xml", xmlHead + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><bookViews><workbookView/></bookViews><sheets>` + wbSheets.String() + `</sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + rels.String() + fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, n+1) + `</Relationships>`},
		{"xl/styles.xml", stylesXML},
	}
	for _, p := range parts {
		if err := add(p.name, p.body); err != nil {
			return err
		}
	}
	for i, s := range sheets {
		if err := add(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), sheetXML(s, i == 0)); err != nil {
			return err
		}
	}
	return zw.Close()
}

const xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// The styles: 0 plain, 1 bold header, 2 date, 3 date and time.
const stylesXML = xmlHead + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><numFmts count="1"><numFmt numFmtId="164" formatCode="yyyy-mm-dd hh:mm"/></numFmts><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="4"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/><xf numFmtId="14" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/><xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`

// SheetName makes a valid sheet name: at most 31 characters, none of
// \ / ? * [ ] :, not empty (Sheet1, Sheet2 … for the i-th).
func SheetName(name string, i int) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Sprintf("Sheet%d", i+1), nil
	}
	if strings.ContainsAny(name, `\/?*[]:`) {
		return "", fmt.Errorf("the sheet name %q holds one of \\ / ? * [ ] : which Excel does not allow", name)
	}
	if strings.HasPrefix(name, "'") || strings.HasSuffix(name, "'") {
		return "", fmt.Errorf("the sheet name %q starts or ends with an apostrophe, which Excel does not allow", name)
	}
	if utf8.RuneCountInString(name) > 31 {
		r := []rune(name)
		name = string(r[:31])
	}
	return name, nil
}

func sheetXML(s NewSheet, selected bool) string {
	var b strings.Builder
	cols := len(s.Header)
	for _, r := range s.Rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols > MaxCols {
		cols = MaxCols
	}
	widths := make([]int, cols)
	for i, h := range s.Header {
		if i < cols {
			widths[i] = textWidth(h) + 2 // room for the filter button
		}
	}
	for _, r := range s.Rows {
		for i, v := range r {
			if i < cols {
				if w := valueWidth(v); w > widths[i] {
					widths[i] = w
				}
			}
		}
	}
	header := len(s.Header) > 0
	b.WriteString(xmlHead + `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`)
	last := len(s.Rows)
	if header {
		last++
	}
	if cols > 0 && last > 0 {
		fmt.Fprintf(&b, `<dimension ref="A1:%s%d"/>`, ColName(cols-1), last)
	}
	b.WriteString(`<sheetViews><sheetView workbookViewId="0"`)
	if selected {
		b.WriteString(` tabSelected="1"`)
	}
	if header {
		b.WriteString(`><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/><selection pane="bottomLeft" activeCell="A2" sqref="A2"/></sheetView>`)
	} else {
		b.WriteString(`/>`)
	}
	b.WriteString(`</sheetViews><sheetFormatPr defaultRowHeight="15"/>`)
	if cols > 0 {
		b.WriteString(`<cols>`)
		for i, w := range widths {
			w = max(8, min(w+1, 60))
			fmt.Fprintf(&b, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, w)
		}
		b.WriteString(`</cols>`)
	}
	b.WriteString(`<sheetData>`)
	row := 0
	if header {
		row++
		fmt.Fprintf(&b, `<row r="%d">`, row)
		for i, h := range s.Header {
			if i < cols {
				writeCell(&b, i, row, h, styleHeader)
			}
		}
		b.WriteString(`</row>`)
	}
	for _, r := range s.Rows {
		row++
		fmt.Fprintf(&b, `<row r="%d">`, row)
		for i, v := range r {
			if i < cols {
				writeCell(&b, i, row, v, styleNone)
			}
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData>`)
	if header && cols > 0 {
		fmt.Fprintf(&b, `<autoFilter ref="A1:%s%d"/>`, ColName(cols-1), max(row, 1))
	}
	b.WriteString(`<pageMargins left="0.7" right="0.7" top="0.75" bottom="0.75" header="0.3" footer="0.3"/></worksheet>`)
	return b.String()
}

func writeCell(b *strings.Builder, col, row int, v any, style int) {
	ref := ColName(col) + strconv.Itoa(row)
	st := ""
	if style != styleNone {
		st = fmt.Sprintf(` s="%d"`, style)
	}
	num := func(f float64) {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			text(b, ref, st, fmt.Sprint(f))
			return
		}
		fmt.Fprintf(b, `<c r="%s"%s><v>%s</v></c>`, ref, st, strconv.FormatFloat(f, 'g', -1, 64))
	}
	switch x := v.(type) {
	case nil:
		if style != styleNone {
			fmt.Fprintf(b, `<c r="%s"%s/>`, ref, st)
		}
	case Formula:
		fmt.Fprintf(b, `<c r="%s"%s><f>%s</f></c>`, ref, st, esc(strings.TrimPrefix(string(x), "=")))
	case bool:
		bv := "0"
		if x {
			bv = "1"
		}
		fmt.Fprintf(b, `<c r="%s"%s t="b"><v>%s</v></c>`, ref, st, bv)
	case float64:
		num(x)
	case float32:
		num(float64(x))
	case int:
		num(float64(x))
	case int64:
		num(float64(x))
	case time.Time:
		ds := styleDate
		if x.Hour() != 0 || x.Minute() != 0 || x.Second() != 0 {
			ds = styleDateTime
		}
		if style == styleHeader {
			ds = style
		}
		fmt.Fprintf(b, `<c r="%s" s="%d"><v>%s</v></c>`, ref, ds, strconv.FormatFloat(TimeSerial(x), 'f', -1, 64))
	case string:
		text(b, ref, st, x)
	default:
		text(b, ref, st, fmt.Sprint(x))
	}
}

// text writes an inline string: it is never read as a formula, whatever
// it starts with.
func text(b *strings.Builder, ref, st, s string) {
	if utf8.RuneCountInString(s) > MaxCellText {
		s = string([]rune(s)[:MaxCellText-1]) + "…"
	}
	space := ""
	if s != strings.TrimSpace(s) {
		space = ` xml:space="preserve"`
	}
	fmt.Fprintf(b, `<c r="%s"%s t="inlineStr"><is><t%s>%s</t></is></c>`, ref, st, space, esc(s))
}

func esc(s string) string {
	var b bytes.Buffer
	// Characters XML cannot hold at all are dropped.
	clean := strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || r >= 0x10000 {
			return r
		}
		return -1
	}, s)
	_ = xml.EscapeText(&b, []byte(clean))
	return b.String()
}

func textWidth(s string) int {
	w := 0
	for _, l := range strings.Split(s, "\n") {
		if n := utf8.RuneCountInString(l); n > w {
			w = n
		}
	}
	return w
}

func valueWidth(v any) int {
	switch x := v.(type) {
	case nil:
		return 0
	case string:
		return textWidth(x)
	case time.Time:
		if x.Hour() != 0 || x.Minute() != 0 {
			return 16
		}
		return 10
	case float64:
		return len(strconv.FormatFloat(x, 'g', -1, 64))
	case Formula:
		return 10
	}
	return len(fmt.Sprint(v))
}
