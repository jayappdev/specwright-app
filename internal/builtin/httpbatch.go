package builtin

// http_batch: many requests at once, a few at a time, with a rate limit
// and retries, for a flow that fetches one record per id. Each request is
// built and checked as http_request's are (prepareRequest): the same
// address rules, private-network guard, proxy and secrets by name. Like
// http_request, only GET and HEAD run without a person's approval
// (SendsOut).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/htmlsel"
	"workflowstudio/internal/texttpl"
	"workflowstudio/internal/textutil"

	"golang.org/x/net/html"
)

const (
	batchMaxRequests = 1000
	batchMaxTotal    = 8 << 20 // all the answers' text together
)

// BatchItem is one request's outcome.
type BatchItem struct {
	Index    int         `json:"index"`
	ID       any         `json:"id,omitempty"`
	Method   string      `json:"method"`
	URL      string      `json:"url"`
	Status   int         `json:"status,omitempty"`
	OK       bool        `json:"ok"`
	JSON     any         `json:"json,omitempty"`
	Body     string      `json:"body,omitempty"`
	Title    string      `json:"title,omitempty"` // with as_text, of an HTML answer
	Links    []BatchLink `json:"links,omitempty"` // with as_text: the page's links, absolute
	Error    string      `json:"error,omitempty"`
	Attempts int         `json:"attempts"`
	MS       int64       `json:"ms"`
}

// BatchLink is a link on a page http_batch read as text.
type BatchLink struct {
	Text string `json:"text,omitempty"`
	URL  string `json:"url"`
}

// BatchResult is what http_batch did.
type BatchResult struct {
	Count   int         `json:"count"`
	OK      int         `json:"ok"`
	Failed  int         `json:"failed"`
	Results []BatchItem `json:"results"`
	Note    string      `json:"note,omitempty"`
}

// batchRequests expands http_batch's arguments into one argument set per
// request: requests, or url (a template) with items; the shared settings
// under each.
func batchRequests(a args) ([]args, error) {
	shared := args{}
	for _, k := range []string{"method", "headers", "query", "auth_secret", "auth_scheme", "json", "body"} {
		if v, ok := a[k]; ok {
			shared[k] = v
		}
	}
	merge := func(item map[string]any) args {
		out := args{}
		for k, v := range shared {
			out[k] = v
		}
		for k, v := range item {
			if k == "headers" || k == "query" {
				m := map[string]any{}
				if base, ok := shared[k].(map[string]any); ok {
					for x, y := range base {
						m[x] = y
					}
				}
				if over, ok := v.(map[string]any); ok {
					for x, y := range over {
						m[x] = y
					}
				}
				out[k] = m
				continue
			}
			out[k] = v
		}
		return out
	}
	// A flow step's arguments are text: a list may come as JSON.
	for _, k := range []string{"requests", "items"} {
		if s, ok := a[k].(string); ok && strings.TrimSpace(s) != "" {
			var v any
			if err := json.Unmarshal([]byte(s), &v); err != nil {
				return nil, fmt.Errorf("%s is not a JSON list: %v", k, err)
			}
			a[k] = v
		}
	}
	var out []args
	if list, ok := a["requests"].([]any); ok && len(list) == 0 {
		// An empty list on purpose is nothing to send, not a mistake: a flow
		// step that builds its requests (the links still to follow, say) can
		// find none, and the flow goes on with no answers.
		return nil, nil
	} else if ok {
		for i, r := range list {
			switch x := r.(type) {
			case string:
				out = append(out, merge(map[string]any{"url": x}))
			case map[string]any:
				out = append(out, merge(x))
			default:
				return nil, fmt.Errorf("requests[%d] must be an address or an object with url", i)
			}
		}
	} else if tpl := a.str("url"); tpl != "" {
		items, _ := a["items"].([]any)
		if len(items) == 0 {
			return nil, errors.New(`url needs items: the values to fill it with, e.g. url "https://api.example.com/orders/{{id}}" and items [{"id": 1}, {"id": 2}]`)
		}
		t, err := texttpl.Parse(tpl)
		if err != nil {
			return nil, fmt.Errorf("url: %v", err)
		}
		for i, it := range items {
			res := t.Render(normJSON(it), texttpl.EscapeNone)
			if len(res.Missing) > 0 {
				return nil, fmt.Errorf("items[%d] has no %s for the url", i, strings.Join(res.Missing, ", "))
			}
			r := merge(map[string]any{"url": res.Text})
			if m, ok := it.(map[string]any); ok {
				if id, ok := m["id"]; ok {
					r["id"] = id
				}
			} else {
				r["id"] = it
			}
			out = append(out, r)
		}
	} else {
		return nil, errors.New(`give requests (a list of addresses or {url, method, json…}) or url (an address with {{field}} in it) and items`)
	}
	if len(out) > batchMaxRequests {
		return nil, fmt.Errorf("%d requests; at most %d per call", len(out), batchMaxRequests)
	}
	return out, nil
}

// URLsOf gives the addresses a web tool's call would open: its url, or
// each of http_batch's requests (nil when the arguments are not valid;
// the tool then refuses them itself).
func URLsOf(name string, a map[string]any) []string {
	x := args(a)
	if name != "http_batch" {
		if u := strings.TrimSpace(x.str("url")); u != "" {
			return []string{u}
		}
		return nil
	}
	reqs, err := batchRequests(copyArgs(x))
	if err != nil {
		return nil
	}
	out := make([]string, len(reqs))
	for i, r := range reqs {
		out[i] = strings.TrimSpace(r.str("url"))
	}
	return out
}

// httpBatchSendsOut: whether any request writes (not GET or HEAD), and a
// description for the person approving it.
func httpBatchSendsOut(a args) (bool, string) {
	reqs, err := batchRequests(copyArgs(a))
	if err != nil {
		// Not readable yet (a flow step whose list a template fills in
		// when it runs): count it as sending unless it only reads, so the
		// step is listed for approval rather than let through.
		m := strings.ToUpper(firstStr(strings.TrimSpace(a.str("method")), "GET"))
		if (m == "GET" || m == "HEAD") && a["requests"] == nil && strings.TrimSpace(a.str("auth_secret")) == "" {
			return false, ""
		}
		return true, "send requests that are known only when it runs"
	}
	writes := 0
	first := ""
	for _, r := range reqs {
		m := strings.ToUpper(firstStr(strings.TrimSpace(r.str("method")), "GET"))
		// A request with a secret sends the secret out, whatever its method.
		secret := strings.TrimSpace(r.str("auth_secret"))
		if m != "GET" && m != "HEAD" || secret != "" {
			if writes == 0 {
				first = m + " " + r.str("url")
				if secret != "" {
					first += " with the secret " + secret
				}
			}
			writes++
		}
	}
	if writes == 0 {
		return false, ""
	}
	if writes == 1 {
		return true, first
	}
	return true, fmt.Sprintf("%d requests that send data, the first %s", writes, first)
}

func copyArgs(a args) args {
	out := args{}
	for k, v := range a {
		out[k] = v
	}
	return out
}

// limiter spaces request starts at least every gap apart, across workers.
type limiter struct {
	mu   sync.Mutex
	next time.Time
	gap  time.Duration
}

func (l *limiter) wait(ctx context.Context) error {
	if l.gap <= 0 {
		return nil
	}
	l.mu.Lock()
	now := time.Now()
	at := l.next
	if at.Before(now) {
		at = now
	}
	l.next = at.Add(l.gap)
	l.mu.Unlock()
	return sleepCtx(ctx, time.Until(at))
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func httpBatch(ctx context.Context, b *Box, a args) (string, error) {
	reqs, err := batchRequests(a)
	if err != nil {
		return "", err
	}
	// Check every request before sending any, so a bad one does not leave
	// the batch half done.
	for i, r := range reqs {
		req, err := b.prepareRequest(context.Background(), withoutSecret(r))
		if err == nil && r.str("auth_secret") != "" && req.URL.Scheme != "https" && !localHost(req.URL.Hostname()) {
			err = errors.New("a secret is only sent over https (or to this computer)")
		}
		if err != nil {
			return "", fmt.Errorf("request %d (%s): %v", i+1, r.str("url"), err)
		}
	}
	workers := a.num("concurrency", 4, 1, 16)
	retries := a.num("retries", 2, 0, 5)
	timeout := time.Duration(a.num("timeout_seconds", 30, 1, 300)) * time.Second
	total := time.Duration(a.num("total_timeout_seconds", 600, 10, 3600)) * time.Second
	perItem := a.num("max_chars", 4000, 200, 200000)
	fields := a.strs("fields")
	asText := a.flag("as_text")
	lim := &limiter{}
	if rate, ok := a["rate"].(float64); ok && rate > 0 {
		lim.gap = time.Duration(float64(time.Second) / min(rate, 100))
	}
	ctx, cancel := context.WithTimeout(ctx, total)
	defer cancel()

	res := BatchResult{Count: len(reqs), Results: make([]BatchItem, len(reqs))}
	var used int64
	var usedMu sync.Mutex
	budget := func(n int) bool {
		usedMu.Lock()
		defer usedMu.Unlock()
		if used+int64(n) > batchMaxTotal {
			return false
		}
		used += int64(n)
		return true
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				res.Results[i] = b.batchOne(ctx, reqs[i], i, lim, retries, timeout, perItem, fields, asText, budget)
			}
		}()
	}
	unsent := len(reqs) // the first request not handed to a worker
	for i := range reqs {
		select {
		case jobs <- i:
			continue
		case <-ctx.Done():
		}
		unsent = i
		break
	}
	close(jobs)
	wg.Wait()
	for j := unsent; j < len(reqs); j++ {
		res.Results[j] = BatchItem{Index: j, ID: reqs[j]["id"], URL: reqs[j].str("url"), Method: methodOf(reqs[j]), Error: "not sent: total_timeout_seconds ran out"}
	}
	for _, r := range res.Results {
		if r.OK {
			res.OK++
		} else {
			res.Failed++
		}
	}
	if used >= batchMaxTotal {
		res.Note = fmt.Sprintf("the answers passed %s together, so later ones were left out; use fields to keep only what you need", human(batchMaxTotal))
	}
	if strings.EqualFold(a.str("format"), "text") {
		return batchText(res), nil
	}
	return toJSON(res), nil
}

func methodOf(a args) string {
	return strings.ToUpper(firstStr(strings.TrimSpace(a.str("method")), "GET"))
}

// withoutSecret is a request's arguments for checking only: the secret is
// not fetched (that may ask a person) until the request is sent.
func withoutSecret(a args) args {
	out := args{}
	for k, v := range a {
		if k != "auth_secret" {
			out[k] = v
		}
	}
	return out
}

// retryable says whether a failed attempt may be tried again: a network
// error or a server that is busy. A request that writes is retried only
// when the server said it did not take it (429), so nothing is sent twice.
func retryable(method string, status int, err error) bool {
	safe := method == "GET" || method == "HEAD" || method == "OPTIONS" || method == "PUT" || method == "DELETE"
	if status == http.StatusTooManyRequests {
		return true
	}
	if !safe {
		return false
	}
	return err != nil || status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}

func (b *Box) batchOne(ctx context.Context, r args, i int, lim *limiter, retries int, timeout time.Duration, perItem int, fields []string, asText bool, budget func(int) bool) BatchItem {
	item := BatchItem{Index: i, ID: r["id"], Method: methodOf(r), URL: r.str("url")}
	start := time.Now()
	defer func() { item.MS = time.Since(start).Milliseconds() }()
	for attempt := 0; ; attempt++ {
		if err := lim.wait(ctx); err != nil {
			item.Error = "not sent: " + err.Error()
			return item
		}
		item.Attempts++
		status, data, retryAfter, err := b.batchSend(ctx, r, timeout)
		item.Status = status
		if attempt < retries && ctx.Err() == nil && retryable(item.Method, status, err) {
			wait := time.Duration(1<<attempt) * 500 * time.Millisecond
			if retryAfter > 0 {
				wait = min(retryAfter, 60*time.Second)
			}
			if sleepCtx(ctx, wait) == nil {
				continue
			}
		}
		if err != nil {
			item.Error = err.Error()
			return item
		}
		item.OK = status < 400
		var j any
		if json.Unmarshal(data, &j) == nil {
			if len(fields) > 0 {
				j = pickFields(j, fields)
			}
			raw, _ := json.Marshal(j)
			if !budget(len(raw)) {
				item.Body = "(left out: the batch's answers are too large together)"
				return item
			}
			if len(raw) > perItem {
				item.Body = string(raw[:perItem]) + "…"
			} else {
				item.JSON = j
			}
		} else {
			text := string(data)
			if asText && looksHTML(data) {
				// A web page as its readable text, its title and its links,
				// for a flow that reads sites rather than calling an API.
				item.Title, text = htmlToText(text)
				item.Links = pageLinks(data, item.URL, batchMaxLinks)
			}
			if isBinary(data) {
				text = fmt.Sprintf("(%s of binary content)", human(int64(len(data))))
			}
			if len(text) > perItem {
				text = text[:perItem] + "…"
			}
			if budget(len(text)) {
				item.Body = text
			}
		}
		if !item.OK {
			item.Error = fmt.Sprintf("answered %d %s", status, http.StatusText(status))
		}
		return item
	}
}

// batchSend sends one attempt and reads the answer; retryAfter is the
// server's Retry-After, when it gave one in seconds.
func (b *Box) batchSend(ctx context.Context, r args, timeout time.Duration) (int, []byte, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := b.prepareRequest(ctx, r)
	if err != nil {
		return 0, nil, 0, err
	}
	req.Header.Set("User-Agent", "WorkflowStudio/1 (http_batch)")
	resp, err := b.client(timeout).Do(req)
	if err != nil {
		return 0, nil, 0, fmt.Errorf("the request failed: %v", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, fetchDataLimit))
	if err != nil {
		return resp.StatusCode, nil, 0, fmt.Errorf("reading the answer: %v", err)
	}
	var after time.Duration
	if s, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && s >= 0 {
		after = time.Duration(s) * time.Second
	}
	return resp.StatusCode, data, after, nil
}

// pickFields keeps only the given dotted paths of a JSON answer (or of
// each item, when the answer is a list).
func pickFields(v any, fields []string) any {
	if list, ok := v.([]any); ok {
		out := make([]any, len(list))
		for i, x := range list {
			out[i] = pickFields(x, fields)
		}
		return out
	}
	out := map[string]any{}
	for _, f := range fields {
		if x, ok := digPath(v, f); ok {
			out[f] = x
		}
	}
	return out
}

func batchText(r BatchResult) string {
	var s strings.Builder
	fmt.Fprintf(&s, "%d requests: %d ok, %d failed.\n", r.Count, r.OK, r.Failed)
	for _, it := range r.Results {
		status := it.Error
		if it.OK {
			status = strconv.Itoa(it.Status) + " " + http.StatusText(it.Status)
		}
		tries := ""
		if it.Attempts > 1 {
			tries = fmt.Sprintf(" (%d tries)", it.Attempts)
		}
		fmt.Fprintf(&s, "%d. %s %s → %s%s\n", it.Index+1, it.Method, it.URL, status, tries)
	}
	if r.Note != "" {
		s.WriteString("Note: " + r.Note + ".\n")
	}
	return strings.TrimRight(s.String(), "\n")
}

// batchMaxLinks: the most links as_text gives for one page.
const batchMaxLinks = 300

// looksHTML: whether an answer is an HTML page.
func looksHTML(data []byte) bool {
	head := strings.ToLower(string(data[:min(len(data), 1024)]))
	return strings.Contains(head, "<html") || strings.Contains(head, "<!doctype html") || strings.Contains(head, "<body") || strings.Contains(head, "<head")
}

// pageLinks gives a page's http(s) links, made absolute against its
// address, each once, at most max, with their text.
func pageLinks(data []byte, base string, max int) []BatchLink {
	doc, err := html.Parse(strings.NewReader(string(data)))
	if err != nil {
		return nil
	}
	from, err := url.Parse(base)
	if err != nil {
		return nil
	}
	var out []BatchLink
	seen := map[string]bool{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if len(out) >= max {
			return
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			if href, ok := htmlsel.Attr(n, "href"); ok {
				if u, err := from.Parse(strings.TrimSpace(href)); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
					u.Fragment = ""
					if k := u.String(); !seen[k] {
						seen[k] = true
						out = append(out, BatchLink{Text: textutil.Clip(strings.Join(strings.Fields(htmlsel.Text(n)), " "), 120), URL: k})
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}
