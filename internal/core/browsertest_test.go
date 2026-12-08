package core

import (
	"encoding/json"
	"strings"
	"testing"

	"codegen/internal/browser"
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
