package builtin

// html_extract: fields from a web page by CSS selector, as JSON, the same
// way every run and with no AI (N12). The page is fetched like
// fetch_webpage (the same network guard and proxy), or given as HTML text
// or a workspace file. A selector that matches nothing at all is an error
// unless allow_empty is set, so a page whose layout changed fails the step
// instead of quietly giving nothing.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"

	"golang.org/x/net/html"

	"workflowstudio/internal/htmlsel"
)

const (
	extractDefaultItems = 500
	extractMaxItems     = 5000
)

// extractField is one field: its selector and what to take from the match.
type extractField struct {
	name string
	sel  *htmlsel.Selector
	take string // "text", "html" or an attribute's name
	self bool   // the selector is "." or empty with an @: the item itself
}

func htmlExtract(ctx context.Context, b *Box, a args) (string, error) {
	fields, err := extractFields(a["fields"])
	if err != nil {
		return "", err
	}
	page, base, err := extractSource(ctx, b, a)
	if err != nil {
		return "", err
	}
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return "", fmt.Errorf("the page is not readable HTML: %v", err)
	}
	if bh := baseHref(doc); bh != "" && base != nil {
		if u, err := base.Parse(bh); err == nil {
			base = u
		}
	}
	all := a.flag("all")
	allowEmpty := a.flag("allow_empty")
	var out any
	if is := strings.TrimSpace(a.str("items")); is != "" {
		sel, err := htmlsel.Compile(is)
		if err != nil {
			return "", fmt.Errorf("items: %v", err)
		}
		limit := a.num("limit", extractDefaultItems, 1, extractMaxItems)
		nodes := sel.All(doc)
		if len(nodes) == 0 && !allowEmpty {
			return "", fmt.Errorf("no element on the page matches items %q: the page may have changed, or it builds its content with JavaScript (fetch it with format=raw to see what was sent); set allow_empty if none is a valid answer", is)
		}
		rows := make([]map[string]any, 0, min(len(nodes), limit))
		for _, n := range nodes[:min(len(nodes), limit)] {
			rows = append(rows, extractFrom(n, fields, all, base))
		}
		if !allowEmpty && len(rows) > 0 {
			if f := emptyField(rows, fields); f != "" {
				return "", fmt.Errorf("field %q matched nothing in any of the %d items: check its selector (it is looked for inside each item); set allow_empty if that is expected", f, len(rows))
			}
		}
		out = rows
	} else {
		row := extractFrom(doc, fields, all, base)
		if !allowEmpty {
			if f := emptyField([]map[string]any{row}, fields); f != "" {
				return "", fmt.Errorf("field %q matched nothing on the page: the page may have changed, or it builds its content with JavaScript; set allow_empty if that is expected", f)
			}
		}
		out = row
	}
	// HTML is left as it is (<a>, not \u003ca\u003e): it is read by people and the AI
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return "", err
	}
	return strings.TrimSpace(buf.String()), nil
}

// extractFields reads fields: {"name": "selector", "link": "a @href"}.
func extractFields(v any) ([]extractField, error) {
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		return nil, errors.New(`give "fields": names with CSS selectors, e.g. {"title": "h1", "price": ".price", "link": "a.more @href"}`)
	}
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	var out []extractField
	for _, name := range names {
		spec, ok := m[name].(string)
		if !ok {
			return nil, fmt.Errorf("field %q: give a selector as text, e.g. \"h1\" or \"a @href\"", name)
		}
		f := extractField{name: name, take: "text"}
		spec = strings.TrimSpace(spec)
		if i := strings.LastIndex(spec, "@"); i >= 0 && !strings.ContainsAny(spec[i:], "]\"'") {
			f.take = strings.ToLower(strings.TrimSpace(spec[i+1:]))
			spec = strings.TrimSpace(spec[:i])
			if f.take == "" {
				return nil, fmt.Errorf("field %q: name an attribute after @ (e.g. @href), or @text or @html", name)
			}
		}
		if spec == "" || spec == "." {
			f.self = true
		} else {
			sel, err := htmlsel.Compile(spec)
			if err != nil {
				return nil, fmt.Errorf("field %q: %v", name, err)
			}
			f.sel = sel
		}
		out = append(out, f)
	}
	return out, nil
}

// extractSource is the page's HTML, from url, html or path, and the address
// relative links are resolved against (nil when there is none).
func extractSource(ctx context.Context, b *Box, a args) (string, *url.URL, error) {
	given := 0
	for _, k := range []string{"url", "html", "path"} {
		if a.str(k) != "" {
			given++
		}
	}
	if given != 1 {
		return "", nil, errors.New(`give one of "url" (a page to fetch), "html" (the page's HTML, e.g. a step's output) or "path" (an HTML file in the workspace)`)
	}
	if h := a.str("html"); h != "" {
		var base *url.URL
		if bu := a.str("base_url"); bu != "" {
			base, _ = url.Parse(bu)
		}
		return h, base, nil
	}
	if p := a.str("path"); p != "" {
		abs, _, err := b.resolve(p)
		if err != nil {
			return "", nil, err
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return "", nil, err
		}
		if len(data) > fetchDataLimit {
			return "", nil, fmt.Errorf("the file is over %d MB", fetchDataLimit>>20)
		}
		var base *url.URL
		if bu := a.str("base_url"); bu != "" {
			base, _ = url.Parse(bu)
		}
		return string(data), base, nil
	}
	u, err := url.Parse(strings.TrimSpace(a.str("url")))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", nil, errors.New("url must be an absolute http(s) address")
	}
	resp, body, err := agentGet(ctx, b, u, "html_extract", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	if err != nil {
		return "", nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", nil, fmt.Errorf("%s returned %s", resp.Request.URL, resp.Status)
	}
	if len(body) > fetchDataLimit {
		return "", nil, fmt.Errorf("the page is over %d MB", fetchDataLimit>>20)
	}
	if isBinary(body) {
		return "", nil, fmt.Errorf("%s is not a page (%s)", resp.Request.URL, resp.Header.Get("Content-Type"))
	}
	return string(body), resp.Request.URL, nil
}

// extractFrom takes every field from inside n: the first match's value,
// or every match's with all; nil (or []) when nothing matches.
func extractFrom(n *html.Node, fields []extractField, all bool, base *url.URL) map[string]any {
	row := make(map[string]any, len(fields))
	for _, f := range fields {
		if f.self {
			v, ok := takeValue(n, f.take, base)
			if ok {
				row[f.name] = v
			} else {
				row[f.name] = nil
			}
			continue
		}
		if all {
			vals := []string{}
			for _, m := range f.sel.All(n) {
				if v, ok := takeValue(m, f.take, base); ok {
					vals = append(vals, v)
				}
			}
			row[f.name] = vals
			continue
		}
		row[f.name] = nil
		for _, m := range f.sel.All(n) {
			if v, ok := takeValue(m, f.take, base); ok {
				row[f.name] = v
				break
			}
		}
	}
	return row
}

// takeValue is what a field takes from an element: its text, its inner
// HTML, or an attribute (links and sources made absolute).
func takeValue(n *html.Node, take string, base *url.URL) (string, bool) {
	switch take {
	case "text":
		return htmlsel.Text(n), true
	case "html":
		var sb strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			_ = html.Render(&sb, c)
		}
		return strings.TrimSpace(sb.String()), true
	}
	v, ok := htmlsel.Attr(n, take)
	if !ok {
		return "", false
	}
	v = strings.TrimSpace(v)
	switch take {
	case "href", "src", "action", "data-src", "poster", "cite":
		if base != nil && v != "" && !strings.HasPrefix(v, "#") && !strings.HasPrefix(strings.ToLower(v), "javascript:") {
			if u, err := base.Parse(v); err == nil {
				v = u.String()
			}
		}
	}
	return v, true
}

// emptyField is the first field that has no value in any row, or "".
func emptyField(rows []map[string]any, fields []extractField) string {
	for _, f := range fields {
		found := false
		for _, r := range rows {
			switch v := r[f.name].(type) {
			case string:
				found = true
			case []string:
				found = found || len(v) > 0
			}
			if found {
				break
			}
		}
		if !found {
			return f.name
		}
	}
	return ""
}

func baseHref(doc *html.Node) string {
	sel, _ := htmlsel.Compile("head base[href]")
	if n := sel.First(doc); n != nil {
		v, _ := htmlsel.Attr(n, "href")
		return v
	}
	return ""
}
