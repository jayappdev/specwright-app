package browser

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
}
