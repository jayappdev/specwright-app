package browser

// Render: a page Flow Studio made itself (a dashboard snapshot) as a PDF or
// a PNG. The page is given as HTML and loaded into an empty tab of a fresh
// profile; it must carry everything it needs (styles, fonts and pictures
// inside it), because every request to the network is blocked.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// RenderOptions say what to make of the HTML.
type RenderOptions struct {
	Format string `json:"format"` // pdf | png
	Width  int    `json:"width"`  // png: the window's width (CSS pixels)
	Dark   bool   `json:"dark,omitempty"`
}

// maxRenderHTML is the largest page Render takes.
const maxRenderHTML = 64 << 20

// Render makes a PDF or a PNG of a page given as HTML.
func (b *Browser) Render(ctx context.Context, html string, o RenderOptions) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("the browser failed unexpectedly (%v)", r)
		}
	}()
	if o.Format != "pdf" && o.Format != "png" {
		return nil, fmt.Errorf("%q is not pdf or png", o.Format)
	}
	if len(html) > maxRenderHTML {
		return nil, errors.New("the page is too large to render")
	}
	if o.Width <= 0 || o.Width > 3840 {
		o.Width = 1280
	}
	chrome := b.chrome()
	if chrome == "" {
		return nil, errors.New("no Chrome, Chromium or Edge was found: install Google Chrome to save a PDF or a PNG")
	}
	b.mu.Lock()
	helper := b.helper
	b.mu.Unlock()
	if helper != nil {
		return b.renderInHelper(ctx, html, chrome, o)
	}
	return renderChrome(ctx, html, chrome, o)
}

func (b *Browser) renderInHelper(ctx context.Context, html, chrome string, o RenderOptions) ([]byte, error) {
	r, err := b.askHelper(ctx, helperRequest{Chrome: chrome, Render: &o, HTML: html, TimeoutMS: (90 * time.Second).Milliseconds()})
	if err != nil {
		return nil, fmt.Errorf("could not render the page: %v", err)
	}
	return r.PNG, nil
}

// renderChrome loads the HTML into a blank tab with the network blocked,
// then prints it (PDF) or takes a picture of all of it (PNG).
func renderChrome(ctx context.Context, html, chrome string, o RenderOptions) ([]byte, error) {
	profile, err := os.MkdirTemp("", "ws-render-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(profile)
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(chrome),
		chromedp.UserDataDir(profile),
		chromedp.WindowSize(o.Width, 900),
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
	// nothing leaves the computer: only data: URLs (the page's own
	// pictures and fonts) load
	paused := chromedp.Events(tctx, fetch.RequestPaused)
	go func() {
		defer func() { _ = recover() }()
		for e, err := range paused {
			if err != nil {
				return
			}
			if strings.HasPrefix(e.Request.URL, "data:") || e.Request.URL == "about:blank" {
				_, _ = chromedp.Call(tctx, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: e.RequestID})
			} else {
				_, _ = chromedp.Call(tctx, fetch.FailRequest, fetch.FailRequestParams{RequestID: e.RequestID, ErrorReason: network.ErrorReasonBlockedByClient})
			}
		}
	}()
	if _, err := chromedp.Call(tctx, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*", RequestStage: fetch.RequestStageRequest}}}); err != nil {
		return nil, fmt.Errorf("could not start Chrome: %v", err)
	}
	if o.Dark {
		_, _ = chromedp.Call(tctx, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: "dark"}}})
	}
	if err := chromedp.Do(tctx, chromedp.Navigate("about:blank")); err != nil {
		return nil, fmt.Errorf("could not open a blank page: %v", err)
	}
	tree, err := chromedp.Call(tctx, page.GetFrameTree, cdp.Empty{})
	if err != nil {
		return nil, fmt.Errorf("could not render the page: %v", err)
	}
	if _, err := chromedp.Call(tctx, page.SetDocumentContent, page.SetDocumentContentParams{FrameID: tree.FrameTree.Frame.ID, HTML: html}); err != nil {
		return nil, fmt.Errorf("could not render the page: %v", err)
	}
	_ = chromedp.Do(tctx, chromedp.Sleep(400*time.Millisecond)) // fonts and pictures from data: URLs
	var out []byte
	if o.Format == "pdf" {
		yes := true
		r, err := chromedp.Call(tctx, page.PrintToPDF, page.PrintToPDFParams{PrintBackground: &yes, PreferCSSPageSize: &yes})
		if err != nil {
			return nil, fmt.Errorf("could not make the PDF: %v", err)
		}
		out = r.Data
	} else if out, err = chromedp.Run(tctx, chromedp.FullScreenshot(100)); err != nil {
		return nil, fmt.Errorf("could not take the picture: %v", err)
	}
	return out, nil
}
