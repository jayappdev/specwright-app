package core

// Signed-in sites (Settings › Signed-in sites): browse_page reads pages of
// sites the person signed in to in a Chrome window of the app's own, on the
// domains they allow. The allowlist is changed here, from the app only: no
// tool can change it. See internal/browser.

import (
	"codegen/internal/browser"
	"codegen/internal/builtin"
	"context"
	"time"
)

// BrowserState is the allowlist, the browser found and the session.
func (h *Hub) BrowserState() browser.State { return h.Browser.State() }

// SetBrowserDomains saves the domains browse_page may read.
func (h *Hub) SetBrowserDomains(domains []string) (browser.State, error) {
	return h.Browser.SetDomains(domains)
}

// SetBrowserSignInHosts saves the sign-in hosts (an identity provider's)
// reads may pass through.
func (h *Hub) SetBrowserSignInHosts(hosts []string) (browser.State, error) {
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
	return builtin.BrowsedPage{URL: red.String(p.URL), Title: red.String(p.Title), Text: red.String(p.Text)}, nil
}
