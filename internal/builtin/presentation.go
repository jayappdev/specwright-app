package builtin

// presentation: an HTML slide deck from a list of slides (or Markdown), in
// one of the deck styles below. One self-contained page, saved under
// out/presentations: every slide is visible on a scrolling page with no
// script (how FlowWright shows it, and how it prints, a slide per page);
// opened in a browser, Present shows one slide at a time, moved with the
// arrow keys.
//
// The slide rules are those of a 1920×1080 canvas (1440×1080 for 4:3):
// 128px margins, no text under 24px, one footer row 64px from the bottom,
// one type scale, two background tones and an accent tone. The CSS below
// is written in canvas pixels with the unit `q` ("128q"), which deckCSS
// turns into calc(128*var(--u)); --u is one canvas pixel at the size the
// slide is drawn, so a deck scales with no script.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DeckMarker is on every presentation page.
const DeckMarker = `data-flowwright-deck="1"`

const maxSlides = 80

// DeckStyle is one look for a presentation: its colours and typefaces as
// CSS variables. To add a style, add an entry to deckStyles: the layouts
// are shared, so a style is only its tokens.
type DeckStyle struct {
	Name  string
	About string
	// Tokens: --paper --ink --soft --accent --on-accent --line --card (the
	// light tone), --deep --on-deep --on-deep-soft --accent-on-deep (the
	// dark tone), --stage --on-stage (the page around the slides),
	// --font-display --font-body.
	Tokens string
	// WebFonts is the stylesheet of the style's typefaces, linked only
	// when the call asks for web_fonts; without it the font stacks fall
	// back to the computer's own.
	WebFonts string
}

// deckStyles: the first is the default.
var deckStyles = []DeckStyle{
	{
		Name:  "studio",
		About: "off-white and deep navy with a teal accent; Space Grotesk headings over Inter",
		Tokens: `--paper:#fbfbf8;--ink:#0f2a3d;--soft:#4a5568;--accent:#2b7a78;--on-accent:#fbfbf8;--line:#e3e6e4;--card:#ffffff;` +
			`--deep:#0f2a3d;--on-deep:#fbfbf8;--on-deep-soft:#a9bac6;--accent-on-deep:#7fd1c7;` +
			`--stage:#e9ebe6;--on-stage:#3a4650;` +
			`--font-display:"Space Grotesk","Avenir Next","Segoe UI",system-ui,sans-serif;--font-body:Inter,-apple-system,"Segoe UI",Helvetica,Arial,sans-serif`,
		WebFonts: "https://fonts.googleapis.com/css2?family=Inter:wght@400;600&family=Space+Grotesk:wght@500;600&display=swap",
	},
	{
		Name:  "midnight",
		About: "the studio layouts on charcoal with an amber accent, for a dark room",
		Tokens: `--paper:#161b22;--ink:#eef1ee;--soft:#a3adb8;--accent:#f2a65a;--on-accent:#161b22;--line:#2b333d;--card:#1d242d;` +
			`--deep:#0d1117;--on-deep:#eef1ee;--on-deep-soft:#a3adb8;--accent-on-deep:#f2a65a;` +
			`--stage:#07090c;--on-stage:#a3adb8;` +
			`--font-display:"Space Grotesk","Avenir Next","Segoe UI",system-ui,sans-serif;--font-body:Inter,-apple-system,"Segoe UI",Helvetica,Arial,sans-serif`,
		WebFonts: "https://fonts.googleapis.com/css2?family=Inter:wght@400;600&family=Space+Grotesk:wght@500;600&display=swap",
	},
	{
		Name:  "plain",
		About: "the greys and blue of FlowWright's tables and dashboards, in the computer's own typeface",
		Tokens: `--paper:#f6f8fa;--ink:#1f2328;--soft:#57606a;--accent:#0969da;--on-accent:#ffffff;--line:#d0d7de;--card:#ffffff;` +
			`--deep:#24292f;--on-deep:#f6f8fa;--on-deep-soft:#b1bac4;--accent-on-deep:#79c0ff;` +
			`--stage:#e6eaee;--on-stage:#424a53;` +
			`--font-display:-apple-system,"Segoe UI",Helvetica,Arial,sans-serif;--font-body:-apple-system,"Segoe UI",Helvetica,Arial,sans-serif`,
	},
}

// DeckStyles lists the presentation styles, the default first.
func DeckStyles() []DeckStyle { return deckStyles }

func deckStyleNames() []string {
	var out []string
	for _, s := range deckStyles {
		out = append(out, s.Name)
	}
	return out
}

func deckStyle(name string) (DeckStyle, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return deckStyles[0], nil
	}
	for _, s := range deckStyles {
		if s.Name == name {
			return s, nil
		}
	}
	return DeckStyle{}, fmt.Errorf("unknown style %q: use one of %s", name, strings.Join(deckStyleNames(), ", "))
}

// the layouts and what each is for (also the order they are documented in)
var deckLayouts = []string{"cover", "section", "statement", "content", "cards", "stats", "quote", "panel"}

type deckCard struct{ title, text string }

type deckStat struct{ value, label string }

// a slide, ready to draw
type deckSlide struct {
	layout, tone             string
	eyebrow, title, subtitle string
	text                     string // Markdown
	bullets                  []string
	cards                    []deckCard
	stats                    []deckStat
	quote, by                string
	panel                    string // an earlier step's output
	source, notes            string
}

// DeckSpec is what the presentation tool lays out.
type DeckSpec struct {
	Title    string
	Style    DeckStyle
	Wide     bool // 16:9 (false: 4:3)
	WebFonts bool
	Slides   []deckSlide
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

// pairs reads cards or stats: objects, or plain strings (the first field).
func pairs(v any, first, second []string) [][2]string {
	if t, ok := v.(string); ok && strings.HasPrefix(strings.TrimSpace(t), "[") {
		var x any
		if json.Unmarshal([]byte(t), &x) == nil {
			v = x
		}
	}
	list, _ := v.([]any)
	var out [][2]string
	for _, e := range list {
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

// slideOf turns one slide object into a slide; first: it opens the deck.
func slideOf(m map[string]any, first bool) (deckSlide, error) {
	a := args(m)
	if src := a.str("markdown"); strings.TrimSpace(src) != "" && len(m) == 1 {
		return slideFromMarkdown(src, first), nil
	}
	t := strings.TrimSpace
	s := deckSlide{
		eyebrow: t(a.str("eyebrow")), title: t(a.str("title")), subtitle: t(a.str("subtitle")),
		text: t(firstStr(a.str("text"), a.str("markdown"))), bullets: strList(m["bullets"]),
		quote: t(a.str("quote")), by: t(a.str("by")), panel: t(a.str("panel")),
		source: t(a.str("source")), notes: t(a.str("notes")), tone: deckTone(a.str("tone")),
	}
	for _, p := range pairs(m["cards"], []string{"title", "name", "label"}, []string{"text", "body", "description"}) {
		s.cards = append(s.cards, deckCard{p[0], p[1]})
	}
	for _, p := range pairs(m["stats"], []string{"value", "number"}, []string{"label", "caption", "name"}) {
		s.stats = append(s.stats, deckStat{p[0], p[1]})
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
	body := s.text != "" || len(s.bullets) > 0
	if s.layout == "" {
		switch {
		case s.quote != "":
			s.layout = "quote"
		case len(s.stats) > 0:
			s.layout = "stats"
		case len(s.cards) > 0:
			s.layout = "cards"
		case s.panel != "":
			s.layout = "panel"
		case body:
			s.layout = "content"
		case first:
			s.layout = "cover"
		default:
			s.layout = "statement"
		}
	}
	if s.tone == "" {
		s.tone = map[string]string{"cover": "ink", "section": "ink", "statement": "accent"}[s.layout]
		if s.tone == "" {
			s.tone = "paper"
		}
	}
}

var (
	deckBreakRE   = regexp.MustCompile(`(?m)^[ \t]*-{3,}[ \t]*$`)
	deckHeadingRE = regexp.MustCompile(`^(#{1,3})[ \t]+(.+?)[ \t#]*$`)
	deckNotesRE   = regexp.MustCompile(`(?im)^notes?:[ \t]*`)
	deckSourceRE  = regexp.MustCompile(`(?i)^source:[ \t]*(.+)$`)
)

// slideFromMarkdown reads one slide written as Markdown: a heading (its
// title), then the body; "Notes:" starts the speaker notes and a last
// line "Source: …" is the footer. A slide that is only a quote (> …) is
// a quote slide, and a line "— name" under it is who said it.
func slideFromMarkdown(src string, first bool) deckSlide {
	var s deckSlide
	src = strings.ReplaceAll(src, "\r\n", "\n")
	if loc := deckNotesRE.FindStringIndex(src); loc != nil {
		s.notes = strings.TrimSpace(src[loc[1]:])
		src = src[:loc[0]]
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
	for _, l := range strings.Split(rest, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, ">"):
			quote = append(quote, strings.TrimSpace(strings.TrimPrefix(l, ">")))
		case l == "":
		case len(quote) > 0 && s.by == "" && (strings.HasPrefix(l, "—") || strings.HasPrefix(l, "--")):
			s.by = strings.TrimSpace(strings.TrimLeft(l, "—- "))
		default:
			quoted = false
		}
	}
	switch {
	case quoted && len(quote) > 0:
		s.quote = strings.TrimSpace(strings.Join(quote, " "))
		if s.title != "" { // a heading over a quote names the slide
			s.eyebrow, s.title = s.title, ""
		}
	case level == 1:
		// "# Title" opens the deck or a part of it; what follows is its subtitle
		s.by = ""
		s.layout = "section"
		if first {
			s.layout = "cover"
		}
		s.subtitle = strings.Join(strings.Fields(rest), " ")
	case s.title == "" && rest != "" && !strings.Contains(rest, "\n") && len(rest) <= 140 && !strings.ContainsAny(rest[:1], "-*+|`"):
		s.by = ""
		s.title = rest // one plain line: a statement
	default:
		s.by = ""
		s.text = rest
	}
	finishSlide(&s, first)
	return s
}

func parseDeck(a args) (DeckSpec, error) {
	d := DeckSpec{Title: strings.TrimSpace(a.str("title")), Wide: true, WebFonts: a.flag("web_fonts")}
	var err error
	if d.Style, err = deckStyle(a.str("style")); err != nil {
		return d, err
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
		s, err := slideOf(m, len(d.Slides) == 0)
		if err != nil {
			return d, fmt.Errorf("slide %d: %v", len(d.Slides)+1, err)
		}
		d.Slides = append(d.Slides, s)
	}
	for _, chunk := range deckBreakRE.Split(a.str("markdown"), -1) {
		if strings.TrimSpace(chunk) != "" {
			d.Slides = append(d.Slides, slideFromMarkdown(chunk, len(d.Slides) == 0))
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
	return d, nil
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
.slide h1{font-size:120q;line-height:1.05;letter-spacing:-2q}
.slide h2{font-size:72q;line-height:1.1;letter-spacing:-1q}
.slide h3{font-size:36q;line-height:1.2;font-weight:600}
.eyebrow{font-size:24q;font-weight:600;letter-spacing:3q;text-transform:uppercase;color:var(--hi)}
.sub{font-size:40q;line-height:1.3;color:var(--muted);max-width:1400q}
.body{display:flex;flex-direction:column;gap:20q;max-width:1400q}
.body ul,.body ol{padding-left:44q;display:flex;flex-direction:column;gap:14q}
.body li::marker{color:var(--hi)}
.body a{color:var(--hi)}
.body strong{font-weight:600}
.body code{font:.85em ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;background:var(--tile);padding:.1em .35em;border-radius:6q}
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
.n4 .stat .num{font-size:96q}
.l-cover,.l-statement,.l-quote{justify-content:center}
.l-cover{gap:32q}
.l-cover .by{position:absolute;left:128q;bottom:64q;font-size:24q;line-height:1;color:var(--muted)}
.l-section{justify-content:flex-end}
.l-section h2{font-size:96q}
.l-statement h2{font-size:104q;line-height:1.08;max-width:1500q}
.l-quote{gap:48q}
.l-quote blockquote{font-family:var(--font-display);font-size:64q;line-height:1.2;font-weight:500;border-left:6q solid var(--hi);padding-left:48q;max-width:1500q;text-wrap:balance}
.l-quote .by{font-size:28q;color:var(--muted);padding-left:54q}
.panel{flex:1;min-height:0;display:flex;align-items:center;justify-content:center;background:#fff;color:#1f2328;border:max(1px,1q) solid var(--rule);border-radius:16q;padding:24q;overflow:hidden}
.panel svg{width:100%;height:100%}
.panel .sw-table-wrap,.panel .md,.panel .html,.panel pre{align-self:flex-start;width:100%;font-size:26q}
.panel table.sw-table{font-size:24q;width:100%}
.panel .sw-table caption{font-size:26q}
.panel .sw-table caption small{font-size:20q}
.panel .sw-table th,.panel .sw-table td{padding:10q 20q}
.panel pre{white-space:pre-wrap;font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}
.has-source{padding-bottom:160q}
.source{position:absolute;left:128q;right:320q;bottom:64q;font-size:24q;line-height:1;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.notes{width:var(--w);margin-top:-10px;font-size:13px;line-height:1.5}
.notes summary{cursor:pointer;font-weight:600}
.notes p{margin:6px 0 0;max-width:80ch;white-space:pre-wrap}
body.present{background:#000;overflow:hidden}
body.present .bar,body.present .notes{display:none}
body.present .deck{--w:min(100vw,100vh*var(--ar));height:100vh;justify-content:center;padding:0;gap:0}
body.present .slide{display:none;border-radius:0;box-shadow:none;cursor:pointer}
body.present .slide.on{display:flex}
@media print{
body{background:none}
.bar,.notes{display:none!important}
.deck{--w:100vw;padding:0;gap:0}
.slide{border-radius:0;box-shadow:none;break-after:page;break-inside:avoid}
}
`

var deckUnitRE = regexp.MustCompile(`(-?\d+(?:\.\d+)?)q\b`)

// deckCSS is deckCSSSource with every canvas pixel (128q) as a length
// that follows the slide's drawn size.
var deckCSS = deckUnitRE.ReplaceAllString(deckCSSSource, "calc($1*var(--u))")

// deckJS: Present (one slide at a time, full screen where allowed) for a
// deck opened in a browser. FlowWright's own view runs no script and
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

func writeSlide(b *strings.Builder, s deckSlide, n int) {
	esc := html.EscapeString
	cls := "slide l-" + s.layout + " tone-" + s.tone
	footer := s.source
	if s.layout == "cover" {
		footer = ""
	}
	if footer != "" {
		cls += " has-source"
	}
	fmt.Fprintf(b, `<section class="%s" id="slide-%d" data-n="%d">`, cls, n, n)
	if s.eyebrow != "" {
		b.WriteString(`<p class="eyebrow">` + esc(s.eyebrow) + `</p>`)
	}
	heading := "h2"
	if s.layout == "cover" {
		heading = "h1"
	}
	if s.title != "" {
		b.WriteString("<" + heading + ">" + esc(s.title) + "</" + heading + ">")
	}
	if s.subtitle != "" {
		b.WriteString(`<p class="sub">` + esc(s.subtitle) + `</p>`)
	}
	if s.quote != "" {
		b.WriteString(`<blockquote>` + esc(s.quote) + `</blockquote>`)
	}
	if s.by != "" {
		b.WriteString(`<p class="by">` + esc(s.by) + `</p>`)
	}
	if s.text != "" || len(s.bullets) > 0 {
		b.WriteString(`<div class="body">`)
		if s.text != "" {
			b.WriteString(deckMD(s.text))
		}
		if len(s.bullets) > 0 {
			b.WriteString("<ul>")
			for _, li := range s.bullets {
				b.WriteString("<li>" + esc(li) + "</li>")
			}
			b.WriteString("</ul>")
		}
		b.WriteString(`</div>`)
	}
	grid := func(n int) {
		cols := n
		if n > 4 { // more than a row holds: rows of three
			cols = 3
		}
		fmt.Fprintf(b, `<div class="grid n%d" style="--n:%d">`, cols, cols)
	}
	if len(s.stats) > 0 {
		grid(len(s.stats))
		for _, st := range s.stats {
			b.WriteString(`<div class="card stat"><p class="num">` + esc(st.value) + `</p>`)
			if st.label != "" {
				b.WriteString(`<p class="cap">` + esc(st.label) + `</p>`)
			}
			b.WriteString(`</div>`)
		}
		b.WriteString(`</div>`)
	}
	if len(s.cards) > 0 {
		grid(len(s.cards))
		for _, c := range s.cards {
			b.WriteString(`<div class="card">`)
			if c.title != "" {
				b.WriteString(`<h3>` + esc(c.title) + `</h3>`)
			}
			if c.text != "" {
				b.WriteString(`<p>` + esc(c.text) + `</p>`)
			}
			b.WriteString(`</div>`)
		}
		b.WriteString(`</div>`)
	}
	if s.panel != "" {
		// a chart, table, rows, Markdown or text from an earlier step, as on a dashboard
		b.WriteString(`<div class="panel">` + makePanel(s.panel).body + `</div>`)
	}
	if footer != "" {
		b.WriteString(`<p class="source">` + esc(footer) + `</p>`)
	}
	b.WriteString("</section>\n")
	if s.notes != "" {
		b.WriteString(`<details class="notes"><summary>Speaker notes, slide ` + strconv.Itoa(n) + `</summary><p>` + esc(s.notes) + `</p></details>` + "\n")
	}
}

// DeckPage lays the slides out as one HTML page.
func DeckPage(d DeckSpec) string {
	var b strings.Builder
	esc := html.EscapeString
	b.WriteString("<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>" + esc(d.Title) + "</title>")
	if d.WebFonts && d.Style.WebFonts != "" {
		b.WriteString(`<link rel="stylesheet" href="` + esc(d.Style.WebFonts) + `">`)
	}
	page, ratio := "13.333in 7.5in", ""
	if !d.Wide {
		page, ratio = "10in 7.5in", " r43"
	}
	// TableCSS first: the deck's own rules size a table for a slide
	fmt.Fprintf(&b, "<style>:root{%s}%s%s@page{size:%s;margin:0}</style></head>\n", d.Style.Tokens, TableCSS, deckCSS, page)
	fmt.Fprintf(&b, "<body %s data-style=\"%s\">\n", DeckMarker, esc(d.Style.Name))
	fmt.Fprintf(&b, "<div class=\"bar\"><b>%s</b><span>%d slides · P to present, arrow keys to move, Esc to leave</span><button type=\"button\" id=\"present\">Present</button></div>\n", esc(d.Title), len(d.Slides))
	b.WriteString(`<main class="deck` + ratio + `">` + "\n")
	for i, s := range d.Slides {
		writeSlide(&b, s, i+1)
	}
	b.WriteString("</main>\n" + deckJS + "\n</body></html>\n")
	return b.String()
}

func presentationTool(_ context.Context, b *Box, a args) (string, error) {
	d, err := parseDeck(a)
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

// PreviewPresentation lays the deck out without saving it.
func PreviewPresentation(raw map[string]any) (string, error) {
	d, err := parseDeck(args(raw))
	if err != nil {
		return "", err
	}
	return DeckPage(d), nil
}
