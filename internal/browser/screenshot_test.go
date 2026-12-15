package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"
)

func TestCheckLocal(t *testing.T) {
	for _, ok := range []string{"http://localhost:5173/", "https://127.0.0.1/x", "http://[::1]:8080/", "http://app.localhost/"} {
		if _, err := checkLocal(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"https://example.com/", "file:///etc/passwd", "localhost:5173", "http://10.0.0.5/", "http://localhost.evil.com/"} {
		if _, err := checkLocal(bad); err == nil {
			t.Errorf("%s should be refused", bad)
		}
	}
}

// TestScreenshotRealChrome runs only where a Chromium is at hand (set
// WS_TEST_CHROME to its path).
func TestScreenshotRealChrome(t *testing.T) {
	chrome := os.Getenv("WS_TEST_CHROME")
	if chrome == "" {
		t.Skip("WS_TEST_CHROME not set")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body style="margin:0"><div id="box" style="width:120px;height:60px;background:red"></div></body></html>`))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	png, err := shootChrome(ctx, mustLocal(t, srv.URL), chrome, ShotOptions{Width: 400, Height: 300, Scale: 1, Selector: "#box"})
	if err != nil {
		t.Fatal(err)
	}
	if len(png) < 24 || string(png[1:4]) != "PNG" {
		t.Fatalf("not a PNG: %d bytes", len(png))
	}
	w := int(png[16])<<24 | int(png[17])<<16 | int(png[18])<<8 | int(png[19])
	if w != 120 {
		t.Fatalf("element picture width = %d, want 120", w)
	}
}

func mustLocal(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := checkLocal(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
