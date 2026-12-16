package dashboard

import (
	"strings"
	"testing"
	"time"
)

func TestExpr(t *testing.T) {
	row := map[string]any{"temp": 25.0, "limit": "24", "status": "down", "room": "lab-2", "cost": "$1,200"}
	for expr, want := range map[string]bool{
		"":                              true,
		"temp > limit":                  true,
		"temp >= limit - 1":             true,
		"temp < limit":                  false,
		"status = 'down'":               true,
		"status = down":                 true,
		`status != "DOWN"`:              false,
		"room contains 'lab'":           true,
		"temp > 20 and room = 'office'": false,
		"temp > 30 or room = 'lab-2'":   true,
		"not (temp > 30)":               true,
		"cost > 1000":                   true,
		"missing = ''":                  false,
	} {
		e, err := ParseExpr(expr)
		if err != nil {
			t.Fatalf("%q: %v", expr, err)
		}
		if got := e.Holds(row); got != want {
			t.Errorf("%q = %v, want %v", expr, got, want)
		}
	}
	for _, bad := range []string{"temp >", "(temp > 1", "temp > 1 )"} {
		if _, err := ParseExpr(bad); err == nil {
			t.Errorf("%q should not parse", bad)
		}
	}
}

func TestResolvePicture(t *testing.T) {
	svg := CleanSVG(`<svg viewBox="0 0 100 50"><rect id="room-1"/><rect id="room-2"/><text id="t-1">x</text><path id="pipe"/></svg>`)
	rows := []map[string]any{
		{"room": "room-1", "temp": 26.0, "limit": 24.0, "x": 10.0, "y": "20%"},
		{"room": "room-2", "temp": 21.0, "limit": 24.0, "x": 60.0, "y": 30.0},
		{"room": "room-9", "temp": 22.0, "limit": 24.0},
	}
	tile := Tile{Type: "picture", Asset: "plan.svg", Layers: []Layer{
		{ID: "fill", Kind: "fill", Shape: "{{row.room}}", Rules: []StatusRule{{When: "temp > limit", Status: "critical"}, {Status: "good"}}},
		{ID: "labels", Kind: "label", X: "{{row.x}}", Y: "{{row.y}}", Text: "{{status.icon}} {{row.temp}} °C", Rules: []StatusRule{{When: "temp > limit", Status: "critical"}}},
		{ID: "banner", Kind: "html", X: "50", Y: "5", HTML: `<b onclick="x()">Hot</b> <script>1</script>{{row.room}}`, When: "temp > limit"},
		{ID: "lvl", Kind: "level", Shape: "{{row.room}}", Value: "temp", Min: ptr(20), Max: ptr(30)},
		{ID: "pump", Kind: "motion", Shape: "pipe", When: "temp > 25"},
	}}
	p := ResolvePicture(tile, rows, []string{"room", "temp", "limit", "x", "y"}, svg, "")
	if strings.Join(p.Missing, ",") != "room-9" {
		t.Fatalf("missing: %v", p.Missing)
	}
	var fills []string
	for _, s := range p.Shapes {
		if s.Layer == "fill" {
			fills = append(fills, s.ID+"="+s.Status)
		}
		if s.Layer == "lvl" && s.ID == "room-1" && (s.Level == nil || *s.Level < 0.59 || *s.Level > 0.61) {
			t.Errorf("level: %+v", s)
		}
		if s.Layer == "pump" && (s.Motion == nil || !*s.Motion) {
			t.Errorf("motion on: %+v", s)
		}
	}
	if strings.Join(fills, ",") != "room-1=critical,room-2=good" {
		t.Errorf("fills: %v", fills)
	}
	var labels, htmls []Mark
	for _, m := range p.Marks {
		if m.Layer == "labels" {
			labels = append(labels, m)
		} else if m.Layer == "banner" {
			htmls = append(htmls, m)
		}
	}
	if len(labels) != 2 || labels[0].Text != "✕ 26 °C" || labels[0].Y != 20 || labels[1].Status != "" {
		t.Errorf("labels: %+v", labels)
	}
	// the banner: a fixed place, but it reads the row, so one per row that is hot
	if len(htmls) != 1 || strings.Contains(htmls[0].HTML, "onclick") || strings.Contains(htmls[0].HTML, "script") || !strings.Contains(htmls[0].HTML, "<b>Hot</b> room-1") {
		t.Errorf("html: %+v", htmls)
	}
	if p.Statuses["critical"] < 2 || p.Statuses["good"] != 1 {
		t.Errorf("statuses: %v", p.Statuses)
	}
}

func ptr(f float64) *float64 { return &f }

func TestHTMLAndCardTiles(t *testing.T) {
	rows := []map[string]any{{"name": "<Ann>", "open": 3.0}, {"name": "Bo", "open": 9.0}}
	got := FillHTML(`<h2>{{row.name}}</h2><ul>{{#each}}<li class="{{status}}">{{row.name}}: {{row.open}}</li>{{/each}}</ul><a href="javascript:x">x</a><img src="https://t.example/p.png"><iframe src="x"></iframe>`, rows, []StatusRule{{When: "open > 5", Status: "warning"}})
	for _, want := range []string{"<h2>&lt;Ann&gt;</h2>", `<li class="">&lt;Ann&gt;: 3</li>`, `<li class="warning">Bo: 9</li>`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	for _, bad := range []string{"javascript:", "t.example", "iframe"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q kept: %s", bad, got)
		}
	}
	c := MakeCard(rows[1], []string{"name", "open"}, "Team {{row.name}}", nil, []StatusRule{{When: "open > 5", Status: "serious"}})
	if c.Title != "Team Bo" || c.Status != "serious" || len(c.Fields) != 2 || c.Fields[1][1] != "9" {
		t.Errorf("card: %+v", c)
	}
}

func TestPictureTileView(t *testing.T) {
	tile := Tile{ID: "p", Type: "picture", Asset: "plan.svg", Data: &Binding{Flow: "f", Dataset: "rooms"},
		Layers: []Layer{{Kind: "fill", Shape: "{{row.room}}", Rules: []StatusRule{{When: "down", Status: "critical"}}}}}
	rec := &Record{Format: "rows", Columns: []string{"room", "down"}, Rows: []map[string]any{{"room": "a", "down": true}, {"room": "zz", "down": false}}}
	v := Resolve(tile, Inputs{Rec: rec, Hist: []Record{*rec}, Flow: FlowInfo{ID: "f", Exists: true},
		Picture: func(string) (string, string, error) { return `<svg><rect id="a"/></svg>`, "", nil }})
	if v.Picture == nil || len(v.Picture.Shapes) != 1 || !strings.Contains(v.Note, "1 row has no shape in the picture: zz") {
		t.Fatalf("view: %+v", v)
	}
	// a picture with no dataset: shown as it is
	tile.Data = nil
	if v := Resolve(tile, Inputs{Picture: func(string) (string, string, error) { return `<svg/>`, "", nil }}); v.State != "ok" || v.Picture == nil {
		t.Fatalf("no data: %+v", v)
	}
	snap, err := Snapshot(&Dashboard{ID: "d", Name: "D"}, []PageView{{Title: "P", Tiles: []TileView{v}}}, timeNow())
	if err != nil || !strings.Contains(snap, `class="pic"`) {
		t.Fatalf("snapshot: %v", err)
	}
}

func timeNow() time.Time { return time.Now() }
