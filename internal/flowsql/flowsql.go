// Package flowsql runs a flow's Query with SQL transformation
// (docs/design/2026-12-02-chat-to-flow.md):
// one read-only query over the steps before it, each step whose result is
// a table being a table named after its id, in a database of its own that
// is removed afterwards.
package flowsql

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"

	"workflowstudio/internal/chat"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// sqlRows: how many rows a Query with SQL step gives at most
const sqlRows = 1000

// Step runs node n's query over the outputs of the steps before it.
func Step(ctx context.Context, f *flow.Flow, n *flow.Node, d flow.Data) (string, error) {
	dir, err := os.MkdirTemp("", "flow-sql-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	x, err := chat.OpenIndexAt(dir)
	if err != nil {
		return "", err
	}
	defer x.Close()
	before := f.Ancestors(n.ID)
	order, _ := f.Order()
	for _, id := range order {
		out, ran := d.Steps[id]
		if !before[id] || id == "start" || !ran || strings.TrimSpace(out) == "" {
			continue
		}
		if _, err := x.Add(chat.Data{Name: id + "." + textutil.ContentExt(out), Step: id}, out); err != nil {
			return "", err
		}
	}
	cols, rows, _, err := x.Query(ctx, n.Template, sqlRows)
	if err != nil {
		return "", err
	}
	list := make([]json.RawMessage, 0, len(rows))
	for _, r := range rows {
		var b strings.Builder
		b.WriteString("{")
		for i, c := range cols {
			if i > 0 {
				b.WriteString(",")
			}
			k, _ := json.Marshal(c)
			b.Write(k)
			b.WriteString(":")
			b.Write(JSONValue(r[i]))
		}
		b.WriteString("}")
		list = append(list, json.RawMessage(b.String()))
	}
	out, err := json.MarshalIndent(list, "", "  ")
	return string(out), err
}

var plainNumberRE = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)

// JSONValue: a cell as JSON, a plain number as a number (so charts and
// sums work), everything else as text
func JSONValue(s string) []byte {
	if plainNumberRE.MatchString(s) && len(s) < 16 {
		if _, err := strconv.ParseFloat(s, 64); err == nil {
			return []byte(s)
		}
	}
	b, _ := json.Marshal(s)
	return b
}

// ChatTables rewrites a chat query's setup tables (setup_<step>) to a
// flow's (<step>), for the steps given
func ChatTables(q string, steps []string) string {
	for _, id := range steps {
		chatName, flowName := chat.TableBase("setup-"+id), chat.TableBase(id)
		q = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])`+regexp.QuoteMeta(chatName)+`([^A-Za-z0-9_]|$)`).ReplaceAllString(q, "${1}"+flowName+"${2}")
	}
	return q
}
