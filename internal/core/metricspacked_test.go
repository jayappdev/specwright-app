package core

import (
	"encoding/json"
	"testing"
	"time"
)

// unpack does what Metrics.jsx's unpackRows does.
func unpack(p PackedRows) []map[string]any {
	text := map[string]bool{}
	for _, c := range p.Text {
		text[c] = true
	}
	var out []map[string]any
	at := p.Base
	for _, r := range p.Rows {
		m := map[string]any{}
		for i, c := range p.Cols {
			v := r[i]
			switch {
			case c == "at":
				at += v.(int64)
				v = time.Unix(at, 0).UTC().Format(time.RFC3339)
			case text[c]:
				v = p.Dict[v.(int)]
			}
			m[c] = v
		}
		out = append(out, m)
	}
	return out
}

func TestPackRows(t *testing.T) {
	rows := []MetricsRow{
		{At: "2026-12-01T10:00:00Z", RunID: "a", Source: "knowledge", Name: "Condense KB", Step: "KB", Project: "shop", Workspace: "/w/shop",
			Agent: "claude", Model: "sonnet", State: "done", In: 18000, Out: 3000, Cost: 0.07, Calls: 1, MS: 40000, HoursHow: "0 h: …"},
		{At: "2026-12-01T10:04:00Z", RunID: "b", Source: "flows", Name: "Report", Step: "answer", Project: "shop", Workspace: "/w/shop",
			Agent: "claude", Model: "sonnet", State: "failed", Hours: 1.5, ReviewHours: 0.25, HoursFrom: "owner", MS: 9000},
	}
	p := packRows(rows)
	if len(p.Dict) != 13 { // 16 text values, of which shop, claude, sonnet repeat
		t.Fatalf("dict %d: %v", len(p.Dict), p.Dict)
	}
	// what the window sees once unpacked, as JSON, against MetricsRows' rows
	gb, _ := json.Marshal(unpack(p))
	var got []map[string]any
	_ = json.Unmarshal(gb, &got)
	for i, r := range rows {
		b, _ := json.Marshal(r)
		var want map[string]any
		_ = json.Unmarshal(b, &want)
		for _, k := range []string{"hoursHow", "runId", "workspace"} {
			delete(want, k) // the CSV export reads them from MetricsRows
		}
		for k, v := range want {
			if got[i][k] != v {
				t.Fatalf("row %d %s = %v, want %v", i, k, got[i][k], v)
			}
		}
	}
}
