package kbpages

import (
	"bytes"
	"html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	gmhtml "github.com/yuin/goldmark/renderer/html"

	"workflowstudio/internal/kbskill"
)

// Confluence's storage format (XHTML with Confluence's own elements), the
// format its REST API takes a page's body in.

var gm = goldmark.New(
	goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList),
	goldmark.WithRendererOptions(gmhtml.WithXHTML()),
)

var (
	reIndexBlock = regexp.MustCompile(`(?s)<!-- kb-index -->(.*?)<!-- /kb-index -->`)
	reAnyComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	reCode       = regexp.MustCompile(`(?s)<pre><code(?: class="language-([^"]+)")?>(.*?)</code></pre>`)
	reHeadingTag = regexp.MustCompile(`(?s)<h([1-6])>(.*?)</h[1-6]>`)
	reLink       = regexp.MustCompile(`(?s)<a href="([^"]*)">(.*?)</a>`)
	reTag        = regexp.MustCompile(`<[^>]+>`)
)

// Storage is a page's Markdown (as Render writes it) in Confluence's
// storage format. Its title is left out (Confluence shows the page's
// title); its properties go in a Page Properties macro, so Confluence can
// list pages by them; each heading gets an anchor that the "On this page"
// links go to; links to other pages of the tree (by file name, in titles)
// become links to those Confluence pages.
func Storage(md string, titles map[string]string) string {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	// the title: Confluence's own
	if strings.HasPrefix(md, "# ") {
		if i := strings.Index(md, "\n"); i > 0 {
			md = md[i+1:]
		} else {
			md = ""
		}
	}
	// the page's index: its properties table as a Page Properties macro
	var props, rest string
	if m := reIndexBlock.FindStringSubmatchIndex(md); m != nil {
		block := md[m[2]:m[3]]
		props, rest = splitFirstTable(block)
		md = md[:m[0]] + "KBPAGEPROPERTIESHERE\n\n" + rest + md[m[1]:]
	}
	md = reAnyComment.ReplaceAllString(md, "")
	body := render(md)
	if props != "" {
		macro := `<ac:structured-macro ac:name="details" ac:schema-version="1"><ac:rich-text-body>` + render(props) + `</ac:rich-text-body></ac:structured-macro>`
		body = strings.Replace(body, "<p>KBPAGEPROPERTIESHERE</p>", macro, 1)
		body = strings.Replace(body, "KBPAGEPROPERTIESHERE", macro, 1)
	}
	return convert(body, titles)
}

func render(md string) string {
	var b bytes.Buffer
	if err := gm.Convert([]byte(md), &b); err != nil {
		return "<p>" + html.EscapeString(md) + "</p>"
	}
	return strings.TrimSpace(b.String())
}

// splitFirstTable cuts a Markdown block into its first table and the rest
func splitFirstTable(block string) (table, rest string) {
	lines := strings.Split(strings.TrimSpace(block), "\n")
	i := 0
	for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
		i++
	}
	if i < 2 {
		return "", block
	}
	return strings.Join(lines[:i], "\n"), strings.Join(lines[i:], "\n")
}

// convert turns rendered HTML into storage format: code blocks as Code
// macros, anchors on headings, links to pages and anchors as Confluence
// links
func convert(body string, titles map[string]string) string {
	body = strings.ReplaceAll(body, "<!-- raw HTML omitted -->", "")
	body = reCode.ReplaceAllStringFunc(body, func(s string) string {
		m := reCode.FindStringSubmatch(s)
		code := html.UnescapeString(m[2])
		var b strings.Builder
		b.WriteString(`<ac:structured-macro ac:name="code" ac:schema-version="1">`)
		if m[1] != "" {
			b.WriteString(`<ac:parameter ac:name="language">` + html.EscapeString(confluenceLang(m[1])) + `</ac:parameter>`)
		}
		b.WriteString(`<ac:plain-text-body><![CDATA[` + strings.ReplaceAll(strings.TrimRight(code, "\n"), "]]>", "]]]]><![CDATA[>") + `]]></ac:plain-text-body></ac:structured-macro>`)
		return b.String()
	})
	body = reHeadingTag.ReplaceAllStringFunc(body, func(s string) string {
		m := reHeadingTag.FindStringSubmatch(s)
		a := kbskill.Anchor(html.UnescapeString(reTag.ReplaceAllString(m[2], "")))
		return `<h` + m[1] + `><ac:structured-macro ac:name="anchor" ac:schema-version="1"><ac:parameter ac:name="">` + a + `</ac:parameter></ac:structured-macro>` + m[2] + `</h` + m[1] + `>`
	})
	body = reLink.ReplaceAllStringFunc(body, func(s string) string {
		m := reLink.FindStringSubmatch(s)
		href, text := html.UnescapeString(m[1]), m[2]
		file, anchor, _ := strings.Cut(href, "#")
		switch {
		case file == "" && anchor != "":
			return `<ac:link ac:anchor="` + html.EscapeString(anchor) + `"><ac:link-body>` + text + `</ac:link-body></ac:link>`
		case titles[file] != "":
			a := ""
			if anchor != "" {
				a = ` ac:anchor="` + html.EscapeString(anchor) + `"`
			}
			return `<ac:link` + a + `><ri:page ri:content-title="` + html.EscapeString(titles[file]) + `" /><ac:link-body>` + text + `</ac:link-body></ac:link>`
		}
		return s // a web link stays as it is
	})
	return body
}

// confluenceLang: the Code macro's name for a fenced block's language
func confluenceLang(l string) string {
	switch l = strings.ToLower(l); l {
	case "sh", "shell", "zsh":
		return "bash"
	case "js", "jsx", "mjs":
		return "javascript"
	case "ts", "tsx":
		return "typescript"
	case "py":
		return "python"
	case "yml":
		return "yaml"
	case "md", "markdown", "text", "txt":
		return "text"
	}
	return l
}
