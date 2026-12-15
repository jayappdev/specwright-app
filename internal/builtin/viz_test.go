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
	for _, st := range DeckStyles("") {
		for _, k := range deckColorKeys {
			if !deckHexRE.MatchString(st.Colors[k]) {
				t.Fatalf("style %s has no colour %s", st.Name, k)
			}
		}
		// text holds 4.5:1 on its background, in every tone
		for _, tone := range []string{"paper", "ink", "accent"} {
			bg, fg, muted, hi := st.toneColors(tone)
			for what, c := range map[string]string{"text": fg, "quiet text": muted, "highlight": hi} {
				if r := contrast(bg, c); r < 4.5 {
					t.Fatalf("style %s, tone %s: %s %s on %s is %.1f:1", st.Name, tone, what, c, bg, r)
				}
			}
		}
		if st.Display == "" || st.Body == "" || !strings.Contains(st.Tokens(), "--font-body:"+st.Body) {
			t.Fatalf("style %s has no typefaces", st.Name)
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

// a 1×1 PNG
const dotPNG = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xff\xff?\x00\x05\xfe\x02\xfe\xa75\x81\x84\x00\x00\x00\x00IEND\xaeB`\x82"

func TestPresentationContent(t *testing.T) {
	b := New(Config{})
	b.SetRoot(t.TempDir())
	write(t, b.root, "img/team.png", dotPNG)
	write(t, b.root, "notes.txt", "x")
	bar, _ := parseChart(args{"type": "bar", "title": "Revenue", "labels": []any{"EU", "US"}, "values": []any{1.0, 2.0}})
	deck := map[string]any{"path": "out/d", "slides": []any{
		map[string]any{"title": "The **new** path", "subtitle": "See [the plan](https://example.com/plan)", "image": "img/team.png", "image_at": "full"},
		map[string]any{"title": "1. Why", "bullets": []any{"`one` path", "a <b>buddy</b>"}, "image": "img/team.png", "image_alt": "The team", "image_at": "left"},
		map[string]any{"title": "Revenue", "text": "Up *again*.", "panel": ChartSVG(bar, "")},
		map[string]any{"title": "Compare", "columns": []any{
			map[string]any{"title": "Before", "bullets": []any{"Six paths"}},
			map[string]any{"title": "After", "stats": []any{map[string]any{"value": "1", "label": "path"}}},
		}},
		map[string]any{"title": "The office", "image": "https://example.com/office.jpg", "tone": "ink", "panel": ChartSVG(bar, "")},
	}}
	page, err := b.Call(context.Background(), "presentation", deck)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		// inline marks in titles, bullets and the line under a title; the rest as written
		`<h1>The <strong>new</strong> path</h1>`, `<a href="https://example.com/plan">the plan</a>`, "<h2>1. Why</h2>", "<li><code>one</code> path</li>", "<li>a &lt;b&gt;buddy&lt;/b&gt;</li>",
		// a picture behind the slide, on the dark tone
		`class="slide l-cover tone-ink has-bg"`, `<img class="bg" src="data:image/png;base64,`, `<div class="scrim"></div>`,
		// words beside a picture (left) and beside a chart
		`<div class="cols" style="--n:2"><div class="col"><div class="figure"><img src="data:image/png;base64,`, `alt="The team" class="cover">`,
		`<div class="col"><div class="body"><p>Up <em>again</em>.</p>`, `<div class="col"><div class="panel k-chart"><svg`,
		// columns, each with its heading; tiles in a column are the narrow size
		`<div class="col"><h3>Before</h3>`, `<div class="col"><h3>After</h3><div class="grid n1 narrow" style="--n:1">`,
		`<img src="https://example.com/office.jpg" alt="office">`,
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("missing %s", want)
		}
	}
	// the chart is in the deck's colours: no white sheet, the style's first series colour, the slide's text colour
	chart := page[strings.Index(page, `<div class="panel k-chart">`):]
	chart = chart[:strings.Index(chart, "</svg>")]
	if strings.Contains(chart, `fill="#ffffff"/>`) || strings.Contains(chart, chartPalette[0]) || !strings.Contains(chart, `fill="#2b7a78"`) || !strings.Contains(chart, `fill="#0f2a3d"`) {
		t.Fatalf("the chart keeps its own colours: %s", chart)
	}
	// on the dark tone: the dark-tone series colour and light text
	dark := page[strings.LastIndex(page, `<div class="panel k-chart">`):]
	if !strings.Contains(dark, `fill="#7fd1c7"`) || !strings.Contains(dark, `fill="#fbfbf8"`) || strings.Contains(dark[:strings.Index(dark, "</svg>")], `"#1f2328"`) {
		t.Fatal("the chart on a dark slide is not in its colours")
	}

	// a preview reads no file: the picture is named
	page, err = PreviewPresentation(map[string]any{"markdown": "## Team\n![The team](img/team.png)\n- one"})
	if err != nil || !strings.Contains(page, `<div class="figure ph"><p>team.png<br>`) || strings.Contains(page, "data:image") {
		t.Fatal(err, "a preview names the picture")
	}
	// Markdown: columns
	page, _ = PreviewPresentation(map[string]any{"markdown": "## Compare\nBefore\n|||\nAfter **now**"})
	if !strings.Contains(page, `<div class="cols" style="--n:2"><div class="col"><div class="body"><p>Before</p>`) || !strings.Contains(page, "<p>After <strong>now</strong></p>") {
		t.Fatal("Markdown columns")
	}
	for _, bad := range []map[string]any{
		{"slides": []any{map[string]any{"title": "x", "image": "notes.txt"}}},
		{"slides": []any{map[string]any{"title": "x", "image": "img/none.png"}}},
		{"slides": []any{map[string]any{"title": "x", "image": "../outside.png"}}},
		{"slides": []any{map[string]any{"title": "x", "image": "http://example.com/a.png"}}},
		{"slides": []any{map[string]any{"title": "x", "image": "img/team.png", "image_at": "top"}}},
		{"slides": []any{map[string]any{"title": "x", "columns": []any{"a", "b", "c", "d"}}}},
		{"markdown": "# a", "accent": "teal"},
	} {
		if _, err := b.Call(context.Background(), "presentation", bad); err == nil {
			t.Fatalf("%v should be refused", bad)
		}
	}
}

func TestPresentationTooFull(t *testing.T) {
	long := strings.Repeat("A sentence that goes on for a while about the plan. ", 3)
	var bullets []any
	for range 12 {
		bullets = append(bullets, long)
	}
	d, err := parseDeck(args{"slides": []any{
		map[string]any{"title": "Fine", "bullets": []any{"One", "Two", "Three", "Four", "Five"}},
		map[string]any{"title": "Too much", "bullets": bullets},
		map[string]any{"title": "Numbers", "stats": []any{map[string]any{"value": "$1,234,567,890.00"}, map[string]any{"value": "2"}, map[string]any{"value": "3"}, map[string]any{"value": "4"}}},
		map[string]any{"title": "Cards", "cards": []any{map[string]any{"title": "A", "text": "short"}, map[string]any{"title": "B"}, map[string]any{"title": "C"}}},
	}}, DeckEnv{})
	if err != nil {
		t.Fatal(err)
	}
	w := d.Warnings()
	if len(w) != 2 || !strings.HasPrefix(w[0], "slide 2 (“Too much”) holds about ") || !strings.Contains(w[0], "split it") ||
		!strings.Contains(w[1], "slide 3 (“Numbers”): the number “$1,234,567,890.00” is too long") {
		t.Fatalf("%q", w)
	}
	page := DeckPage(d)
	if !strings.HasPrefix(page, "<!doctype html>\n<!-- presentation: slide 2 (“Too much”) holds about ") || strings.Count(page, `<p class="warn">`) != 2 {
		t.Fatal("the page says which slides to fix")
	}
	// a deck that fits says nothing
	page, _ = PreviewPresentation(map[string]any{"markdown": "# Hello\n---\n## Plan\n- one\n- two"})
	if strings.Contains(page, "<!-- presentation") || strings.Contains(page, `<p class="warn">`) {
		t.Fatal("nothing to fix")
	}
}

func TestDeckStyles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "acme.json", `{"about": "Acme's red", "base": "plain", "colors": {"accent": "#D4002A", "paper": "#fff"}, "display": "Georgia, serif", "chart": ["#d4002a", "#333333"]}`)
	write(t, dir, "Night Shift.json", `{"name": "night", "base": "midnight", "colors": {"on_accent": "#000000", "accent": "#ffd166"}}`)
	write(t, dir, "broken.json", `{"colors": {"accent": "red"}}`)
	write(t, dir, "inject.json", `{"body": "x;} body{display:none"}`)
	write(t, dir, "studio.json", `{}`)
	write(t, dir, "readme.txt", "not a style")
	own, problems := LoadDeckStyles(dir)
	if len(own) != 2 || own[0].Name != "acme" || own[1].Name != "night" || len(problems) != 3 {
		t.Fatalf("%+v %q", own, problems)
	}
	acme := own[0]
	if !acme.Custom || acme.Colors["accent"] != "#d4002a" || acme.Colors["paper"] != "#ffffff" || acme.Colors["ink"] != "#1f2328" || acme.Display != "Georgia, serif" ||
		acme.Body != deckSystem || acme.Chart[0] != "#d4002a" || len(acme.Faces) != 0 {
		t.Fatalf("%+v", acme)
	}
	// the text on a new accent, and the accent on the dark tone, stay readable
	if contrast(acme.Colors["accent"], acme.Colors["on-accent"]) < 4.5 || contrast(acme.Colors["deep"], acme.Colors["accent-on-deep"]) < 4.5 {
		t.Fatalf("%+v", acme.Colors)
	}
	if own[1].Colors["on-accent"] != "#000000" { // given: kept
		t.Fatalf("%+v", own[1].Colors)
	}
	if all := DeckStyles(dir); len(all) != len(builtinDeckStyles)+2 || all[0].Name != "studio" {
		t.Fatal("built-in first, then your own")
	}

	// the tool reads them; an unknown style names the choices and what was not read
	b := New(Config{DeckStyles: func() string { return dir }})
	b.SetRoot(t.TempDir())
	page, err := b.Call(context.Background(), "presentation", map[string]any{"markdown": "# Hello", "style": "Acme"})
	if err != nil || !strings.Contains(page, `data-style="acme"`) || !strings.Contains(page, "--accent:#d4002a") || !strings.Contains(page, "--font-display:Georgia, serif") {
		t.Fatal(err)
	}
	_, err = b.Call(context.Background(), "presentation", map[string]any{"markdown": "# Hello", "style": "inject"})
	if err == nil || !strings.Contains(err.Error(), "studio, midnight, plain, acme, night") || !strings.Contains(err.Error(), "inject.json") {
		t.Fatal(err)
	}
	// an accent of the call's own
	page, err = PreviewPresentation(map[string]any{"markdown": "# Hello", "accent": "#fd0"})
	if err != nil || !strings.Contains(page, "--accent:#ffdd00;--on-accent:#0f2a3d") {
		t.Fatal(err, "a light accent takes dark text")
	}
	// a sample of each style, for choosing one
	for _, st := range DeckStyles(dir) {
		page, err := DeckStylePreview(DeckEnv{StylesDir: dir}, st.Name)
		if err != nil || strings.Count(page, `<section class="slide`) != 3 || strings.Contains(page, "@font-face") {
			t.Fatal(st.Name, err)
		}
	}

	// bundled typefaces: written into the page when their files are here, and only then
	css := fontFaceCSS(builtinDeckStyles[0])
	for family, f := range deckFaces {
		_, err := deckFontFS.ReadFile("deckfonts/" + f.file)
		if has := strings.Contains(css, `font-family:"`+family+`"`); has != (err == nil) {
			t.Fatalf("%s: bundled %v, in the page %v", family, err == nil, has)
		}
	}
	// the typefaces come last, after the slides, so the top of the page stays readable
	if page, _ := PreviewPresentation(map[string]any{"markdown": "# Hello"}); css != "" && strings.Index(page, "@font-face") < strings.Index(page, "</main>") {
		t.Fatal("the typefaces belong at the end of the page")
	}
	page, _ = PreviewPresentation(map[string]any{"markdown": "# Hello", "embed_fonts": false})
	if strings.Contains(page, "@font-face") || fontFaceCSS(builtinDeckStyles[2]) != "" {
		t.Fatal("no typefaces when not asked, or for a style without any")
	}
}
