package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"workflowstudio/internal/bigout"
	"workflowstudio/internal/flow"
)

// --- browse_page -------------------------------------------------------------
//
// A page of a site the person is signed in to (core browser.go): read-only,
// only on the domains they allowed in Settings › Signed-in sites. The page's
// address, title and text come back; never its cookies.

// BrowsedPage is what browse_page reads.
type BrowsedPage struct {
	URL   string      `json:"url"`
	Title string      `json:"title"`
	Text  string      `json:"text"`
	Links []BatchLink `json:"links,omitempty"` // the page's links, absolute
}

// BrowseJSONShape is browse_page's output with format=json.
var BrowseJSONShape = &flow.Schema{Type: "object", Required: []string{"url", "title", "text"}, Properties: flow.Props{
	{Name: "url", Schema: &flow.Schema{Type: "string", Description: "the page's address, after redirects"}},
	{Name: "title", Schema: &flow.Schema{Type: "string"}},
	{Name: "text", Schema: &flow.Schema{Type: "string", Description: "the page's readable text"}},
	{Name: "links", Schema: &flow.Schema{Type: "array", Description: "the page's links, absolute", Items: &flow.Schema{Type: "object", Properties: flow.Props{
		{Name: "text", Schema: &flow.Schema{Type: "string"}},
		{Name: "url", Schema: &flow.Schema{Type: "string"}},
	}}}},
}}

func browsePage(ctx context.Context, b *Box, a args) (string, error) {
	if b.browse == nil {
		return "", errors.New("signed-in pages are not available here")
	}
	u, err := a.need("url")
	if err != nil {
		return "", err
	}
	format := strings.ToLower(strings.TrimSpace(a.str("format")))
	if format != "" && format != "text" && format != "json" {
		return "", fmt.Errorf("format must be text or json, not %q", format)
	}
	wait := time.Duration(a.num("wait_ms", 1500, 0, 10000)) * time.Millisecond
	p, err := b.browse(ctx, u, wait)
	if err != nil {
		return "", err
	}
	if format == "json" {
		data, _ := json.Marshal(p)
		return string(data), nil
	}
	limit := a.num("max_chars", 20000, 500, 200000)
	text, more := p.Text, ""
	if len(text) > limit {
		text = bigout.SafeCut(p.Text, limit)
		more = fmt.Sprintf("\n… %s more; raise max_chars (up to 200000) to read further", bigout.Human(len(p.Text)-len(text)))
		if rel, err := bigout.Save(b.root, "browse_page", "text", p.Text); err == nil {
			more += fmt.Sprintf(", or read the whole text from %s with read_file (start_line / end_line)", rel)
		}
	}
	head := p.URL
	if p.Title != "" {
		head += "\nTitle: " + p.Title
	}
	return head + "\n\n" + text + more, nil
}
