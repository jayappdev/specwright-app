package builtin

// The looks of a presentation (presentation.go): the built-in styles, a
// person's own styles read from JSON files, an accent colour of the
// call's own, the typefaces bundled into a deck, and a chart redrawn in
// the deck's colours.

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// DeckStyle is one look for a presentation: its colours and typefaces.
// The layouts are shared, so a style is only these values.
type DeckStyle struct {
	Name  string `json:"name"`
	About string `json:"about"`
	// Colors, by name (deckColorKeys): paper ink soft accent on-accent line
	// card (the light tone), deep on-deep on-deep-soft accent-on-deep (the
	// dark tone), stage on-stage (the page around the slides). #rrggbb.
	Colors map[string]string `json:"colors"`
	// Display and Body are font stacks (headings; everything else).
	Display string `json:"display"`
	Body    string `json:"body"`
	// Chart and ChartDeep colour a chart's series on the light and the
	// dark tone (none: the chart keeps its own).
	Chart     []string `json:"chart,omitempty"`
	ChartDeep []string `json:"chart_deep,omitempty"`
	// Faces names the bundled typefaces the style uses (deckFaces): they
	// are written into the page, so it needs no network.
	Faces []string `json:"faces,omitempty"`
	// WebFonts is a stylesheet of the style's typefaces, linked only when
	// the call asks for web_fonts.
	WebFonts string `json:"web_fonts,omitempty"`
	// Custom: read from a file, not built in.
	Custom bool `json:"custom,omitempty"`
}

var deckColorKeys = []string{"paper", "ink", "soft", "accent", "on-accent", "line", "card", "deep", "on-deep", "on-deep-soft", "accent-on-deep", "stage", "on-stage"}

const (
	deckGrotesk  = `"Space Grotesk","Avenir Next","Segoe UI",system-ui,sans-serif`
	deckInter    = `Inter,-apple-system,"Segoe UI",Helvetica,Arial,sans-serif`
	deckSystem   = `-apple-system,"Segoe UI",Helvetica,Arial,sans-serif`
	deckWebFonts = "https://fonts.googleapis.com/css2?family=Inter:wght@400;600&family=Space+Grotesk:wght@500;600&display=swap"
)

// builtinDeckStyles: the first is the default.
var builtinDeckStyles = []DeckStyle{
	{
		Name: "studio", About: "off-white and deep navy with a teal accent; Space Grotesk headings over Inter",
		Colors: map[string]string{
			"paper": "#fbfbf8", "ink": "#0f2a3d", "soft": "#4a5568", "accent": "#2b7a78", "on-accent": "#fbfbf8", "line": "#e3e6e4", "card": "#ffffff",
			"deep": "#0f2a3d", "on-deep": "#fbfbf8", "on-deep-soft": "#a9bac6", "accent-on-deep": "#7fd1c7", "stage": "#e9ebe6", "on-stage": "#3a4650",
		},
		Display: deckGrotesk, Body: deckInter, Faces: []string{"Inter", "Space Grotesk"}, WebFonts: deckWebFonts,
		Chart:     []string{"#2b7a78", "#0f2a3d", "#d9793a", "#7c9cbf", "#c2a02a", "#8a5a83"},
		ChartDeep: []string{"#7fd1c7", "#f3b27a", "#a8c4e0", "#e6cf6a", "#d6a3cf", "#fbfbf8"},
	},
	{
		Name: "midnight", About: "the studio layouts on charcoal with an amber accent, for a dark room",
		Colors: map[string]string{
			"paper": "#161b22", "ink": "#eef1ee", "soft": "#a3adb8", "accent": "#f2a65a", "on-accent": "#161b22", "line": "#2b333d", "card": "#1d242d",
			"deep": "#0d1117", "on-deep": "#eef1ee", "on-deep-soft": "#a3adb8", "accent-on-deep": "#f2a65a", "stage": "#07090c", "on-stage": "#a3adb8",
		},
		Display: deckGrotesk, Body: deckInter, Faces: []string{"Inter", "Space Grotesk"}, WebFonts: deckWebFonts,
		Chart:     []string{"#f2a65a", "#6cc5b0", "#8fb8de", "#e6cf6a", "#d6a3cf", "#eef1ee"},
		ChartDeep: []string{"#f2a65a", "#6cc5b0", "#8fb8de", "#e6cf6a", "#d6a3cf", "#eef1ee"},
	},
	{
		Name: "plain", About: "the greys and blue of Flow Studio's tables and dashboards, in the computer's own typeface",
		Colors: map[string]string{
			"paper": "#f6f8fa", "ink": "#1f2328", "soft": "#57606a", "accent": "#0969da", "on-accent": "#ffffff", "line": "#d0d7de", "card": "#ffffff",
			"deep": "#24292f", "on-deep": "#f6f8fa", "on-deep-soft": "#b1bac4", "accent-on-deep": "#79c0ff", "stage": "#e6eaee", "on-stage": "#424a53",
		},
		Display: deckSystem, Body: deckSystem,
		ChartDeep: []string{"#79c0ff", "#ffa657", "#7ee787", "#d2a8ff", "#f2cc60", "#ff9bce"},
	},
}

// Tokens is the style as CSS variables.
func (s DeckStyle) Tokens() string {
	var b strings.Builder
	for _, k := range deckColorKeys {
		b.WriteString("--" + k + ":" + s.Colors[k] + ";")
	}
	b.WriteString("--font-display:" + s.Display + ";--font-body:" + s.Body)
	return b.String()
}

var (
	deckNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	deckHexRE  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	deckHex3RE = regexp.MustCompile(`^#[0-9a-fA-F]{3}$`)
	// a font stack: names, commas and quotes, nothing that ends a CSS value
	deckFontRE = regexp.MustCompile(`^[\w ,"'.-]{1,240}$`)
	deckLinkRE = regexp.MustCompile(`^https://[\w./?=&:+;,@%~-]{1,400}$`)
)

// deckHex reads #rgb or #rrggbb as #rrggbb.
func deckHex(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if deckHex3RE.MatchString(s) {
		return strings.ToLower("#" + string([]byte{s[1], s[1], s[2], s[2], s[3], s[3]})), true
	}
	return strings.ToLower(s), deckHexRE.MatchString(s)
}

// a custom style as its file holds it: only what differs from its base
type deckStyleFile struct {
	DeckStyle
	Base string `json:"base"`
}

// customDeckStyle checks a style file and fills what it leaves out from
// its base (default: the first built-in style).
func customDeckStyle(f deckStyleFile, fallbackName string) (DeckStyle, error) {
	name := strings.ToLower(strings.TrimSpace(firstStr(f.Name, fallbackName)))
	if !deckNameRE.MatchString(name) {
		return DeckStyle{}, fmt.Errorf("name %q: use lower-case letters, digits, - and _ (at most 40)", name)
	}
	base := builtinDeckStyles[0]
	if b := strings.ToLower(strings.TrimSpace(f.Base)); b != "" {
		found := false
		for _, s := range builtinDeckStyles {
			if s.Name == b {
				base, found = s, true
			}
		}
		if !found {
			return DeckStyle{}, fmt.Errorf("base %q is not a built-in style (%s)", f.Base, strings.Join(builtinDeckStyleNames(), ", "))
		}
	}
	out := DeckStyle{Name: name, About: strings.TrimSpace(f.About), Custom: true, Colors: map[string]string{},
		Display: base.Display, Body: base.Body, Chart: base.Chart, ChartDeep: base.ChartDeep, Faces: base.Faces, WebFonts: base.WebFonts}
	if out.About == "" {
		out.About = "your own style, from " + base.Name
	}
	for _, k := range deckColorKeys {
		out.Colors[k] = base.Colors[k]
	}
	for k, v := range f.Colors {
		key := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(k)), "_", "-")
		hex, ok := deckHex(v)
		if _, known := out.Colors[key]; !known {
			return DeckStyle{}, fmt.Errorf("colour %q is not one of %s", k, strings.Join(deckColorKeys, ", "))
		}
		if !ok {
			return DeckStyle{}, fmt.Errorf("colour %s: %q is not a hex colour such as #2b7a78", k, v)
		}
		out.Colors[key] = hex
	}
	// its own typefaces: the base's bundled ones no longer apply
	for _, font := range []struct {
		given string
		to    *string
		what  string
	}{{f.Display, &out.Display, "display"}, {f.Body, &out.Body, "body"}} {
		if strings.TrimSpace(font.given) == "" {
			continue
		}
		if !deckFontRE.MatchString(font.given) {
			return DeckStyle{}, fmt.Errorf("%s: a font stack such as \"Georgia, serif\" (letters, digits, spaces, commas and quotes)", font.what)
		}
		*font.to = strings.TrimSpace(font.given)
		out.WebFonts = ""
	}
	if w := strings.TrimSpace(f.WebFonts); w != "" {
		if !deckLinkRE.MatchString(w) {
			return DeckStyle{}, fmt.Errorf("web_fonts must be an https link to a stylesheet")
		}
		out.WebFonts = w
	}
	for _, list := range []struct {
		given []string
		to    *[]string
		what  string
	}{{f.Chart, &out.Chart, "chart"}, {f.ChartDeep, &out.ChartDeep, "chart_deep"}} {
		if len(list.given) == 0 {
			continue
		}
		var cs []string
		for _, c := range list.given {
			hex, ok := deckHex(c)
			if !ok {
				return DeckStyle{}, fmt.Errorf("%s: %q is not a hex colour", list.what, c)
			}
			cs = append(cs, hex)
		}
		*list.to = cs
	}
	if _, set := f.Colors["accent"]; set {
		out = withAccent(out, out.Colors["accent"], f.Colors)
	}
	return out, nil
}

// LoadDeckStyles reads a folder's own styles (one .json file each, named
// after the file unless it has a name), by name. A file that is
// not a style is reported and left out; a built-in name cannot be taken.
func LoadDeckStyles(dir string) ([]DeckStyle, []string) {
	if dir == "" {
		return nil, nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	sort.Strings(files)
	var out []DeckStyle
	var problems []string
	seen := map[string]bool{}
	for _, s := range builtinDeckStyles {
		seen[s.Name] = true
	}
	for _, p := range files {
		base := filepath.Base(p)
		raw, err := os.ReadFile(p)
		var f deckStyleFile
		if err == nil {
			err = json.Unmarshal(raw, &f)
		}
		var st DeckStyle
		if err == nil {
			st, err = customDeckStyle(f, strings.TrimSuffix(strings.ToLower(base), ".json"))
		}
		if err == nil && seen[st.Name] {
			err = fmt.Errorf("the name %q is already a style", st.Name)
		}
		if err != nil {
			problems = append(problems, base+": "+err.Error())
			continue
		}
		seen[st.Name] = true
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, problems
}

// DeckStyles lists the presentation styles: the built-in ones (the
// default first), then the folder's own.
func DeckStyles(dir string) []DeckStyle {
	own, _ := LoadDeckStyles(dir)
	return append(append([]DeckStyle{}, builtinDeckStyles...), own...)
}

func builtinDeckStyleNames() []string {
	var out []string
	for _, s := range builtinDeckStyles {
		out = append(out, s.Name)
	}
	return out
}

func findDeckStyle(dir, name string) (DeckStyle, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return builtinDeckStyles[0], nil
	}
	all := DeckStyles(dir)
	var names []string
	for _, s := range all {
		if s.Name == name {
			return s, nil
		}
		names = append(names, s.Name)
	}
	hint := ""
	if _, problems := LoadDeckStyles(dir); len(problems) > 0 {
		hint = " (not read: " + strings.Join(problems, "; ") + ")"
	}
	return DeckStyle{}, fmt.Errorf("unknown style %q: use one of %s%s", name, strings.Join(names, ", "), hint)
}

// --- colour arithmetic -------------------------------------------------------

func rgbOf(hex string) (r, g, b float64) {
	if len(hex) != 7 {
		return 0, 0, 0
	}
	n, _ := strconv.ParseUint(hex[1:], 16, 32)
	return float64(n >> 16 & 255), float64(n >> 8 & 255), float64(n & 255)
}

// mixHex is a with t of b mixed in (0: a, 1: b).
func mixHex(a, b string, t float64) string {
	ar, ag, ab := rgbOf(a)
	br, bg, bb := rgbOf(b)
	m := func(x, y float64) int { return int(math.Round(x + (y-x)*t)) }
	return fmt.Sprintf("#%02x%02x%02x", m(ar, br), m(ag, bg), m(ab, bb))
}

func luminance(hex string) float64 {
	lin := func(c float64) float64 {
		c /= 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	r, g, b := rgbOf(hex)
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// contrast is the WCAG contrast ratio of two colours (1 to 21).
func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// withAccent is the style with another accent colour: the text on it and
// its lighter form on the dark tone are worked out so both stay readable
// (unless given explicitly), and it leads the chart colours.
func withAccent(s DeckStyle, accent string, given map[string]string) DeckStyle {
	out := s
	out.Colors = map[string]string{}
	for k, v := range s.Colors {
		out.Colors[k] = v
	}
	out.Colors["accent"] = accent
	has := func(k string) bool {
		_, a := given[k]
		_, b := given[strings.ReplaceAll(k, "-", "_")]
		return a || b
	}
	if !has("on-accent") {
		best := out.Colors["on-accent"]
		for _, k := range []string{"paper", "ink", "deep", "on-deep"} {
			if contrast(out.Colors[k], accent) > contrast(best, accent) {
				best = out.Colors[k]
			}
		}
		out.Colors["on-accent"] = best
	}
	if !has("accent-on-deep") {
		onDeep := accent
		for i := 0; i < 8 && contrast(onDeep, out.Colors["deep"]) < 4.5; i++ {
			onDeep = mixHex(onDeep, out.Colors["on-deep"], 0.2)
		}
		out.Colors["accent-on-deep"] = onDeep
	}
	if len(s.Chart) > 0 {
		out.Chart = append([]string{accent}, s.Chart[1:]...)
	}
	if len(s.ChartDeep) > 0 {
		out.ChartDeep = append([]string{out.Colors["accent-on-deep"]}, s.ChartDeep[1:]...)
	}
	return out
}

// toneColors: a tone's background, text, quiet text and highlight.
func (s DeckStyle) toneColors(tone string) (bg, fg, muted, hi string) {
	c := s.Colors
	switch tone {
	case "ink":
		return c["deep"], c["on-deep"], c["on-deep-soft"], c["accent-on-deep"]
	case "accent":
		return c["accent"], c["on-accent"], c["on-accent"], c["on-accent"]
	}
	return c["paper"], c["ink"], c["soft"], c["accent"]
}

// --- a chart in the deck's colours -------------------------------------------

var (
	chartBackRE  = regexp.MustCompile(`\n?<rect width="\d+" height="\d+" fill="#ffffff"/>`)
	chartColorRE = regexp.MustCompile(`"#[0-9a-fA-F]{6}"`)
)

// deckChart redraws a Flow Studio chart (its SVG) for a slide of the tone:
// no white sheet behind it, its text, grid and tiles in the slide's
// colours, its series in the style's.
func deckChart(svg string, s DeckStyle, tone string) string {
	bg, fg, muted, _ := s.toneColors(tone)
	dark := luminance(bg) < 0.3
	rule, tile := mixHex(bg, fg, 0.16), mixHex(bg, fg, 0.07)
	to := map[string]string{
		"#1f2328": fg, "#3a3f45": fg, "#57606a": muted, "#8c959f": muted,
		"#e6e8eb": rule, "#f0f1f3": rule, "#f6f8fa": tile, "#eaeef2": tile, "#eef1f4": tile,
	}
	if dark { // good / so-so / bad, and their tints, for a dark sheet
		for from, bright := range map[string]string{"#1a7f37": "#56d364", "#bf8700": "#e3b341", "#cf222e": "#ff7b72"} {
			to[from] = bright
		}
		to["#d2f4d3"], to["#fff1c2"], to["#ffd8d3"] = mixHex(bg, "#1a7f37", 0.4), mixHex(bg, "#bf8700", 0.4), mixHex(bg, "#cf222e", 0.4)
	}
	pal := s.Chart
	if dark || tone == "accent" {
		pal = s.ChartDeep
	}
	if len(pal) > 0 {
		for i, c := range chartPalette {
			to[c] = pal[i%len(pal)]
		}
	}
	svg = chartBackRE.ReplaceAllString(svg, "")
	svg = strings.ReplaceAll(svg, `stroke="#ffffff"`, `stroke="`+bg+`"`)
	return chartColorRE.ReplaceAllStringFunc(svg, func(q string) string {
		if c, ok := to[strings.ToLower(q[1:8])]; ok {
			return `"` + c + `"`
		}
		return q
	})
}

// --- bundled typefaces -------------------------------------------------------

// deckfonts holds the typefaces written into a deck (woff2, variable
// weight, Latin), under the SIL Open Font License; see its README.
//
//go:embed deckfonts
var deckFontFS embed.FS

type deckFace struct{ file, weight string }

// deckFaces: the bundled typefaces by family name.
var deckFaces = map[string]deckFace{
	"Inter":         {"inter-latin-wght-normal.woff2", "100 900"},
	"Space Grotesk": {"space-grotesk-latin-wght-normal.woff2", "300 700"},
}

// fontFaceCSS is the @font-face rules of the style's bundled typefaces,
// the files inside the rules; "" for a face whose file is not bundled.
func fontFaceCSS(s DeckStyle) string {
	var b strings.Builder
	for _, family := range s.Faces {
		f, ok := deckFaces[family]
		if !ok {
			continue
		}
		raw, err := deckFontFS.ReadFile("deckfonts/" + f.file)
		if err != nil || len(raw) == 0 {
			continue
		}
		fmt.Fprintf(&b, `@font-face{font-family:"%s";font-style:normal;font-weight:%s;font-display:swap;src:url(data:font/woff2;base64,%s) format("woff2")}`,
			family, f.weight, base64.StdEncoding.EncodeToString(raw))
	}
	return b.String()
}

// --- the same style on a dashboard -----------------------------------------------

// DashboardLook is a presentation style as a dashboard wears it: the CSS
// variables of the app's dashboards for the light and the dark theme (the
// style's paper and deep tones), and its bundled typefaces. One style for
// both, so a team's deck and its dashboard look alike.
func DashboardLook(dir, name string) (light, dark, faces string, err error) {
	s, err := findDeckStyle(dir, name)
	if err != nil {
		return "", "", "", err
	}
	c := s.Colors
	vars := func(bg, surface, fg, muted, line, accent string, chart []string) string {
		var b strings.Builder
		fmt.Fprintf(&b, "--db-bg:%s;--surface:%s;--fg:%s;--muted:%s;--border:%s;--mx-accent:%s;--viz-1:%s;--hover:%s;",
			bg, surface, fg, muted, line, accent, accent, mixHex(surface, fg, 0.06))
		for i, col := range chart {
			if i >= 6 {
				break
			}
			fmt.Fprintf(&b, "--viz-%d:%s;", i+1, col)
		}
		b.WriteString("--db-display:" + s.Display + ";--db-body:" + s.Body + ";")
		// the status colours readable on this background, whatever the app's theme
		if luminance(bg) < 0.4 {
			b.WriteString("--warn:#d29922;--error:#f85149;--ok:#3fb950;")
		} else {
			b.WriteString("--warn:#9a6700;--error:#cf222e;--ok:#1a7f37;")
		}
		return b.String()
	}
	light = vars(c["paper"], c["card"], c["ink"], c["soft"], c["line"], c["accent"], s.Chart)
	darkChart := s.ChartDeep
	if len(darkChart) == 0 {
		darkChart = s.Chart
	}
	dark = vars(c["deep"], mixHex(c["deep"], c["on-deep"], 0.07), c["on-deep"], c["on-deep-soft"], mixHex(c["deep"], c["on-deep"], 0.18), c["accent-on-deep"], darkChart)
	return light, dark, fontFaceCSS(s), nil
}
