package builtin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ReadablePage fetches a page for a person who clicked a link to it (the
// app's reader panel): its final address, title and readable text. It is
// the person's own request, like a browser's, so it is not an agent tool
// call: no approvals, and intranet addresses are allowed.
func ReadablePage(ctx context.Context, raw string, limit int) (finalURL, title, text string, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", "", "", errors.New("not a web address (http or https)")
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	req.Header.Set("User-Agent", "WorkflowStudio/1 (reader)")
	req.Header.Set("Accept", "text/html,text/plain,text/markdown;q=0.9,*/*;q=0.5")
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyFromEnvironment
	resp, err := (&http.Client{Transport: tr, Timeout: 25 * time.Second}).Do(req)
	if err != nil {
		return "", "", "", fmt.Errorf("could not open the page: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, fetchDataLimit))
	finalURL = resp.Request.URL.String()
	if resp.StatusCode >= 400 {
		return finalURL, "", "", fmt.Errorf("the site answered %s", resp.Status)
	}
	if isBinary(body) {
		return finalURL, "", "", fmt.Errorf("it is a file (%s), not a page", resp.Header.Get("Content-Type"))
	}
	text = string(body)
	if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "html") || strings.Contains(strings.ToLower(text[:min(len(text), 500)]), "<html") {
		title, text = htmlToText(text)
	}
	text = strings.TrimSpace(text)
	if limit > 0 && len(text) > limit {
		text = text[:limit] + "\n…"
	}
	return finalURL, title, text, nil
}
