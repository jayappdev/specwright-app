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
)

// The test binary is also the helper: BROWSER_HELPER says how it behaves.
func TestMain(m *testing.M) {
	switch os.Getenv("BROWSER_HELPER") {
	case "read":
		os.Exit(HelperMain(os.Stdin, os.Stdout))
	case "crash": // as Chrome's driver failing in a goroutine of its own
		fmt.Fprintln(os.Stderr, "starting Chrome")
		done := make(chan bool)
		go func() { panic("send on closed channel in the driver") }()
		<-done
	}
	os.Exit(m.Run())
}

func helperBrowser(t *testing.T, mode string) *Browser {
	t.Helper()
	t.Setenv("BROWSER_HELPER", mode)
	b := New(t.TempDir())
	if _, err := b.SetDomains([]string{"localhost"}); err != nil {
		t.Fatal(err)
	}
	b.SetHelper(os.Args[0], "-test.run=^$")
	return b
}

// A helper that crashes is an error that says why; the app goes on, and the
// next read is not refused as busy.
func TestReadHelperCrash(t *testing.T) {
	b := helperBrowser(t, "crash")
	b.chrome = func() string { return "/no/chrome/needed" }
	for range 2 {
		_, err := b.Read(context.Background(), "http://localhost:1/doc", 0)
		if err == nil || !strings.Contains(err.Error(), "stopped unexpectedly") || !strings.Contains(err.Error(), "send on closed channel") {
			t.Fatalf("%v", err)
		}
	}
	if data, err := os.ReadFile(b.crashLog()); err != nil || !strings.Contains(string(data), "goroutine") {
		t.Fatalf("the crash log: %v %q", err, data)
	}
	if s := b.signIns(); len(s) != 0 {
		t.Fatalf("a browser failure says nothing about the sign-in: %+v", s)
	}
}

// A cancelled read stops the helper.
func TestReadHelperCancelled(t *testing.T) {
	b := helperBrowser(t, "crash")
	b.chrome = func() string { return "/no/chrome/needed" }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := b.Read(ctx, "http://localhost:1/doc", 0); err == nil {
		t.Fatal("no error")
	}
}

// A real read through the helper: the page, and an expired sign-in kept as
// ErrSignIn across the process boundary.
func TestReadInHelper(t *testing.T) {
	if testing.Short() || FindChrome() == "" {
		t.Skip("needs Chrome")
	}
	login := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html><title>Sign in</title><body>Password</body></html>")
	}))
	defer login.Close()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/private" {
			http.Redirect(w, r, login.URL+"/login", http.StatusFound)
			return
		}
		fmt.Fprint(w, `<html><title>Runbook</title><body><p>Step one</p></body></html>`)
	}))
	defer site.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(site.URL, "http://"))
	b := helperBrowser(t, "read")
	p, err := b.Read(context.Background(), "http://localhost:"+port+"/doc", 0)
	if err != nil || p.Title != "Runbook" || !strings.Contains(p.Text, "Step one") {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := b.SetSignInHosts([]string{"127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := b.Read(ctx, "http://localhost:"+port+"/private", 0); !errors.Is(err, ErrSignIn) {
		t.Fatalf("want ErrSignIn: %v", err)
	}
}

// Chrome that cannot start is an error, read in this process too: no second
// Chrome is started, so chromedp's goroutine never closes its channel twice
// (the crash: close of closed channel in ExecAllocator.Allocate).
func TestReadChromeFailsToStart(t *testing.T) {
	b := New(t.TempDir())
	if _, err := b.SetDomains([]string{"localhost"}); err != nil {
		t.Fatal(err)
	}
	b.chrome = func() string { return "/usr/bin/false" }
	for range 3 {
		_, err := b.Read(context.Background(), "http://localhost:1/doc", 0)
		if err == nil || !strings.Contains(err.Error(), "could not start Chrome") {
			t.Fatalf("%v", err)
		}
	}
	time.Sleep(2 * time.Second) // a panic in chromedp's goroutines would end the test binary here
}
