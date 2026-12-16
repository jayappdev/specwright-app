package dashboard

// A dashboard's look: a presentation style's colours and typefaces (one
// style for both, so a team's deck and its dashboard look alike), and CSS
// of the person's own, cleaned when it is saved and scoped to the
// dashboard when it is shown, so it can change the tiles and nothing else.

import (
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/fsutil"
)

// AssetDir is the folder of a dashboard's own files: its CSS, the fonts
// and pictures that CSS uses, and the pictures of picture tiles.
func AssetDir(root, id string) string { return apphome.ProjectDir(root, "dashboards", "assets", id) }

// CustomCSSFile is the dashboard's own CSS, in its asset folder.
const CustomCSSFile = "custom.css"

// Asset kinds and the files each takes.
var assetExts = map[string][]string{
	"css":     {".css"},
	"font":    {".woff2", ".woff", ".ttf", ".otf"},
	"picture": {".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp"},
}

// MaxAsset is the largest file a dashboard takes in.
const MaxAsset = 8 << 20

// assetNameRE: the names an asset is saved under (lower case, no folders).
var assetNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,79}$`)

// AssetName is a file's name as an asset: lower case, safe characters.
func AssetName(name string) string {
	name = strings.ToLower(filepath.Base(name))
	var b strings.Builder
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '.', c == '-', c == '_':
			b.WriteRune(c)
		default:
			b.WriteByte('-')
		}
	}
	s := strings.TrimLeft(b.String(), "-._")
	if len(s) > 80 {
		ext := filepath.Ext(s)
		s = s[:80-len(ext)] + ext
	}
	return s
}

// AssetKind says what kind of asset a file name is ("" for none).
func AssetKind(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	for k, exts := range assetExts {
		if slices.Contains(exts, ext) {
			return k
		}
	}
	return ""
}

// ReadAsset reads one of a dashboard's assets.
func ReadAsset(root, id, name string) ([]byte, error) {
	if !dashboardIDRE.MatchString(id) || !assetNameRE.MatchString(name) {
		return nil, fmt.Errorf("no file %q", name)
	}
	return os.ReadFile(filepath.Join(AssetDir(root, id), name))
}

// WriteAsset saves one of a dashboard's assets.
func WriteAsset(root, id, name string, b []byte) error {
	if !dashboardIDRE.MatchString(id) || !assetNameRE.MatchString(name) {
		return fmt.Errorf("%q cannot be a file name", name)
	}
	if len(b) > MaxAsset {
		return fmt.Errorf("%s is larger than %d MB", name, MaxAsset>>20)
	}
	dir := AssetDir(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(filepath.Join(dir, name), b, 0o644)
}

// Assets lists a dashboard's files of a kind ("" for all), by name.
func Assets(root, id, kind string) []string {
	ents, _ := os.ReadDir(AssetDir(root, id))
	out := []string{}
	for _, e := range ents {
		if e.IsDir() || e.Name() == CustomCSSFile || (kind != "" && AssetKind(e.Name()) != kind) {
			continue
		}
		out = append(out, e.Name())
	}
	return out
}

// dataURI is an asset as a data: URL ("" when it cannot be read).
func dataURI(root, id, name string) string {
	b, err := ReadAsset(root, id, name)
	if err != nil {
		return ""
	}
	typ := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	switch strings.ToLower(filepath.Ext(name)) {
	case ".woff2":
		typ = "font/woff2"
	case ".woff":
		typ = "font/woff"
	case ".ttf":
		typ = "font/ttf"
	case ".otf":
		typ = "font/otf"
	case ".svg":
		typ = "image/svg+xml"
	}
	if typ == "" {
		typ = "application/octet-stream"
	}
	return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(b)
}

var (
	cssCommentRE = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssURLRE     = regexp.MustCompile(`(?i)url\(\s*(['"]?)([^'")]*)(['"]?)\s*\)`)
	cssImportRE  = regexp.MustCompile(`(?i)@import[^;]*;?`)
	cssBadRE     = regexp.MustCompile(`(?i)(expression\s*\(|javascript:|vbscript:|behavior\s*:|-moz-binding)`)
	cssFixedRE   = regexp.MustCompile(`(?i)position\s*:\s*fixed`)
	cssRemoteRE  = regexp.MustCompile(`(?i)\b(https?|ftp|file):[^\s;)'"]*|(^|[\s(,'"])//[^\s;)'"]+`)
	cssEscapeRE  = regexp.MustCompile(`\\[0-9a-fA-F]{1,6}\s?|\\.`)
)

// CleanCSS makes CSS safe to keep: no @import, nothing fetched from
// elsewhere (a url() must be a data: URL or the name of one of the
// dashboard's own files, which has resolve say yes to), no script-like
// values, and no position: fixed (it would cover the app around the
// dashboard). It returns the CSS and, in words, what it removed.
func CleanCSS(css string, resolve func(name string) bool) (string, []string) {
	var removed []string
	note := func(s string) {
		if !slices.Contains(removed, s) {
			removed = append(removed, s)
		}
	}
	css = cssCommentRE.ReplaceAllString(css, "")
	if cssEscapeRE.MatchString(css) {
		// CSS escapes can spell url( or expression( so a filter misses
		// them; a dashboard's CSS has no need of them
		css = cssEscapeRE.ReplaceAllString(css, "")
		note("backslash escapes")
	}
	if cssImportRE.MatchString(css) {
		css = cssImportRE.ReplaceAllString(css, "")
		note("@import (the dashboard loads nothing from elsewhere)")
	}
	css = cssURLRE.ReplaceAllStringFunc(css, func(m string) string {
		u := strings.TrimSpace(cssURLRE.FindStringSubmatch(m)[2])
		switch {
		case strings.HasPrefix(strings.ToLower(u), "data:image/"), strings.HasPrefix(strings.ToLower(u), "data:font/"), strings.HasPrefix(strings.ToLower(u), "data:application/font"):
			return m
		case resolve != nil && assetNameRE.MatchString(AssetName(u)) && resolve(AssetName(u)):
			return `url("` + AssetName(u) + `")`
		}
		note("links to files outside the dashboard (" + textClip(u, 60) + ")")
		return "none"
	})
	if cssRemoteRE.MatchString(css) {
		css = cssRemoteRE.ReplaceAllString(css, "$2")
		note("links to files outside the dashboard")
	}
	if cssBadRE.MatchString(css) {
		css = cssBadRE.ReplaceAllString(css, "/*removed*/")
		note("script-like values (expression, javascript:, behavior)")
	}
	if cssFixedRE.MatchString(css) {
		css = cssFixedRE.ReplaceAllString(css, "position: absolute")
		note("position: fixed (made absolute, inside the dashboard)")
	}
	if strings.Count(css, "{") != strings.Count(css, "}") {
		note("an unclosed { or } (the rules after it may not apply)")
	}
	if strings.Contains(strings.ToLower(css), "</style") {
		css = strings.ReplaceAll(strings.ReplaceAll(css, "</style", ""), "</STYLE", "")
		note("</style>")
	}
	return strings.TrimSpace(css), removed
}

func textClip(s string, n int) string {
	if len([]rune(s)) > n {
		return string([]rune(s)[:n]) + "…"
	}
	return s
}

// ScopeCSS puts every rule of css under scope (a selector), so it can only
// reach inside the dashboard: ":root", "html" and "body" become the scope
// itself. Rules inside @media, @supports and @container are scoped too;
// @font-face and @keyframes are kept as they are.
func ScopeCSS(css, scope string) string {
	var b strings.Builder
	scopeBlock(&b, css, scope)
	return b.String()
}

func scopeBlock(b *strings.Builder, css, scope string) {
	i := 0
	for i < len(css) {
		open := strings.IndexByte(css[i:], '{')
		if open < 0 {
			return // text after the last rule: not a rule
		}
		sel := strings.TrimSpace(css[i : i+open])
		// the block's end, counting nested braces
		depth, j := 0, i+open
		for ; j < len(css); j++ {
			if css[j] == '{' {
				depth++
			} else if css[j] == '}' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if j >= len(css) {
			j = len(css) - 1
		}
		body := css[i+open+1 : j]
		lower := strings.ToLower(sel)
		switch {
		case strings.HasPrefix(lower, "@media"), strings.HasPrefix(lower, "@supports"), strings.HasPrefix(lower, "@container"), strings.HasPrefix(lower, "@layer"):
			b.WriteString(sel + "{")
			scopeBlock(b, body, scope)
			b.WriteString("}")
		case strings.HasPrefix(lower, "@font-face"), strings.HasPrefix(lower, "@keyframes"), strings.HasPrefix(lower, "@-webkit-keyframes"):
			b.WriteString(sel + "{" + body + "}")
		case strings.HasPrefix(lower, "@"):
			// other at-rules (@page, @namespace…) have no place in a dashboard
		default:
			var parts []string
			for _, s := range strings.Split(sel, ",") {
				s = strings.TrimSpace(s)
				if s == "" {
					continue
				}
				switch low := strings.ToLower(s); {
				case low == ":root" || low == "html" || low == "body" || low == "*":
					if low == "*" {
						parts = append(parts, scope+" *")
					} else {
						parts = append(parts, scope)
					}
				case strings.HasPrefix(low, "html ") || strings.HasPrefix(low, "body ") || strings.HasPrefix(low, ":root "):
					parts = append(parts, scope+" "+strings.TrimSpace(s[strings.IndexByte(s, ' '):]))
				default:
					parts = append(parts, scope+" "+s)
				}
			}
			if len(parts) > 0 {
				b.WriteString(strings.Join(parts, ",") + "{" + body + "}")
			}
		}
		i = j + 1
	}
}

// inlineURLs puts the dashboard's own files into its CSS as data: URLs, so
// the page (and a snapshot of it) needs nothing else.
func inlineURLs(root, id, css string) string {
	return cssURLRE.ReplaceAllStringFunc(css, func(m string) string {
		u := cssURLRE.FindStringSubmatch(m)[2]
		if strings.HasPrefix(u, "data:") {
			return m
		}
		if d := dataURI(root, id, u); d != "" {
			return `url("` + d + `")`
		}
		return "none"
	})
}

// SaveCustomCSS cleans css and keeps it as the dashboard's own CSS ("" removes
// it). It returns the CSS kept and what was removed.
func SaveCustomCSS(root, id, css string) (string, []string, error) {
	if !dashboardIDRE.MatchString(id) {
		return "", nil, fmt.Errorf("no dashboard %q", id)
	}
	path := filepath.Join(AssetDir(root, id), CustomCSSFile)
	if strings.TrimSpace(css) == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", nil, err
		}
		return "", nil, nil
	}
	have := map[string]bool{}
	for _, n := range Assets(root, id, "") {
		have[n] = true
	}
	clean, removed := CleanCSS(css, func(name string) bool { return have[name] })
	if len(clean) > 512<<10 {
		return "", nil, errors.New("the CSS is larger than 512 KB")
	}
	if err := WriteAsset(root, id, CustomCSSFile, []byte(clean)); err != nil {
		return "", nil, err
	}
	return clean, removed, nil
}

// CustomCSS is the dashboard's own CSS, as saved ("" for none).
func CustomCSS(root, id string) string {
	b, err := ReadAsset(root, id, CustomCSSFile)
	if err != nil {
		return ""
	}
	return string(b)
}

// StyleScope is the selector a dashboard's CSS is scoped to.
func StyleScope(id string) string { return `.db-styled[data-dash="` + id + `"]` }

// LookCSS is everything a dashboard's look needs as one stylesheet: the
// style's colours (light, and its dark tone when the app is dark) and
// typefaces, and the dashboard's own CSS, scoped to it, with its files
// inside. tokens, darkTokens and faces come from the presentation style
// ("" for none: the app's own look).
func LookCSS(root string, d *Dashboard, tokens, darkTokens, faces string) string {
	scope := StyleScope(d.ID)
	var b strings.Builder
	b.WriteString(faces)
	if tokens != "" {
		b.WriteString(scope + "{" + tokens + "}")
	}
	if darkTokens != "" {
		b.WriteString(`html[data-mode="dark"] ` + scope + "{" + darkTokens + "}")
		b.WriteString(`@media (prefers-color-scheme:dark){` + scope + `.snapshot{` + darkTokens + "}}")
	}
	if css := CustomCSS(root, d.ID); css != "" {
		b.WriteString(ScopeCSS(inlineURLs(root, d.ID, css), scope))
	}
	return b.String()
}

// ClassNames are the names a dashboard's own CSS can style, for the style
// editor's list.
var ClassNames = [][2]string{
	{".db-tile", "every tile"},
	{".db-t-stat, .db-t-table, .db-t-chart, .db-t-text, .db-t-picture, .db-t-html, .db-t-card, .db-t-status", "tiles of one kind"},
	{`[data-tile="t1"]`, "one tile, by its id"},
	{".db-tile-head h3", "a tile's title"},
	{".db-stat-value", "a stat's number"},
	{".db-change", "a stat's change since the run before"},
	{".db-table th, .db-table td", "table headings and cells"},
	{".db-text", "a text tile's words"},
	{".db-note", "the line that says why data is missing or old"},
	{".db-pages", "the page tabs"},
}
