package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"workflowstudio/internal/browser"
)

// Test read says why a read stopped, without Chrome for these cases.
func TestBrowserTestRead(t *testing.T) {
	h, _ := newHub(t)
	r := h.BrowserTestRead("https://wiki.example.com/")
	if r.OK || r.Problem != "other" || r.Error == "" {
		t.Fatalf("no site allowed yet: %+v", r)
	}
	if _, err := h.SetBrowserDomains([]string{"wiki.example.com"}); err != nil {
		t.Fatal(err)
	}
	r = h.BrowserTestRead("https://intranet.example.org/")
	if r.OK || r.Problem != "notallowed" {
		t.Fatalf("not an allowed site: %+v", r)
	}
	r = h.BrowserTestRead("wiki.example.com")
	if r.OK || r.Problem != "other" {
		t.Fatalf("not an address: %+v", r)
	}
	if e := (&browser.BlockedError{Site: "a.example.com", Host: "login.example.net"}).Error(); e == "" {
		t.Fatal("empty")
	}
}

// An empty page still says how long its text is: the result view reads it.
func TestBrowserTestJSON(t *testing.T) {
	data, err := json.Marshal(BrowserTest{OK: true, URL: "https://wiki.example.com/"})
	if err != nil || !strings.Contains(string(data), `"chars":0`) || !strings.Contains(string(data), `"ms":0`) {
		t.Fatalf("%s %v", data, err)
	}
}

// A link to a page that is not a signed-in site is fetched as a browser would.
func TestReadLinkPage(t *testing.T) {
	h, _ := newHub(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><title>Notes</title><body>Hello reader</body></html>"))
	}))
	defer srv.Close()
	lp := h.ReadLinkPage(srv.URL + "/")
	if lp.Problem != "" || lp.SignedIn || lp.Title != "Notes" || !strings.Contains(lp.Text, "Hello reader") {
		t.Fatalf("%+v", lp)
	}
	if lp := h.ReadLinkPage("ftp://x"); lp.Problem != "other" {
		t.Fatalf("%+v", lp)
	}
}
