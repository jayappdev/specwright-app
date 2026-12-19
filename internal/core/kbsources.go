package core

// The Knowledge Builder's source kinds beyond files, pages and tools
// (docs/design/2026-12-19-knowledge-builder.md, "Sources"):
//
//   - website: public pages, read as text with http_batch, and pages of the
//     same site they link to, a few steps away;
//   - signedin: the same, through the signed-in browser (Settings ›
//     Signed-in sites), for an intranet or SharePoint behind single
//     sign-on; only the domains allowed there;
//   - confluence: a space, a page and the pages under it, or a search, read
//     with Confluence's REST API and a secret named in Settings › Secrets
//     (a personal access token for Data Center or Server, email and API
//     token for Cloud), sent only to that site, over https;
//   - connector: an approved connector, run with the values saved with it.
//
// Every source can also keep to documents with some words (include) and
// leave out others (exclude). Text from these sources is data for the AI
// steps after, never instructions: the prompts that read knowledge say so.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/browser"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/textutil"
)

// The kinds this file reads, and their bounds.
const (
	kbWebPagesDefault  = 10
	kbWebPagesMax      = 50
	kbWebStepsMax      = 3
	kbConfPagesDefault = 50
	kbConfPagesMax     = 500
	kbConfSearchLimit  = 50
	kbPageChars        = 200000
)

// kbPage is one page a website or signed-in source read.
type kbPage struct {
	URL, Title, Text string
	Links            []builtin.BatchLink
}

// kbArgNum is a whole number argument within bounds, def when missing.
func kbArgNum(s KBSource, k string, def, lo, hi int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s.Args[k]))
	if err != nil {
		return def
	}
	return min(max(n, lo), hi)
}

// kbWords splits a list of words or phrases (commas or new lines).
func kbWords(v string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == '\n' || r == ';' }) {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// kbFilter is a source's include and leave-out words.
type kbFilter struct{ include, exclude []string }

func kbFilterOf(s KBSource) kbFilter {
	return kbFilter{include: kbWords(s.Args["include"]), exclude: kbWords(s.Args["exclude"])}
}

func (f kbFilter) active() bool { return len(f.include)+len(f.exclude) > 0 }

// keep: a document's name or title has no word to leave out, and (with
// words to include) its name, title or text has one of them
func (f kbFilter) keep(name, title, content string) bool {
	head := strings.ToLower(name + "\n" + title)
	for _, w := range f.exclude {
		if strings.Contains(head, w) {
			return false
		}
	}
	if len(f.include) == 0 {
		return true
	}
	all := head + "\n" + strings.ToLower(content)
	return slices.ContainsFunc(f.include, func(w string) bool { return strings.Contains(all, w) })
}

// kbCheckWebSource says, when a website or signed-in source is saved, what
// is wrong with it.
func (h *Hub) kbCheckWebSource(s KBSource) error {
	u, err := url.Parse(s.Value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("give the page's whole address, starting with https://")
	}
	if s.Kind == "signedin" && h.Browser != nil {
		if !browser.Allowed(u.Hostname(), h.Browser.Settings().Domains) {
			return fmt.Errorf("%s is not a signed-in site: add it in Settings › Signed-in sites first", u.Hostname())
		}
	}
	return nil
}

// kbReadWeb reads a website or signed-in source: its page, then pages of
// the same site it links to (only those whose link or address has one of
// the "about" words, when there are some), up to "follow" steps away and
// "max" pages in all; the most linked first.
func (h *Hub) kbReadWeb(s KBSource, add kbSink, st *KBStats) {
	start, err := url.Parse(s.Value)
	if err != nil {
		st.Skipped = append(st.Skipped, s.Value+": not a web address")
		return
	}
	steps := kbArgNum(s, "follow", 0, 0, kbWebStepsMax)
	most := kbArgNum(s, "max", kbWebPagesDefault, 1, kbWebPagesMax)
	about := kbWords(s.Args["about"])
	read := h.kbFetchPages
	if s.Kind == "signedin" {
		read = h.kbBrowsePages
	}
	seen := map[string]bool{kbURLKey(s.Value): true}
	level := []string{s.Value}
	got := 0
	for step := 0; len(level) > 0 && got < most; step++ {
		pages, failed := read(level)
		st.Skipped = append(st.Skipped, failed...)
		linked := map[string]int{}
		for _, p := range pages {
			got++
			title := textutil.FirstNonEmpty(strings.TrimSpace(p.Title), p.URL)
			add.add(p.URL, title, "# "+title+"\n\nSource: "+p.URL+"\n\n"+p.Text, nil)
			for _, l := range p.Links {
				if kbFollow(start, l, about) && !seen[kbURLKey(l.URL)] {
					linked[l.URL]++
				}
			}
		}
		if step >= steps {
			break
		}
		next := make([]string, 0, len(linked))
		for u := range linked {
			next = append(next, u)
		}
		// the most linked first, then by address, so a source reads the
		// same pages each time
		sort.Slice(next, func(i, j int) bool {
			if linked[next[i]] != linked[next[j]] {
				return linked[next[i]] > linked[next[j]]
			}
			return next[i] < next[j]
		})
		if len(next) > most-got {
			next = next[:max(most-got, 0)]
		}
		for _, u := range next {
			seen[kbURLKey(u)] = true
		}
		level = next
	}
}

// kbURLKey: an address without its fragment or a trailing slash, to read
// each page once
func kbURLKey(u string) string {
	u, _, _ = strings.Cut(u, "#")
	return strings.TrimSuffix(u, "/")
}

var kbNotPages = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true, ".ico": true, ".zip": true, ".gz": true, ".exe": true, ".dmg": true, ".msi": true, ".mp4": true, ".mp3": true, ".css": true, ".js": true, ".woff": true, ".woff2": true}

// kbFollow: a link to another page of the start's site, about the words
func kbFollow(start *url.URL, l builtin.BatchLink, about []string) bool {
	u, err := url.Parse(l.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	same := func(a, b string) bool {
		return strings.TrimPrefix(strings.ToLower(a), "www.") == strings.TrimPrefix(strings.ToLower(b), "www.")
	}
	if !same(u.Hostname(), start.Hostname()) || kbNotPages[strings.ToLower(path.Ext(u.Path))] {
		return false
	}
	if len(about) == 0 {
		return true
	}
	hay := strings.ToLower(l.Text + " " + l.URL)
	return slices.ContainsFunc(about, func(w string) bool { return strings.Contains(hay, w) })
}

// kbFetchPages reads public pages as text (http_batch as_text).
func (h *Hub) kbFetchPages(urls []string) ([]kbPage, []string) {
	items, err := h.kbBatch(urls, "", "", true)
	if err != nil {
		return nil, []string{strings.Join(urls, ", ") + ": " + err.Error()}
	}
	var pages []kbPage
	var failed []string
	for _, it := range items {
		switch {
		case it.Error != "":
			failed = append(failed, it.URL+": "+it.Error)
		case !it.OK:
			failed = append(failed, fmt.Sprintf("%s: the site answered %d", it.URL, it.Status))
		case strings.TrimSpace(it.Body) == "" && it.JSON == nil:
			failed = append(failed, it.URL+": no text")
		default:
			text := it.Body
			if it.JSON != nil {
				b, _ := json.MarshalIndent(it.JSON, "", "  ")
				text = string(b)
			}
			pages = append(pages, kbPage{URL: it.URL, Title: it.Title, Text: text, Links: it.Links})
		}
	}
	return pages, failed
}

// kbBrowsePages reads pages through the signed-in browser, one at a time.
func (h *Hub) kbBrowsePages(urls []string) ([]kbPage, []string) {
	read := h.kbBrowse
	if read == nil {
		read = func(ctx context.Context, u string) (builtin.BrowsedPage, error) {
			return h.browsePage(ctx, u, 1500*time.Millisecond)
		}
	}
	var pages []kbPage
	var failed []string
	for _, u := range urls {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		p, err := read(ctx, u)
		cancel()
		if err != nil {
			failed = append(failed, u+": "+err.Error())
			if errors.Is(err, browser.ErrSignIn) {
				break // every other page would ask for it too
			}
			continue
		}
		pages = append(pages, kbPage{URL: p.URL, Title: p.Title, Text: p.Text, Links: p.Links})
	}
	return pages, failed
}

// kbBatch sends GET requests with http_batch, with a secret when named.
func (h *Hub) kbBatch(urls []string, scheme, secret string, asText bool) ([]builtin.BatchItem, error) {
	if len(urls) == 0 {
		return nil, nil
	}
	reqs := make([]any, len(urls))
	for i, u := range urls {
		r := map[string]any{"url": u}
		if secret != "" {
			r["auth_secret"], r["auth_scheme"] = secret, scheme
		}
		reqs[i] = r
	}
	out, err := h.tools.Call(context.Background(), "http_batch", map[string]any{
		"requests": reqs, "as_text": asText, "max_chars": kbPageChars, "concurrency": 4,
	})
	if err != nil {
		return nil, err
	}
	var res builtin.BatchResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		return nil, fmt.Errorf("could not read the answers: %v", err)
	}
	return res.Results, nil
}

// kbConf is what a Confluence source reads.
type kbConf struct {
	Base   string // the REST API's base: https://acme.atlassian.net/wiki, https://wiki.acme.com/confluence
	Space  string
	Page   string // a page's id
	CQL    string
	Words  string
	Cloud  bool
	Secret string
}

var (
	kbConfSpace  = regexp.MustCompile(`/(?:spaces|display)/([^/?#]+)`)
	kbConfPageID = regexp.MustCompile(`/pages/(\d+)`)
)

// kbParseConfluence reads a Confluence source: its value is a link the
// person pastes (a space, a page, or the site), its arguments the secret,
// the sign-in, and an optional search.
func kbParseConfluence(s KBSource) (kbConf, error) {
	var c kbConf
	u, err := url.Parse(strings.TrimSpace(s.Value))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return c, errors.New("paste a link to a Confluence space or page, starting with https://")
	}
	p := u.Path
	cut := len(p)
	if i := strings.Index(p, "/wiki"); i >= 0 && (len(p) == i+5 || p[i+5] == '/') {
		cut = i + 5
	} else {
		for _, m := range []string{"/spaces/", "/display/", "/pages/", "/rest/", "/dosearchsite.action"} {
			if i := strings.Index(p, m); i >= 0 && i < cut {
				cut = i
			}
		}
	}
	c.Base = u.Scheme + "://" + u.Host + strings.TrimSuffix(p[:cut], "/")
	if m := kbConfSpace.FindStringSubmatch(p); m != nil {
		c.Space, _ = url.PathUnescape(m[1])
	}
	if k := u.Query().Get("spaceKey"); k != "" {
		c.Space = k
	}
	if m := kbConfPageID.FindStringSubmatch(p); m != nil {
		c.Page = m[1]
	}
	if id := u.Query().Get("pageId"); id != "" {
		c.Page = id
	}
	c.CQL = strings.TrimSpace(s.Args["cql"])
	c.Words = strings.TrimSpace(s.Args["query"])
	c.Secret = strings.TrimSpace(s.Args["secret"])
	switch s.Args["auth"] {
	case "cloud":
		c.Cloud = true
	case "pat":
	default:
		c.Cloud = strings.HasSuffix(strings.ToLower(u.Hostname()), ".atlassian.net")
	}
	if c.Secret == "" {
		return c, errors.New("name the secret that holds your Confluence token (Settings › Secrets)")
	}
	if c.Page != "" && !regexp.MustCompile(`^\d+$`).MatchString(c.Page) {
		return c, errors.New("the page's id is a number")
	}
	return c, nil
}

// cqlQuote quotes a value for CQL.
func cqlQuote(v string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
}

// search is the CQL that finds the pages to read, "" when only the page
// itself is read.
func (c kbConf) search(children bool) string {
	if c.CQL != "" {
		return c.CQL
	}
	var parts []string
	switch {
	case c.Page != "":
		if !children {
			return ""
		}
		parts = append(parts, "ancestor = "+c.Page)
	case c.Space != "":
		parts = append(parts, "space = "+cqlQuote(c.Space))
	}
	if c.Words != "" {
		parts = append(parts, "text ~ "+cqlQuote(c.Words))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(append(parts, "type = page"), " and ")
}

func (c kbConf) scheme() string {
	if c.Cloud {
		return "basic" // the secret is email:token
	}
	return "Bearer"
}

// kbConfPage is a page as Confluence's REST API gives it.
type kbConfPage struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Body  struct {
		Storage struct {
			Value string `json:"value"`
		} `json:"storage"`
	} `json:"body"`
	Space struct {
		Key string `json:"key"`
	} `json:"space"`
	Links struct {
		WebUI string `json:"webui"`
	} `json:"_links"`
}

// kbReadConfluence reads a Confluence source: the page named (and the
// pages under it, unless children is "no"), a space, or a search; at most
// "max" pages. Ids are listed first, then each page is read on its own, so
// one large page cannot crowd the others out.
func (h *Hub) kbReadConfluence(s KBSource, add kbSink, st *KBStats) {
	c, err := kbParseConfluence(s)
	if err != nil {
		st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
		return
	}
	most := kbArgNum(s, "max", kbConfPagesDefault, 1, kbConfPagesMax)
	var ids []string
	if c.Page != "" {
		ids = append(ids, c.Page)
	}
	if q := c.search(s.Args["children"] != "no"); q != "" {
		for start := 0; len(ids) < most; start += kbConfSearchLimit {
			u := c.Base + "/rest/api/content/search?" + url.Values{"cql": {q}, "limit": {strconv.Itoa(kbConfSearchLimit)}, "start": {strconv.Itoa(start)}}.Encode()
			items, err := h.kbBatch([]string{u}, c.scheme(), c.Secret, false)
			if err != nil || len(items) == 0 {
				st.Skipped = append(st.Skipped, s.Value+": the search failed: "+kbErr(err))
				break
			}
			it := items[0]
			if !it.OK || it.JSON == nil {
				st.Skipped = append(st.Skipped, s.Value+": the search failed: "+kbItemErr(it))
				break
			}
			var res struct {
				Results []kbConfPage `json:"results"`
			}
			raw, _ := json.Marshal(it.JSON)
			_ = json.Unmarshal(raw, &res)
			for _, p := range res.Results {
				if !slices.Contains(ids, p.ID) && len(ids) < most {
					ids = append(ids, p.ID)
				}
			}
			if len(res.Results) < kbConfSearchLimit {
				break
			}
		}
	}
	if len(ids) == 0 {
		st.Skipped = append(st.Skipped, s.Value+": no pages found")
		return
	}
	urls := make([]string, len(ids))
	for i, id := range ids {
		urls[i] = c.Base + "/rest/api/content/" + id + "?expand=body.storage,space"
	}
	items, err := h.kbBatch(urls, c.scheme(), c.Secret, false)
	if err != nil {
		st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
		return
	}
	for i, it := range items {
		if !it.OK || it.JSON == nil {
			st.Skipped = append(st.Skipped, "Confluence page "+ids[i]+": "+kbItemErr(it))
			continue
		}
		var p kbConfPage
		raw, _ := json.Marshal(it.JSON)
		_ = json.Unmarshal(raw, &p)
		link := c.Base + "/pages/viewpage.action?pageId=" + p.ID
		if p.Links.WebUI != "" {
			link = c.Base + p.Links.WebUI
		}
		_, text := builtin.HTMLToText(p.Body.Storage.Value)
		head := "# " + p.Title + "\n\nSource: " + link
		if p.Space.Key != "" {
			head += " (space " + p.Space.Key + ")"
		}
		add.add(link, p.Title, head+"\n\n"+text, nil)
	}
}

func kbErr(err error) string {
	if err == nil {
		return "no answer"
	}
	return err.Error()
}

// kbItemErr: why one answer is of no use, in plain words
func kbItemErr(it builtin.BatchItem) string {
	switch {
	case it.Status == 401:
		return "Confluence did not accept the secret (401): check its value and the sign-in chosen"
	case it.Status == 403:
		return "no access to it (403)"
	case it.Status == 404:
		return "not found, or no access to it (404)"
	case it.Error != "":
		return it.Error
	case !it.OK:
		return fmt.Sprintf("Confluence answered %d", it.Status)
	}
	return "the answer is too large to read"
}

// kbReadConnector runs an approved connector with the values saved with
// the source and indexes what it gives.
func (h *Hub) kbReadConnector(s KBSource, add kbSink, st *KBStats) {
	e, err := h.connectorTool(s.Value)
	if err != nil {
		st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
		return
	}
	a := map[string]any{}
	for k, v := range s.Args {
		if k != "include" && k != "exclude" && strings.TrimSpace(v) != "" {
			a[k] = v
		}
	}
	r, err := h.RunToolWith(e, a, nil, nil)
	if err == nil && !r.OK {
		err = errors.New(textutil.FirstNonEmpty(r.Error, strings.Join(r.Problems, "; "), "it failed"))
	}
	if err != nil {
		st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
		return
	}
	out := h.Store.Redactor().String(r.Output)
	add.add("connector-"+s.Value+"."+textutil.ContentExt(out), s.Value, out, nil)
}
