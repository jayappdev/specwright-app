package builtin

// page_screenshot: a picture of a page on this computer (a dev server),
// saved as a PNG in the workspace, so an agent can look at UI work it
// changed. The browser side (internal/browser) opens only local
// addresses with a fresh, empty profile; this side picks where the file
// goes, inside the workspace.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"workflowstudio/internal/fsutil"
)

// ShotRequest says how to take the picture (browser.ShotOptions, without
// importing the browser here).
type ShotRequest struct {
	Width, Height, Scale int
	FullPage, Dark       bool
	Selector             string
	WaitMS               int64
	AllowExternal        bool
}

// shotNow is a test hook for the default file name.
var shotNow = time.Now

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func pageScreenshot(ctx context.Context, b *Box, a args) (string, error) {
	if b.shot == nil {
		return "", errors.New("screenshots are not available here")
	}
	raw, err := a.need("url")
	if err != nil {
		return "", err
	}
	format := strings.ToLower(strings.TrimSpace(a.str("format")))
	if format != "" && format != "text" && format != "json" {
		return "", fmt.Errorf("format must be text or json, not %q", format)
	}
	path := strings.TrimSpace(a.str("path"))
	if path == "" {
		host := "page"
		if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
			host = unsafeName.ReplaceAllString(u.Hostname(), "-")
		}
		path = "out/screenshots/" + host + "-" + shotNow().Format("20060102-150405") + ".png"
	}
	if !strings.EqualFold(filepath.Ext(path), ".png") {
		return "", fmt.Errorf("path must end in .png, not %q", path)
	}
	abs, rel, err := b.resolve(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(abs); err == nil && !a.flag("overwrite") {
		return "", fmt.Errorf("%s already exists; set overwrite to replace it", rel)
	}
	scale := a.num("scale", 1, 1, 2)
	png, err := b.shot(ctx, raw, ShotRequest{
		Width:         a.num("width", 1280, 200, 3840),
		Height:        a.num("height", 800, 200, 2160),
		Scale:         scale,
		FullPage:      a.flag("full_page"),
		Dark:          a.flag("dark"),
		Selector:      strings.TrimSpace(a.str("selector")),
		WaitMS:        int64(a.num("wait_ms", 500, 0, 15000)),
		AllowExternal: a.flag("allow_external"),
	})
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	if err := fsutil.WriteFileAtomic(abs, png, 0o644); err != nil {
		return "", err
	}
	w, h := pngSize(png)
	if format == "json" {
		data, _ := json.Marshal(map[string]any{"path": rel, "bytes": len(png), "width": w, "height": h})
		return string(data), nil
	}
	return fmt.Sprintf("Saved %s (%d×%d pixels, %d KB).", rel, w, h, (len(png)+1023)/1024), nil
}

// pngSize reads the width and height from a PNG's header (0, 0 when it is
// not one).
func pngSize(b []byte) (int, int) {
	if len(b) < 24 || string(b[1:4]) != "PNG" || string(b[12:16]) != "IHDR" {
		return 0, 0
	}
	be := func(p []byte) int { return int(p[0])<<24 | int(p[1])<<16 | int(p[2])<<8 | int(p[3]) }
	return be(b[16:20]), be(b[20:24])
}
