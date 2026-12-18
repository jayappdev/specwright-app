package dashboard

// SVG pictures for picture tiles: cleaned as they come in, so a picture can
// be put into the page as it is (its shapes coloured by data) without
// running anything or reaching anywhere.

import (
	"errors"
	"regexp"
	"sort"
	"strings"
)

var (
	// <style> too: the picture goes into the app's own page, where its CSS
	// would restyle the whole app (hide or relabel an approval dialog)
	svgDropRE = regexp.MustCompile(`(?is)<(script|style|foreignObject|iframe|object|embed|audio|video|handler|listener)\b.*?</(script|style|foreignObject|iframe|object|embed|audio|video|handler|listener)\s*>|<(script|style|foreignObject|iframe|object|embed|audio|video|handler|listener)\b[^>]*/?>`)
	// an attribute may follow a "/" as well as a space: <rect/onclick=…>
	svgOnRE      = regexp.MustCompile(`(?i)[\s/]+on[a-z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	svgHrefRE    = regexp.MustCompile(`(?i)[\s/]+(xlink:href|href)\s*=\s*("([^"]*)"|'([^']*)'|([^\s>"']+))`)
	svgPIRE      = regexp.MustCompile(`(?s)<\?xml.*?\?>|<!DOCTYPE[^>]*(\[.*?\])?\s*>|<!--.*?-->`)
	svgStyleURL  = regexp.MustCompile(`(?i)url\(\s*['"]?\s*(https?:|//|javascript:)[^)]*\)`)
	svgImportRE  = regexp.MustCompile(`(?i)@import[^;]*;?`)
	svgIDRE      = regexp.MustCompile(`\sid\s*=\s*"([^"]+)"|\sid\s*=\s*'([^']+)'`)
	svgSetAttrRE = regexp.MustCompile(`(?is)<(set|animate)\b[^>]*attributeName\s*=\s*["']?(href|xlink:href|on[a-z]+)["']?[^>]*>`)
)

// fixedPosRE: CSS that would lay a picture's part over the whole window.
var fixedPosRE = regexp.MustCompile(`(?i)position\s*:\s*(fixed|sticky)\s*;?`)

// CleanSVG takes out of an SVG what could run or load something: scripts,
// foreign HTML, event handlers, links that are not to its own parts (#id)
// or a picture inside it (data:image), CSS that loads from elsewhere, and
// the XML prolog and DOCTYPE (which can define entities).
func CleanSVG(svg string) string {
	svg = svgPIRE.ReplaceAllString(svg, "")
	svg = svgDropRE.ReplaceAllString(svg, "")
	svg = svgSetAttrRE.ReplaceAllString(svg, "")
	svg = svgOnRE.ReplaceAllString(svg, "")
	svg = svgHrefRE.ReplaceAllStringFunc(svg, func(m string) string {
		sm := svgHrefRE.FindStringSubmatch(m)
		v := strings.TrimSpace(sm[3] + sm[4] + sm[5])
		low := strings.ToLower(v)
		if strings.HasPrefix(v, "#") || strings.HasPrefix(low, "data:image/png") || strings.HasPrefix(low, "data:image/jpeg") || strings.HasPrefix(low, "data:image/gif") || strings.HasPrefix(low, "data:image/webp") {
			return m
		}
		return ""
	})
	svg = svgStyleURL.ReplaceAllString(svg, "none")
	svg = svgImportRE.ReplaceAllString(svg, "")
	svg = fixedPosRE.ReplaceAllString(svg, "")
	if i := strings.Index(strings.ToLower(svg), "<svg"); i > 0 {
		svg = svg[i:]
	}
	return strings.TrimSpace(svg)
}

// SVGIDs lists the ids of an SVG's elements, sorted: what layers can bind to.
func SVGIDs(svg string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, m := range svgIDRE.FindAllStringSubmatch(svg, -1) {
		id := m[1] + m[2]
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// Picture reads one of a dashboard's pictures: an SVG cleaned again (it
// was cleaned when it came in; this holds for one put there by hand), or
// a photo as a data: URL.
func Picture(root, id, name string) (svg, image string, err error) {
	b, err := ReadAsset(root, id, name)
	if err != nil {
		return "", "", errors.New("it is not in the dashboard's folder")
	}
	if strings.HasSuffix(strings.ToLower(name), ".svg") {
		return CleanSVG(string(b)), "", nil
	}
	return "", dataURI(root, id, name), nil
}
