// Package kbfiles reads a knowledge base's files: any text file (by its
// content, not a list of extensions), text saved as UTF-16 (Windows tools
// often do), and the text of Word, Excel and PowerPoint documents. Every file
// left out is counted with its reason, so a source that indexes nothing says
// why. The knowledge bases themselves are in core (knowledge.go).
package kbfiles

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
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
		return "", "PDF, not read yet (save it as Word or text, or add it through a tool)"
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

// officeText is the text of a Word, PowerPoint or Excel document.
func officeText(p, ext string) (string, error) {
	z, err := zip.OpenReader(p)
	if err != nil {
		return "", err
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
			return "", err
		}
		return wordText(b), nil
	case ".ppt":
		var slides []string
		for _, f := range z.File {
			if strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml") {
				slides = append(slides, f.Name)
			}
		}
		sort.Slice(slides, func(i, j int) bool { return slideNum(slides[i]) < slideNum(slides[j]) })
		var out []string
		for i, s := range slides {
			b, err := part(s)
			if err != nil {
				continue
			}
			if t := strings.TrimSpace(wordText(b)); t != "" {
				out = append(out, fmt.Sprintf("## Slide %d\n\n%s", i+1, t))
			}
		}
		return strings.Join(out, "\n\n"), nil
	default: // .xls
		return excelText(z.File, part)
	}
}

func slideNum(name string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, "ppt/slides/slide"), ".xml"))
	return n
}

// wordText is the text of a Word or slide part: its paragraphs (w:p, a:p)
// on lines of their own, their runs' text (w:t, a:t) joined.
func wordText(b []byte) string {
	d := xml.NewDecoder(bytes.NewReader(b))
	var out, para strings.Builder
	inText := false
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
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				if s := strings.TrimSpace(para.String()); s != "" {
					out.WriteString(s + "\n\n")
				}
				para.Reset()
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

// excelText is each sheet of a workbook as tab-separated rows (the index
// makes a table of a sheet that is one), under its name.
func excelText(files []*zip.File, part func(string) ([]byte, error)) (string, error) {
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
	var sheets []string
	for _, f := range files {
		if strings.HasPrefix(f.Name, "xl/worksheets/sheet") && strings.HasSuffix(f.Name, ".xml") {
			sheets = append(sheets, f.Name)
		}
	}
	sort.Strings(sheets)
	var out []string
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
		if len(rows) > 0 {
			sheet := strings.TrimSuffix(strings.TrimPrefix(name, "xl/worksheets/"), ".xml")
			if len(sheets) == 1 {
				out = append(out, strings.Join(rows, "\n"))
			} else {
				out = append(out, "## "+sheet+"\n\n"+strings.Join(rows, "\n"))
			}
		}
	}
	return strings.Join(out, "\n\n"), nil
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
