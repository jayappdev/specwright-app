package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tinyPNG is a PNG header saying 640×480 (enough for pngSize).
func tinyPNG() []byte {
	b := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR")
	return append(b, 0, 0, 2, 128, 0, 0, 1, 224, 8, 6, 0, 0, 0)
}

func TestPageScreenshot(t *testing.T) {
	b, root := box(t)
	callErr(t, b, "page_screenshot", map[string]any{"url": "http://localhost:5173/"}) // no hook
	var got ShotRequest
	var gotURL string
	b.shot = func(_ context.Context, u string, o ShotRequest) ([]byte, error) {
		gotURL, got = u, o
		if strings.Contains(u, "fail") {
			return nil, errors.New("page did not load")
		}
		return tinyPNG(), nil
	}
	old := shotNow
	shotNow = func() time.Time { return time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC) }
	t.Cleanup(func() { shotNow = old })

	out := call(t, b, "page_screenshot", map[string]any{"url": "http://localhost:5173/orders", "scale": 2, "dark": true, "width": 900})
	if !strings.Contains(out, "out/screenshots/localhost-20261215-093000.png") || !strings.Contains(out, "640×480") {
		t.Fatalf("out = %q", out)
	}
	if gotURL != "http://localhost:5173/orders" || got.Scale != 2 || !got.Dark || got.Width != 900 || got.Height != 800 || got.WaitMS != 500 {
		t.Fatalf("request = %q %+v", gotURL, got)
	}
	if _, err := os.Stat(filepath.Join(root, "out/screenshots/localhost-20261215-093000.png")); err != nil {
		t.Fatal(err)
	}
	// The same name again needs overwrite.
	callErr(t, b, "page_screenshot", map[string]any{"url": "http://localhost:5173/orders"})
	call(t, b, "page_screenshot", map[string]any{"url": "http://localhost:5173/orders", "overwrite": true})

	var j map[string]any
	if err := json.Unmarshal([]byte(call(t, b, "page_screenshot", map[string]any{"url": "http://127.0.0.1:3000/", "path": "shots/a.png", "format": "json"})), &j); err != nil {
		t.Fatal(err)
	}
	if j["path"] != "shots/a.png" || j["width"].(float64) != 640 {
		t.Fatalf("json = %v", j)
	}
	// Outside the workspace, not a PNG, and a failed picture leaves no file.
	callErr(t, b, "page_screenshot", map[string]any{"url": "http://localhost/", "path": "../x.png"})
	callErr(t, b, "page_screenshot", map[string]any{"url": "http://localhost/", "path": "x.jpg"})
	callErr(t, b, "page_screenshot", map[string]any{"url": "http://localhost/fail", "path": "f.png"})
	if _, err := os.Stat(filepath.Join(root, "f.png")); err == nil {
		t.Fatal("a failed picture left a file")
	}
}
