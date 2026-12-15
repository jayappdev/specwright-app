package browser

// Screenshot: a picture of a page on this computer (a dev server on
// localhost), for checking UI work. It never uses the signed-in profile:
// each picture is taken with a fresh, empty profile that is removed
// afterwards. Only local addresses are opened, and by default every
// request to another host is blocked, so nothing leaves the computer (a
// font or script from a CDN then does not load; AllowExternal lets them).

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// ShotOptions say how to take a screenshot.
type ShotOptions struct {
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Scale         int    `json:"scale"`              // 1 or 2 (device pixels per CSS pixel)
	FullPage      bool   `json:"fullPage,omitempty"` // the whole page, not only the window
	Selector      string `json:"selector,omitempty"` // only this element (a CSS selector)
	Dark          bool   `json:"dark,omitempty"`     // prefers-color-scheme: dark
	WaitMS        int64  `json:"waitMs"`             // after the page has loaded
	AllowExternal bool   `json:"allowExternal,omitempty"`
}

// LocalHost: an address on this computer.
func LocalHost(h string) bool {
	h = strings.ToLower(strings.Trim(h, "[]"))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// checkLocal accepts only http(s) addresses on this computer.
func checkLocal(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("give an http(s) address, such as http://localhost:5173/orders")
	}
	if !LocalHost(u.Hostname()) {
		return nil, fmt.Errorf("only pages on this computer (localhost, 127.0.0.1) can be pictured, not %s", u.Hostname())
	}
	return u, nil
}

func (o *ShotOptions) normalize() {
	if o.Width <= 0 {
		o.Width = 1280
	}
	if o.Height <= 0 {
		o.Height = 800
	}
	o.Width, o.Height = min(o.Width, 3840), min(o.Height, 2160)
	if o.Scale != 2 {
		o.Scale = 1
	}
	o.WaitMS = min(max(o.WaitMS, 0), 15000)
}

// Screenshot takes a PNG of a local page.
func (b *Browser) Screenshot(ctx context.Context, raw string, o ShotOptions) (png []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			png, err = nil, fmt.Errorf("could not picture %s: the browser failed unexpectedly (%v)", raw, r)
		}
	}()
	u, err := checkLocal(raw)
	if err != nil {
		return nil, err
	}
	o.normalize()
	chrome := b.chrome()
	if chrome == "" {
		return nil, errors.New("no Chrome, Chromium or Edge was found: install Google Chrome")
	}
	b.mu.Lock()
	helper := b.helper
	b.mu.Unlock()
	if helper != nil {
		return b.shotInHelper(ctx, u, chrome, o)
	}
	return shootChrome(ctx, u, chrome, o)
}

// shootChrome takes the picture: in the helper process when there is one.
func shootChrome(ctx context.Context, u *url.URL, chrome string, o ShotOptions) ([]byte, error) {
	profile, err := os.MkdirTemp("", "ws-shot-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(profile)
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(chrome),
		chromedp.UserDataDir(profile),
		chromedp.WindowSize(o.Width, o.Height),
		chromedp.Flag("disable-background-networking", true),
		chromedp.Flag("disable-sync", true),
		chromedp.Flag("mute-audio", true),
		chromedp.Flag("hide-scrollbars", true),
	)
	actx, cancelA := chromedp.NewExecAllocator(ctx, opts...)
	defer cancelA()
	bctx, cancelT := chromedp.NewContext(actx)
	defer cancelT()
	tctx, cancel := context.WithTimeout(bctx, 60*time.Second)
	defer cancel()
	if err := chromedp.Do(tctx); err != nil {
		return nil, fmt.Errorf("could not start Chrome (%s): %v", chrome, err)
	}
	defer func() {
		if c := chromedp.FromContext(bctx); c != nil && c.Browser != nil {
			_ = chromedp.Cancel(bctx)
		}
	}()
	// every request: local ones go on; others are blocked unless allowed,
	// and a page may never navigate away from this computer
	paused := chromedp.Events(tctx, fetch.RequestPaused)
	go func() {
		defer func() { _ = recover() }()
		for e, err := range paused {
			if err != nil {
				return
			}
			ok := false
			if e.Request != nil {
				if ru, err := url.Parse(e.Request.URL); err == nil {
					local := LocalHost(ru.Hostname()) || ru.Scheme == "data" || ru.Scheme == "blob"
					ok = local || (o.AllowExternal && e.ResourceType != network.ResourceTypeDocument)
				}
			}
			if ok {
				_, _ = chromedp.Call(tctx, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: e.RequestID})
			} else {
				_, _ = chromedp.Call(tctx, fetch.FailRequest, fetch.FailRequestParams{RequestID: e.RequestID, ErrorReason: network.ErrorReasonBlockedByClient})
			}
		}
	}()
	if _, err := chromedp.Call(tctx, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*", RequestStage: fetch.RequestStageRequest}}}); err != nil {
		return nil, fmt.Errorf("could not start Chrome: %v", err)
	}
	if _, err := chromedp.Call(tctx, emulation.SetDeviceMetricsOverride, emulation.SetDeviceMetricsOverrideParams{Width: int64(o.Width), Height: int64(o.Height), DeviceScaleFactor: float64(o.Scale)}); err != nil {
		return nil, err
	}
	if o.Dark {
		_, _ = chromedp.Call(tctx, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: "dark"}}})
	}
	if err := chromedp.Do(tctx, chromedp.Navigate(u.String())); err != nil {
		return nil, fmt.Errorf("could not open %s: %v (is the dev server running?)", u, err)
	}
	if o.WaitMS > 0 {
		_ = chromedp.Do(tctx, chromedp.Sleep(time.Duration(o.WaitMS)*time.Millisecond))
	}
	var buf []byte
	switch {
	case o.Selector != "":
		sctx, done := context.WithTimeout(tctx, 10*time.Second)
		defer done()
		if buf, err = chromedp.Run(sctx, chromedp.ScreenshotScale(chromedp.CSS(o.Selector), float64(o.Scale), chromedp.NodeVisible)); err != nil {
			return nil, fmt.Errorf("no visible element matches %q on %s", o.Selector, u)
		}
	case o.FullPage:
		buf, err = chromedp.Run(tctx, chromedp.FullScreenshot(100)) // 100: PNG
	default:
		buf, err = chromedp.Run(tctx, chromedp.CaptureScreenshot())
	}
	if err != nil {
		return nil, fmt.Errorf("could not take the picture: %v", err)
	}
	return buf, nil
}
