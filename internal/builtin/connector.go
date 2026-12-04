package builtin

// use_connector: the project's connectors (Knowledge › Connectors), each a
// tool set up for one data source with its configuration and credentials
// fixed; the AI passes only the values that change per call (the SQL, the
// link). The app runs it (Config.Connector).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ConnectorInfo is a connector as use_connector lists it.
type ConnectorInfo struct {
	ID, Name, Desc string
	Dynamic        []string
}

func useConnector(ctx context.Context, b *Box, a args) (string, error) {
	var list []ConnectorInfo
	if b.connectors != nil {
		list = b.connectors()
	}
	id := strings.TrimSpace(a.str("connector"))
	if id == "" {
		if len(list) == 0 {
			return "This project has no connectors yet (they are made on the Knowledge screen).", nil
		}
		var o strings.Builder
		o.WriteString("Connectors (run one with connector and values: only the parameters listed; configuration and credentials are fixed):\n")
		for _, c := range list {
			fmt.Fprintf(&o, "- %q %s", c.ID, c.Name)
			if c.Desc != "" {
				fmt.Fprintf(&o, ": %s", c.Desc)
			}
			fmt.Fprintf(&o, " — values: %s\n", strings.Join(c.Dynamic, ", "))
		}
		return o.String(), nil
	}
	if b.useConnector == nil {
		return "", errors.New("connectors cannot run here")
	}
	values := map[string]string{}
	switch v := a["values"].(type) {
	case map[string]any:
		for k, x := range v {
			if s, ok := x.(string); ok {
				values[k] = s
			} else {
				j, _ := json.Marshal(x)
				values[k] = string(j)
			}
		}
	case string:
		if strings.TrimSpace(v) != "" {
			var m map[string]any
			if err := json.Unmarshal([]byte(v), &m); err != nil {
				return "", errors.New(`"values" is an object: {"sql": "SELECT …"}`)
			}
			for k, x := range m {
				values[k] = fmt.Sprint(x)
			}
		}
	}
	out, err := b.useConnector(ctx, id, values)
	if err != nil {
		return "", err
	}
	max := a.num("max_chars", 20000, 200, 200000)
	if len(out) > max {
		out = out[:max] + fmt.Sprintf("\n… (cut at %d of %d characters: narrow the query)", max, len(out))
	}
	return out, nil
}
