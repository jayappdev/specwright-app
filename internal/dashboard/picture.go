package dashboard

// Picture tiles: a picture (an SVG or a photo) with layers of data over it,
// and the HTML and Card tiles. A layer is resolved here, row by row, into
// what the window draws: styles for an SVG's own shapes (fill, outline,
// level, rotate, text, show / hide, motion), and marks placed in % of the
// picture (pins, labels, cards, bubbles, heat, HTML boxes).

import (
	"fmt"
	"html"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Layer is one layer of a picture tile.
type Layer struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // LayerKinds
	// Name: what the designer's list calls it
	Name string `json:"name,omitempty"`
	// Where it goes: on an SVG shape (Shape, a template naming its id:
	// "{{row.room}}" or "server-room"), or at X, Y in % of the picture
	// (numbers, or templates of the row's columns: "{{row.x}}"). One per
	// row when they use the row; once (the first row) when they do not.
	Shape string `json:"shape,omitempty"`
	X     string `json:"x,omitempty"`
	Y     string `json:"y,omitempty"`
	// Text: what it shows (a template: "{{row.temp}} °C", "{{status.icon}}")
	Text string `json:"text,omitempty"`
	// HTML: an html layer's markup (a template; values are escaped)
	HTML string `json:"html,omitempty"`
	// When: show only when this holds for the row
	When string `json:"when,omitempty"`
	// Rules: the row's status, the first that holds (fill, outline, pin,
	// label, card); none: no status
	Rules []StatusRule `json:"rules,omitempty"`
	// Value: a number column for level, rotate, bubble, heat, an outline's
	// thickness, or a fill's amount ramp (with no rules); Min and Max are
	// its range (default: the rows' own)
	Value string   `json:"value,omitempty"`
	Min   *float64 `json:"min,omitempty"`
	Max   *float64 `json:"max,omitempty"`
	// From, To: a rotate layer's angles at Min and Max (degrees)
	From float64 `json:"from,omitempty"`
	To   float64 `json:"to,omitempty"`
	// Click: what clicking it does (stage 5; drill.go)
	Click *Click `json:"click,omitempty"`
}

// StatusRule gives a status when its condition holds ("" holds always).
type StatusRule struct {
	When   string `json:"when,omitempty"`
	Status string `json:"status"` // Statuses
}

// Layer kinds, and the statuses with the icon and word each shows (never
// colour alone).
var (
	LayerKinds = []string{"fill", "outline", "level", "rotate", "text", "show", "motion", "pin", "label", "card", "bubble", "heat", "html"}
	shapeKinds = []string{"fill", "outline", "level", "rotate", "text", "show", "motion"}
	Statuses   = []string{"good", "info", "warning", "serious", "critical"}
	statusIcon = map[string]string{"good": "✓", "info": "ⓘ", "warning": "▲", "serious": "◆", "critical": "✕"}
	statusWord = map[string]string{"good": "Good", "info": "Note", "warning": "Warning", "serious": "Serious", "critical": "Critical"}
)

// ShapeStyle is how an SVG shape looks for its row.
type ShapeStyle struct {
	ID     string   `json:"id"`
	Status string   `json:"status,omitempty"`
	Amount *float64 `json:"amount,omitempty"` // a fill's ramp or a level, 0–1
	Stroke *float64 `json:"stroke,omitempty"` // an outline's thickness (px)
	Rotate *float64 `json:"rotate,omitempty"` // degrees
	Level  *float64 `json:"level,omitempty"`  // filled from the bottom, 0–1
	Text   *string  `json:"text,omitempty"`   // a <text>'s words
	Hidden bool     `json:"hidden,omitempty"`
	Motion *bool    `json:"motion,omitempty"` // a moving dash (on) or still (off)
	Title  string   `json:"title,omitempty"`  // its tooltip: the row in words
	Layer  string   `json:"layer"`
	Row    int      `json:"row"`
}

// Mark is something placed over the picture.
type Mark struct {
	Kind   string            `json:"kind"`
	X      float64           `json:"x"` // % of the picture
	Y      float64           `json:"y"`
	Text   string            `json:"text,omitempty"`
	HTML   string            `json:"html,omitempty"`
	Status string            `json:"status,omitempty"`
	Size   float64           `json:"size,omitempty"` // bubble, heat: 0–1
	Fields map[string]string `json:"fields,omitempty"`
	Title  string            `json:"title,omitempty"`
	Layer  string            `json:"layer"`
	Row    int               `json:"row"`
}

// PictureView is a picture tile as the window draws it.
type PictureView struct {
	Asset string `json:"asset"`
	// SVG: the cleaned SVG, put into the page so its shapes can be
	// styled; Image: a photo as a data: URL
	SVG     string       `json:"svg,omitempty"`
	Image   string       `json:"image,omitempty"`
	Shapes  []ShapeStyle `json:"shapes"`
	Marks   []Mark       `json:"marks"`
	Missing []string     `json:"missing,omitempty"` // rows whose shape is not in the SVG
	// Rows: the rows as text, for layers whose click uses them (by Row)
	Rows []map[string]string `json:"rows,omitempty"`
	// Statuses: how many rows have each status, for the legend
	Statuses map[string]int `json:"statuses,omitempty"`
	Problem  string         `json:"problem,omitempty"`
}

// CardView is one record as a card.
type CardView struct {
	Title  string      `json:"title"`
	Fields [][2]string `json:"fields"`
	Status string      `json:"status,omitempty"`
	// Row: the row as text, for the tile's click
	Row map[string]string `json:"row,omitempty"`
}

var tplRE = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// FillRow fills a template from one row: {{row.col}} or {{col}},
// {{status.icon}}, {{status.word}}, {{status}}. Escape escapes each value
// for HTML.
func FillRow(tpl string, row map[string]any, status string, escape bool) string {
	return tplRE.ReplaceAllStringFunc(tpl, func(m string) string {
		name := strings.TrimSpace(tplRE.FindStringSubmatch(m)[1])
		var s string
		switch name {
		case "status", "status.name":
			s = status
		case "status.icon":
			s = statusIcon[status]
		case "status.word":
			s = statusWord[status]
		default:
			col := strings.TrimPrefix(name, "row.")
			v, ok := row[col]
			if !ok {
				if e, err := ParseExpr(name); err == nil && strings.ContainsAny(name, "+-*/") {
					s = Format(e.Value(row))
					break
				}
				return ""
			}
			s = Format(v)
		}
		if escape {
			return html.EscapeString(s)
		}
		return s
	})
}

// usesRow says whether a template reads the row (so the layer is one per row).
func usesRow(tpls ...string) bool {
	for _, t := range tpls {
		if tplRE.MatchString(t) {
			return true
		}
	}
	return false
}

// statusOf is the first rule's status that holds for row ("" for none).
func statusOf(rules []StatusRule, row map[string]any) string {
	for _, r := range rules {
		e, err := ParseExpr(r.When)
		if err == nil && e.Holds(row) {
			return r.Status
		}
	}
	return ""
}

// rowRange is a number column's lowest and highest value over rows.
func rowRange(rows []map[string]any, col string) (lo, hi float64, ok bool) {
	for _, r := range rows {
		if f, isNum := Num(r[col]); isNum {
			if !ok || f < lo {
				lo = f
			}
			if !ok || f > hi {
				hi = f
			}
			ok = true
		}
	}
	return
}

// rowTitle is a row in words, for a tooltip: its first few columns.
func rowTitle(row map[string]any, cols []string, status string) string {
	var parts []string
	for _, c := range cols {
		if len(parts) >= 5 {
			break
		}
		if v, ok := row[c]; ok && v != nil && v != "" {
			parts = append(parts, c+": "+Format(v))
		}
	}
	s := strings.Join(parts, " · ")
	if status != "" {
		s = statusIcon[status] + " " + statusWord[status] + " · " + s
	}
	return s
}

// tableOf is a record as rows (a value dataset is one row with "value").
func tableOf(r *Record) ([]map[string]any, []string) {
	switch r.Format {
	case "rows":
		return r.Rows, r.Columns
	case "value":
		return []map[string]any{{"value": r.Value}}, []string{"value"}
	}
	return []map[string]any{{"text": r.Text}}, []string{"text"}
}

// ResolvePicture draws a picture tile's layers over rows. svg is the
// cleaned SVG ("" for a photo) and image a photo's data: URL.
func ResolvePicture(t Tile, rows []map[string]any, cols []string, svg, image string) PictureView {
	pv := PictureView{Asset: t.Asset, SVG: svg, Image: image, Shapes: []ShapeStyle{}, Marks: []Mark{}, Statuses: map[string]int{}}
	ids := map[string]bool{}
	if svg != "" {
		for _, id := range SVGIDs(svg) {
			ids[id] = true
		}
	}
	for _, l := range t.Layers {
		when, err := ParseExpr(l.When)
		if err != nil {
			pv.Problem = fmt.Sprintf("The layer %q: %v", textOr(l.Name, l.Kind), err)
			continue
		}
		perRow := usesRow(l.Shape, l.X, l.Y, l.Text, l.HTML) || l.Value != "" || len(l.Rules) > 0
		use := rows
		if !perRow && len(rows) > 0 {
			use = rows[:1]
		}
		if len(rows) == 0 && !perRow {
			use = []map[string]any{{}} // a fixed layer shows even without data
		}
		lo, hi, haveRange := 0.0, 0.0, false
		if l.Value != "" {
			lo, hi, haveRange = rowRange(rows, l.Value)
			if l.Min != nil {
				lo = *l.Min
			}
			if l.Max != nil {
				hi = *l.Max
			}
		}
		frac := func(row map[string]any) *float64 {
			if l.Value == "" || !haveRange && l.Min == nil {
				return nil
			}
			f, ok := Num(row[l.Value])
			if !ok {
				return nil
			}
			x := 1.0
			if hi > lo {
				x = math.Max(0, math.Min(1, (f-lo)/(hi-lo)))
			}
			return &x
		}
		for i, row := range use {
			idx := i
			if !perRow {
				idx = 0
			}
			st := statusOf(l.Rules, row)
			shown := when.Holds(row)
			if slices.Contains(shapeKinds, l.Kind) {
				id := strings.TrimSpace(FillRow(l.Shape, row, st, false))
				if id == "" {
					continue
				}
				if svg == "" {
					pv.Problem = "Layers on shapes need an SVG picture."
					continue
				}
				if !ids[id] {
					if !slices.Contains(pv.Missing, id) {
						pv.Missing = append(pv.Missing, id)
					}
					continue
				}
				s := ShapeStyle{ID: id, Layer: l.ID, Row: idx, Title: rowTitle(row, cols, st)}
				switch l.Kind {
				case "show":
					s.Hidden = !shown
				case "motion":
					on := shown && (l.Value == "" || truth(row[l.Value]))
					s.Motion = &on
					if l.Text != "" {
						s.Title = FillRow(l.Text, row, st, false) + " · " + s.Title
					}
				default:
					if !shown {
						continue
					}
					switch l.Kind {
					case "fill":
						s.Status = st
						if st == "" {
							s.Amount = frac(row)
						}
					case "outline":
						s.Status = st
						if f := frac(row); f != nil {
							w := 1 + *f*5
							s.Stroke = &w
						}
					case "level":
						s.Level = frac(row)
						s.Status = st
					case "rotate":
						if f := frac(row); f != nil {
							a := l.From + (l.To-l.From)**f
							s.Rotate = &a
						}
					case "text":
						txt := FillRow(l.Text, row, st, false)
						s.Text = &txt
					}
				}
				if s.Status != "" {
					pv.Statuses[s.Status]++
				}
				pv.Shapes = append(pv.Shapes, s)
				continue
			}
			if !shown {
				continue
			}
			x, okx := placeNum(FillRow(l.X, row, st, false))
			y, oky := placeNum(FillRow(l.Y, row, st, false))
			if !okx || !oky {
				continue // the row does not say where
			}
			m := Mark{Kind: l.Kind, X: x, Y: y, Status: st, Layer: l.ID, Row: idx, Title: rowTitle(row, cols, st)}
			switch l.Kind {
			case "pin", "label":
				m.Text = FillRow(l.Text, row, st, false)
			case "card":
				m.Text = FillRow(textOr(l.Text, "{{row."+firstOr(cols, "value")+"}}"), row, st, false)
				m.Fields = map[string]string{}
				for _, c := range cols {
					if len(m.Fields) < 6 {
						m.Fields[c] = Format(row[c])
					}
				}
			case "bubble", "heat":
				if f := frac(row); f != nil {
					m.Size = *f
				} else {
					m.Size = 0.5
				}
				m.Text = FillRow(l.Text, row, st, false)
			case "html":
				m.HTML = CleanHTML(FillRow(l.HTML, row, st, true))
			}
			if st != "" {
				pv.Statuses[st]++
			}
			pv.Marks = append(pv.Marks, m)
		}
	}
	if slices.ContainsFunc(t.Layers, func(l Layer) bool { return l.Click != nil }) {
		pv.Rows = TextRows(rows, cols, maxClickRows)
	}
	return pv
}

// maxClickRows is the most rows a view sends for clicks.
const maxClickRows = 500

// TextRows is rows as text by column (the first n), for clicks.
func TextRows(rows []map[string]any, cols []string, n int) []map[string]string {
	out := make([]map[string]string, 0, min(len(rows), n))
	for _, r := range rows[:min(len(rows), n)] {
		m := make(map[string]string, len(cols))
		for _, c := range cols {
			m[c] = Format(r[c])
		}
		out = append(out, m)
	}
	return out
}

func firstOr(xs []string, d string) string {
	if len(xs) > 0 {
		return xs[0]
	}
	return d
}

// placeNum reads a position in % ("40", "40%", "0.4" stays 0.4%).
func placeNum(s string) (float64, bool) {
	s = strings.TrimSuffix(strings.TrimSpace(s), "%")
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) {
		return 0, false
	}
	return math.Max(0, math.Min(100, f)), true
}

var (
	htmlPairRE = regexp.MustCompile(`(?is)<(script|style|iframe|object|template|svg|math|noscript|textarea|title|xmp)\b[^>]*>.*?</(script|style|iframe|object|template|svg|math|noscript|textarea|title|xmp)\s*>`)
	htmlDropRE = regexp.MustCompile(`(?is)</?(script|style|iframe|object|embed|link|meta|base|form|frame|frameset|template|svg|math|noscript|textarea|title|xmp|input|button|select)\b[^>]*>`)
	htmlOnRE   = regexp.MustCompile(`(?i)[\s/]+on[a-z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	htmlURLRE  = regexp.MustCompile(`(?i)[\s/]+(href|src|action|formaction|xlink:href|srcset|background|poster)\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	htmlStyleU = regexp.MustCompile(`(?i)url\s*\(|expression\s*\(|@import`)
)

// CleanHTML keeps the markup of an HTML tile or layer and nothing that
// runs or loads: no scripts, styles, frames or forms, no event handlers,
// no links or sources other than a data: picture or a link to a page on
// the web opened by the person, and no url() in style attributes.
func CleanHTML(s string) string {
	for i := 0; i < 3; i++ { // a removal can join two halves into a tag again
		s = htmlPairRE.ReplaceAllString(s, "")
		s = htmlDropRE.ReplaceAllString(s, "")
	}
	s = htmlOnRE.ReplaceAllString(s, "")
	s = htmlURLRE.ReplaceAllStringFunc(s, func(m string) string {
		sm := htmlURLRE.FindStringSubmatch(m)
		v := strings.Trim(sm[2], `"'`)
		low := strings.ToLower(strings.TrimSpace(v))
		switch strings.ToLower(sm[1]) {
		case "href":
			if strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "#") {
				return ` href="` + html.EscapeString(v) + `" target="_blank" rel="noopener noreferrer"`
			}
		case "src":
			if strings.HasPrefix(low, "data:image/png") || strings.HasPrefix(low, "data:image/jpeg") || strings.HasPrefix(low, "data:image/gif") || strings.HasPrefix(low, "data:image/webp") {
				return m
			}
		}
		return ""
	})
	s = htmlStyleU.ReplaceAllString(s, "")
	s = fixedPosRE.ReplaceAllString(s, "") // nothing laid over the app's window
	return s
}

var eachRE = regexp.MustCompile(`(?s)\{\{\s*#each\s*\}\}(.*?)\{\{\s*/each\s*\}\}`)

// MaxEach is how many rows an HTML tile's {{#each}} repeats.
const MaxEach = 200

// FillHTML fills an HTML tile's template: {{#each}}…{{/each}} repeats for
// every row, and the rest reads the first row. Every value is escaped and
// the markup cleaned.
func FillHTML(tpl string, rows []map[string]any, rules []StatusRule) string {
	tpl = eachRE.ReplaceAllStringFunc(tpl, func(m string) string {
		body := eachRE.FindStringSubmatch(m)[1]
		var b strings.Builder
		for i, row := range rows {
			if i >= MaxEach {
				break
			}
			b.WriteString(FillRow(body, row, statusOf(rules, row), true))
		}
		return b.String()
	})
	first := map[string]any{}
	if len(rows) > 0 {
		first = rows[0]
	}
	return CleanHTML(FillRow(tpl, first, statusOf(rules, first), true))
}

// MakeCard is a row as a card: its title (a template), the fields (all
// columns when none are named) and its status.
func MakeCard(row map[string]any, cols []string, title string, fields []string, rules []StatusRule) CardView {
	st := statusOf(rules, row)
	c := CardView{Status: st, Fields: [][2]string{}}
	if title == "" && len(cols) > 0 {
		title = "{{row." + cols[0] + "}}"
	}
	c.Title = FillRow(title, row, st, false)
	if len(fields) == 0 {
		fields = cols
	}
	for _, f := range fields {
		if v, ok := row[f]; ok {
			c.Fields = append(c.Fields, [2]string{f, Format(v)})
		}
	}
	return c
}
