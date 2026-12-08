package browser

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

func TestNormalizeDomain(t *testing.T) {
	for in, want := range map[string]string{
		"Intranet.Example.com":           "intranet.example.com",
		"https://wiki.example.com/x?y=1": "wiki.example.com",
		"*.example.com":                  "example.com",
		".example.com":                   "example.com",
		"example.com:8443":               "example.com",
		"localhost":                      "localhost",
		"example":                        "",
		"":                               "",
		"a b.com":                        "",
		"user@example.com":               "",
	} {
		if got := NormalizeDomain(in); got != want {
			t.Errorf("NormalizeDomain(%q) = %q, want %q", in, got, want)
		}
	}
	if got := NormalizeDomains([]string{"b.com", "A.com", "b.com", " ", "x"}); strings.Join(got, ",") != "a.com,b.com" {
		t.Error(got)
	}
}

func TestAllowed(t *testing.T) {
	list := []string{"example.com", "intranet.corp.net"}
	for host, want := range map[string]bool{
		"example.com":           true,
		"wiki.example.com":      true,
		"EXAMPLE.com.":          true,
		"badexample.com":        false, // not a subdomain
		"example.com.evil.net":  false,
		"corp.net":              false, // only the listed domain and below
		"a.intranet.corp.net":   true,
		"intranet.corp.net.com": false,
	} {
		if got := Allowed(host, list); got != want {
			t.Errorf("Allowed(%q) = %v", host, got)
		}
	}
}

func TestSettingsAndChecks(t *testing.T) {
	b := New(t.TempDir())
	b.chrome = func() string { return "" }
	if _, _, err := b.check("https://example.com"); err == nil || !strings.Contains(err.Error(), "no site is allowed yet") {
		t.Fatal(err)
	}
	if _, err := b.SetDomains([]string{"example"}); err == nil {
		t.Fatal("a word that is not a domain is refused")
	}
	st, err := b.SetDomains([]string{"https://Wiki.Example.com/home", "wiki.example.com"})
	if err != nil || strings.Join(st.Domains, ",") != "wiki.example.com" {
		t.Fatal(st, err)
	}
	if _, _, err := b.check("https://evil.net/?q=secret"); !errors.Is(err, ErrNotAllowed) {
		t.Fatal(err)
	}
	if _, _, err := b.check("file:///etc/passwd"); err == nil {
		t.Fatal("only http(s)")
	}
	if _, _, err := b.check("https://a.wiki.example.com/page"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Read(context.Background(), "https://wiki.example.com", 0); err == nil || !strings.Contains(err.Error(), "no Chrome") {
		t.Fatal(err)
	}
	if err := b.SignIn("https://wiki.example.com"); err == nil || !strings.Contains(err.Error(), "no Chrome") {
		t.Fatal(err)
	}
}

// With a real Chrome: a page reads signed in (the profile keeps its
// cookie), and a redirect to a host off the allowlist is blocked.
func TestReadWithChrome(t *testing.T) {
	if testing.Short() || FindChrome() == "" {
		t.Skip("needs Chrome")
	}
	// the "sign-in" host: 127.0.0.1, not on the allowlist
	login := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html><title>Sign in</title><body>Enter your password</body></html>")
	}))
	defer login.Close()
	var ua string // the browser the site sees
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/signin": // what the person does in the sign-in window
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "s3cr3t", Path: "/", Expires: time.Now().Add(time.Hour)})
			fmt.Fprint(w, "<html><body>signed in</body></html>")
		case "/report":
			if c, err := r.Cookie("session"); err != nil || c.Value != "s3cr3t" {
				http.Redirect(w, r, login.URL+"/login", http.StatusFound)
				return
			}
			ua = r.UserAgent()
			fmt.Fprint(w, `<html><title>Weekly report</title><body><h1>Sales</h1><p>North 1,200</p><script>document.body.insertAdjacentHTML("beforeend","<p>built by script</p>")</script></body></html>`)
		}
	}))
	defer site.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(site.URL, "http://"))
	base := "http://localhost:" + port

	b := New(t.TempDir())
	if _, err := b.SetDomains([]string{"localhost"}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// not signed in: the site sends the browser to the sign-in host
	if _, err := b.Read(ctx, base+"/report", 0); err == nil || !strings.Contains(err.Error(), "127.0.0.1") || !strings.Contains(err.Error(), "sign-in") {
		t.Fatalf("a redirect off the allowlist is blocked: %v", err)
	}
	// signing in leaves a cookie in the profile (here read headless)
	if _, err := b.Read(ctx, base+"/signin", 0); err != nil {
		t.Fatal(err)
	}
	p, err := b.Read(ctx, base+"/report", 1500*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Weekly report" || !strings.Contains(p.Text, "North 1,200") || !strings.Contains(p.Text, "built by script") || !strings.HasPrefix(p.URL, base) {
		t.Fatalf("%+v", p)
	}
	if strings.Contains(p.Text+p.URL+p.Title, "s3cr3t") {
		t.Fatal("the cookie never comes back")
	}
	// an address off the allowlist is not opened at all
	if _, err := b.Read(ctx, login.URL, 0); !errors.Is(err, ErrNotAllowed) {
		t.Fatal(err)
	}
	if err := b.SignOut(); err != nil || b.State().Session {
		t.Fatal(err)
	}
	// the site sees a normal Chrome, not HeadlessChrome
	if !strings.Contains(ua, "Chrome/") || strings.Contains(ua, "Headless") {
		t.Fatalf("user agent %q", ua)
	}
}

// Single sign-on as Microsoft Entra ID does it: the site's own session
// ends with Chrome, so each read goes through the sign-in host, which
// remembers the person ("Stay signed in") and posts them back signed in.
func TestReadThroughSignInHost(t *testing.T) {
	if testing.Short() || FindChrome() == "" {
		t.Skip("needs Chrome")
	}
	var site *httptest.Server
	siteURL := func() string {
		_, port, _ := net.SplitHostPort(strings.TrimPrefix(site.URL, "http://"))
		return "http://localhost:" + port
	}
	// the identity provider, on 127.0.0.1
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/signin": // the person signs in and ticks "Stay signed in"
			http.SetCookie(w, &http.Cookie{Name: "idp", Value: "person", Path: "/", Expires: time.Now().Add(time.Hour)})
			http.Redirect(w, r, siteURL()+"/", http.StatusFound)
		case "/authorize":
			if c, err := r.Cookie("idp"); err != nil || c.Value != "person" {
				fmt.Fprint(w, "<html><title>Sign in to your account</title><body>Email, phone or Skype: TOP SECRET LOGIN PAGE</body></html>")
				return
			}
			// form_post: the page posts the token back by itself
			fmt.Fprintf(w, `<html><body onload="document.forms[0].submit()"><form method="post" action="%s/callback"><input type="hidden" name="id_token" value="tok"></form></body></html>`, siteURL())
		}
	}))
	defer idp.Close()
	site = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, "<html><body>home</body></html>")
		case "/callback":
			if r.Method != http.MethodPost || r.FormValue("id_token") != "tok" {
				http.Error(w, "bad", http.StatusBadRequest)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "app", Value: "ok", Path: "/"}) // a session cookie
			http.Redirect(w, r, "/report", http.StatusFound)
		case "/report":
			if c, err := r.Cookie("app"); err != nil || c.Value != "ok" {
				http.Redirect(w, r, idp.URL+"/authorize", http.StatusFound)
				return
			}
			fmt.Fprint(w, "<html><title>Report</title><body>Revenue 42</body></html>")
		case "/login-start":
			http.Redirect(w, r, idp.URL+"/signin", http.StatusFound)
		}
	}))
	defer site.Close()

	b := New(t.TempDir())
	if _, err := b.SetDomains([]string{"localhost"}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// without the provider as a sign-in host, the redirect is blocked
	if _, err := b.Read(ctx, siteURL()+"/report", 0); err == nil || !strings.Contains(err.Error(), "add the sign-in provider") {
		t.Fatal(err)
	}
	if _, err := b.SetSignInHosts([]string{"localhost"}); err == nil {
		t.Fatal("an allowed site cannot be a sign-in host")
	}
	st, err := b.SetSignInHosts([]string{"127.0.0.1"})
	if err != nil || len(st.SignInHosts) != 1 || len(st.Providers) == 0 {
		t.Fatal(st, err)
	}
	// not signed in at the provider: the read stops there, giving nothing of it
	_, err = b.Read(ctx, siteURL()+"/report", 0)
	if !errors.Is(err, ErrSignIn) || strings.Contains(err.Error(), "TOP SECRET") {
		t.Fatalf("an expired sign-in: %v", err)
	}
	// the provider's pages cannot be opened directly
	if _, err := b.Read(ctx, idp.URL+"/authorize", 0); !errors.Is(err, ErrNotAllowed) {
		t.Fatal(err)
	}
	// the person signs in (here through the site, as the sign-in window would)
	if _, err := b.Read(ctx, siteURL()+"/login-start", 0); err != nil {
		t.Fatal(err)
	}
	// a later read, in a new Chrome: the site's session cookie is gone,
	// and single sign-on brings the person back signed in
	p, err := b.Read(ctx, siteURL()+"/report", 0)
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Report" || !strings.Contains(p.Text, "Revenue 42") || !strings.HasPrefix(p.URL, siteURL()) {
		t.Fatalf("%+v", p)
	}
}

// Single sign-on without "Stay signed in" (common in company tenants): the
// provider's cookie is a session cookie too. A later read, in a new Chrome,
// must still be signed in.
func TestReadSessionOnlySignIn(t *testing.T) {
	if testing.Short() || FindChrome() == "" {
		t.Skip("needs Chrome")
	}
	var site *httptest.Server
	siteURL := func() string {
		_, port, _ := net.SplitHostPort(strings.TrimPrefix(site.URL, "http://"))
		return "http://localhost:" + port
	}
	// the identity provider, on 127.0.0.1
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/signin": // the person signs in and ticks "Stay signed in"
			http.SetCookie(w, &http.Cookie{Name: "idp", Value: "person", Path: "/"})
			http.Redirect(w, r, siteURL()+"/", http.StatusFound)
		case "/authorize":
			if c, err := r.Cookie("idp"); err != nil || c.Value != "person" {
				fmt.Fprint(w, "<html><title>Sign in to your account</title><body>Email, phone or Skype: TOP SECRET LOGIN PAGE</body></html>")
				return
			}
			// form_post: the page posts the token back by itself
			fmt.Fprintf(w, `<html><body onload="document.forms[0].submit()"><form method="post" action="%s/callback"><input type="hidden" name="id_token" value="tok"></form></body></html>`, siteURL())
		}
	}))
	defer idp.Close()
	site = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, "<html><body>home</body></html>")
		case "/callback":
			if r.Method != http.MethodPost || r.FormValue("id_token") != "tok" {
				http.Error(w, "bad", http.StatusBadRequest)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "app", Value: "ok", Path: "/"}) // a session cookie
			http.Redirect(w, r, "/report", http.StatusFound)
		case "/report":
			if c, err := r.Cookie("app"); err != nil || c.Value != "ok" {
				http.Redirect(w, r, idp.URL+"/authorize", http.StatusFound)
				return
			}
			fmt.Fprint(w, "<html><title>Report</title><body>Revenue 42</body></html>")
		case "/login-start":
			http.Redirect(w, r, idp.URL+"/signin", http.StatusFound)
		}
	}))
	defer site.Close()

	b := New(t.TempDir())
	if _, err := b.SetDomains([]string{"localhost"}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// without the provider as a sign-in host, the redirect is blocked
	if _, err := b.Read(ctx, siteURL()+"/report", 0); err == nil || !strings.Contains(err.Error(), "add the sign-in provider") {
		t.Fatal(err)
	}
	if _, err := b.SetSignInHosts([]string{"localhost"}); err == nil {
		t.Fatal("an allowed site cannot be a sign-in host")
	}
	st, err := b.SetSignInHosts([]string{"127.0.0.1"})
	if err != nil || len(st.SignInHosts) != 1 || len(st.Providers) == 0 {
		t.Fatal(st, err)
	}
	// not signed in at the provider: the read stops there, giving nothing of it
	_, err = b.Read(ctx, siteURL()+"/report", 0)
	if !errors.Is(err, ErrSignIn) || strings.Contains(err.Error(), "TOP SECRET") {
		t.Fatalf("an expired sign-in: %v", err)
	}
	// the provider's pages cannot be opened directly
	if _, err := b.Read(ctx, idp.URL+"/authorize", 0); !errors.Is(err, ErrNotAllowed) {
		t.Fatal(err)
	}
	// the person signs in (here through the site, as the sign-in window would)
	if _, err := b.Read(ctx, siteURL()+"/login-start", 0); err != nil {
		t.Fatal(err)
	}
	// a later read, in a new Chrome: the site's session cookie is gone,
	// and single sign-on brings the person back signed in
	p, err := b.Read(ctx, siteURL()+"/report", 0)
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Report" || !strings.Contains(p.Text, "Revenue 42") || !strings.HasPrefix(p.URL, siteURL()) {
		t.Fatalf("%+v", p)
	}
}

// The sign-in window, as a person uses it, with session-only cookies: they
// sign in, close the window (on macOS Chrome keeps running: the app quits
// it), and a later read is signed in. It opens a visible Chrome window, so
// it runs only with SIGNIN_WINDOW_TEST=1.
func TestSignInWindowKeepsSession(t *testing.T) {
	if os.Getenv("SIGNIN_WINDOW_TEST") == "" || FindChrome() == "" {
		t.Skip("opens a Chrome window: set SIGNIN_WINDOW_TEST=1")
	}
	var site *httptest.Server
	siteURL := func() string {
		_, port, _ := net.SplitHostPort(strings.TrimPrefix(site.URL, "http://"))
		return "http://localhost:" + port
	}
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/signin": // no "Stay signed in": a session cookie
			http.SetCookie(w, &http.Cookie{Name: "idp", Value: "person", Path: "/"})
			http.Redirect(w, r, siteURL()+"/", http.StatusFound)
		case "/authorize":
			if c, err := r.Cookie("idp"); err != nil || c.Value != "person" {
				fmt.Fprint(w, "<html><title>Sign in</title><body>sign in</body></html>")
				return
			}
			fmt.Fprintf(w, `<html><body onload="document.forms[0].submit()"><form method="post" action="%s/callback"><input type="hidden" name="id_token" value="tok"></form></body></html>`, siteURL())
		}
	}))
	defer idp.Close()
	site = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, "<html><body>home</body></html>")
		case "/callback":
			http.SetCookie(w, &http.Cookie{Name: "app", Value: "ok", Path: "/"})
			http.Redirect(w, r, "/report", http.StatusFound)
		case "/report":
			if c, err := r.Cookie("app"); err != nil || c.Value != "ok" {
				http.Redirect(w, r, idp.URL+"/authorize", http.StatusFound)
				return
			}
			fmt.Fprint(w, "<html><title>Report</title><body>Revenue 42</body></html>")
		case "/login-start":
			http.Redirect(w, r, idp.URL+"/signin", http.StatusFound)
		}
	}))
	defer site.Close()

	b := New(t.TempDir())
	if _, err := b.SetDomains([]string{"localhost"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SetSignInHosts([]string{"127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	if err := b.SignIn(siteURL() + "/login-start"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * keepEvery) // signed in; the cookies are kept
	// the person closes the window
	b.mu.Lock()
	ctx := b.signInCtx
	b.mu.Unlock()
	ts, err := chromedp.Targets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range ts {
		if x.Type == "page" {
			_, _ = chromedp.CallBrowser(ctx, target.CloseTarget, target.CloseTargetParams{TargetID: x.TargetID})
		}
	}
	for end := time.Now().Add(15 * time.Second); b.State().SignInOpen; {
		if time.Now().After(end) {
			t.Fatal("the sign-in window still counts as open after its last window closed")
		}
		time.Sleep(200 * time.Millisecond)
	}
	// the app checks the sign-in by itself, and records it
	for end := time.Now().Add(60 * time.Second); b.State().Checking != ""; {
		if time.Now().After(end) {
			t.Fatal("the sign-in check did not end")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if st := b.State(); len(st.SignIns) != 1 || st.SignIns[0].Domain != "localhost" || !st.SignIns[0].OK {
		t.Fatalf("sign-ins %+v", st.SignIns)
	}
	p, err := b.Read(context.Background(), siteURL()+"/report", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Text, "Revenue 42") {
		t.Fatalf("%+v", p)
	}
}

// What a read finds about its site's sign-in is recorded, for Settings ›
// Sign-ins; other failures change nothing, and signing out forgets them.
func TestSignInRecords(t *testing.T) {
	b := New(t.TempDir())
	if _, err := b.SetDomains([]string{"example.com", "wiki.example.com"}); err != nil {
		t.Fatal(err)
	}
	b.noteRead("https://wiki.example.com/a", nil)
	b.noteRead("https://www.example.com/", fmt.Errorf("%w: needs a sign-in", ErrSignIn))
	b.noteRead("https://wiki.example.com/b", errors.New("net::ERR_CONNECTION_RESET")) // no change
	b.noteRead("https://other.org/", nil)                                             // not an allowed site
	st := b.State()
	if len(st.SignIns) != 2 {
		t.Fatalf("%+v", st.SignIns)
	}
	if r := st.SignIns[0]; r.Domain != "example.com" || r.OK || r.Problem != "signin" {
		t.Fatalf("%+v", r)
	}
	if r := st.SignIns[1]; r.Domain != "wiki.example.com" || !r.OK {
		t.Fatalf("the most specific site, and a failed read of another kind changes nothing: %+v", r)
	}
	b.noteRead("https://x.example.com/", &BlockedError{Site: "x.example.com", Host: "login.microsoftonline.com"})
	if r := b.State().SignIns[0]; r.Problem != "provider" {
		t.Fatalf("%+v", r)
	}
	// a site removed from the list is not shown
	if _, err := b.SetDomains([]string{"wiki.example.com"}); err != nil {
		t.Fatal(err)
	}
	if st := b.State(); len(st.SignIns) != 1 {
		t.Fatalf("%+v", st.SignIns)
	}
	if err := b.SignOut(); err != nil || len(b.State().SignIns) != 0 {
		t.Fatal(err, b.State().SignIns)
	}
}

// A page that builds its text after loading, as apps behind single sign-on
// often do: without a wait it reads empty; with one, its text.
func TestReadScriptBuiltPage(t *testing.T) {
	if testing.Short() || FindChrome() == "" {
		t.Skip("needs Chrome")
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><title>App</title><body><div id="root"></div><script>setTimeout(()=>{document.getElementById("root").textContent="Dashboard ready"},1500)</script></body></html>`)
	}))
	defer site.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(site.URL, "http://"))
	b := New(t.TempDir())
	if _, err := b.SetDomains([]string{"localhost"}); err != nil {
		t.Fatal(err)
	}
	p, err := b.Read(context.Background(), "http://localhost:"+port+"/", 0)
	if err != nil || p.Text != "" {
		t.Fatalf("no wait: %q %v", p.Text, err)
	}
	p, err = b.Read(context.Background(), "http://localhost:"+port+"/", 8*time.Second)
	if err != nil || p.Text != "Dashboard ready" {
		t.Fatalf("with a wait: %q %v", p.Text, err)
	}
}
