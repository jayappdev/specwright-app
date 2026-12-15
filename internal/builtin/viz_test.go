package builtin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func chartOf(t *testing.T, raw string) (ChartSpec, string) {
	t.Helper()
	var a map[string]any
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		t.Fatal(err)
	}
	s, err := parseChart(args(a))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ChartPNG(s); err != nil {
		t.Fatal(err)
	}
	return s, ChartSVG(s, "")
}

func TestKPIGaugeBulletSparklines(t *testing.T) {
	// kpi: the value, and the change against the second series (green up, red down)
	s, svg := chartOf(t, `{"type":"tiles","unit":"$","rows":[{"m":"Revenue","now":182400,"prev":161000},{"m":"Refunds","now":3100,"prev":4200}],"x":"m","y":["now","prev"]}`)
	if s.Type != "kpi" || !strings.Contains(svg, ">$182k<") || !strings.Contains(svg, "+13.3% vs prev") || !strings.Contains(svg, "-26.2% vs prev") {
		t.Fatal(svg)
	}
	if !strings.Contains(svg, colGood) || !strings.Contains(svg, colBad) || s.Height >= 480 {
		t.Fatalf("colours and a fitted height: %d", s.Height)
	}
	// lower is better: a fall is good
	_, svg = chartOf(t, `{"type":"kpi","lower_is_better":true,"labels":["Refunds"],"series":[{"name":"now","values":[3100]},{"name":"prev","values":[4200]}]}`)
	if !strings.Contains(svg, `fill="`+colGood+`" font-weight="600">-26.2%`) {
		t.Fatal(svg)
	}
	// gauge: bands colour the value; percent scale ends at 100
	s, svg = chartOf(t, `{"type":"gauge","unit":"%","bands":"90, 98","labels":["A","B"],"series":[{"name":"v","values":[99.2,85]},{"name":"target","values":[99,95]}]}`)
	if lo, hi := s.span(); lo != 0 || hi != 100 || len(s.Bands) != 2 || !strings.Contains(svg, ">99.2%<") || !strings.Contains(svg, colBad) {
		t.Fatalf("%v %v %v", lo, hi, s.Bands)
	}
	// bullet: rows, a target mark, lower_is_better zones
	_, svg = chartOf(t, `{"type":"bullet","unit":" ms","bands":[200,400],"lower_is_better":true,"rows":[{"e":"search","p95":180,"budget":250}],"x":"e","y":["p95","budget"]}`)
	if !strings.Contains(svg, ">180 ms<") || !strings.Contains(svg, ">budget<") || !strings.Contains(svg, lightGood) {
		t.Fatal(svg)
	}
	// sparklines from long rows: a line per value of y
	s, svg = chartOf(t, `{"type":"sparklines","rows":[{"d":"1","svc":"api","ms":120},{"d":"2","svc":"api","ms":60},{"d":"1","svc":"db","ms":40},{"d":"2","svc":"db","ms":80}],"x":"d","y":"svc","value":"ms","lower_is_better":true}`)
	if len(s.Series) != 2 || s.XLabel != "" || !strings.Contains(svg, ">-50.0%<") || !strings.Contains(svg, ">+100.0%<") {
		t.Fatal(svg)
	}
	// limits
	var a map[string]any
	_ = json.Unmarshal([]byte(`{"type":"gauge","values":[1,2,3,4,5,6,7,8,9]}`), &a)
	if _, err := parseChart(args(a)); err == nil || !strings.Contains(err.Error(), "at most 8 gauges") {
		t.Fatal(err)
	}
	// the round trip a PNG export uses
	if back, err := ChartFromSVG(svg); err != nil || back.Type != "sparklines" || !back.LowerBetter {
		t.Fatalf("%+v %v", back, err)
	}
}

func TestTableTool(t *testing.T) {
	rows := `[{"region":"EU","revenue":182400.5,"orders":1204,"margin":0.31,"p95":180,"trend":[1,3,2]},{"region":"US","revenue":161000,"orders":1290,"margin":0.18,"p95":420,"trend":[3,2,1]},{"region":"APAC","revenue":-5,"orders":388,"margin":0.24,"p95":260,"trend":[]}]`
	cols := `["region",{"field":"revenue","format":"currency","decimals":0},{"field":"orders","format":"bar","total":"avg"},{"field":"margin","format":"percent","bands":[0.2,0.3]},{"field":"p95","format":"duration_ms","rules":[{"op":">","value":300,"color":"bad","row":true}]},{"field":"trend","format":"sparkline"}]`
	page, err := PreviewTable(map[string]any{"rows": rows, "columns": cols, "sort": "-revenue", "totals": "true", "title": "Regions"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{TableMarker, "<caption>Regions", ">$182,400<", ">-$5<", ">31.0%<", ">420ms<", `<tr style="background:#ffebe9">`, "<svg class=\"spark\"", ">$343,396<", ">960.67<", "Total"} {
		if !strings.Contains(page, want) {
			t.Fatalf("missing %s in\n%s", want, page)
		}
	}
	if strings.Index(page, ">EU<") > strings.Index(page, ">US<") || strings.Index(page, ">US<") > strings.Index(page, ">APAC<") {
		t.Fatal("sorted by revenue, largest first")
	}
	// formats guessed; markdown
	md, err := PreviewTable(map[string]any{"rows": `{"rows":[{"name":"a","size":2048,"when":"2026-11-02T10:00:00Z"}]}`, "formats": `{"size":"bytes"}`, "format": "markdown"})
	if err != nil || !strings.Contains(md, "| a | 2026-11-02 | 2.0 KB |") || !strings.Contains(md, "---:") {
		t.Fatalf("%q %v", md, err)
	}
	for _, bad := range []map[string]any{{"rows": "[]"}, {"rows": "[1,2]"}, {"rows": "nope"}, {"rows": `[{"a":1}]`, "columns": `[{"field":"a","format":"weird"}]`}} {
		if _, err := PreviewTable(bad); err == nil {
			t.Fatalf("%v should be refused", bad)
		}
	}
	// the tool saves the page
	b := New(Config{})
	b.SetRoot(t.TempDir())
	out, err := tableTool(context.Background(), b, args{"rows": rows, "path": "out/r"})
	if err != nil || !strings.Contains(out, TableMarker) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(b.root, "out", "r.html")); err != nil {
		t.Fatal(err)
	}
}

func TestDashboardTool(t *testing.T) {
	kpi, _ := parseChart(args{"type": "kpi", "title": "Now", "labels": []any{"A"}, "values": []any{1.0}})
	table, _ := PreviewTable(map[string]any{"rows": `[{"a":1}]`, "title": "T"})
	page, err := PreviewDashboard(map[string]any{
		"title": "Weekly", "intro": "**hi**", "columns": "3", "wide": "[4]",
		"panel_1": ChartSVG(kpi, ""), "panel_2": table, "panel_3": `[{"x":1,"y":2}]`,
		"panel_4": "<html><body><b>bold</b><script>alert(1)</script><i onclick=\"x()\">i</i></body></html>",
		"panel_6": "# Notes\n- one", "titles": "|||Raw|ignored|Notes",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{DashboardMarker, "<h1>Weekly</h1>", "<strong>hi</strong>", "--cols:3", `class="panel chart"`, `class="panel table"`, `class="panel rows"`, `class="panel html wide"`, "<h2>Raw</h2>", "<h2>Notes</h2>", "<b>bold</b>", `data-specwright-panel="chart"`} {
		if !strings.Contains(page, want) {
			t.Fatalf("missing %s", want)
		}
	}
	for _, bad := range []string{ChartMarker, "alert(1)", `onclick="x()"`} {
		if strings.Contains(page, bad) {
			t.Fatalf("%s: no chart of its own, no scripts from panels", bad)
		}
	}
	if _, err := PreviewDashboard(map[string]any{"title": "x"}); err == nil {
		t.Fatal("a dashboard needs a panel")
	}
}

func TestPresentationTool(t *testing.T) {
	kpi, _ := parseChart(args{"type": "kpi", "title": "Now", "labels": []any{"A"}, "values": []any{1.0}})
	page, err := PreviewPresentation(map[string]any{
		"title": "Q3 review", "subtitle": "People Ops",
		"slides": []any{
			map[string]any{"eyebrow": "In numbers", "title": "Faster", "stats": []any{map[string]any{"value": "41%", "label": "faster ramp"}, "6→1"}, "source": "Survey <n=212>"},
			map[string]any{"title": "What changed", "text": "**One** path", "bullets": []any{"A buddy", "<script>alert(1)</script>"}, "notes": "Start here"},
			map[string]any{"title": "Options", "cards": `[{"title":"A","text":"cheap"},{"title":"B"},{"title":"C"},{"title":"D"},{"title":"E"}]`},
			map[string]any{"quote": "One company.", "by": "A joiner"},
			map[string]any{"title": "Revenue", "panel": ChartSVG(kpi, "")},
			map[string]any{"title": "Next: sales in Q4"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		DeckMarker, `data-style="studio"`, "--accent:#2b7a78", "<title>Q3 review</title>",
		`<section class="slide l-cover tone-ink" id="slide-1" data-n="1"><h1>Q3 review</h1><p class="sub">People Ops</p>`,
		`class="slide l-stats tone-paper has-source"`, `<div class="grid n2" style="--n:2">`, `<p class="num">41%</p><p class="cap">faster ramp</p>`, `<p class="source">Survey &lt;n=212&gt;</p>`,
		`class="slide l-content tone-paper"`, "<strong>One</strong> path", "<li>A buddy</li>", `Speaker notes, slide 3</summary><p>Start here</p>`,
		`<div class="grid n3" style="--n:3">`, `<h3>A</h3><p>cheap</p>`,
		`class="slide l-quote tone-paper"`, "<blockquote>One company.</blockquote><p class=\"by\">A joiner</p>",
		`class="slide l-panel tone-paper"`, `data-specwright-panel="chart"`,
		`class="slide l-statement tone-accent" id="slide-7"`, "padding:calc(128*var(--u))", "@page{size:13.333in 7.5in",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("missing %s", want)
		}
	}
	for _, bad := range []string{"<script>alert(1)", ChartMarker, "fonts.googleapis.com", "128q"} {
		if strings.Contains(page, bad) {
			t.Fatalf("%s should not be in the page", bad)
		}
	}

	// Markdown, another style, 4:3, the style's web fonts
	page, err = PreviewPresentation(map[string]any{"style": "Midnight", "size": "4:3", "web_fonts": true,
		"markdown": "# Q3 review\nPeople Ops\n---\n## What changed\n- One path\n- A buddy\n\nSource: survey\nNotes: start with the survey\n---\n> It feels like one company.\n— a new joiner\n---\nShip it in Q4\n---\n# Part two"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`data-style="midnight"`, `<main class="deck r43">`, "fonts.googleapis.com", "@page{size:10in 7.5in",
		`l-cover tone-ink" id="slide-1" data-n="1"><h1>Q3 review</h1><p class="sub">People Ops</p>`,
		`l-content tone-paper has-source" id="slide-2"`, "<li>One path</li>", `<p class="source">survey</p>`, "<p>start with the survey</p>",
		`<blockquote>It feels like one company.</blockquote><p class="by">a new joiner</p>`,
		`l-statement tone-accent" id="slide-4" data-n="4"><h2>Ship it in Q4</h2>`, `l-section tone-ink" id="slide-5"`,
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("missing %s", want)
		}
	}
	if strings.Count(page, `<section class="slide`) != 5 {
		t.Fatal("five slides")
	}

	for _, bad := range []map[string]any{
		{"title": "x"}, {"slides": `[{"title":"a"}]`, "style": "neon"}, {"slides": `[{"title":"a","layout":"hero"}]`},
		{"slides": `[1]`}, {"slides": "nope"}, {"markdown": "# a", "size": "1:1"},
	} {
		if _, err := PreviewPresentation(bad); err == nil {
			t.Fatalf("%v should be refused", bad)
		}
	}
	// every style has every token the layouts use
	for _, st := range DeckStyles() {
		for _, tok := range []string{"--paper:", "--ink:", "--soft:", "--accent:", "--on-accent:", "--line:", "--card:", "--deep:", "--on-deep:", "--on-deep-soft:", "--accent-on-deep:", "--stage:", "--on-stage:", "--font-display:", "--font-body:"} {
			if !strings.Contains(st.Tokens, tok) {
				t.Fatalf("style %s has no %s", st.Name, tok)
			}
		}
	}
	// the tool saves the page
	b := New(Config{})
	b.SetRoot(t.TempDir())
	out, err := b.Call(context.Background(), "presentation", map[string]any{"markdown": "# Hello", "path": "out/deck"})
	if err != nil || !strings.Contains(out, DeckMarker) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(b.root, "out", "deck.html")); err != nil {
		t.Fatal(err)
	}
}
