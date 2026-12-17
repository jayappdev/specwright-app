package main

import (
	"context"
	"log/slog"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// The window's size at start (main.go), and the smallest it may be.
const (
	startWidth, startHeight = 1360, 880
	minWidth, minHeight     = 900, 600
)

// Room left on the screen around the window: the taskbar or menu bar and
// the window's own frame, which the screen's size does not count.
const fitMarginX, fitMarginY = 40, 96

// fitWindow makes the window fit the screen it opens on. At its start size
// it is taller than a 1366×768 laptop screen, and Windows then puts its
// title bar above the top of the screen, out of reach with its Minimize,
// Maximize and Close buttons. On a screen too small even for its smallest
// size it opens maximized. Only when the page first loads: a reload keeps
// the size you gave the window.
func fitWindow(ctx context.Context) { fitOnce.Do(func() { fit(ctx) }) }

var fitOnce sync.Once

func fit(ctx context.Context) {
	screens, err := runtime.ScreenGetAll(ctx)
	if err != nil || len(screens) == 0 {
		slog.Debug("fit window: no screen", "err", err)
		return
	}
	s := screens[0]
	for _, x := range screens {
		if x.IsCurrent {
			s = x
			break
		}
		if x.IsPrimary {
			s = x
		}
	}
	w, h, max := fitSize(s.Size.Width, s.Size.Height)
	switch {
	case max:
		runtime.WindowMaximise(ctx)
	case w != startWidth || h != startHeight:
		runtime.WindowSetSize(ctx, w, h)
		runtime.WindowCenter(ctx)
	}
}

// fitSize is the window's size on a screen of sw×sh (logical pixels), or
// max when even its smallest size does not fit. 0×0 (unknown) keeps the
// start size.
func fitSize(sw, sh int) (w, h int, max bool) {
	if sw <= 0 || sh <= 0 {
		return startWidth, startHeight, false
	}
	w, h = min(startWidth, sw-fitMarginX), min(startHeight, sh-fitMarginY)
	if w < minWidth || h < minHeight {
		return startWidth, startHeight, true
	}
	return w, h, false
}
