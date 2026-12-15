package builtin

// jsonata: the AI runs a JSONata expression (jsonata.org) on JSON — given
// inline, or a JSON file of the project — to get exact totals, lists and
// shapes out of large tool results instead of reading them by eye. The
// same engine as Transform › JSONata in flows (flow.EvalJSONata).

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"workflowstudio/internal/flow"
)

const jsonataMaxFile = 20 << 20

func jsonataTool(_ context.Context, b *Box, a args) (string, error) {
	expr := strings.TrimSpace(a.str("expression"))
	if expr == "" {
		return "", errors.New(`give "expression": a JSONata expression, e.g. $sum(orders.total)`)
	}
	data := a.str("json")
	if p := strings.TrimSpace(a.str("path")); p != "" {
		abs, rel, err := b.resolve(p)
		if err != nil {
			return "", err
		}
		fi, err := os.Stat(abs)
		if err != nil || fi.IsDir() {
			return "", fmt.Errorf("%s is not a file", rel)
		}
		if fi.Size() > jsonataMaxFile {
			return "", fmt.Errorf("%s is larger than 20 MB", rel)
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			return "", err
		}
		data = string(raw)
		if strings.HasSuffix(strings.ToLower(rel), ".jsonl") {
			data = jsonlToArray(data)
		}
	}
	if strings.TrimSpace(data) == "" {
		return "", errors.New(`give the data: "json" (JSON text) or "path" (a JSON file of the project)`)
	}
	out, err := flow.EvalJSONata(expr, data, nil)
	if err != nil {
		return "", err
	}
	if out == "" {
		return "No match: the expression gave nothing for this data.", nil
	}
	max := a.num("max_chars", 20000, 200, 200000)
	if len(out) > max {
		return out[:max] + fmt.Sprintf("\n… (cut at %d of %d characters: narrow the expression, or raise max_chars)", max, len(out)), nil
	}
	return out, nil
}
