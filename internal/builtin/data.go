package builtin

// query_data: read-only SQL over a database in the project — an SQLite
// file, or CSV, TSV and JSON files (a file, or a folder of them) loaded as
// tables. Without "sql" it describes the tables, so the AI can look first.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"workflowstudio/internal/chat"
)

const (
	dataMaxFiles = 30
	dataMaxBytes = 50 << 20
)

var tableExt = map[string]bool{".csv": true, ".tsv": true, ".json": true, ".jsonl": true}

// isSQLite: an SQLite database file (by its header)
func isSQLite(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := make([]byte, 16)
	n, _ := f.Read(h)
	return n == 16 && string(h) == "SQLite format 3\x00"
}

// openData opens a source: the database, and what to remove afterwards
func openData(abs, rel string) (*chat.Index, func(), error) {
	fi, err := os.Stat(abs)
	if err != nil {
		return nil, func() {}, fmt.Errorf("%s does not exist", rel)
	}
	if !fi.IsDir() && isSQLite(abs) {
		x, err := chat.OpenReadOnly(abs)
		if err != nil {
			return nil, func() {}, err
		}
		return x, func() { x.Close() }, nil
	}
	var files []string
	if fi.IsDir() {
		ents, _ := os.ReadDir(abs)
		for _, e := range ents {
			if !e.IsDir() && tableExt[strings.ToLower(filepath.Ext(e.Name()))] {
				files = append(files, filepath.Join(abs, e.Name()))
			}
		}
		if len(files) == 0 {
			return nil, func() {}, fmt.Errorf("%s has no CSV, TSV or JSON files", rel)
		}
		if len(files) > dataMaxFiles {
			files = files[:dataMaxFiles]
		}
	} else if tableExt[strings.ToLower(filepath.Ext(abs))] {
		files = []string{abs}
	} else {
		return nil, func() {}, fmt.Errorf("%s is not an SQLite database or a CSV, TSV or JSON file", rel)
	}
	dir, err := os.MkdirTemp("", "query-data-*")
	if err != nil {
		return nil, func() {}, err
	}
	x, err := chat.OpenIndexAt(dir)
	if err != nil {
		os.RemoveAll(dir)
		return nil, func() {}, err
	}
	done := func() { x.Close(); os.RemoveAll(dir) }
	total := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if total += len(b); total > dataMaxBytes {
			done()
			return nil, func() {}, errors.New("the files are too large to query (more than 50 MB)")
		}
		content := string(b)
		if strings.EqualFold(filepath.Ext(f), ".jsonl") {
			content = jsonlToArray(content)
		}
		if _, err := x.Add(chat.Data{Name: filepath.Base(f)}, content); err != nil {
			done()
			return nil, func() {}, err
		}
	}
	return x, done, nil
}

// jsonlToArray: JSON lines as one JSON array
func jsonlToArray(s string) string {
	var parts []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			parts = append(parts, l)
		}
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func queryData(ctx context.Context, b *Box, a args) (string, error) {
	src := a.str("source")
	if src == "" {
		return "", errors.New(`give "source": an SQLite database, a CSV, TSV or JSON file, or a folder of them`)
	}
	abs, rel, err := b.resolve(src)
	if err != nil {
		return "", err
	}
	x, done, err := openData(abs, rel)
	defer done()
	if err != nil {
		return "", err
	}
	q := strings.TrimSpace(a.str("sql"))
	if q == "" {
		ts, err := x.Tables(ctx)
		if err != nil {
			return "", err
		}
		if len(ts) == 0 {
			return rel + " has no tables.", nil
		}
		var out strings.Builder
		fmt.Fprintf(&out, "Tables in %s (query them with sql):\n", rel)
		for _, t := range ts {
			kind := "table"
			if t.View {
				kind = "view"
			}
			var cs []string
			for _, c := range t.Columns {
				cs = append(cs, strings.TrimSpace(c.Name+" "+c.Type))
			}
			fmt.Fprintf(&out, "- %s (%s, %d rows): %s\n", t.Name, kind, t.Rows, strings.Join(cs, ", "))
		}
		return out.String(), nil
	}
	max := a.num("max_rows", 200, 1, 1000)
	cols, rows, more, err := x.Query(ctx, q, max)
	if err != nil {
		return "", err
	}
	list := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		m := make(map[string]any, len(cols))
		for i, c := range cols {
			m[c] = cell(r[i])
		}
		list = append(list, m)
	}
	out, _ := json.MarshalIndent(map[string]any{"columns": cols, "rows": list, "count": len(rows), "more": more}, "", "  ")
	return string(out), nil
}

var plainNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)

// cell: a plain number as a number (charts and sums work), else text
func cell(s string) any {
	if plainNumber.MatchString(s) && len(s) < 16 {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
	}
	return s
}
