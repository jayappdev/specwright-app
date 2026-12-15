package builtin

// presentation: an HTML slide deck from a list of slides (or Markdown), in
// one of the deck styles (deckstyle.go). One self-contained page, saved
// under out/presentations: every slide is visible on a scrolling page
// with no script (how Workflow Studio shows it, and how it prints, a slide per
// page); opened in a browser, Present shows one slide at a time, moved
// with the arrow keys.
//
// The slide rules are those of a 1920×1080 canvas (1440×1080 for 4:3):
// 128px margins, no text under 24px, one footer row 64px from the bottom,
// one type scale, two background tones and an accent tone. The CSS below
// is written in canvas pixels with the unit `q` ("128q"), which deckCSS
// turns into calc(128*var(--u)); --u is one canvas pixel at the size the
// slide is drawn, so a deck scales with no script.
//
// Nothing on a slide scrolls or shrinks, so the tool estimates how full
// each slide is (deckNotes) and says which to split: in a comment at the
// top of the page, for the AI that made the deck, and under the slide on
// the scrolling page, for a person.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// DeckMarker is on every presentation page.
const DeckMarker = `data-flowwright-deck="1"`

const (
	maxSlides    = 80
	maxDeckImage = 5 << 20 // a picture written into the page
)

// DeckEnv is what a deck reads from outside the call.
type DeckEnv struct {
	// StylesDir holds a person's own styles (LoadDeckStyles); "": none.
	StylesDir string
	// Image returns a project picture as a data: URI; nil (a preview):
	// the picture is named on the slide, not shown.
	Image func(path string) (string, error)
}

// the layouts a slide can name (it is worked out when left out)
var deckLayouts = []string{"cover", "section", "statement", "content", "cards", "stats", "quote", "panel", "image", "columns"}

type deckCard struct{ title, text string }

type deckStat struct{ value, label string }

// a picture: src is a data: URI or an https link; "" when only named
type deckImage struct {
	src, alt, name string
	cover          bool
}

// what a slide, or one of its columns, holds under its headings
type deckBlock struct {
	heading string // a column's own heading
	text    string // Markdown
	bullets []string
	cards   []deckCard
	stats   []deckStat
	panel   string // an earlier step's output
	image   *deckImage
}

func (k deckBlock) words() bool {
	return k.text != "" || len(k.bullets) > 0 || len(k.cards) > 0 || len(k.stats) > 0
}
func (k deckBlock) visual() bool { return k.panel != "" || k.image != nil }

// a slide, ready to draw
type deckSlide struct {
	layout, tone             string
	eyebrow, title, subtitle string
	quote, by                string
	source, notes            string
	deckBlock
	columns []deckBlock
	imageAt string     // right (default) | left | full
	back    *deckImage // imageAt full: behind the slide
	split   bool       // words beside its panel or picture
}

// a remark on a slide for whoever made the deck
type deckNote struct {
	slide int
	text  string
}

// DeckSpec is what the presentation tool lays out.
type DeckSpec struct {
	Title    string
	Style    DeckStyle
	Wide     bool // 16:9 (false: 4:3)
	WebFonts bool
	FontCSS  string // the style's bundled typefaces, as @font-face rules
	Slides   []deckSlide
	Notes    []deckNote
}

// Warnings lists what the deck's maker should fix, a line each.
func (d DeckSpec) Warnings() []string {
	var out []string
	for _, n := range d.Notes {
		out = append(out, n.text)
	}
	return out
}

// slidesArg reads slides: a list of objects, its JSON text, or an object
// holding slides.
func slidesArg(v any) ([]map[string]any, error) {
	if t, ok := v.(string); ok {
		t = strings.TrimSpace(t)
		if t == "" {
			return nil, nil
		}
		if err := json.Unmarshal([]byte(t), &v); err != nil {
			return nil, fmt.Errorf("slides is not JSON: %v", err)
		}
	}
	if m, ok := v.(map[string]any); ok {
		v = m["slides"]
	}
	list, ok := v.([]any)
	if !ok {
		if v == nil {
			return nil, nil
		}
		return nil, fmt.Errorf("slides must be a list of slides, e.g. [{\"title\": \"Plan\", \"bullets\": [\"One\", \"Two\"]}]")
	}
	var out []map[string]any
	for i, e := range list {
		switch x := e.(type) {
		case map[string]any:
			out = append(out, x)
		case string: // a slide given as its Markdown
			out = append(out, map[string]any{"markdown": x})
		default:
			return nil, fmt.Errorf("slide %d must be an object such as {\"title\": …, \"text\": …}", i+1)
		}
	}
	return out, nil
}

// listArg reads a list given as a list or as its JSON text.
func listArg(v any) []any {
	if t, ok := v.(string); ok && strings.HasPrefix(strings.TrimSpace(t), "[") {
		var x any
		if json.Unmarshal([]byte(t), &x) == nil {
			v = x
		}
	}
	list, _ := v.([]any)
	return list
}

// pairs reads cards or stats: objects, or plain strings (the first field).
func pairs(v any, first, second []string) [][2]string {
	var out [][2]string
	for _, e := range listArg(v) {
		switch x := e.(type) {
		case map[string]any:
			a := args(x)
			pick := func(keys []string) string {
				for _, k := range keys {
					if s := strings.TrimSpace(a.str(k)); s != "" {
						return s
					}
				}
				return ""
			}
			if p := [2]string{pick(first), pick(second)}; p[0] != "" || p[1] != "" {
				out = append(out, p)
			}
		case nil:
		default:
			if s := strings.TrimSpace(cellText(x)); s != "" {
				out = append(out, [2]string{s, ""})
			}
		}
	}
	return out
}

func deckTone(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "ink", "dark", "deep":
		return "ink"
	case "accent":
		return "accent"
	case "paper", "light":
		return "paper"
	}
	return ""
}

var deckImageTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml"}

// loadImage reads a slide's picture: a project file (written into the
// page), an https link (fetched when the page is opened) or a data: URI.
func loadImage(env DeckEnv, ref, alt, fit string) (*deckImage, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, nil
	}
	im := &deckImage{alt: strings.TrimSpace(alt), cover: strings.EqualFold(strings.TrimSpace(fit), "cover")}
	low := strings.ToLower(ref)
	switch {
	case strings.HasPrefix(low, "data:image/"):
		im.src, im.name = ref, "picture"
	case strings.HasPrefix(low, "https://"):
		if strings.ContainsAny(ref, " \"'<>") {
			return nil, fmt.Errorf("image: %q is not a link", ref)
		}
		im.src, im.name = ref, filepath.Base(strings.SplitN(ref, "?", 2)[0])
	case strings.Contains(low, "://") || strings.HasPrefix(low, "data:"):
		return nil, fmt.Errorf("image: give a picture file of the project (png, jpg, gif, webp, svg) or an https link")
	default:
		im.name = filepath.Base(filepath.FromSlash(ref))
		if _, ok := deckImageTypes[strings.ToLower(filepath.Ext(ref))]; !ok {
			return nil, fmt.Errorf("image %s is not a picture (png, jpg, gif, webp, svg)", ref)
		}
		if env.Image != nil {
			src, err := env.Image(ref)
			if err != nil {
				return nil, fmt.Errorf("image %s: %v", ref, err)
			}
			im.src = src
		}
	}
	if im.alt == "" {
		im.alt = strings.TrimSuffix(im.name, filepath.Ext(im.name))
	}
	return im, nil
}

// blockOf reads what a slide or a column holds.
func blockOf(m map[string]any, env DeckEnv) (deckBlock, error) {
	a := args(m)
	k := deckBlock{text: strings.TrimSpace(firstStr(a.str("text"), a.str("markdown"))), bullets: strList(m["bullets"]), panel: strings.TrimSpace(a.str("panel"))}
	for _, p := range pairs(m["cards"], []string{"title", "name", "label"}, []string{"text", "body", "description"}) {
		k.cards = append(k.cards, deckCard{p[0], p[1]})
	}
	for _, p := range pairs(m["stats"], []string{"value", "number"}, []string{"label", "caption", "name"}) {
		k.stats = append(k.stats, deckStat{p[0], p[1]})
	}
	var err error
	k.image, err = loadImage(env, a.str("image"), firstStr(a.str("image_alt"), a.str("alt")), a.str("image_fit"))
	return k, err
}

// slideOf turns one slide object into a slide; first: it opens the deck.
func slideOf(m map[string]any, first bool, env DeckEnv) (deckSlide, error) {
	a := args(m)
	if src := a.str("markdown"); strings.TrimSpace(src) != "" && len(m) == 1 {
		return slideFromMarkdown(src, first, env)
	}
	t := strings.TrimSpace
	s := deckSlide{
		eyebrow: t(a.str("eyebrow")), title: t(a.str("title")), subtitle: t(a.str("subtitle")),
		quote: t(a.str("quote")), by: t(a.str("by")),
		source: t(a.str("source")), notes: t(a.str("notes")), tone: deckTone(a.str("tone")),
	}
	var err error
	if s.deckBlock, err = blockOf(m, env); err != nil {
		return s, err
	}
	for i, c := range listArg(m["columns"]) {
		cm, ok := c.(map[string]any)
		if !ok {
			cm = map[string]any{"text": cellText(c)}
		}
		k, err := blockOf(cm, env)
		if err != nil {
			return s, fmt.Errorf("column %d: %v", i+1, err)
		}
		k.heading = t(args(cm).str("title"))
		s.columns = append(s.columns, k)
	}
	if len(s.columns) > 3 {
		return s, fmt.Errorf("%d columns: a slide holds at most 3", len(s.columns))
	}
	switch at := strings.ToLower(t(a.str("image_at"))); at {
	case "", "right", "left", "full":
		s.imageAt = at
	default:
		return s, fmt.Errorf("image_at must be right (default), left or full")
	}
	s.layout = strings.ToLower(t(a.str("layout")))
	if s.layout != "" {
		ok := false
		for _, l := range deckLayouts {
			ok = ok || l == s.layout
		}
		if !ok {
			return s, fmt.Errorf("unknown layout %q: use one of %s, or leave it out", s.layout, strings.Join(deckLayouts, ", "))
		}
	}
	finishSlide(&s, first)
	return s, nil
}

// finishSlide picks the layout from what the slide holds, and its tone.
func finishSlide(s *deckSlide, first bool) {
	if s.image != nil && s.imageAt == "full" { // behind the slide, not on it
		s.back, s.image = s.image, nil
	}
	if s.layout == "" {
		switch {
		case s.quote != "":
			s.layout = "quote"
		case len(s.columns) > 0:
			s.layout = "columns"
		case len(s.stats) > 0:
			s.layout = "stats"
		case len(s.cards) > 0:
			s.layout = "cards"
		case s.panel != "":
			s.layout = "panel"
		case s.image != nil || s.back != nil && s.title != "" && !first:
			s.layout = "image"
		case s.text != "" || len(s.bullets) > 0:
			s.layout = "content"
		case first:
			s.layout = "cover"
		default:
			s.layout = "statement"
		}
	}
	s.split = len(s.columns) == 0 && s.words() && s.visual()
	if s.tone == "" {
		s.tone = map[string]string{"cover": "ink", "section": "ink", "statement": "accent"}[s.layout]
		if s.back != nil { // words over a picture: on the dark tone
			s.tone = "ink"
		}
		if s.tone == "" {
			s.tone = "paper"
		}
	}
}

var (
	deckBreakRE   = regexp.MustCompile(`(?m)^[ \t]*-{3,}[ \t]*$`)
	deckColumnRE  = regexp.MustCompile(`(?m)^[ \t]*\|{3,}[ \t]*$`)
	deckHeadingRE = regexp.MustCompile(`^(#{1,3})[ \t]+(.+?)[ \t#]*$`)
	deckNotesRE   = regexp.MustCompile(`(?im)^notes?:[ \t]*`)
	deckSourceRE  = regexp.MustCompile(`(?i)^source:[ \t]*(.+)$`)
	deckPictureRE = regexp.MustCompile(`(?m)^[ \t]*!\[([^\]]*)\]\(([^)\s]+)\)[ \t]*$`)
)

// slideFromMarkdown reads one slide written as Markdown: a heading (its
// title), then the body; "Notes:" starts the speaker notes and a last
// line "Source: …" is the footer. A slide that is only a quote (> …) is
// a quote slide, and a line "— name" under it is who said it. A line
// that is only a picture (![what it shows](file)) is the slide's
// picture, and lines of ||| divide the body into columns.
func slideFromMarkdown(src string, first bool, env DeckEnv) (deckSlide, error) {
	var s deckSlide
	src = strings.ReplaceAll(src, "\r\n", "\n")
	if loc := deckNotesRE.FindStringIndex(src); loc != nil {
		s.notes = strings.TrimSpace(src[loc[1]:])
		src = src[:loc[0]]
	}
	if m := deckPictureRE.FindStringSubmatch(src); m != nil {
		im, err := loadImage(env, m[2], m[1], "")
		if err != nil {
			return s, err
		}
		s.image = im
		src = strings.Replace(src, m[0], "", 1)
	}
	lines := strings.Split(strings.TrimSpace(src), "\n")
	if n := len(lines); n > 0 {
		if m := deckSourceRE.FindStringSubmatch(strings.TrimSpace(lines[n-1])); m != nil {
			s.source = m[1]
			lines = lines[:n-1]
		}
	}
	level := 0
	if len(lines) > 0 {
		if m := deckHeadingRE.FindStringSubmatch(strings.TrimSpace(lines[0])); m != nil {
			level, s.title = len(m[1]), m[2]
			lines = lines[1:]
		}
	}
	rest := strings.TrimSpace(strings.Join(lines, "\n"))
	quoted := rest != ""
	var quote []string
	by := ""
	for _, l := range strings.Split(rest, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, ">"):
			quote = append(quote, strings.TrimSpace(strings.TrimPrefix(l, ">")))
		case l == "":
		case len(quote) > 0 && by == "" && (strings.HasPrefix(l, "—") || strings.HasPrefix(l, "--")):
			by = strings.TrimSpace(strings.TrimLeft(l, "—- "))
		default:
			quoted = false
		}
	}
	switch {
	case quoted && len(quote) > 0:
		s.quote, s.by = strings.TrimSpace(strings.Join(quote, " ")), by
		if s.title != "" { // a heading over a quote names the slide
			s.eyebrow, s.title = s.title, ""
		}
	case level == 1:
		// "# Title" opens the deck or a part of it; what follows is its subtitle
		s.layout = "section"
		if first {
			s.layout = "cover"
		}
		s.subtitle = strings.Join(strings.Fields(rest), " ")
	case deckColumnRE.MatchString(rest):
		for _, col := range deckColumnRE.Split(rest, -1) {
			if col = strings.TrimSpace(col); col != "" && len(s.columns) < 3 {
				s.columns = append(s.columns, deckBlock{text: col})
			}
		}
	case s.title == "" && rest != "" && s.image == nil && !strings.Contains(rest, "\n") && len(rest) <= 140 && !strings.ContainsAny(rest[:1], "-*+|`"):
		s.title = rest // one plain line: a statement
	default:
		s.text = rest
	}
	finishSlide(&s, first)
	return s, nil
}

func parseDeck(a args, env DeckEnv) (DeckSpec, error) {
	d := DeckSpec{Title: strings.TrimSpace(a.str("title")), Wide: true, WebFonts: a.flag("web_fonts")}
	var err error
	if d.Style, err = findDeckStyle(env.StylesDir, a.str("style")); err != nil {
		return d, err
	}
	if c := strings.TrimSpace(a.str("accent")); c != "" {
		hex, ok := deckHex(c)
		if !ok {
			return d, fmt.Errorf("accent: %q is not a hex colour such as #d4002a", c)
		}
		d.Style = withAccent(d.Style, hex, nil)
	}
	if _, set := a["embed_fonts"]; !set || a.flag("embed_fonts") {
		d.FontCSS = fontFaceCSS(d.Style)
	}
	switch strings.ReplaceAll(strings.TrimSpace(a.str("size")), " ", "") {
	case "", "16:9", "16x9":
	case "4:3", "4x3":
		d.Wide = false
	default:
		return d, fmt.Errorf("size must be 16:9 (default) or 4:3")
	}
	raw, err := slidesArg(a["slides"])
	if err != nil {
		return d, err
	}
	for _, m := range raw {
		s, err := slideOf(m, len(d.Slides) == 0, env)
		if err != nil {
			return d, fmt.Errorf("slide %d: %v", len(d.Slides)+1, err)
		}
		d.Slides = append(d.Slides, s)
	}
	for _, chunk := range deckBreakRE.Split(a.str("markdown"), -1) {
		if strings.TrimSpace(chunk) != "" {
			s, err := slideFromMarkdown(chunk, len(d.Slides) == 0, env)
			if err != nil {
				return d, fmt.Errorf("slide %d: %v", len(d.Slides)+1, err)
			}
			d.Slides = append(d.Slides, s)
		}
	}
	if len(d.Slides) == 0 {
		return d, fmt.Errorf("give the slides: slides (a list such as [{\"title\": \"Plan\", \"bullets\": [\"One\", \"Two\"]}]) or markdown (slides separated by a line of ---)")
	}
	if len(d.Slides) > maxSlides {
		return d, fmt.Errorf("%d slides: a deck holds at most %d", len(d.Slides), maxSlides)
	}
	// the deck's title opens it, unless the first slide is already a cover
	if sub := strings.TrimSpace(a.str("subtitle")); d.Slides[0].layout != "cover" && d.Title != "" {
		d.Slides = append([]deckSlide{{layout: "cover", tone: "ink", title: d.Title, subtitle: sub}}, d.Slides...)
	} else if d.Slides[0].layout == "cover" && d.Slides[0].subtitle == "" {
		d.Slides[0].subtitle = sub
	}
	if d.Title == "" {
		d.Title = firstStr(d.Slides[0].title, "Presentation")
	}
	d.Notes = deckNotes(d)
	return d, nil
}

// --- how full a slide is -----------------------------------------------------
//
// An estimate in canvas pixels from the type sizes of deckCSSSource: a
// character is about half its font size wide, a line its size times its
// line height. Rough, and on the cautious side for long words.

func deckLines(s string, size, width float64) float64 {
	return math.Max(1, math.Ceil(float64(utf8.RuneCountInString(s))*size*0.5/width))
}

var deckMarkerRE = regexp.MustCompile(`^(#{1,6}|[-*+]|\d+[.)]|>)\s+`)

// mdHeight: the height of a Markdown body at the body size (32).
func mdHeight(src string, width float64) float64 {
	h, code := 0.0, false
	for _, l := range strings.Split(src, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "```"):
			code = !code
			h += 24
		case l == "":
		case code:
			h += 35
		case strings.HasPrefix(l, "|"):
			if strings.Trim(l, "|-: ") != "" {
				h += 64
			}
		default:
			h += deckLines(deckMarkerRE.ReplaceAllString(l, ""), 32, width-44)*45 + 17
		}
	}
	return h
}

// gridShape: how many tiles sit in a row, of n, where perRow fit.
func gridShape(n, perRow int) (cols, rows int) {
	cols = min(n, perRow)
	if perRow == 4 && n > 4 { // more than a row holds: rows of three
		cols = 3
	}
	return cols, (n + cols - 1) / cols
}

// blockHeight: the room a block needs at the width, and what does not
// fit across (a number too long for its tile).
func blockHeight(k deckBlock, width float64, perRow int, gap float64) (float64, []string) {
	var parts []float64
	var wide []string
	if k.heading != "" {
		parts = append(parts, deckLines(k.heading, 36, width)*43)
	}
	if k.text != "" || len(k.bullets) > 0 {
		h := mdHeight(k.text, math.Min(width, 1400))
		for _, li := range k.bullets {
			h += deckLines(li, 32, math.Min(width, 1400)-44)*45 + 14
		}
		parts = append(parts, h)
	}
	if n := len(k.stats); n > 0 {
		cols, rows := gridShape(n, perRow)
		tileW := (width-float64(cols-1)*32)/float64(cols) - 80
		size := 132.0
		switch {
		case perRow < 4 || cols == 4:
			size = 96
		case cols <= 2:
			size = 180
		}
		tile := 0.0
		for _, st := range k.stats {
			h := 80 + size
			if st.label != "" {
				h += 12 + deckLines(st.label, 28, tileW)*39
			}
			tile = math.Max(tile, h)
			if float64(utf8.RuneCountInString(st.value))*size*0.6 > tileW {
				wide = append(wide, fmt.Sprintf("the number “%s” is too long for its tile: shorten it or show fewer in a row", st.value))
			}
		}
		parts = append(parts, float64(rows)*tile+float64(rows-1)*32)
	}
	if n := len(k.cards); n > 0 {
		cols, rows := gridShape(n, perRow)
		tileW := (width-float64(cols-1)*32)/float64(cols) - 80
		tile := 0.0
		for _, c := range k.cards {
			h := 80.0
			if c.title != "" {
				h += deckLines(c.title, 36, tileW) * 43
			}
			if c.text != "" {
				h += 12 + deckLines(c.text, 28, tileW)*39
			}
			tile = math.Max(tile, h)
		}
		parts = append(parts, float64(rows)*tile+float64(rows-1)*32)
	}
	if k.panel != "" {
		parts = append(parts, 320) // a chart or table needs at least this to read
	}
	if k.image != nil {
		parts = append(parts, 280)
	}
	total := gap * float64(max(len(parts)-1, 0))
	for _, p := range parts {
		total += p
	}
	return total, wide
}

// deckNotes estimates each slide and says which hold too much.
func deckNotes(d DeckSpec) []deckNote {
	var out []deckNote
	width := 1664.0
	if !d.Wide {
		width = 1184
	}
	for i, s := range d.Slides {
		n := i + 1
		name := "slide " + strconv.Itoa(n)
		if s.title != "" {
			t := s.title
			if utf8.RuneCountInString(t) > 40 {
				t = string([]rune(t)[:40]) + "…"
			}
			name += " (“" + t + "”)"
		}
		room := 1080.0 - 128 - 128
		if s.source != "" && s.layout != "cover" {
			room -= 32
		}
		var parts []float64
		if s.eyebrow != "" {
			parts = append(parts, 34)
		}
		if s.title != "" {
			size, lh, w := 72.0, 1.1, width
			switch s.layout {
			case "cover":
				size, lh = 120, 1.05
			case "section":
				size = 96
			case "statement":
				size, lh, w = 104, 1.08, math.Min(width, 1500)
			}
			parts = append(parts, deckLines(s.title, size, w)*size*lh)
		}
		if s.subtitle != "" {
			parts = append(parts, deckLines(s.subtitle, 40, math.Min(width, 1400))*52)
		}
		if s.quote != "" {
			parts = append(parts, deckLines(s.quote, 64, math.Min(width, 1500)-54)*77)
		}
		if s.by != "" && s.layout != "cover" {
			parts = append(parts, 39)
		}
		var wide []string
		switch {
		case len(s.columns) > 0 || s.split:
			cols := s.columns
			if s.split {
				cols = []deckBlock{{text: s.text, bullets: s.bullets, cards: s.cards, stats: s.stats}, {panel: s.panel, image: s.image}}
			}
			colW := (width - float64(len(cols)-1)*64) / float64(len(cols))
			tallest := 0.0
			for _, c := range cols {
				h, w := blockHeight(c, colW, 4-len(cols), 28)
				tallest, wide = math.Max(tallest, h), append(wide, w...)
			}
			parts = append(parts, tallest)
		default:
			if h, w := blockHeight(s.deckBlock, width, 4, 40); h > 0 {
				parts, wide = append(parts, h), w
			}
		}
		used := 40 * float64(max(len(parts)-1, 0))
		for _, p := range parts {
			used += p
		}
		if used > room*1.03 {
			out = append(out, deckNote{n, fmt.Sprintf("%s holds about %d%% of what a slide has room for, and the rest is cut off: split it into two slides or shorten it", name, int(math.Round(used/room*100)))})
		}
		for _, w := range wide {
			out = append(out, deckNote{n, name + ": " + w})
		}
	}
	return out
}

// deckCSSSource is written in canvas pixels (the unit q); see deckCSS.
const deckCSSSource = `
*{box-sizing:border-box}
html,body{margin:0}
body{background:var(--stage);color:var(--on-stage);font-family:var(--font-body);-webkit-font-smoothing:antialiased;-webkit-print-color-adjust:exact;print-color-adjust:exact}
.bar{display:none;align-items:center;gap:12px;max-width:1312px;margin:0 auto;padding:14px 16px 0;font-size:13px;line-height:1.4}
.js .bar{display:flex}
.bar b{font-weight:600;margin-right:auto;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.bar button{font:inherit;font-weight:600;padding:6px 14px;border-radius:6px;border:0;background:var(--accent);color:var(--on-accent);cursor:pointer}
.bar button:focus-visible{outline:2px solid var(--on-stage);outline-offset:2px}
.deck{--w:min(100vw - 32px,1280px);--cw:1920;--ar:1.7777778;display:flex;flex-direction:column;align-items:center;gap:20px;padding:16px 16px 48px}
.deck.r43{--w:min(100vw - 32px,1024px);--cw:1440;--ar:1.3333333}
.slide{--u:calc(var(--w)/var(--cw));--bg:var(--paper);--fg:var(--ink);--muted:var(--soft);--hi:var(--accent);--rule:var(--line);--tile:var(--card);
position:relative;flex:none;width:var(--w);height:calc(var(--w)/var(--ar));overflow:hidden;padding:128q;display:flex;flex-direction:column;gap:40q;
background:var(--bg);color:var(--fg);font-size:32q;line-height:1.4;border-radius:6px;box-shadow:0 4px 24px rgba(0,0,0,.08)}
.tone-ink{--bg:var(--deep);--fg:var(--on-deep);--muted:var(--on-deep-soft);--hi:var(--accent-on-deep);--rule:color-mix(in srgb,var(--on-deep) 16%,transparent);--tile:color-mix(in srgb,var(--on-deep) 7%,transparent)}
.tone-accent{--bg:var(--accent);--fg:var(--on-accent);--muted:var(--on-accent);--hi:var(--on-accent);--rule:color-mix(in srgb,var(--on-accent) 28%,transparent);--tile:color-mix(in srgb,var(--on-accent) 10%,transparent)}
.slide::after{content:attr(data-n);position:absolute;right:128q;bottom:64q;font-size:24q;line-height:1;color:var(--muted);font-variant-numeric:tabular-nums}
.l-cover::after{content:none}
.slide h1,.slide h2,.slide h3,.slide p,.slide ul,.slide ol,.slide blockquote,.slide pre{margin:0}
.slide h1,.slide h2{font-family:var(--font-display);font-weight:600;text-wrap:balance}
.slide h1 strong,.slide h2 strong,.slide blockquote strong{font-weight:inherit;color:var(--hi)}
.slide strong{font-weight:600}
.slide a{color:var(--hi)}
.slide code{font:.85em ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;background:var(--tile);padding:.1em .35em;border-radius:6q}
.slide h1{font-size:120q;line-height:1.05;letter-spacing:-2q}
.slide h2{font-size:72q;line-height:1.1;letter-spacing:-1q}
.slide h3{font-size:36q;line-height:1.2;font-weight:600}
.eyebrow{font-size:24q;font-weight:600;letter-spacing:3q;text-transform:uppercase;color:var(--hi)}
.sub{font-size:40q;line-height:1.3;color:var(--muted);max-width:1400q}
.body{display:flex;flex-direction:column;gap:20q;max-width:1400q}
.body ul,.body ol{padding-left:44q;display:flex;flex-direction:column;gap:14q}
.body li::marker{color:var(--hi)}
.body pre{font-size:24q;line-height:1.45;background:var(--tile);border:max(1px,1q) solid var(--rule);border-radius:12q;padding:24q;overflow:hidden;white-space:pre-wrap}
.body pre code{font-size:1em;background:none;padding:0}
.body table{border-collapse:collapse;font-size:28q;font-variant-numeric:tabular-nums}
.body th,.body td{border-bottom:max(1px,1q) solid var(--rule);padding:12q 28q 12q 0;text-align:left}
.body th{font-weight:600}
.body blockquote{border-left:6q solid var(--hi);padding-left:32q;color:var(--muted)}
.grid{display:grid;grid-template-columns:repeat(var(--n),minmax(0,1fr));gap:32q}
.card{display:flex;flex-direction:column;gap:12q;padding:40q;background:var(--tile);border:max(1px,1q) solid var(--rule);border-radius:16q;min-width:0}
.card p{font-size:28q;color:var(--muted)}
.stat .num{font-family:var(--font-display);font-size:132q;font-weight:600;line-height:1;letter-spacing:-2q;color:var(--fg);font-variant-numeric:tabular-nums}
.n1 .stat .num,.n2 .stat .num{font-size:180q}
.n4 .stat .num,.narrow .stat .num{font-size:96q}
.cols{flex:1;min-height:0;display:grid;grid-template-columns:repeat(var(--n),minmax(0,1fr));gap:64q}
.col{display:flex;flex-direction:column;gap:28q;min-width:0;min-height:0}
.figure{flex:1;min-height:0;display:flex;align-items:center;justify-content:center}
.figure img{width:100%;height:100%;object-fit:contain;border-radius:16q}
.figure img.cover{object-fit:cover}
.figure.ph{border:max(1px,2q) dashed var(--rule);border-radius:16q;font-size:24q;color:var(--muted);padding:24q;text-align:center}
.slide>img.bg{position:absolute;left:0;top:0;width:100%;height:100%;object-fit:cover}
.scrim{position:absolute;left:0;top:0;width:100%;height:100%;background:var(--bg);opacity:.62}
.has-bg>*{position:relative}
.has-bg>.scrim,.has-bg>.source,.has-bg>.by{position:absolute}
.l-cover,.l-statement,.l-quote{justify-content:center}
.l-image.has-bg{justify-content:flex-end}
.l-cover{gap:32q}
.l-cover .by{position:absolute;left:128q;bottom:64q;font-size:24q;line-height:1;color:var(--muted)}
.l-section{justify-content:flex-end}
.l-section h2{font-size:96q}
.l-statement h2{font-size:104q;line-height:1.08;max-width:1500q}
.l-quote{gap:48q}
.l-quote blockquote{font-family:var(--font-display);font-size:64q;line-height:1.2;font-weight:500;border-left:6q solid var(--hi);padding-left:48q;max-width:1500q;text-wrap:balance}
.l-quote .by{font-size:28q;color:var(--muted);padding-left:54q}
.panel{flex:1;min-height:0;display:flex;align-items:center;justify-content:center;overflow:hidden}
.panel svg{width:100%;height:100%}
.panel svg text{font-family:var(--font-body)}
.panel .sw-table-wrap,.panel .md,.panel .html,.panel pre{align-self:flex-start;width:100%;font-size:26q}
.panel table.sw-table{font:inherit;font-size:24q;width:100%;color:var(--fg)}
.panel .sw-table caption{font-size:26q}
.panel .sw-table caption small{font-size:20q;color:var(--muted)}
.panel .sw-table th,.panel .sw-table td{padding:10q 20q;border-bottom-color:var(--rule)}
.panel .sw-table thead th{background:var(--tile);border-bottom-color:var(--rule);cursor:default}
.panel .sw-table tbody tr:nth-child(even),.panel .sw-table tbody tr:hover{background:none}
.panel .sw-table tbody tr[style] td{color:#1f2328}
.panel .sw-table tfoot td{background:var(--tile);border-top-color:var(--rule)}
.panel pre{white-space:pre-wrap;font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}
.has-source{padding-bottom:160q}
.source{position:absolute;left:128q;right:320q;bottom:64q;font-size:24q;line-height:1;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.notes,.warn{width:var(--w);margin:-10px 0 0;font-size:13px;line-height:1.5}
.warn{font-weight:600}
.warn::before{content:"\26A0  "}
.notes summary{cursor:pointer;font-weight:600}
.notes p{margin:6px 0 0;max-width:80ch;white-space:pre-wrap}
body.present{background:#000;overflow:hidden}
body.present .bar,body.present .notes,body.present .warn{display:none}
body.present .deck{--w:min(100vw,100vh*var(--ar));height:100vh;justify-content:center;padding:0;gap:0}
body.present .slide{display:none;border-radius:0;box-shadow:none;cursor:pointer}
body.present .slide.on{display:flex}
@media print{
body{background:none}
.bar,.notes,.warn{display:none!important}
.deck{--w:100vw;padding:0;gap:0}
.slide{border-radius:0;box-shadow:none;break-after:page;break-inside:avoid}
}
`

var deckUnitRE = regexp.MustCompile(`(-?\d+(?:\.\d+)?)q\b`)

// deckCSS is deckCSSSource with every canvas pixel (128q) as a length
// that follows the slide's drawn size.
var deckCSS = deckUnitRE.ReplaceAllString(deckCSSSource, "calc($1*var(--u))")

// deckJS: Present (one slide at a time, full screen where allowed) for a
// deck opened in a browser. Workflow Studio's own view runs no script and
// shows the scrolling page.
const deckJS = `<script>
(function(){var d=document,r=d.documentElement,b=d.body,s=[].slice.call(d.querySelectorAll(".slide")),i=0;
if(!s.length)return;r.classList.add("js");
function on(){return b.classList.contains("present")}
function show(n){i=Math.max(0,Math.min(s.length-1,n));s.forEach(function(x,k){x.classList.toggle("on",k===i)});if(on())try{history.replaceState(null,"","#"+(i+1))}catch(e){}}
function present(yes){b.classList.toggle("present",yes);if(yes){show(i);if(r.requestFullscreen)r.requestFullscreen().catch(function(){})}else{if(d.fullscreenElement&&d.exitFullscreen)d.exitFullscreen();s[i].scrollIntoView({block:"center"})}}
d.getElementById("present").onclick=function(){present(true)};
d.addEventListener("keydown",function(e){var k=e.key;if(e.metaKey||e.ctrlKey||e.altKey)return;
if(!on()){if(k==="p"||k==="P"){present(true);e.preventDefault()}return}
if(k==="Escape"||k==="p"||k==="P")present(false);
else if(k==="ArrowRight"||k==="ArrowDown"||k==="PageDown"||k===" "||k==="Enter")show(i+1);
else if(k==="ArrowLeft"||k==="ArrowUp"||k==="PageUp"||k==="Backspace")show(i-1);
else if(k==="Home")show(0);else if(k==="End")show(s.length-1);else return;e.preventDefault()});
d.querySelector(".deck").addEventListener("click",function(e){var t=e.target.closest(".slide");if(!t||e.target.closest("a"))return;
if(on())show(i+(e.clientX<innerWidth/3?-1:1));else i=s.indexOf(t)});
d.addEventListener("fullscreenchange",function(){if(!d.fullscreenElement&&on())present(false)});
var h=parseInt(location.hash.slice(1),10);if(h>0&&h<=s.length){i=h-1;s[i].scrollIntoView()}
})();
</script>`

func deckMD(src string) string {
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return "<p>" + html.EscapeString(src) + "</p>"
	}
	return buf.String()
}

// deckInline is one line with Markdown's inline marks (**bold**, *italic*,
// `code`, [links](…)) as HTML; anything else in it is shown as written.
func deckInline(s string) string {
	plain := html.EscapeString(s)
	if !strings.ContainsAny(s, "*_`[") {
		return plain
	}
	var buf bytes.Buffer
	if err := md.Convert([]byte(s), &buf); err != nil {
		return plain
	}
	out := strings.TrimSpace(buf.String())
	inner := strings.TrimSuffix(strings.TrimPrefix(out, "<p>"), "</p>")
	// one paragraph and nothing dropped, or it is not an inline line
	if len(inner) != len(out)-7 || strings.Contains(inner, "<p>") || strings.Contains(inner, "raw HTML omitted") || strings.Contains(inner, "<img") {
		return plain
	}
	return inner
}

// deckRender draws slides in a style.
type deckRender struct {
	style DeckStyle
	b     strings.Builder
}

func (r *deckRender) picture(im *deckImage, class string) {
	if im.src == "" { // a preview: the file is read when the flow runs
		r.b.WriteString(`<div class="figure ph"><p>` + html.EscapeString(im.name) + `<br>shown when the deck is made</p></div>`)
		return
	}
	if im.cover {
		class = strings.TrimSpace(class + " cover")
	}
	img := `<img src="` + html.EscapeString(im.src) + `" alt="` + html.EscapeString(im.alt) + `"`
	if class != "" {
		img += ` class="` + class + `"`
	}
	r.b.WriteString(`<div class="figure">` + img + `></div>`)
}

func (r *deckRender) grid(n, perRow int, narrow bool) {
	cols, _ := gridShape(n, perRow)
	class := "grid n" + strconv.Itoa(cols)
	if narrow {
		class += " narrow"
	}
	fmt.Fprintf(&r.b, `<div class="%s" style="--n:%d">`, class, cols)
}

// block draws what a slide or a column holds; perRow: tiles in a row.
func (r *deckRender) block(k deckBlock, tone string, perRow int) {
	b, in := &r.b, deckInline
	if k.heading != "" {
		b.WriteString(`<h3>` + in(k.heading) + `</h3>`)
	}
	if k.text != "" || len(k.bullets) > 0 {
		b.WriteString(`<div class="body">`)
		if k.text != "" {
			b.WriteString(deckMD(k.text))
		}
		if len(k.bullets) > 0 {
			b.WriteString("<ul>")
			for _, li := range k.bullets {
				b.WriteString("<li>" + in(li) + "</li>")
			}
			b.WriteString("</ul>")
		}
		b.WriteString(`</div>`)
	}
	if len(k.stats) > 0 {
		r.grid(len(k.stats), perRow, perRow < 4)
		for _, st := range k.stats {
			b.WriteString(`<div class="card stat"><p class="num">` + html.EscapeString(st.value) + `</p>`)
			if st.label != "" {
				b.WriteString(`<p class="cap">` + in(st.label) + `</p>`)
			}
			b.WriteString(`</div>`)
		}
		b.WriteString(`</div>`)
	}
	if len(k.cards) > 0 {
		r.grid(len(k.cards), perRow, perRow < 4)
		for _, c := range k.cards {
			b.WriteString(`<div class="card">`)
			if c.title != "" {
				b.WriteString(`<h3>` + in(c.title) + `</h3>`)
			}
			if c.text != "" {
				b.WriteString(`<p>` + in(c.text) + `</p>`)
			}
			b.WriteString(`</div>`)
		}
		b.WriteString(`</div>`)
	}
	if k.panel != "" {
		// a chart, table, rows, Markdown or text from an earlier step, as on a
		// dashboard; a chart is redrawn in the slide's colours
		p := makePanel(k.panel)
		if p.kind == "chart" {
			p.body = deckChart(p.body, r.style, tone)
		}
		b.WriteString(`<div class="panel k-` + p.kind + `">` + p.body + `</div>`)
	}
	if k.image != nil {
		r.picture(k.image, "")
	}
}

func (r *deckRender) slide(s deckSlide, n int, notes []string) {
	b, in := &r.b, deckInline
	cls := "slide l-" + s.layout + " tone-" + s.tone
	footer := s.source
	if s.layout == "cover" {
		footer = ""
	}
	if footer != "" {
		cls += " has-source"
	}
	if s.back != nil && s.back.src != "" {
		cls += " has-bg"
	}
	fmt.Fprintf(b, `<section class="%s" id="slide-%d" data-n="%d">`, cls, n, n)
	if s.back != nil && s.back.src != "" {
		b.WriteString(`<img class="bg" src="` + html.EscapeString(s.back.src) + `" alt="` + html.EscapeString(s.back.alt) + `"><div class="scrim"></div>`)
	}
	if s.eyebrow != "" {
		b.WriteString(`<p class="eyebrow">` + in(s.eyebrow) + `</p>`)
	}
	heading := "h2"
	if s.layout == "cover" {
		heading = "h1"
	}
	if s.title != "" {
		b.WriteString("<" + heading + ">" + in(s.title) + "</" + heading + ">")
	}
	if s.subtitle != "" {
		b.WriteString(`<p class="sub">` + in(s.subtitle) + `</p>`)
	}
	if s.quote != "" {
		b.WriteString(`<blockquote>` + in(s.quote) + `</blockquote>`)
	}
	if s.by != "" {
		b.WriteString(`<p class="by">` + in(s.by) + `</p>`)
	}
	cols := s.columns
	if s.split { // the words, and beside them the panel or picture
		words, visual := s.deckBlock, deckBlock{panel: s.panel, image: s.image}
		words.panel, words.image = "", nil
		if visual.image != nil && s.panel == "" {
			im := *visual.image
			im.cover = true
			visual.image = &im
		}
		cols = []deckBlock{words, visual}
		if s.imageAt == "left" {
			cols = []deckBlock{visual, words}
		}
	}
	if len(cols) > 0 {
		fmt.Fprintf(b, `<div class="cols" style="--n:%d">`, len(cols))
		for _, c := range cols {
			b.WriteString(`<div class="col">`)
			r.block(c, s.tone, 4-len(cols))
			b.WriteString(`</div>`)
		}
		b.WriteString(`</div>`)
	} else {
		r.block(s.deckBlock, s.tone, 4)
	}
	if footer != "" {
		b.WriteString(`<p class="source">` + in(footer) + `</p>`)
	}
	b.WriteString("</section>\n")
	for _, note := range notes {
		b.WriteString(`<p class="warn">` + html.EscapeString(note) + `</p>` + "\n")
	}
	if s.notes != "" {
		b.WriteString(`<details class="notes"><summary>Speaker notes, slide ` + strconv.Itoa(n) + `</summary><p>` + html.EscapeString(s.notes) + `</p></details>` + "\n")
	}
}

// DeckPage lays the slides out as one HTML page.
func DeckPage(d DeckSpec) string {
	r := &deckRender{style: d.Style}
	b, esc := &r.b, html.EscapeString
	b.WriteString("<!doctype html>\n")
	if len(d.Notes) > 0 {
		// for whoever made the deck: what to fix (a person sees it under the slide)
		b.WriteString("<!-- presentation: " + strings.ReplaceAll(strings.Join(d.Warnings(), "; "), "--", "—") + " -->\n")
	}
	b.WriteString("<html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>" + esc(d.Title) + "</title>")
	if d.WebFonts && d.Style.WebFonts != "" {
		b.WriteString(`<link rel="stylesheet" href="` + esc(d.Style.WebFonts) + `">`)
	}
	page, ratio := "13.333in 7.5in", ""
	if !d.Wide {
		page, ratio = "10in 7.5in", " r43"
	}
	// TableCSS first: the deck's own rules size and colour a table for a slide
	fmt.Fprintf(b, "<style>:root{%s}%s%s@page{size:%s;margin:0}</style></head>\n", d.Style.Tokens(), TableCSS, deckCSS, page)
	fmt.Fprintf(b, "<body %s data-style=\"%s\">\n", DeckMarker, esc(d.Style.Name))
	fmt.Fprintf(b, "<div class=\"bar\"><b>%s</b><span>%d slides · P to present, arrow keys to move, Esc to leave</span><button type=\"button\" id=\"present\">Present</button></div>\n", esc(d.Title), len(d.Slides))
	b.WriteString(`<main class="deck` + ratio + `">` + "\n")
	for i, s := range d.Slides {
		var notes []string
		for _, n := range d.Notes {
			if n.slide == i+1 {
				notes = append(notes, n.text)
			}
		}
		r.slide(s, i+1, notes)
	}
	b.WriteString("</main>\n" + deckJS + "\n")
	if d.FontCSS != "" {
		// last: about 100 KB of typeface, after everything a reader of the
		// page's source (an AI shown its first lines) needs to see
		b.WriteString("<style>" + d.FontCSS + "</style>\n")
	}
	b.WriteString("</body></html>\n")
	return b.String()
}

// deckImage reads a project picture as a data: URI.
func (b *Box) deckImage(ref string) (string, error) {
	abs, _, err := b.resolve(ref)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("there is no such file")
	}
	if st.Size() > maxDeckImage {
		return "", fmt.Errorf("it is %d MB; a picture in a deck is at most %d MB", st.Size()>>20, maxDeckImage>>20)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	return "data:" + deckImageTypes[strings.ToLower(filepath.Ext(abs))] + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}

func (b *Box) deckEnv() DeckEnv {
	env := DeckEnv{Image: b.deckImage}
	if b.deckStyles != nil {
		env.StylesDir = b.deckStyles()
	}
	return env
}

func presentationTool(_ context.Context, b *Box, a args) (string, error) {
	d, err := parseDeck(a, b.deckEnv())
	if err != nil {
		return "", err
	}
	page := DeckPage(d)
	p := strings.TrimSpace(a.str("path"))
	if p == "" {
		p = "out/presentations/" + slugOf(d.Title, "presentation") + "-" + time.Now().Format("20060102-150405") + ".html"
	}
	if !strings.HasSuffix(strings.ToLower(p), ".html") {
		p += ".html"
	}
	abs, _, err := b.resolve(p)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(abs, []byte(page), 0o644); err != nil {
		return "", err
	}
	return page, nil
}

// PreviewPresentation lays the deck out without saving it or reading
// its pictures (they are named on their slides).
func PreviewPresentation(raw map[string]any) (string, error) {
	return PreviewPresentationIn(DeckEnv{}, raw)
}

// PreviewPresentationIn is PreviewPresentation with a person's own styles.
func PreviewPresentationIn(env DeckEnv, raw map[string]any) (string, error) {
	d, err := parseDeck(args(raw), env)
	if err != nil {
		return "", err
	}
	return DeckPage(d), nil
}

// DeckStylePreview is a three-slide sample of a style, for choosing one.
func DeckStylePreview(env DeckEnv, style string) (string, error) {
	return PreviewPresentationIn(env, map[string]any{"style": style, "embed_fonts": false, "slides": []any{
		map[string]any{"layout": "cover", "title": "A title in this style", "subtitle": "And the line under it"},
		map[string]any{"eyebrow": "In numbers", "title": "A slide with numbers", "stats": []any{
			map[string]any{"value": "41%", "label": "faster ramp"}, map[string]any{"value": "6→1", "label": "paths"}, map[string]any{"value": "212", "label": "people"}}},
		map[string]any{"title": "One sentence, **large**"},
	}})
}
