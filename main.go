// Command Flow Studio is the desktop app: a Wails shell around core.Hub.
//
//	WorkflowStudio         start the desktop app
//	WorkflowStudio window [--folder DIR]  another main window (File › New window)
//	WorkflowStudio agentbridge run the agentbridge MCP server on stdio (started by the agent CLIs)
//	WorkflowStudio aishim <cli> run claude/copilot for a tool and record the AI it uses
//	WorkflowStudio devserver   serve the real backend to the browser preview (development)
//	WorkflowStudio copilot-hook permission   Copilot CLI permission hook (asks in the app)
package main

import (
	"embed"
	"flag"
	"fmt"
	"os"
	"workflowstudio/internal/browser"
	"workflowstudio/internal/core"
	"workflowstudio/internal/crashlog"
	"workflowstudio/internal/store"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"workflowstudio/internal/aishim"
	"workflowstudio/internal/extension"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if len(os.Args) > 1 && os.Args[1] == "aishim" {
		os.Exit(aishim.Main(os.Args[2:]))
	}
	if len(os.Args) > 2 && os.Args[1] == "copilot-hook" && os.Args[2] == "permission" {
		if err := extension.PermissionHook(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "copilot-hook:", err)
		}
		return // always exit 0: no output means Copilot's own default
	}
	if len(os.Args) > 1 && os.Args[1] == "devserver" {
		if err := devServer(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "devserver:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "browser-read" { // one page read with Chrome (internal/browser/helper.go)
		os.Exit(browser.HelperMain(os.Stdin, os.Stdout))
	}
	if len(os.Args) > 1 && os.Args[1] == "tool" { // Flow Studio's tools without MCP (agents' shell)
		os.Exit(extension.RunToolCLI(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "agentbridge" {
		if err := extension.ServeMCP(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "agentbridge:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "runner" { // a window for one flow (runner.go)
		crashlog.Start(store.DefaultDir(), "runner")
		if err := runnerMain(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "runner:", err)
			os.Exit(1)
		}
		return
	}
	o := core.Options{}
	var agentName, model string
	if len(os.Args) > 1 && os.Args[1] == "window" { // another main window (core/windows.go)
		fs := flag.NewFlagSet("window", flag.ExitOnError)
		folder := fs.String("folder", "", "the folder to open")
		fs.StringVar(&agentName, "agent", "", "claude, copilot or mock")
		fs.StringVar(&model, "model", "", "the model")
		_ = fs.Parse(os.Args[2:])
		o.StartFolder, o.NewWindow = *folder, true
	}
	// a crash closes the window with no word: keep why, and say so next time
	lastCrash = crashlog.Take(store.DefaultDir())
	crashlog.Start(store.DefaultDir(), "app")
	app, err := newAppWith(o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Flow Studio:", err)
		os.Exit(1)
	}
	if token := os.Getenv(core.RunnerTokenEnv); o.NewWindow && token != "" && agentName != "" {
		os.Unsetenv(core.RunnerTokenEnv) // the session's token, not for the tools it starts
		if err := app.hub.SetAgent(agentName, token, model); err != nil {
			fmt.Fprintln(os.Stderr, "window: agent:", err)
		}
	}
	err = wails.Run(&options.App{
		Menu:             appMenu(app),
		Title:            "Flow Studio",
		Width:            startWidth,
		Height:           startHeight,
		MinWidth:         minWidth,
		MinHeight:        minHeight,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 13, G: 17, B: 23, A: 1},
		OnStartup:        app.startup,
		OnDomReady:       fitWindow,
		OnShutdown:       app.shutdown,
		Bind:             []interface{}{app},
		Mac: &mac.Options{
			TitleBar: mac.TitleBarDefault(),
			About:    &mac.AboutInfo{Title: "Flow Studio", Message: "Design, run and chat with AI flows, with Claude or GitHub Copilot. Formerly Workflow Studio and FlowWright."},
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Flow Studio:", err)
		os.Exit(1)
	}
}
