package core

// Signed-in sites (Settings › Signed-in sites): browse_page reads pages of
// sites the person signed in to in a Chrome window of the app's own, on the
// domains they allow. The allowlist is changed here, from the app only: no
// tool can change it. See internal/browser.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"workflowstudio/internal/browser"
	"workflowstudio/internal/builtin"
)

// BrowserState is the allowlist, the browser found and the session.
func (h *Hub) BrowserState() browser.State { return h.Browser.State() }

// setBrowserDomains saves the domains browse_page may read.
func (h *Hub) setBrowserDomains(domains []string) (browser.State, error) {
	return h.Browser.SetDomains(domains)
}

// setBrowserSignInHosts saves the sign-in hosts (an identity provider's)
// reads may pass through.
func (h *Hub) setBrowserSignInHosts(hosts []string) (browser.State, error) {
	return h.Browser.SetSignInHosts(hosts)
}

// BrowserSignIn opens the sign-in window at the address.
func (h *Hub) BrowserSignIn(url string) error { return h.Browser.SignIn(url) }

// BrowserSignOut forgets every sign-in.
func (h *Hub) BrowserSignOut() error { return h.Browser.SignOut() }

// browsePage is browse_page's reader; the page's text is redacted like
// every other tool output.
func (h *Hub) browsePage(ctx context.Context, url string, wait time.Duration) (builtin.BrowsedPage, error) {
	p, err := h.Browser.Read(ctx, url, wait)
	if err != nil {
		return builtin.BrowsedPage{}, err
	}
	red := h.Store.Redactor()
	out := builtin.BrowsedPage{URL: red.String(p.URL), Title: red.String(p.Title), Text: red.String(p.Text)}
	for _, l := range p.Links {
		out.Links = append(out.Links, builtin.BatchLink{Text: red.String(l.Text), URL: red.String(l.URL)})
	}
	return out, nil
}

// pageShot takes page_screenshot's picture: a page on this computer, with a
// fresh profile, never the signed-in one.
func (h *Hub) pageShot(ctx context.Context, addr string, o builtin.ShotRequest) ([]byte, error) {
	return h.Browser.Screenshot(ctx, addr, browser.ShotOptions{Width: o.Width, Height: o.Height, Scale: o.Scale, FullPage: o.FullPage,
		Selector: o.Selector, Dark: o.Dark, WaitMS: o.WaitMS, AllowExternal: o.AllowExternal})
}

// BrowserTest is Settings › Signed-in sites › Test read: what a read of one
// page gives, or why it stopped, so the person can check a sign-in (single
// sign-on included) before the AI or a flow relies on it.
type BrowserTest struct {
	OK      bool   `json:"ok"`
	URL     string `json:"url"`               // where the read ended
	Title   string `json:"title,omitempty"`   // the page's title
	Chars   int    `json:"chars"`             // the length of its text
	Preview string `json:"preview,omitempty"` // its first lines, redacted
	MS      int64  `json:"ms"`
	// why it stopped: signin (the provider asks to sign in again),
	// provider (sent to a host that is not a sign-in host: Host),
	// notallowed (the address is not an allowed site), other
	Problem string `json:"problem,omitempty"`
	Host    string `json:"host,omitempty"`
	Error   string `json:"error,omitempty"`
}

// previewChars: how much of the page Test read shows; testWait: how long
// Test read lets a page that builds itself with scripts settle (pages
// behind single sign-on often do), as browse_page does when asked to wait
const (
	previewChars = 600
	testWait     = 8 * time.Second
)

// BrowserTestRead reads one page as browse_page would and says how it went.
// A failed read is a result, not an error.
func (h *Hub) BrowserTestRead(url string) (t BrowserTest) {
	start := time.Now()
	// a failure inside the read is a result too: it never takes the app down
	defer func() {
		if r := recover(); r != nil {
			t = BrowserTest{URL: url, MS: time.Since(start).Milliseconds(), Problem: "other", Error: fmt.Sprintf("the read failed unexpectedly: %v", r)}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := h.browsePage(ctx, url, testWait)
	t = BrowserTest{URL: url, MS: time.Since(start).Milliseconds()}
	if err != nil {
		t.Error = h.Store.Redactor().String(err.Error())
		var blocked *browser.BlockedError
		switch {
		case errors.Is(err, browser.ErrSignIn):
			t.Problem = "signin"
		case errors.As(err, &blocked):
			t.Problem, t.Host = "provider", blocked.Host
		case errors.Is(err, browser.ErrNotAllowed):
			t.Problem = "notallowed"
		default:
			t.Problem = "other"
		}
		return t
	}
	text := strings.TrimSpace(p.Text)
	t.OK, t.URL, t.Title, t.Chars = true, p.URL, p.Title, len([]rune(text))
	if r := []rune(text); len(r) > previewChars {
		text = string(r[:previewChars]) + "…"
	}
	t.Preview = text
	return t
}

// LinkPage is a page opened from a link in the app, for its reader panel:
// links never take over the app's window.
type LinkPage struct {
	URL      string `json:"url"`
	Title    string `json:"title"`
	Text     string `json:"text"`
	SignedIn bool   `json:"signedIn"` // read through the person's sign-in (a signed-in site)
	// why it could not be read: signin, provider, other (as BrowserTest)
	Problem string `json:"problem,omitempty"`
	Error   string `json:"error,omitempty"`
}

// linkChars caps the text the reader panel shows.
const linkChars = 200000

// ReadLinkPage reads the page a link points to: a signed-in site through the
// person's sign-in (as browse_page does), any other page as a browser would
// fetch it. A failure is a result, never an error.
func (h *Hub) ReadLinkPage(raw string) (lp LinkPage) {
	lp.URL = raw
	defer func() {
		if r := recover(); r != nil {
			lp = LinkPage{URL: raw, Problem: "other", Error: fmt.Sprintf("the page could not be read: %v", r)}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	u, err := url.Parse(strings.TrimSpace(raw))
	if err == nil && browser.Allowed(u.Hostname(), h.Browser.Settings().Domains) {
		lp.SignedIn = true
		p, err := h.browsePage(ctx, raw, testWait)
		if err != nil {
			var blocked *browser.BlockedError
			switch {
			case errors.Is(err, browser.ErrSignIn):
				lp.Problem = "signin"
			case errors.As(err, &blocked):
				lp.Problem = "provider"
			default:
				lp.Problem = "other"
			}
			lp.Error = h.Store.Redactor().String(err.Error())
			return lp
		}
		lp.URL, lp.Title, lp.Text = p.URL, p.Title, cut(p.Text, linkChars)
		return lp
	}
	final, title, text, err := builtin.ReadablePage(ctx, raw, linkChars)
	if final != "" {
		lp.URL = final
	}
	if err != nil {
		lp.Problem, lp.Error = "other", err.Error()
		return lp
	}
	lp.Title, lp.Text = title, text
	return lp
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "\n…"
	}
	return s
}
