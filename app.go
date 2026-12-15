package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"workflowstudio/internal/crashlog"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/core"
)

// App exposes core.Hub to the UI. Wails binds every exported method; the
// frontend calls them as window.go.main.App.<Method>(...) and receives hub
// events on the "hub:event" channel.
type App struct {
	ctx   context.Context
	hub   *core.Hub
	unsub func()
}

// lastCrash is the crash report of the app's last run, shown once.
var (
	lastCrash   *crashlog.Report
	lastCrashMu sync.Mutex
)

// LastCrash is the report of a crash that closed the app (or a flow's
// window) since it was last shown, once; nil when there is none.
func (a *App) LastCrash() *crashlog.Report {
	lastCrashMu.Lock()
	defer lastCrashMu.Unlock()
	r := lastCrash
	lastCrash = nil
	return r
}

// NewApp creates the hub.
func NewApp() (*App, error) { return newApp("") }

// newApp creates the hub with its data in storeDir ("" = the app's usual folder).
func newApp(storeDir string) (*App, error) { return newAppWith(core.Options{StoreDir: storeDir}) }

// newAppWith creates the hub with these options (a runner window's, say).
func newAppWith(o core.Options) (*App, error) {
	// a Finder-launched app gets a minimal PATH: borrow the login shell's so
	// claude, copilot, node, go and mvn are found
	core.UseLoginShellPath()
	exe, _ := os.Executable()
	o.AIShimExe = exe
	o.DataOutOfProjects = true // Workflow Studio's files stay out of the person's project unless they move them in
	h, err := core.New(o)
	if err != nil {
		return nil, err
	}
	return &App{hub: h}, nil
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.hub.Clipboard = func(text string) error { return runtime.ClipboardSetText(ctx, text) }
	a.hub.SetOnFocus(func() { // another window asked for this one (core/windows.go)
		runtime.WindowUnminimise(ctx)
		runtime.WindowShow(ctx)
		runtime.Show(ctx)
	})
	ch, unsub := a.hub.Bus.Subscribe(1024, nil)
	a.unsub = unsub
	go func() {
		for e := range ch {
			if e.Type == "workspace.opened" && a.hub.RunnerFlow() == "" { // the title names the folder
				runtime.WindowSetTitle(ctx, filepath.Base(e.Summary)+" — Workflow Studio")
			}
			runtime.EventsEmit(ctx, "hub:event", e)
		}
	}()
}

func (a *App) shutdown(context.Context) {
	if a.unsub != nil {
		a.unsub()
	}
	a.hub.Close()
}

// --- app & agent ---------------------------------------------------------

func (a *App) Info() core.Info                            { return val(a.hub.Info()) }
func (a *App) DetectCredentials() []core.CredentialSource { return val(a.hub.DetectCredentials()) }
func (a *App) SetAgent(name, token, model string) error   { return a.hub.SetAgent(name, token, model) }
func (a *App) ClearToken()                                { a.hub.ClearToken() }

// OpenNewWindow opens folder in a new Workflow Studio window ("" = one with no
// folder); a folder open in another window brings that one forward.
func (a *App) OpenNewWindow(folder string) (core.NewWindowResult, error) {
	return ok(a.hub.OpenNewWindow(folder))
}

// ChooseFolder asks for a folder without opening it here ("" = cancelled).
func (a *App) ChooseFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder to open in a new window", CanCreateDirectories: true})
}

// OpenRunnerWindow opens a flow in a Workflow Studio window of its own, where
// it can be run and watched apart from the rest of the app.
func (a *App) OpenRunnerWindow(flowID string) error { return a.hub.OpenRunnerWindow(flowID) }

// SetCopilotWeb sets which web pages Copilot may open in runs.
func (a *App) SetCopilotWeb(w agent.WebAccess) error { return a.hub.SetCopilotWeb(w) }
