package builtin

// template_render: fill a Markdown, HTML, text or Word template with data,
// so a report with a fixed layout needs no AI step. internal/texttpl holds
// the template language; this file reads the inputs, fills Word documents
// and writes the result.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"workflowstudio/internal/texttpl"
)

const (
	tplMaxTemplate = 4 << 20  // a template file
	tplMaxData     = 16 << 20 // a data file
	tplMaxOut      = 16 << 20 // the filled text, or one part of a Word file
	tplMaxReply    = 100000   // filled text returned without out
)

func templateRender(_ context.Context, b *Box, a args) (string, error) {
	tpl, format, from, docx, err := readTemplate(b, a)
	if err != nil {
		return "", err
	}
	data, err := templateData(b, a)
	if err != nil {
		return "", err
	}
	to := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(a.str("to")), "."))
	if to == "word" {
		to = "docx"
	}
	strict := a.flag("strict")

	if docx != nil {
		if to != "" && to != "docx" {
			return "", fmt.Errorf("a Word template makes a Word file; to %q is not possible", to)
		}
		filled, missing, err := fillDocx(docx, data)
		if err != nil {
			return "", err
		}
		if err := missingErr(missing, strict); err != nil {
			return "", err
		}
		return writeRendered(b, a, filled, "docx", from, missing)
	}

	esc := texttpl.EscapeNone
	if format == "html" {
		esc = texttpl.EscapeHTML
	}
	res, err := fillText(tpl, data, esc)
	if err != nil {
		return "", err
	}
	if err := missingErr(res.Missing, strict); err != nil {
		return "", err
	}
	switch to {
	case "", format:
	case "html", "docx", "pdf":
		if format != "markdown" {
			return "", fmt.Errorf("only a Markdown template can be turned into %s; this one is %s", to, format)
		}
		out, _, err := exportMarkdown(res.Text, a.str("title"), to)
		if err != nil {
			return "", err
		}
		return writeRendered(b, a, out, to, from, res.Missing)
	case "md", "markdown", "text", "txt":
		return "", fmt.Errorf("this template is %s; to can be html, docx or pdf (Markdown templates only), or left out", format)
	default:
		return "", fmt.Errorf("to must be html, docx or pdf, not %q", to)
	}
	if strings.TrimSpace(a.str("out")) == "" {
		text := res.Text
		if len(text) > tplMaxReply {
			return "", fmt.Errorf("the filled template is %s; give out to write it to a file", human(int64(len(text))))
		}
		return text + missingNote(res.Missing), nil
	}
	ext := map[string]string{"markdown": "md", "html": "html", "text": ""}[format]
	if from != "" {
		ext = strings.TrimPrefix(filepath.Ext(from), ".")
	}
	return writeRendered(b, a, []byte(res.Text), ext, from, res.Missing)
}

// readTemplate returns the template text and its format (markdown, html or
// text), or a Word template's bytes, and the workspace path it came from.
func readTemplate(b *Box, a args) (tpl, format, from string, docx []byte, err error) {
	format = strings.ToLower(strings.TrimSpace(a.str("format")))
	switch format {
	case "", "markdown", "html", "text":
	case "md":
		format = "markdown"
	case "txt":
		format = "text"
	default:
		return "", "", "", nil, fmt.Errorf("format must be markdown, html or text, not %q", format)
	}
	if t := a.str("template"); t != "" {
		if a.str("template_path") != "" {
			return "", "", "", nil, errors.New("give template or template_path, not both")
		}
		return t, firstStr(format, "markdown"), "", nil, nil
	}
	p := a.str("template_path")
	if p == "" {
		return "", "", "", nil, errors.New("give template (the text) or template_path (a .md, .html, .txt or .docx file in the workspace)")
	}
	abs, rel, err := b.resolve(p)
	if err != nil {
		return "", "", "", nil, err
	}
	raw, err := readCapped(abs, rel, tplMaxTemplate)
	if err != nil {
		return "", "", "", nil, err
	}
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".docx", ".docm", ".dotx":
		return "", "docx", rel, raw, nil
	case ".doc":
		return "", "", "", nil, fmt.Errorf("%s is an old Word file; save it as .docx first", rel)
	case ".md", ".markdown":
		format = firstStr(format, "markdown")
	case ".html", ".htm", ".xhtml":
		format = firstStr(format, "html")
	default:
		format = firstStr(format, "text")
	}
	return string(raw), format, rel, nil, nil
}

func readCapped(abs, rel string, max int64) ([]byte, error) {
	st, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", rel, err)
	}
	if st.IsDir() {
		return nil, fmt.Errorf("%s is a folder", rel)
	}
	if st.Size() > max {
		return nil, fmt.Errorf("%s is %s; the limit is %s", rel, human(st.Size()), human(max))
	}
	return os.ReadFile(abs)
}

// templateData reads data (a JSON value, or JSON as text) and data_path (a
// JSON, JSON Lines or CSV file). A list becomes {"rows": [...]}, so a
// template always starts from an object; with both, data's keys are added
// over the file's.
func templateData(b *Box, a args) (map[string]any, error) {
	var base map[string]any
	if p := a.str("data_path"); p != "" {
		abs, rel, err := b.resolve(p)
		if err != nil {
			return nil, err
		}
		raw, err := readCapped(abs, rel, tplMaxData)
		if err != nil {
			return nil, err
		}
		v, err := parseDataFile(rel, raw)
		if err != nil {
			return nil, err
		}
		base = asObject(v)
	}
	inline := a["data"]
	if s, ok := inline.(string); ok {
		inline = nil
		if strings.TrimSpace(s) != "" {
			if err := json.Unmarshal([]byte(s), &inline); err != nil {
				return nil, fmt.Errorf("data is not JSON: %v", err)
			}
		}
	}
	if inline == nil {
		if base == nil {
			return map[string]any{}, nil
		}
		return base, nil
	}
	over := asObject(normJSON(inline))
	if base == nil {
		return over, nil
	}
	for k, v := range over {
		base[k] = v
	}
	return base, nil
}

// normJSON makes a value from the arguments look as if it came from
// json.Unmarshal (numbers as float64 and so on), which texttpl expects.
func normJSON(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if json.Unmarshal(raw, &out) != nil {
		return v
	}
	return out
}

func asObject(v any) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		return x
	case nil:
		return map[string]any{}
	case []any:
		return map[string]any{"rows": x}
	}
	return map[string]any{"value": v}
}

func parseDataFile(rel string, raw []byte) (any, error) {
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".csv", ".tsv":
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\ufeff"))))
		if strings.EqualFold(filepath.Ext(rel), ".tsv") {
			r.Comma = '\t'
		}
		r.FieldsPerRecord = -1
		recs, err := r.ReadAll()
		if err != nil {
			return nil, fmt.Errorf("%s: %v", rel, err)
		}
		rows := []any{}
		if len(recs) == 0 {
			return rows, nil
		}
		head := recs[0]
		for _, rec := range recs[1:] {
			row := map[string]any{}
			for i, h := range head {
				if i < len(rec) {
					row[strings.TrimSpace(h)] = rec[i]
				} else {
					row[strings.TrimSpace(h)] = ""
				}
			}
			rows = append(rows, row)
		}
		return rows, nil
	case ".jsonl", ".ndjson":
		rows := []any{}
		for i, line := range strings.Split(string(raw), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var v any
			if err := json.Unmarshal([]byte(line), &v); err != nil {
				return nil, fmt.Errorf("%s line %d: %v", rel, i+1, err)
			}
			rows = append(rows, v)
		}
		return rows, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("%s is not JSON (data_path takes .json, .jsonl or .csv): %v", rel, err)
	}
	return v, nil
}

func fillText(tpl string, data any, esc texttpl.Escape) (texttpl.Result, error) {
	t, err := texttpl.Parse(tpl)
	if err != nil {
		return texttpl.Result{}, fmt.Errorf("template: %v", err)
	}
	res := t.RenderMax(data, esc, tplMaxOut)
	if res.TooLong {
		return res, fmt.Errorf("the filled template passed %s; check for a loop inside a loop", human(tplMaxOut))
	}
	return res, nil
}

func missingErr(missing []string, strict bool) error {
	if strict && len(missing) > 0 {
		return fmt.Errorf("not in the data: %s", strings.Join(missing, ", "))
	}
	return nil
}

func missingNote(missing []string) string {
	if len(missing) == 0 {
		return ""
	}
	return "\n\n(Not in the data, left empty: " + strings.Join(missing, ", ") + ".)"
}

// writeRendered writes the result to out, by default exports/<template
// name>.<ext>, and says what it wrote.
func writeRendered(b *Box, a args, data []byte, ext, from string, missing []string) (string, error) {
	out := strings.TrimSpace(a.str("out"))
	if out == "" {
		name := "document"
		if from != "" {
			name = strings.TrimSuffix(filepath.Base(from), filepath.Ext(from))
		}
		out = "exports/" + slugName(name)
	}
	abs, rel, err := b.outFile(out, ext, a.flag("overwrite"))
	if err != nil {
		return "", err
	}
	if from != "" {
		if src, _, err := b.resolve(from); err == nil && src == abs {
			return "", fmt.Errorf("out is the template itself (%s); write somewhere else", rel)
		}
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	if err := writeAtomic(abs, data, 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("Wrote %s (%s).", rel, human(int64(len(data)))) + missingNote(missing), nil
}

// --- Word templates ------------------------------------------------------------

var (
	wordTextRE = regexp.MustCompile(`(<w:t(?:\s[^>]*)?>)([^<]*)(</w:t>)`)
	blockTagRE = regexp.MustCompile(`^\{\{\s*(?:[#/][^{}]*|else\s*|![^{}]*)\}\}$`)
	wordPartRE = regexp.MustCompile(`^word/(document|header\d*|footer\d*|footnotes|endnotes)\.xml$`)
)

// fillDocx fills the {{…}} tags in a Word file's text, headers and
// footers. Word often splits what you type into several runs, so a tag is
// first joined back into one; a block tag ({{#each}}, {{/if}}…) that is
// alone in its table row or paragraph stands for the whole row or
// paragraph, so a loop repeats table rows or paragraphs and leaves no empty
// ones behind.
func fillDocx(raw []byte, data any) ([]byte, []string, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, nil, fmt.Errorf("not a Word file: %v", err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	seen := map[string]bool{}
	found := false
	for _, f := range zr.File {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method, Modified: f.Modified})
		if err != nil {
			return nil, nil, err
		}
		rc, err := f.Open()
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %v", f.Name, err)
		}
		body, err := io.ReadAll(io.LimitReader(rc, tplMaxOut+1))
		rc.Close()
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %v", f.Name, err)
		}
		if len(body) > tplMaxOut {
			return nil, nil, fmt.Errorf("%s inside the Word file is over %s", f.Name, human(tplMaxOut))
		}
		if wordPartRE.MatchString(path.Clean(f.Name)) {
			found = found || f.Name == "word/document.xml"
			res, err := fillText(wordTemplate(string(body)), data, texttpl.EscapeWord)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %v", strings.TrimSuffix(path.Base(f.Name), ".xml"), err)
			}
			if !wellFormed(res.Text) {
				return nil, nil, fmt.Errorf("%s: filling it broke the Word layout; put each {{#…}} and its {{/…}} in the same paragraph, or each alone in a paragraph or table row of its own", strings.TrimSuffix(path.Base(f.Name), ".xml"))
			}
			for _, m := range res.Missing {
				seen[m] = true
			}
			body = []byte(res.Text)
		}
		if _, err := w.Write(body); err != nil {
			return nil, nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, nil, err
	}
	if !found {
		return nil, nil, errors.New("not a Word file: it has no word/document.xml")
	}
	var missing []string
	for m := range seen {
		missing = append(missing, m)
	}
	sort.Strings(missing)
	return buf.Bytes(), missing, nil
}

// wordTemplate turns a Word part's XML into a template: tags joined into
// one run each, and block tags alone in a row or paragraph put in its
// place.
func wordTemplate(xml string) string {
	xml = replaceElems(xml, "w:p", joinSplitTags)
	standalone := func(el string) string {
		var text strings.Builder
		for _, m := range wordTextRE.FindAllStringSubmatch(el, -1) {
			text.WriteString(m[2])
		}
		t := strings.TrimSpace(text.String())
		if blockTagRE.MatchString(t) {
			return t
		}
		return el
	}
	xml = replaceElems(xml, "w:tr", standalone)
	return replaceElems(xml, "w:p", standalone)
}

// joinSplitTags moves every {{…}} tag in a paragraph into the <w:t> where
// it starts, taking the first run's formatting.
func joinSplitTags(p string) string {
	ms := wordTextRE.FindAllStringSubmatchIndex(p, -1)
	if len(ms) < 2 || !strings.Contains(p, "{") {
		return p
	}
	var full strings.Builder
	var owner []int // owner[k]: the <w:t> the k-th byte of the text is in
	for i, m := range ms {
		full.WriteString(p[m[4]:m[5]])
		for k := m[4]; k < m[5]; k++ {
			owner = append(owner, i)
		}
	}
	text := full.String()
	if !strings.Contains(text, "{{") {
		return p
	}
	for from := 0; ; {
		s := strings.Index(text[from:], "{{")
		if s < 0 {
			break
		}
		s += from
		closer := "}}"
		if strings.HasPrefix(text[s:], "{{{") {
			closer = "}}}"
		}
		e := strings.Index(text[s:], closer)
		if e < 0 {
			break
		}
		e += s + len(closer)
		for k := s; k < e; k++ {
			owner[k] = owner[s]
		}
		from = e
	}
	parts := make([]strings.Builder, len(ms))
	for k := 0; k < len(text); k++ {
		parts[owner[k]].WriteByte(text[k])
	}
	var out strings.Builder
	last := 0
	for i, m := range ms {
		out.WriteString(p[last:m[2]])
		open := p[m[2]:m[3]]
		if !strings.Contains(open, "xml:space") {
			open = `<w:t xml:space="preserve">`
		}
		out.WriteString(open)
		out.WriteString(parts[i].String())
		out.WriteString(p[m[6]:m[7]])
		last = m[1]
	}
	out.WriteString(p[last:])
	return out.String()
}

// replaceElems replaces each outermost <name …>…</name> element in xml
// with fn of it. An element with another of the same name inside (a
// paragraph in a text box) is left as it is.
func replaceElems(xml, name string, fn func(string) string) string {
	var out strings.Builder
	i := 0
	for {
		s := openTag(xml, name, i)
		if s < 0 {
			break
		}
		end, nested := closeOf(xml, name, s)
		if end < 0 {
			break
		}
		out.WriteString(xml[i:s])
		el := xml[s:end]
		if !nested {
			el = fn(el)
		}
		out.WriteString(el)
		i = end
	}
	out.WriteString(xml[i:])
	return out.String()
}

// openTag finds the next <name> or <name …> at or after i.
func openTag(xml, name string, i int) int {
	for {
		k := strings.Index(xml[i:], "<"+name)
		if k < 0 {
			return -1
		}
		k += i
		j := k + 1 + len(name)
		if j < len(xml) && (xml[j] == '>' || xml[j] == ' ' || xml[j] == '/' || xml[j] == '\t' || xml[j] == '\n' || xml[j] == '\r') {
			return k
		}
		i = j
	}
}

// closeOf finds the end of the element opened at s, and whether another
// element of the same name is inside it.
func closeOf(xml, name string, s int) (end int, nested bool) {
	gt := strings.IndexByte(xml[s:], '>')
	if gt < 0 {
		return -1, false
	}
	if xml[s+gt-1] == '/' {
		return s + gt + 1, false
	}
	depth := 1
	i := s + gt + 1
	closeTag := "</" + name + ">"
	for depth > 0 {
		o := openTag(xml, name, i)
		c := strings.Index(xml[i:], closeTag)
		if c < 0 {
			return -1, false
		}
		c += i
		if o >= 0 && o < c {
			g := strings.IndexByte(xml[o:], '>')
			if g < 0 {
				return -1, false
			}
			if xml[o+g-1] != '/' {
				depth++
				nested = true
			}
			i = o + g + 1
			continue
		}
		depth--
		i = c + len(closeTag)
	}
	return i, nested
}

func wellFormed(doc string) bool {
	d := xml.NewDecoder(strings.NewReader(doc))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return true
		}
		if err != nil {
			return false
		}
	}
}
