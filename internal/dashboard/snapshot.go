package dashboard

import (
	"bytes"
	"fmt"
	"html/template"
	"math"
	"strings"
	"time"
)

// PageView is one page's tiles as they are now.
type PageView struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Tiles []TileView `json:"tiles"`
}

// Snapshot is a dashboard as one static HTML file: its pages one after
// another, with their data in it, how old each tile's data is, and no
// script and nothing it loads from elsewhere, so it opens anywhere and
// can be attached to a message. html/template escapes every value.
func Snapshot(d *Dashboard, pages []PageView, at time.Time) (string, error) {
	return SnapshotLook(d, pages, at, "")
}

// SnapshotLook is Snapshot in the dashboard's look (LookCSS): its style's
// colours and typefaces and its own CSS, inside the file.
func SnapshotLook(d *Dashboard, pages []PageView, at time.Time, look string) (string, error) {
	var b bytes.Buffer
	if look != "" && d.Style != "" {
		// the snapshot's own names for the colours, from the style's
		look = StyleScope(d.ID) + "{--bg:var(--db-bg);--ink:var(--fg);--ink2:var(--muted);--line:var(--border);--accent:var(--mx-accent);background:var(--db-bg);color:var(--fg);font-family:var(--db-body)}" + StyleScope(d.ID) + " h1," + StyleScope(d.ID) + " .stat{font-family:var(--db-display)}" + look
	}
	err := snapshotTpl.Execute(&b, map[string]any{"D": d, "Pages": pages, "At": at.Local().Format("Mon Jan 2 2006, 15:04"),
		"Look": template.CSS(strings.ReplaceAll(look, "</", "<\\/"))})
	return b.String(), err
}

// bars draws a chart's points as a simple SVG (columns, or a line for
// line and trend charts), with each label and value written out, so the
// snapshot needs no script to be read.
func bars(pts []Point, kind string) template.HTML {
	if len(pts) == 0 {
		return ""
	}
	const w, h, left, bottom = 640.0, 200.0, 8.0, 34.0
	top := 0.0
	for _, p := range pts {
		top = math.Max(top, p.Value)
	}
	if top <= 0 {
		top = 1
	}
	band := (w - left) / float64(len(pts))
	var s strings.Builder
	fmt.Fprintf(&s, `<svg viewBox="0 0 %.0f %.0f" role="img" class="chart">`, w, h)
	fmt.Fprintf(&s, `<line x1="%.0f" x2="%.0f" y1="%.1f" y2="%.1f" class="axis"/>`, left, w, h-bottom, h-bottom)
	var line strings.Builder
	for i, p := range pts {
		cx := left + band*float64(i) + band/2
		y := (h - bottom - 14) * (p.Value / top)
		top := h - bottom - y
		if kind == "line" || kind == "trend" {
			fmt.Fprintf(&line, "%s%.1f,%.1f", map[bool]string{true: "M", false: " L"}[i == 0], cx, top)
			fmt.Fprintf(&s, `<circle cx="%.1f" cy="%.1f" r="3" class="dot"><title>%s: %s</title></circle>`, cx, top, template.HTMLEscapeString(p.Label), Format(p.Value))
		} else {
			bw := math.Min(28, band*0.7)
			fmt.Fprintf(&s, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="3" class="bar"><title>%s: %s</title></rect>`, cx-bw/2, top, bw, math.Max(y, 0.5), template.HTMLEscapeString(p.Label), Format(p.Value))
		}
		if len(pts) <= 16 || i%((len(pts)+15)/16) == 0 {
			label := p.Label
			if len([]rune(label)) > 12 {
				label = string([]rune(label)[:11]) + "…"
			}
			fmt.Fprintf(&s, `<text x="%.1f" y="%.0f" text-anchor="middle">%s</text>`, cx, h-bottom+14, template.HTMLEscapeString(label))
			fmt.Fprintf(&s, `<text x="%.1f" y="%.1f" text-anchor="middle" class="val">%s</text>`, cx, top-4, Format(p.Value))
		}
	}
	if line.Len() > 0 {
		fmt.Fprintf(&s, `<path d="%s" class="line"/>`, line.String())
	}
	s.WriteString(`</svg>`)
	return template.HTML(s.String()) // every label is escaped above; numbers are formatted
}

// statusColor is a status's colour in a snapshot (the page always shows
// its word and icon too).
var statusColor = map[string]string{"good": "#2da44e", "info": "#0969da", "warning": "#d29922", "serious": "#e16f24", "critical": "#cf222e"}

// picture draws a picture tile for a snapshot: the SVG with its shapes
// coloured (fill, outline, shown or hidden) by a style rule per id, and the
// marks as labels over it. Text, level and rotate layers need the page.
func picture(tile string, p *PictureView) template.HTML {
	if p == nil {
		return ""
	}
	var b strings.Builder
	scope := `.pic[data-pic="` + template.HTMLEscapeString(tile) + `"] `
	b.WriteString("<style>")
	for _, s := range p.Shapes {
		sel := scope + `[id="` + strings.NewReplacer(`"`, "", `\`, "", "<", "", ">", "").Replace(s.ID) + `"]`
		switch {
		case s.Hidden:
			b.WriteString(sel + "{display:none}")
		case s.Status != "" && s.Stroke != nil:
			fmt.Fprintf(&b, "%s{stroke:%s;stroke-width:%.1fpx}", sel, statusColor[s.Status], *s.Stroke)
		case s.Status != "":
			fmt.Fprintf(&b, "%s{fill:%s}", sel, statusColor[s.Status])
		case s.Amount != nil:
			fmt.Fprintf(&b, "%s{fill:var(--accent);fill-opacity:%.2f}", sel, 0.15+0.85**s.Amount)
		}
	}
	b.WriteString("</style>")
	fmt.Fprintf(&b, `<div class="pic" data-pic="%s">`, template.HTMLEscapeString(tile))
	if p.SVG != "" {
		b.WriteString(p.SVG) // cleaned: no scripts, handlers or links out (CleanSVG)
	} else if strings.HasPrefix(p.Image, "data:image/") {
		fmt.Fprintf(&b, `<img src="%s" alt="">`, template.HTMLEscapeString(p.Image))
	}
	for _, m := range p.Marks {
		txt := m.Text
		if m.Status != "" {
			txt = statusIcon[m.Status] + " " + txt
		}
		if m.Kind == "html" {
			fmt.Fprintf(&b, `<span class="mark" style="left:%.1f%%;top:%.1f%%">%s</span>`, m.X, m.Y, m.HTML)
			continue
		}
		if strings.TrimSpace(txt) == "" {
			txt = "●"
		}
		fmt.Fprintf(&b, `<span class="mark %s" style="left:%.1f%%;top:%.1f%%" title="%s">%s</span>`, m.Status, m.X, m.Y, template.HTMLEscapeString(m.Title), template.HTMLEscapeString(txt))
	}
	b.WriteString("</div>")
	return template.HTML(b.String())
}

var snapshotTpl = template.Must(template.New("snap").Funcs(template.FuncMap{
	"picture": picture,
	"safe":    func(s string) template.HTML { return template.HTML(CleanHTML(s)) },
	"bars":    bars,
	"span":    func(w int) int { return max(1, min(w, 12)) },
	"lines":   func(s string) []string { return strings.Split(s, "\n") },
	"tone": func(t string) string {
		if t == "" {
			return "info"
		}
		return t
	},
}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>{{.D.Name}}</title>
<style>
:root{--bg:#f6f7f9;--surface:#fff;--line:#e3e6eb;--ink:#1d2330;--ink2:#5b6474;--accent:#2a78d6;--warn:#b26b00;--warnbg:#fdf3e1;--err:#c2362f;--errbg:#fbe9e8}
@media (prefers-color-scheme:dark){:root{--bg:#14171c;--surface:#1d2128;--line:#2d333d;--ink:#e7eaf0;--ink2:#a7afbd;--accent:#5a9de8;--warn:#e0a23a;--warnbg:#33270f;--err:#ef6b62;--errbg:#3a1a18}}
body{margin:0;background:var(--bg);color:var(--ink);font:14px/1.45 -apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif}
main{max-width:1200px;margin:0 auto;padding:20px}
h1{font-size:22px;margin:0 0 2px}h2{font-size:16px;margin:22px 0 8px}
.sub{color:var(--ink2);font-size:13px}
.grid{display:grid;grid-template-columns:repeat(12,1fr);gap:12px}
.tile{background:var(--surface);border:1px solid var(--line);border-radius:10px;padding:12px 14px;break-inside:avoid}
.tile h3{margin:0 0 6px;font-size:13px;color:var(--ink2)}
.stat{font-size:30px;font-weight:650}
.note{font-size:12px;color:var(--ink2);background:var(--bg);border-radius:6px;padding:5px 8px;margin-top:8px}
.note.warn{color:var(--warn);background:var(--warnbg)}.note.error{color:var(--err);background:var(--errbg)}
table{width:100%;border-collapse:collapse;font-size:12.5px}th{text-align:left;color:var(--ink2);border-bottom:1px solid var(--line);padding:4px 6px}td{border-bottom:1px solid var(--line);padding:4px 6px}
.chart{width:100%;height:auto}.chart text{fill:var(--ink2);font-size:11px}.chart .val{fill:var(--ink)}.bar{fill:var(--accent)}.axis{stroke:var(--line)}.line{fill:none;stroke:var(--accent);stroke-width:2}.dot{fill:var(--accent)}
.pnote{font-size:12.5px;border-left:3px solid var(--accent);padding:2px 8px;margin-top:8px}
.src{font-size:11.5px;color:var(--ink2);margin-top:6px}
.pic{position:relative}.pic svg,.pic img{width:100%;height:auto;display:block}
.mark{position:absolute;transform:translate(-50%,-50%);background:var(--surface);border:1px solid var(--line);border-radius:6px;padding:1px 6px;font-size:11.5px;white-space:nowrap}
.mark.warning{border-color:#d29922}.mark.serious{border-color:#e16f24}.mark.critical{border-color:#cf222e}.mark.good{border-color:#2da44e}
.card dl{display:grid;grid-template-columns:auto 1fr;gap:2px 10px;margin:6px 0 0;font-size:12.5px}.card dt{color:var(--ink2)}.card dd{margin:0}
footer{margin-top:24px;color:var(--ink2);font-size:12px}
@media (max-width:700px){.tile{grid-column:span 12 !important}}
</style>{{if .Look}}<style>{{.Look}}</style>{{end}}</head><body><main class="db-styled snapshot" data-dash="{{.D.ID}}">
<h1>{{.D.Name}}</h1>
<div class="sub">Snapshot of {{.At}}{{with .D.Description}} · {{.}}{{end}}</div>
{{range .Pages}}<h2>{{.Title}}</h2><div class="grid">
{{range .Tiles}}{{if ne .State "hidden"}}<section class="tile" style="grid-column:span {{span .W}}">
<h3>{{if .Title}}{{.Title}}{{else}}{{.FlowName}}{{end}}</h3>
{{if eq .Type "stat"}}{{if .Value}}<div class="stat">{{.Value}}</div>{{end}}
{{else if eq .Type "chart"}}{{bars .Points .Chart}}
{{else if eq .Type "table"}}{{with .Table}}<table><thead><tr>{{range .Columns}}<th>{{.}}</th>{{end}}</tr></thead><tbody>{{range .Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody></table>
<div class="src">{{len .Rows}} of {{.Total}} rows</div>{{end}}
{{else if eq .Type "text"}}<div>{{range lines .Text}}{{.}}<br>{{end}}</div>
{{else if eq .Type "picture"}}{{picture .ID .Picture}}
{{else if eq .Type "html"}}<div class="html">{{safe .HTML}}</div>
{{else if eq .Type "card"}}{{with .Card}}<div class="card"><b>{{.Title}}</b>{{if .Status}} <span class="st {{.Status}}">{{.Status}}</span>{{end}}<dl>{{range .Fields}}<dt>{{index . 0}}</dt><dd>{{index . 1}}</dd>{{end}}</dl></div>{{end}}
{{else if eq .Type "status"}}<table>{{range .Flows}}<tr><td>{{.Name}}</td><td>{{if .Live}}{{.Live.Status}}{{else if .LastState}}{{.LastState}}{{else}}never run{{end}}</td><td>{{if not .LastAt.IsZero}}{{.LastAt.Local.Format "Jan 2 15:04"}}{{end}}</td></tr>{{end}}</table>
{{end}}
{{if .Note}}<div class="note {{tone .Tone}}">{{.Note}}</div>{{end}}
{{range .Notes}}<div class="pnote">{{if .Point}}<b>{{.Point}}:</b> {{end}}{{.Text}}{{if .Author}} <span class="src">— {{.Author}}</span>{{end}}</div>{{end}}
{{if .FlowName}}{{if not .At.IsZero}}<div class="src">{{.FlowName}} · {{.At.Local.Format "Mon Jan 2 15:04"}}</div>{{end}}{{end}}
</section>{{end}}{{end}}
</div>{{end}}
<footer>Made by Workflow Studio. The data is as it was when the snapshot was taken.</footer>
</main></body></html>
`))
