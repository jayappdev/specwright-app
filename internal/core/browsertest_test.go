package core

import (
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
