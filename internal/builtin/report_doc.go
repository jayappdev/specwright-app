package builtin

// json_report, part two: JSON read with its keys in order, and the document
// layout. A single object (a config, an API response, one record with a lot
// inside) is laid out as a document rather than a one-row table:
//
//   - its plain fields as a list of label and value;
//   - each nested object as a section of its own, with a heading (and its
//     nested objects as sections inside it);
//   - each list of records as a table under a heading;
//   - lists of plain values as tags.
//
// Fields keep the order the JSON has them, at every level.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"strings"
)

// reportMaxDepth: sections deeper than this show their JSON instead
const reportMaxDepth = 5

// ordObj is a JSON object with its keys in the JSON's order.
type ordObj struct {
	keys []string
	vals map[string]any
}

func (o *ordObj) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		vb, err := json.Marshal(o.vals[k])
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// parseOrdered reads JSON keeping the order of every object's keys.
func parseOrdered(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	v, err := readOrdered(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err == nil {
		return nil, fmt.Errorf("more than one JSON value")
	}
	return v, nil
}

func readOrdered(dec *json.Decoder) (any, error) {
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	d, ok := t.(json.Delim)
	if !ok {
		return t, nil // string, float64, bool or nil
	}
	switch d {
	case '{':
		o := &ordObj{vals: map[string]any{}}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			k, _ := kt.(string)
			v, err := readOrdered(dec)
			if err != nil {
				return nil, err
			}
			if _, dup := o.vals[k]; !dup {
				o.keys = append(o.keys, k)
			}
			o.vals[k] = v
		}
		_, err := dec.Token()
		return o, err
	case '[':
		l := []any{}
		for dec.More() {
			v, err := readOrdered(dec)
			if err != nil {
				return nil, err
			}
			l = append(l, v)
		}
		_, err := dec.Token()
		return l, err
	}
	return nil, fmt.Errorf("unexpected %v", d)
}

// plainOf: an ordered value as plain maps and lists (for field lookups).
func plainOf(v any) any {
	switch x := v.(type) {
	case *ordObj:
		m := make(map[string]any, len(x.keys))
		for _, k := range x.keys {
			m[k] = plainOf(x.vals[k])
		}
		return m
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = plainOf(e)
		}
		return out
	}
	return v
}

func isRecordList(l []any) bool {
	for _, x := range l {
		if _, ok := x.(*ordObj); ok {
			return true
		}
	}
	return false
}

// valueCol: how one plain value is formatted
func valueCol(v any) reportCol {
	f := guessFormat([]map[string]any{{"v": v}}, "v")
	if f == "sparkline" {
		f = "text"
	}
	return reportCol{kind: "value", fmt: TableColumn{Format: f}}
}

func heading(depth int) int { return min(depth+2, 6) }

// docName: the heading of one record shown as a document
func docName(o *ordObj, i int) string {
	return firstStr(recordName(plainOf(o).(map[string]any)), fmt.Sprintf("Record %d", i+1))
}

// isSection: a value shown as a section of its own (a nested object, or a
// list of records), not as a field
func isSection(v any, depth int) bool {
	switch x := v.(type) {
	case *ordObj:
		return len(x.keys) > 0 && depth < reportMaxDepth
	case []any:
		return isRecordList(x)
	}
	return false
}

// fieldsFirst: an object's keys, its plain fields before its sections (each
// group in the JSON's order), so a field never reads as part of the section
// above it
func fieldsFirst(o *ordObj, depth int) []string {
	var fields, secs []string
	for _, k := range o.keys {
		if isSection(o.vals[k], depth) {
			secs = append(secs, k)
		} else {
			fields = append(fields, k)
		}
	}
	return append(fields, secs...)
}

// docHTML writes an object as a document: its fields, then its sections.
func docHTML(o *ordObj, depth, flatten int, b *strings.Builder) {
	var kv strings.Builder
	flush := func() {
		if kv.Len() > 0 {
			b.WriteString(`<dl class="r-kv">` + kv.String() + `</dl>`)
			kv.Reset()
		}
	}
	field := func(label, cell string) {
		kv.WriteString("<dt>" + html.EscapeString(label) + "</dt><dd>" + cell + "</dd>")
	}
	for _, k := range fieldsFirst(o, depth) {
		label := labelOf(k)
		switch x := o.vals[k].(type) {
		case *ordObj:
			if len(x.keys) == 0 {
				field(label, `<span class="r-none">—</span>`)
				continue
			}
			if depth >= reportMaxDepth {
				field(label, reportCol{}.cell(plainOf(x), 0))
				continue
			}
			flush()
			h := heading(depth)
			fmt.Fprintf(b, `<section class="r-sec"><h%d>%s</h%d>`, h, html.EscapeString(label), h)
			docHTML(x, depth+1, flatten, b)
			b.WriteString(`</section>`)
		case []any:
			if !isRecordList(x) {
				field(label, reportCol{kind: "list"}.cell(plainOf(x), 0))
				continue
			}
			flush()
			h := heading(depth)
			fmt.Fprintf(b, `<section class="r-sec"><h%d>%s <span class="r-count">%d</span></h%d>`, h, html.EscapeString(label), len(x), h)
			raw, _ := json.Marshal(x)
			if r, err := buildReport(raw, reportOpts{layout: "table", flatten: flatten}); err == nil {
				b.WriteString(r.tableHTML(0))
			}
			b.WriteString(`</section>`)
		default:
			field(label, valueCol(x).cell(x, 0))
		}
	}
	flush()
}

// docMD writes an object as Markdown: fields as a list, then sections as
// headings.
func docMD(o *ordObj, depth, flatten int, b *strings.Builder) {
	esc := func(t string) string { return strings.ReplaceAll(t, "\n", " ") }
	listing := false
	field := func(label, val string) {
		fmt.Fprintf(b, "- **%s:** %s\n", label, esc(val))
		listing = true
	}
	section := func(label string) {
		if listing {
			b.WriteString("\n")
			listing = false
		}
		fmt.Fprintf(b, "%s %s\n\n", strings.Repeat("#", heading(depth)), label)
	}
	for _, k := range fieldsFirst(o, depth) {
		label := labelOf(k)
		switch x := o.vals[k].(type) {
		case *ordObj:
			if len(x.keys) == 0 {
				field(label, "—")
				continue
			}
			if depth >= reportMaxDepth {
				field(label, reportCol{}.plain(plainOf(x)))
				continue
			}
			section(label)
			docMD(x, depth+1, flatten, b)
		case []any:
			if !isRecordList(x) {
				field(label, reportCol{kind: "list"}.plain(plainOf(x)))
				continue
			}
			section(fmt.Sprintf("%s (%d)", label, len(x)))
			raw, _ := json.Marshal(x)
			if r, err := buildReport(raw, reportOpts{layout: "table", flatten: flatten}); err == nil {
				r.mdTable(b, 1)
			}
			b.WriteString("\n")
		default:
			field(label, valueCol(x).plain(x))
		}
	}
	if listing {
		b.WriteString("\n")
	}
}

// documentHTML / documentMD: the whole document layout (one object, or one
// section per record)
func (r Report) documentHTML() string {
	var b strings.Builder
	if len(r.Docs) == 1 && r.single {
		docHTML(r.Docs[0], 0, r.flatten, &b)
		return b.String()
	}
	for i, d := range r.Docs {
		fmt.Fprintf(&b, `<section class="r-sec r-doc"><h2>%s</h2>`, html.EscapeString(docName(d, i)))
		docHTML(d, 1, r.flatten, &b)
		b.WriteString(`</section>`)
	}
	return b.String()
}

func (r Report) documentMD(b *strings.Builder) {
	if len(r.Docs) == 1 && r.single {
		docMD(r.Docs[0], 0, r.flatten, b)
		return
	}
	for i, d := range r.Docs {
		fmt.Fprintf(b, "## %s\n\n", docName(d, i))
		docMD(d, 1, r.flatten, b)
	}
}
