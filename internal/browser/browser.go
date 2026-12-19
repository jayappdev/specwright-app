// Package browser reads pages of sites the person is signed in to, for the
// browse_page tool: read-only, and only on the domains they allow.
//
// The person signs in once in a real Chrome window (SignIn) that uses a
// profile of its own, kept in the app's data folder (never the project).
// Read then opens pages headless with that profile, so they come back
// signed in. What leaves this package is a page's address, title and text:
// never its cookies, the profile or anything typed into the sign-in window.
//
// Read only opens addresses; it never clicks, types or submits. Every
// navigation of a page or frame to a host that is not on the allowlist is
// blocked (a redirect to a sign-in page included), and downloads are refused.
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// Settings are what the person chose: the domains pages may be read from,
// and the sign-in hosts (an identity provider such as Microsoft Entra ID)
// a read may pass through on its way there, but never open or end on.
type Settings struct {
	Domains     []string `json:"domains"`
	SignInHosts []string `json:"signInHosts,omitempty"`
}

// Provider is a sign-in provider's hosts, offered in Settings.
type Provider struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Hosts []string `json:"hosts"`
	Hint  string   `json:"hint,omitempty"`
}

// Providers are the usual single sign-on providers. A host covers its
// subdomains (b2clogin.com: every tenant's).
var Providers = []Provider{
	{ID: "entra", Name: "Microsoft Entra ID (Azure AD)", Hosts: []string{
		"login.microsoftonline.com", "login.microsoft.com", "login.windows.net", "login.live.com",
		"autologon.microsoftazuread-sso.com", "b2clogin.com", "ciamlogin.com",
		"login.microsoftonline.us", "login.partner.microsoftonline.cn"},
		Hint: "A sign-in lasts 12 hours after you close the window. If Microsoft asks \"Stay signed in?\", choose Yes: reads then sign in again by themselves for as long as your organization allows. With AD FS, also add your AD FS host."},
	{ID: "okta", Name: "Okta", Hosts: []string{"okta.com", "oktapreview.com", "okta-emea.com"},
		Hint: "A sign-in lasts 12 hours after you close the window. Tick \"Keep me signed in\" so reads sign in again by themselves for longer."},
	{ID: "google", Name: "Google Workspace", Hosts: []string{"accounts.google.com"}},
}

// State is what Settings › Signed-in sites shows.
type State struct {
	Domains     []string   `json:"domains"`
	SignInHosts []string   `json:"signInHosts"`
	Providers   []Provider `json:"providers"`
	Chrome      string     `json:"chrome"`     // the browser found ("" = none)
	SignInOpen  bool       `json:"signInOpen"` // the sign-in window is open
	Session     bool       `json:"session"`    // a profile exists (signed in somewhere)
	// each allowed site's sign-in, as the last read of it found it
	SignIns []SignInRecord `json:"signIns"`
	// the allowed site whose sign-in is being checked, just after the
	// sign-in window closed ("" = none)
	Checking string `json:"checking,omitempty"`
}

// Page is what Read gives: no cookies, no headers.
type Page struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	Text  string `json:"text"`
	// Links: the page's links, absolute, so a reader can follow those on
	// the same site (the Knowledge Builder's signed-in sources do)
	Links []Link `json:"links,omitempty"`
}

// Link is one link of a page: its text and where it goes.
type Link struct {
	Text string `json:"text,omitempty"`
	URL  string `json:"url"`
}

// linksJS: the page's http(s) links, each once, at most 500
const linksJS = `(() => { const seen = new Set(); const out = [];
  for (const a of document.querySelectorAll("a[href]")) {
    const u = a.href.split("#")[0];
    if (!/^https?:/.test(u) || seen.has(u)) continue;
    seen.add(u); out.push({ text: (a.innerText || "").trim().slice(0, 200), url: u });
    if (out.length >= 500) break;
  }
  return out; })()`

// Browser is the signed-in browser of one app.
type Browser struct {
	dir string // <app data>/browser: settings.json and profile/

	mu        sync.Mutex
	signIn    context.CancelFunc // the open sign-in window (it closes it)
	signInCtx context.Context    // its Chrome, for the tests
	busy      bool               // a page is being read
	checking  string             // the site checked after the sign-in window closed
	chrome    func() string
	helper    []string // the command that reads a page in a process of its own (helper.go)
}

// New returns the browser kept in dir.
func New(dir string) *Browser { return &Browser{dir: dir, chrome: FindChrome} }

func (b *Browser) profile() string  { return filepath.Join(b.dir, "profile") }
func (b *Browser) settings() string { return filepath.Join(b.dir, "settings.json") }

// Settings reads the allowlist (none when it was never set).
func (b *Browser) Settings() Settings {
	var s Settings
	if data, err := os.ReadFile(b.settings()); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	s.Domains = NormalizeDomains(s.Domains)
	s.SignInHosts = NormalizeDomains(s.SignInHosts)
	return s
}

func (b *Browser) save(s Settings) error {
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(b.settings(), data, 0o600)
}

// checkDomains: every entry is a domain
func checkDomains(ds []string) error {
	for _, d := range ds {
		if strings.TrimSpace(d) != "" && NormalizeDomain(d) == "" {
			return fmt.Errorf("%q is not a domain (e.g. intranet.example.com)", d)
		}
	}
	return nil
}

// SetSignInHosts saves the sign-in hosts. A host that is also an allowed
// site is refused: a sign-in page must never be what a read gives.
func (b *Browser) SetSignInHosts(hosts []string) (State, error) {
	if err := checkDomains(hosts); err != nil {
		return b.State(), err
	}
	s := b.Settings()
	clean := NormalizeDomains(hosts)
	for _, h := range clean {
		if Allowed(h, s.Domains) {
			return b.State(), fmt.Errorf("%s is an allowed site: a sign-in host cannot be one", h)
		}
	}
	s.SignInHosts = clean
	if err := b.save(s); err != nil {
		return b.State(), err
	}
	return b.State(), nil
}

// SetDomains saves the allowlist.
func (b *Browser) SetDomains(domains []string) (State, error) {
	if err := checkDomains(domains); err != nil {
		return b.State(), err
	}
	s := b.Settings()
	s.Domains = NormalizeDomains(domains)
	for _, h := range s.SignInHosts {
		if Allowed(h, s.Domains) {
			return b.State(), fmt.Errorf("%s is a sign-in host: remove it there first", h)
		}
	}
	if err := b.save(s); err != nil {
		return b.State(), err
	}
	return b.State(), nil
}

// State is the allowlist, the browser found and the session.
func (b *Browser) State() State {
	b.mu.Lock()
	open, checking := b.signIn != nil, b.checking
	b.mu.Unlock()
	_, err := os.Stat(b.profile())
	s := b.Settings()
	var signIns []SignInRecord
	for _, r := range b.signIns() {
		if slices.Contains(s.Domains, r.Domain) {
			signIns = append(signIns, r)
		}
	}
	return State{Domains: s.Domains, SignInHosts: s.SignInHosts, Providers: Providers, Chrome: b.chrome(),
		SignInOpen: open, Session: err == nil, SignIns: signIns, Checking: checking}
}

// NormalizeDomain is a domain as the allowlist keeps it: lowercase, no
// scheme, port, path or leading "*." or "." ("" when it is not a domain).
func NormalizeDomain(d string) string {
	d = strings.ToLower(strings.TrimSpace(d))
	if strings.Contains(d, "://") {
		if u, err := url.Parse(d); err == nil {
			d = u.Hostname()
		}
	}
	d = strings.TrimPrefix(strings.TrimPrefix(d, "*."), ".")
	if i := strings.IndexAny(d, "/?#"); i >= 0 {
		d = d[:i]
	}
	if h, _, err := net.SplitHostPort(d); err == nil {
		d = h
	}
	d = strings.TrimSuffix(d, ".")
	if d == "" || strings.ContainsAny(d, " \t*@") || (!strings.Contains(d, ".") && d != "localhost") {
		return ""
	}
	return d
}

// NormalizeDomains is the allowlist without blanks or repeats, sorted.
func NormalizeDomains(ds []string) []string {
	out := []string{}
	for _, d := range ds {
		if n := NormalizeDomain(d); n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// Allowed: the host is a domain on the list, or a subdomain of one.
func Allowed(host string, domains []string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for _, d := range domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// ErrSignIn: the session has ended; the person signs in again.
var ErrSignIn = errors.New("the sign-in has expired")

// ErrNotAllowed: the address is not on the allowlist.
var ErrNotAllowed = errors.New("not on the allowlist")

// BlockedError: the site sent the browser to a host that is neither an
// allowed site nor a sign-in host, most likely its sign-in provider.
type BlockedError struct {
	Site string // the site read
	Host string // where it sent the browser
}

func (e *BlockedError) Error() string {
	return fmt.Sprintf("%s sent the browser to %s, which is not on the allowlist: most likely its sign-in page (sign in from Settings › Signed-in sites, and add the sign-in provider there), or a site it needs that can be added there", e.Site, e.Host)
}

// check: an absolute http(s) address on the allowlist
func (b *Browser) check(raw string) (*url.URL, []string, error) {
	u, s, err := b.checkAll(raw)
	return u, s.Domains, err
}

// checkAll: check, with the settings
func (b *Browser) checkAll(raw string) (*url.URL, Settings, error) {
	s := b.Settings()
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, s, errors.New("url must be an absolute http(s) address")
	}
	if len(s.Domains) == 0 {
		return nil, s, errors.New("no site is allowed yet: the person adds the domains in Settings › Signed-in sites")
	}
	if !Allowed(u.Hostname(), s.Domains) {
		return nil, s, fmt.Errorf("%s is %w (Settings › Signed-in sites allows %s)", u.Hostname(), ErrNotAllowed, strings.Join(s.Domains, ", "))
	}
	return u, s, nil
}

// SignIn opens a visible Chrome window with the profile at the address, for
// the person to sign in. It is plain Chrome (no automation), so sign-in
// pages that refuse controlled browsers work; it stays open until closed.
func (b *Browser) SignIn(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("give the address of the site to sign in to (https://…)")
	}
	chrome := b.chrome()
	if chrome == "" {
		return errors.New("no Chrome, Chromium or Edge was found: install Google Chrome")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.signIn != nil {
		return errors.New("the sign-in window is already open")
	}
	if b.busy {
		return errors.New("a page is being read; try again in a moment")
	}
	if err := b.startClean(); err != nil {
		return err
	}
	// plain Chrome, with no automation flags (sign-in pages that refuse a
	// controlled browser work), over a private pipe rather than a port: the
	// app only copies the cookies, see keepSessionCookies
	ctx, cancel := context.WithCancel(context.Background())
	actx, cancelA := chromedp.NewExecAllocator(ctx,
		chromedp.ExecPath(chrome),
		chromedp.UserDataDir(b.profile()),
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.Flag("new-window", true),
		// the site, not about:blank, is the first page
		chromedp.ModifyCmdFunc(func(c *exec.Cmd) { c.Args[len(c.Args)-1] = u.String() }),
	)
	nop := func(string, ...any) {}
	bctx, cancelB := chromedp.NewContext(actx, chromedp.WithBrowserOption(chromedp.WithBrowserLogf(nop), chromedp.WithBrowserErrorf(nop)))
	stop := func() { cancelB(); cancelA(); cancel() }
	if _, err := keepSessionCookies(bctx); err != nil { // starts Chrome
		stop()
		return fmt.Errorf("could not open Chrome: %v", err)
	}
	b.signIn, b.signInCtx = stop, bctx
	go func() {
		defer func() { _ = recover() }() // never take the app down
		closed := make(chan struct{})
		go func() { _ = chromedp.WaitClosed(bctx); close(closed) }()
		t := time.NewTicker(keepEvery)
		defer t.Stop()
	watch:
		for {
			select {
			case <-closed:
				break watch
			case <-t.C:
			}
			// with no window left Chrome refuses this: the check below
			_, _ = keepSessionCookies(bctx)
			// on macOS Chrome keeps running when its last window closes:
			// no window left is closed, and Chrome quits (saving the cookies)
			if ts, err := chromedp.Targets(bctx); err == nil && !hasPage(ts) {
				_, _ = chromedp.CallBrowser(bctx, browser.Close, cdp.Empty{})
				select {
				case <-closed:
				case <-time.After(5 * time.Second):
				}
				break watch
			}
		}
		stop()
		// the person closed the window: check the sign-in with a read of
		// the site, so Settings shows whether it worked
		b.mu.Lock()
		b.signIn, b.signInCtx = nil, nil
		b.checking = b.Settings().siteOf(u.Hostname())
		b.mu.Unlock()
		ctx, done := context.WithTimeout(context.Background(), 60*time.Second)
		_, _ = b.Read(ctx, u.String(), 0)
		done()
		b.mu.Lock()
		b.checking = ""
		b.mu.Unlock()
	}()
	return nil
}

// startClean makes the profile start with a new tab: never the pages it
// had open before (a page off the allowlist, a sign-in page), also after
// Chrome was stopped rather than closed
func (b *Browser) startClean() error {
	if err := freeProfile(b.profile()); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(b.profile(), "Default"), 0o700); err != nil {
		return err
	}
	path := filepath.Join(b.profile(), "Default", "Preferences")
	prefs := map[string]any{}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &prefs)
	}
	sub := func(k string) map[string]any {
		m, _ := prefs[k].(map[string]any)
		if m == nil {
			m = map[string]any{}
			prefs[k] = m
		}
		return m
	}
	p := sub("profile")
	p["exit_type"], p["exited_cleanly"] = "Normal", true
	sub("session")["restore_on_startup"] = 5 // the new tab page
	data, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// hasPage: a window (tab) is open
func hasPage(ts []*target.Info) bool {
	for _, t := range ts {
		if t.Type == "page" {
			return true
		}
	}
	return false
}

// keepFor is how long a sign-in made of session cookies lasts after the
// Chrome that made it closes; keepEvery is how often the sign-in window's
// cookies are kept.
const (
	keepFor   = 12 * time.Hour
	keepEvery = 2 * time.Second
)

// keepSessionCookies gives the profile's session cookies an expiry keepFor
// from now, so that they outlive Chrome: company single sign-on often sets
// session cookies only (no "Stay signed in?"), at the provider and at the
// site, and Chrome drops them when it closes. They stay in the profile's own
// cookie store, encrypted like the others; the app never keeps or sees them
// otherwise. It reports how many it kept.
func keepSessionCookies(ctx context.Context) (int, error) {
	r, err := chromedp.CallBrowser(ctx, storage.GetCookies, storage.GetCookiesParams{})
	if err != nil {
		return 0, err
	}
	until := cdp.TimeSinceEpoch(time.Now().Add(keepFor).Unix())
	var keep []*network.CookieParam
	for _, c := range r.Cookies {
		if !c.Session {
			continue
		}
		p := &network.CookieParam{
			Name: c.Name, Value: c.Value, Path: c.Path,
			Secure: c.Secure, HTTPOnly: c.HTTPOnly, SameSite: c.SameSite,
			Expires: until, Priority: c.Priority, SourceScheme: c.SourceScheme,
			SourcePort: c.SourcePort, PartitionKey: c.PartitionKey,
		}
		if strings.HasPrefix(c.Domain, ".") {
			p.Domain = c.Domain // a domain cookie
		} else {
			// a host-only cookie stays host-only (__Host- cookies need it)
			scheme := "http"
			if c.Secure {
				scheme = "https"
			}
			p.URL = scheme + "://" + c.Domain + c.Path
		}
		keep = append(keep, p)
	}
	if len(keep) == 0 {
		return 0, nil
	}
	if _, err := chromedp.CallBrowser(ctx, storage.SetCookies, storage.SetCookiesParams{Cookies: keep}); err != nil {
		return 0, err
	}
	return len(keep), nil
}

// SignOut forgets every sign-in: the profile is deleted.
func (b *Browser) SignOut() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.signIn != nil {
		return errors.New("close the sign-in window first")
	}
	if b.busy {
		return errors.New("a page is being read; try again in a moment")
	}
	_ = os.Remove(b.signInsFile())
	return os.RemoveAll(b.profile())
}

// Read opens the address headless, signed in with the profile, and gives
// its final address, title and text. wait is how long to let a page that
// builds itself with scripts settle after it has loaded.
func (b *Browser) Read(ctx context.Context, raw string, wait time.Duration) (p Page, err error) {
	// a failure inside Chrome's driver is an error, never a crash of the app
	defer func() {
		if r := recover(); r != nil {
			p, err = Page{}, fmt.Errorf("could not read %s: the browser failed unexpectedly (%v)", raw, r)
		}
	}()
	p, err = b.read(ctx, raw, wait)
	b.noteRead(raw, err)
	return p, err
}

func (b *Browser) read(ctx context.Context, raw string, wait time.Duration) (Page, error) {
	u, set, err := b.checkAll(raw)
	if err != nil {
		return Page{}, err
	}
	domains, signIn := set.Domains, set.SignInHosts
	chrome := b.chrome()
	if chrome == "" {
		return Page{}, errors.New("no Chrome, Chromium or Edge was found: install Google Chrome")
	}
	b.mu.Lock()
	switch {
	case b.signIn != nil:
		b.mu.Unlock()
		return Page{}, errors.New("the sign-in window is open: the person closes it when signed in, then the page can be read")
	case b.busy:
		b.mu.Unlock()
		return Page{}, errors.New("another page is being read; read pages one at a time")
	}
	b.busy = true
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.busy = false; b.mu.Unlock() }()
	if err := b.startClean(); err != nil {
		return Page{}, err
	}
	if b.helper != nil { // in a process of its own (helper.go)
		return b.readInHelper(ctx, u, wait)
	}
	return readChrome(ctx, u, domains, signIn, chrome, b.profile(), wait)
}

// readChrome reads u with a headless Chrome on profile: the part of a read
// that runs in the helper process when there is one.
func readChrome(ctx context.Context, u *url.URL, domains, signIn []string, chrome, profile string, wait time.Duration) (Page, error) {
	var err error
	// Chrome's own flags, without chromedp's mock keychain and basic
	// password store: the profile's cookies stay encrypted with the
	// system's key, as in the sign-in window
	opts := []chromedp.ExecAllocatorOption{
		chromedp.ExecPath(chrome),
		chromedp.UserDataDir(profile),
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.Headless,
		chromedp.Flag("disable-background-networking", true),
		chromedp.Flag("disable-sync", true),
		chromedp.Flag("disable-default-apps", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("mute-audio", true),
	}
	actx, cancelA := chromedp.NewExecAllocator(ctx, opts...)
	defer cancelA()
	bctx, cancelT := chromedp.NewContext(actx)
	defer cancelT()
	tctx, cancel := context.WithTimeout(bctx, 45*time.Second)
	defer cancel()
	// start Chrome once, and stop here when it fails: chromedp does not
	// keep a failed start, so any later action on this context would start
	// a second Chrome, and chromedp panics in a goroutine of its own when
	// that one stops (close of closed channel in ExecAllocator.Allocate)
	if err := chromedp.Do(tctx); err != nil {
		return Page{}, fmt.Errorf("could not start Chrome (%s): %v", chrome, err)
	}
	// close Chrome cleanly (it runs first): it saves the cookies the page
	// set, session cookies included (a renewed sign-in), and restores
	// nothing next time
	defer func() {
		if c := chromedp.FromContext(bctx); c == nil || c.Browser == nil {
			return // never start another Chrome to close this one
		}
		kctx, done := context.WithTimeout(bctx, 3*time.Second)
		_, _ = keepSessionCookies(kctx)
		done()
		_ = chromedp.Cancel(bctx)
	}()

	// every page and frame navigation is checked against the allowlist
	var blockedMu sync.Mutex
	blocked := ""
	paused := chromedp.Events(tctx, fetch.RequestPaused)
	go func() {
		defer func() { _ = recover() }() // never take the app down
		for e, err := range paused {
			if err != nil {
				return
			}
			h := ""
			if e.Request != nil {
				if ru, err := url.Parse(e.Request.URL); err == nil {
					h = ru.Hostname()
				}
			}
			// a sign-in host is passed through (single sign-on renews the
			// session there), never ended on: see below
			if Allowed(h, domains) || Allowed(h, signIn) {
				_, _ = chromedp.Call(tctx, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: e.RequestID})
				continue
			}
			blockedMu.Lock()
			if blocked == "" {
				blocked = h
			}
			blockedMu.Unlock()
			_, _ = chromedp.Call(tctx, fetch.FailRequest, fetch.FailRequestParams{RequestID: e.RequestID, ErrorReason: network.ErrorReasonBlockedByClient})
		}
	}()
	if _, err := chromedp.CallBrowser(tctx, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{Behavior: browser.SetDownloadBehaviorBehaviorDeny}); err != nil {
		return Page{}, fmt.Errorf("could not start Chrome: %v", err)
	}
	// headless Chrome names itself HeadlessChrome: some sign-in providers
	// (conditional access) and sites refuse that as an unknown browser
	if v, err := chromedp.CallBrowser(tctx, browser.GetVersion, cdp.Empty{}); err == nil && strings.Contains(v.UserAgent, "HeadlessChrome") {
		_, _ = chromedp.Call(tctx, emulation.SetUserAgentOverride, emulation.SetUserAgentOverrideParams{UserAgent: strings.Replace(v.UserAgent, "HeadlessChrome", "Chrome", 1)})
	}
	if _, err := chromedp.Call(tctx, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*", ResourceType: network.ResourceTypeDocument, RequestStage: fetch.RequestStageRequest}}}); err != nil {
		return Page{}, fmt.Errorf("could not start Chrome: %v", err)
	}
	err = chromedp.Do(tctx, chromedp.Navigate(u.String()))
	// single sign-on: the site may send the browser to its sign-in host,
	// which sends it back signed in (a redirect, or a form it posts by
	// itself). Wait until it is back on an allowed site.
	// A sign-in page that stays put (loaded, same address for 3 s) asks the
	// person to sign in: stop there.
	host, lastHref, still := "", "", time.Now()
	for end := time.Now().Add(20 * time.Second); ; {
		href, herr := chromedp.Run(tctx, chromedp.Evaluate[string](`document.readyState === "complete" ? location.href : ""`))
		host = ""
		if hu, perr := url.Parse(href); herr == nil && perr == nil {
			host = hu.Hostname()
		}
		if href != "" && !Allowed(host, signIn) || time.Now().After(end) {
			break
		}
		if href != lastHref {
			lastHref, still = href, time.Now()
		} else if href != "" && time.Since(still) > 3*time.Second {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	blockedMu.Lock()
	off := blocked
	blockedMu.Unlock()
	if off != "" {
		return Page{}, &BlockedError{Site: u.Hostname(), Host: off}
	}
	if host != "" && Allowed(host, signIn) {
		// nothing of the sign-in page is given
		return Page{}, fmt.Errorf("%w: %s needs a sign-in at %s. The person signs in again from Settings › Signed-in sites", ErrSignIn, u.Hostname(), host)
	}
	if err != nil && !Allowed(host, domains) {
		return Page{}, fmt.Errorf("could not open %s: %v", u, err)
	}
	const textJS = `document.body ? document.body.innerText : ""`
	// a page that builds itself: wait until its text stops changing
	if wait > 0 {
		end := time.Now().Add(wait)
		last := -1
		for time.Now().Before(end) {
			n, err := chromedp.Run(tctx, chromedp.Evaluate[int](`(document.body && document.body.innerText || "").length`))
			if err != nil || n == last && n > 0 {
				break
			}
			last = n
			time.Sleep(400 * time.Millisecond)
		}
	}
	var page Page
	if page.URL, err = chromedp.Run(tctx, chromedp.Evaluate[string](`location.href`)); err == nil {
		if page.Title, err = chromedp.Run(tctx, chromedp.Title()); err == nil {
			page.Text, err = chromedp.Run(tctx, chromedp.Evaluate[string](textJS))
		}
	}
	if err == nil {
		// links are extra: a page whose links cannot be read is still read
		page.Links, _ = chromedp.Run(tctx, chromedp.Evaluate[[]Link](linksJS))
	}
	if err != nil {
		return Page{}, fmt.Errorf("could not read %s: %v", u, err)
	}
	if fu, err := url.Parse(page.URL); err == nil && !Allowed(fu.Hostname(), domains) {
		return Page{}, fmt.Errorf("%s ended on %s, which is not on the allowlist", u.Hostname(), fu.Hostname())
	}
	page.Text = strings.TrimSpace(page.Text)
	return page, nil
}

// FindChrome is the Chrome (or Chromium, Edge, Brave) to use ("" = none).
func FindChrome() string {
	var paths []string
	switch runtime.GOOS {
	case "darwin":
		paths = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		}
		if home, err := os.UserHomeDir(); err == nil {
			paths = append(paths, filepath.Join(home, "Applications/Google Chrome.app/Contents/MacOS/Google Chrome"))
		}
	case "windows":
		pf, pf86, local := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")
		paths = []string{
			filepath.Join(pf, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(pf86, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(local, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(pf86, `Microsoft\Edge\Application\msedge.exe`),
			filepath.Join(pf, `Microsoft\Edge\Application\msedge.exe`),
		}
	default:
		paths = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"}
	}
	for _, p := range paths {
		if found, err := exec.LookPath(p); err == nil {
			return found
		}
	}
	return ""
}

// SignInRecord is one allowed site's sign-in, as Settings › Sign-ins shows
// it: what the last read of it found. A read that failed for another
// reason (the network, a page off the allowlist) changes nothing.
type SignInRecord struct {
	Domain  string    `json:"domain"`            // the allowed site
	At      time.Time `json:"at"`                // when
	OK      bool      `json:"ok"`                // a read worked: signed in
	Problem string    `json:"problem,omitempty"` // signin (sign in again), provider (sent to a host that is not a sign-in host), other
	Error   string    `json:"error,omitempty"`
}

func (b *Browser) signInsFile() string { return filepath.Join(b.dir, "signins.json") }

func (b *Browser) signIns() []SignInRecord {
	var rs []SignInRecord
	if data, err := os.ReadFile(b.signInsFile()); err == nil {
		_ = json.Unmarshal(data, &rs)
	}
	return rs
}

// siteOf is the allowed site that covers host ("" when none does).
func (s Settings) siteOf(host string) string {
	best := ""
	for _, d := range s.Domains {
		if Allowed(host, []string{d}) && len(d) > len(best) {
			best = d
		}
	}
	return best
}

var signInsMu sync.Mutex

// noteRead records what a read found about its site's sign-in. The check
// after the sign-in window closes records every outcome.
func (b *Browser) noteRead(raw string, err error) {
	u, perr := url.Parse(strings.TrimSpace(raw))
	if perr != nil {
		return
	}
	b.mu.Lock()
	checking := b.checking
	b.mu.Unlock()
	site := b.Settings().siteOf(u.Hostname())
	if site == "" {
		return
	}
	r := SignInRecord{Domain: site, At: time.Now().UTC(), OK: err == nil}
	var blocked *BlockedError
	switch {
	case err == nil:
	case errors.Is(err, ErrSignIn):
		r.Problem, r.Error = "signin", err.Error()
	case errors.As(err, &blocked):
		r.Problem, r.Error = "provider", err.Error()
	case checking == site:
		r.Problem, r.Error = "other", err.Error()
	default:
		return
	}
	signInsMu.Lock()
	defer signInsMu.Unlock()
	rs := slices.DeleteFunc(b.signIns(), func(x SignInRecord) bool { return x.Domain == site })
	rs = append(rs, r)
	slices.SortFunc(rs, func(a, c SignInRecord) int { return strings.Compare(a.Domain, c.Domain) })
	if mkErr := os.MkdirAll(b.dir, 0o700); mkErr != nil {
		return
	}
	data, _ := json.MarshalIndent(rs, "", "  ")
	_ = os.WriteFile(b.signInsFile(), data, 0o600)
}
