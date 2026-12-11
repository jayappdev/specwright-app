package main

import (
	goruntime "runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// appMenu is the macOS menu bar: the usual App, Edit and Window menus plus
// File › New window and Open folder (core/windows.go). Elsewhere the
// window has no menu bar, as before; the same commands are in the app.
func appMenu(app *App) *menu.Menu {
	if goruntime.GOOS != "darwin" {
		return nil
	}
	m := menu.NewMenu()
	m.Append(menu.AppMenu())
	file := m.AddSubmenu("File")
	file.AddText("New Window", keys.Combo("n", keys.CmdOrCtrlKey, keys.ShiftKey), func(*menu.CallbackData) {
		if _, err := app.hub.OpenNewWindow(""); err != nil {
			runtime.EventsEmit(app.ctx, "menu", "error", err.Error())
		}
	})
	// these ask in the window, which knows the recent folders and shows errors
	file.AddText("Open Folder…", keys.CmdOrCtrl("o"), func(*menu.CallbackData) {
		runtime.EventsEmit(app.ctx, "menu", "openFolder")
	})
	file.AddText("Open Folder in New Window…", keys.Combo("o", keys.CmdOrCtrlKey, keys.ShiftKey), func(*menu.CallbackData) {
		runtime.EventsEmit(app.ctx, "menu", "openFolderNewWindow")
	})
	m.Append(menu.EditMenu())
	m.Append(menu.WindowMenu())
	return m
}
