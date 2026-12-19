// Package core wires the internal packages into the Hub, the single object
// the desktop UI (through app.go) and the headless runner talk to.
package core

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/textutil"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/aishim"
	"workflowstudio/internal/apphome"
	"workflowstudio/internal/browser"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/library"
	"workflowstudio/internal/memory"
	"workflowstudio/internal/safeenv"
	"workflowstudio/internal/speckit"
	"workflowstudio/internal/storage"
	"workflowstudio/internal/store"
	"workflowstudio/internal/watch"
	"workflowstudio/internal/workflow"
)

// Version of the app.
const Version = "0.1.0"

// Hub owns the bus, store, agents, extension bridge and the open workspace.
type Hub struct {
	probing           atomic.Bool // Info's background version checks are running
	dataOutOfProjects bool        // Options.DataOutOfProjects
	Bus               *bus.Bus
	Store             *store.Store
	Agents            *agent.Registry
	Bridge            *extension.Bridge
	// Browser: pages of sites the person signed in to (browse_page)
	Browser *browser.Browser

	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.RWMutex
	root    string
	profile *workflow.Profile
	wf      *workflow.Workflow
	exts    *extension.Store
	pkgs    *extension.PackageStore
	runner  *workflow.Runner
	// side runs the app's own background AI work (condensing a knowledge
	// base) as Ask AI runs, beside the person's own: the runner takes one
	// run at a time (sideai.go)
	side       *workflow.Runner
	watcher    *watch.Watcher
	stopWatch  context.CancelFunc
	agentName  string
	model      string
	token      string              // session-only credential, never persisted
	runnerFlow string              // Options.Runner
	headless   bool                // Options.Headless
	noTriggers bool                // Options.NoTriggers
	win        windowState         // this window among the others (windows.go)
	folderLock string              // the claim on the open folder (windows.go)
	chats      chatState           // live chat sessions (chatflow.go)
	sec        *secretsService     // session secrets, pending prompts, resolved values (secrets.go)
	qs         questionsState      // ask_user questions waiting for a person (questions.go)
	slices     *sliceRuns          // what Next slice and Run all slices keep between runs (sliceruns.go)
	flowRuns   map[string]*flowRun // live flow runs
	attn       attention           // OS notifications for waits (attention.go)
	// Clipboard copies text for a flow output's "copy" action (set by the
	// desktop app; nil in headless runs).
	Clipboard func(string) error
	// admin mode: the signing key, trusted admins and the app-wide catalog
	// of managed tools (global, not per workspace; admin.go)
	admin     *adminService
	secretKey []byte            // the passphrase-protected secrets key, unlocked (secretkey.go)
	lib       *librariesService // corporate libraries, project skills and scripts (libraries.go)
	flows     *flowsService     // the flow designer (flows.go)
	results   *resultsService   // run results folders, digests, threads (results.go)
	tools     *builtin.Box      // built-in agent tools (read_file, edit_file, …)
	// kbBrowse reads a signed-in page for a knowledge base (nil: the
	// signed-in browser); tests give a stand-in
	kbBrowse  func(ctx context.Context, url string) (builtin.BrowsedPage, error)
	aiShimDir string // claude/copilot launchers put first on tools' PATH ("" = off)
	// Chatflow memory: the open project's .codegen/memory.db (chatmemory.go)
	memMu     sync.Mutex
	mem       *memory.DB
	memRoot   string
	memClosed bool // the hub is closed: memory is not opened again
	// sessions being compacted (chatcompact.go)
	compactMu  sync.Mutex
	compacting map[string]bool
	// Spec Kit download (see speckit.go)
	sk        skDownload          // the Spec Kit download in progress (speckit.go)
	specIdx   specIndexState      // what step runs read through spec_index (specindex.go)
	queue     *queueState         // open items of a tracked step running now (queue.go)
	runCover  map[string][]string // the items each tracked run works on (queue.go)
	traceMu   sync.Mutex          // trace.json: one writer at a time
	perms     permissionState     // permission prompts (permissions.go)
	runs      map[string]*workflow.Run
	reviewing map[string]bool // the reviews running now (reviews.go)
	testCalls chan testCall
	trig      *triggerStore  // triggers.go: the open project's trigger state
	allow     *flowAllow     // triggerallow.go: the flows whose triggers may start here
	sched     sync.WaitGroup // the triggers' scheduler goroutines (Close waits for them)
	afterRun  sync.WaitGroup // what a step does once its run is over (its record; Close waits)

}

// Options configure New.
type Options struct {
	StoreDir string // default store.DefaultDir() (Flow Studio's home, apphome.go)
	Agent    string // default "claude"
	// AIShimExe is this program's path, for the claude/copilot launchers
	// that count the AI a tool uses itself (see internal/aishim). Empty
	// leaves tools' PATH alone.
	AIShimExe string
	// Runner: this app is a runner window for one flow (the flow's id):
	// it runs and shows that flow only, and leaves the background work
	// (schedules and triggers, archiving, marking interrupted runs) to the
	// main Flow Studio window.
	Runner string
	// StartFolder: the folder this window opens with (a window opened with
	// "Open in new window"); NewWindow: a window opened with New window,
	// which does not reopen the last folder (windows.go)
	StartFolder string
	NewWindow   bool
	// DataOutOfProjects: Flow Studio's working files for a project (workflow
	// progress, run results, caches, the archive) are always kept on this
	// computer (~/.flowwright/projects), never in the project: a folder that
	// has them inside is moved out when opened, and SetStorage does not move
	// them back. Its flows, knowledge bases and tools are one library every
	// folder shares (~/.flowwright/library, internal/library). The project
	// keeps only Spec Kit's files, the specs, the code and the agent's
	// instructions and skills.
	DataOutOfProjects bool
	// Headless: no window (the headless command). It does not claim the
	// folders it opens, which is how windows keep to one per folder, so
	// the app can open a project a headless run or runner is working in.
	Headless bool
	// NoTriggers: opening a project does not run its schedules and other
	// triggers here (a one-off headless run); they stay with the app or
	// headless -serve (triggerowner.go).
	NoTriggers bool
}

// New creates a hub. Call Close when done.
func New(o Options) (*Hub, error) {
	if o.StoreDir == "" {
		moveHome() // a move to ~/.flowwright an admin asked for (apphome.go)
		o.StoreDir = store.DefaultDir()
	}
	safeenv.SetKeep(policyKeepEnv) // commands do not inherit secrets (item 5)
	st, err := store.Open(o.StoreDir)
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}
	if o.Runner == "" { // runs another window is running are skipped (their owner is alive)
		st.MarkInterrupted()
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &Hub{Bus: bus.New(), Store: st, Agents: agent.NewRegistry(), ctx: ctx, cancel: cancel,
		agentName: o.Agent, runs: map[string]*workflow.Run{}, runnerFlow: o.Runner, dataOutOfProjects: o.DataOutOfProjects,
		headless: o.Headless, noTriggers: o.NoTriggers}
	h.sec = newSecretsService(st.Redactor(), h.Bus, h, h.secretRunOf)
	if h.agentName == "" {
		h.agentName = "claude"
	}
	h.admin = newAdminService(st.Dir(), extension.NewManagedStore(filepath.Join(st.Dir(), "managed-tools.json")))
	_, _ = store.Claim(h.appClaim()) // this window uses the data folder: no move while it runs (apphome.go)
	h.lib = newLibrariesService(st.Dir(), h.admin, h)
	h.flows = &flowsService{ws: h, tools: h, runs: h, ctx: func() context.Context { return h.ctx }}
	h.results = &resultsService{store: st, bus: h.Bus, ws: h}
	h.slices = newSliceRuns()
	h.Browser = browser.New(filepath.Join(st.Dir(), "browser")) // the app's data, never a project
	h.tools = h.newToolbox()
	if o.AIShimExe != "" {
		// a page is read in a process of its own: a failure in Chrome or
		// its driver never takes the app down
		h.Browser.SetHelper(o.AIShimExe, "browser-read")
		dir := filepath.Join(st.Dir(), "aishim")
		if err := aishim.Install(dir, o.AIShimExe); err == nil {
			h.aiShimDir = dir
		}
	}
	h.results.watchRunEnds(h.ctx)
	h.reportStoreErrors()
	h.applyTimezone() // {{date}} and {{now}} in the person's timezone (preferences.go)
	h.win = windowState{start: o.StartFolder, newWindow: o.NewWindow}
	go h.attentionLoop(h.attentionSubscribe()) // a runner window notifies for its own run
	if o.Runner == "" {
		go h.focusLoop()
		go h.autoArchiveLoop()
		go h.compactLoop()
	}
	h.Bus.SetFilter(func(e *bus.Event) { st.Redactor().Event(e); e.Redacted = true })
	br, err := extension.StartBridge(h)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("start extension bridge: %w", err)
	}
	h.Bridge = br
	return h, nil
}

// Close stops the watcher, cancels live runs and closes the bridge.
func (h *Hub) Close() {
	defer h.releaseClaims()
	h.tools.Close()
	h.closeMemory()
	h.results.stop() // no new results folders
	h.mu.Lock()
	if h.stopWatch != nil {
		h.stopWatch()
	}
	live := make([]*workflow.Run, 0, len(h.runs))
	for _, r := range h.runs {
		r.Cancel()
		live = append(live, r)
	}
	flows := make([]*flowRun, 0, len(h.flowRuns))
	for _, fr := range h.flowRuns {
		flows = append(flows, fr)
	}
	h.mu.Unlock()
	for _, fr := range flows { // flow runs still going stop (a finished one: nothing to do)
		if fr.Cancel != nil {
			fr.Cancel()
		}
	}
	h.cancel()
	waitTimeout(&h.sched, 3*time.Second) // the scheduler and its folder watchers stop
	for _, r := range live {             // let runs record their end before we return
		select {
		case <-r.Done():
		case <-time.After(3 * time.Second):
		}
	}
	waitTimeout(&h.afterRun, 3*time.Second) // and what they write once over (a track's record)
	wait := time.After(3 * time.Second)     // flow runs too: they write their record and files last
	for _, fr := range flows {
		if fr.Done == nil {
			continue
		}
		select {
		case <-fr.Done:
		case <-wait:
		}
	}
	if h.Bridge != nil {
		_ = h.Bridge.Close()
	}
	h.results.wait() // finish writing results folders
	// Last, once nothing records runs any more: the history database is
	// flushed and its file let go (Windows cannot delete or move an open
	// file, which left test folders and a quit app's database locked).
	if h.Store != nil {
		if err := h.Store.Close(); err != nil {
			slog.Warn("closing the history database", "err", err)
		}
	}
}

// Info is the startup snapshot for the UI.
type Info struct {
	Version   string              `json:"version"`
	Workspace string              `json:"workspace"`
	Agent     string              `json:"agent"`
	Model     string              `json:"model"`
	HasToken  bool                `json:"hasToken"`
	Agents    []agent.Status      `json:"agents"`
	StoreDir  string              `json:"storeDir"`
	Node      string              `json:"node"`
	Languages map[string][]string `json:"languages"`
	LangOrder []string            `json:"langOrder"`
	// Runtimes are the tool languages installed here, in priority order
	// (Node.js → Go → Java → Bash); "Auto" uses the first.
	Runtimes []string `json:"runtimes"`
	// OS is the operating system (darwin, windows, linux): where secrets are kept is named after it.
	OS string `json:"os"`
	// Runner: the flow this window runs, when it is a runner window
	Runner string `json:"runner,omitempty"` // StartFolder and NewWindow: this window was opened with Open in new
	// window (on that folder) or New window (on none) (windows.go)
	StartFolder string `json:"startFolder,omitempty"`
	NewWindow   bool   `json:"newWindow,omitempty"`
}

// Info reports versions, agents and the open workspace.
func (h *Hub) Info() Info {
	// answer from the caches at once: asking each CLI for its version and
	// checking java start processes, which held up the first paint (P2).
	// What is not known yet is asked in the background, in parallel, and
	// "info.probed" tells the UI to ask again.
	sts := h.agentStatuses(agent.CachedOnly(h.ctx))
	probe := runtimeNeedsProbe()
	for _, s := range sts {
		if s.Available && s.Version == "" && agent.NeedsProbe(s.Path) {
			probe = true
		}
	}
	if probe {
		if h.probing.CompareAndSwap(false, true) {
			go h.probeInfo()
		}
	}
	node, _ := exec.LookPath("node")
	h.mu.RLock()
	defer h.mu.RUnlock()
	return Info{Version: Version, Runner: h.runnerFlow, StartFolder: h.win.start, NewWindow: h.win.newWindow, Workspace: h.root, Agent: h.agentName, Model: h.model, HasToken: h.token != "", Agents: sts,
		StoreDir: h.Store.Dir(), Node: node, Languages: workflow.Languages, LangOrder: workflow.LanguageOrder, Runtimes: runtimes(true), OS: runtime.GOOS}
}

// agentStatuses asks each agent for its status, in parallel.
func (h *Hub) agentStatuses(ctx context.Context) []agent.Status {
	names := []string{"claude", "copilot", "mock"}
	out := make([]*agent.Status, len(names))
	var wg sync.WaitGroup
	for i, n := range names {
		d, err := h.Agents.Get(n)
		if err != nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := d.Status(ctx)
			out[i] = &s
		}()
	}
	wg.Wait()
	var sts []agent.Status
	for _, s := range out {
		if s != nil {
			sts = append(sts, *s)
		}
	}
	return sts
}

// probeInfo fills the caches Info answers from, then tells the UI.
func (h *Hub) probeInfo() {
	defer h.probing.Store(false) // a CLI installed later is asked at the next Info
	ctx, cancel := context.WithTimeout(h.ctx, 4*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); h.agentStatuses(ctx) }()
	go func() { defer wg.Done(); runtimes(false) }()
	wg.Wait()
	if h.ctx.Err() == nil {
		h.Bus.Publish(bus.Event{Type: "info.probed"})
	}
}

// SetAgent chooses the agent CLI. A token, if given, is kept in memory for
// this session only and handed to the CLI through its environment.
func (h *Hub) SetAgent(name, token, model string) error {
	if _, err := h.Agents.Get(name); err != nil {
		return err
	}
	token = strings.TrimSpace(token)
	if strings.ContainsAny(token, " \t\n") {
		return errors.New("a token cannot contain whitespace")
	}
	if name == "copilot" && strings.HasPrefix(token, "ghp_") {
		return errors.New("the Copilot CLI rejects classic tokens (ghp_…); create a fine-grained token (github_pat_…) with the “Copilot Requests” permission")
	}
	h.mu.Lock()
	h.agentName, h.model = name, strings.TrimSpace(model)
	if token != "" {
		h.token = token
		h.Store.Redactor().Add(token)
	}
	h.mu.Unlock()
	return nil
}

// SetCopilotWeb sets which web pages Copilot may open in runs ("none",
// "sites" with a list of domains or https URLs, or "all"). Copilot runs
// without a person at the keyboard, so a page it may not open is denied.
func (h *Hub) SetCopilotWeb(w agent.WebAccess) error {
	switch w.Mode {
	case "", "none":
		w = agent.WebAccess{Mode: "none"}
	case "all":
		w.Sites = nil
	case "sites":
		var sites []string
		for _, s := range w.Sites {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			if strings.ContainsAny(s, " \t\n,;") {
				return fmt.Errorf("%q: give one domain or URL per line", s)
			}
			if strings.Contains(s, "://") && !strings.HasPrefix(s, "https://") && !strings.HasPrefix(s, "http://") {
				return fmt.Errorf("%q: only http and https addresses", s)
			}
			sites = append(sites, s)
		}
		if len(sites) == 0 {
			return errors.New("name at least one site, or choose no web access")
		}
		w.Sites = sites
	default:
		return fmt.Errorf("unknown web access %q", w.Mode)
	}
	d, err := h.Agents.Get("copilot")
	if err != nil {
		return err
	}
	cp, ok := d.(*agent.Copilot)
	if !ok {
		return errors.New("the Copilot driver cannot take web settings")
	}
	cp.SetWeb(w)
	return nil
}

// ClearToken forgets the session token.
func (h *Hub) ClearToken() { h.mu.Lock(); h.token = ""; h.mu.Unlock() }

func (h *Hub) childEnv() []string {
	h.mu.RLock()
	root := h.root
	h.mu.RUnlock()
	return append(h.tokenEnv(), h.agentPackageEnv(root)...)
}

// cliEnvKeys: the login shell's network settings a command the app runs
// itself needs and a Finder-launched app does not get (only PATH is taken
// over at start): the proxy, the company's certificates, gh's host.
var cliEnvKeys = []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy",
	"SSL_CERT_FILE", "SSL_CERT_DIR", "GIT_SSL_CAINFO", "GH_HOST", "GH_CONFIG_DIR", "XDG_CONFIG_HOME"}

// cliEnv is the whole environment for a command the app runs itself (gh,
// git): this process's (HOME, PATH, the keychain), the login shell's
// network settings it lacks, then childEnv and extra. childEnv alone only
// adds to an environment: a command given just that has no HOME, so it
// finds no sign-in.
func (h *Hub) cliEnv(extra ...string) []string {
	env := os.Environ()
	for _, k := range cliEnvKeys {
		if _, ok := os.LookupEnv(k); !ok {
			if v := loginShellEnv()[k]; v != "" {
				env = append(env, k+"="+v)
			}
		}
	}
	return append(append(env, h.childEnv()...), extra...)
}

func (h *Hub) tokenEnv() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	env := append([]string{}, h.Bridge.Env()...)
	// a tool call may wait for the user to type a secret: give the CLI's
	// MCP client the same patience as the bridge (Claude Code reads this)
	env = append(env, fmt.Sprintf("MCP_TOOL_TIMEOUT=%d", (AskSecretsTimeout+time.Minute).Milliseconds()))
	if h.token != "" {
		switch h.agentName {
		case "copilot":
			env = append(env, "COPILOT_GITHUB_TOKEN="+h.token)
		case "claude":
			if strings.HasPrefix(h.token, "sk-ant-oat") {
				env = append(env, "CLAUDE_CODE_OAUTH_TOKEN="+h.token)
			} else {
				env = append(env, "ANTHROPIC_API_KEY="+h.token)
			}
		}
	}
	return env
}

// WorkspaceState is everything the UI shows about the open workspace.
type WorkspaceState struct {
	Root       string                `json:"root"`
	Name       string                `json:"name"`
	Profile    *workflow.Profile     `json:"profile"`
	Libraries  []workflow.Library    `json:"libraries"`
	Workflow   *workflow.Workflow    `json:"workflow"`
	Extensions []extension.Extension `json:"extensions"`
	FileCount  int                   `json:"fileCount"`
	SpecKit    bool                  `json:"specKit"` // .specify/ exists
	SpecKitSet speckit.Info          `json:"speckit"`
	Projects   []SpecProject         `json:"projects"` // the workspace's Spec Kit projects
	// where Flow Studio keeps this folder's files (internal/storage): "project"
	// (.codegen in the folder), "local" (on this computer) or "none" yet
	Storage string `json:"storage"`
	DataDir string `json:"dataDir,omitempty"` // the folder "local" keeps them in
	// Fresh: the folder had no Flow Studio files when it was opened (only on
	// OpenWorkspace's answer), so the app asks where to keep them
	Fresh bool `json:"fresh,omitempty"`
	// MovedOut: where the folder's Flow Studio files went when it was opened,
	// from a .codegen folder in the project (DataOutOfProjects)
	MovedOut string `json:"movedOut,omitempty"`
	// Library: what the folder's flows, knowledge bases and tools brought
	// into the shared library when it was opened (once)
	Library *library.Report `json:"library,omitempty"`
}

// OpenWorkspace makes root the workspace: loads its profile, workflow and
// extensions and starts the watcher. A main window first claims the
// folder (windows.go): one open in another window is not opened twice.
func (h *Hub) OpenWorkspace(root string) (WorkspaceState, error) {
	abs := apphome.ExpandHome(root)
	if a, err := filepath.Abs(abs); err == nil {
		abs = a
	}
	old, claimed, err := h.claimFolder(abs)
	if err != nil {
		return WorkspaceState{}, err
	}
	st, err := h.openWorkspace(root)
	switch {
	case err != nil && claimed != old:
		store.Release(claimed) // stay on the folder that was open
	case err == nil && old != claimed:
		store.Release(old)
		h.mu.Lock()
		h.folderLock = claimed
		h.mu.Unlock()
	}
	return st, err
}

func (h *Hub) openWorkspace(root string) (WorkspaceState, error) {
	root = apphome.ExpandHome(root)
	abs, err := filepath.Abs(root)
	if err != nil {
		return WorkspaceState{}, err
	}
	fi, err := os.Stat(abs)
	if err != nil || !fi.IsDir() {
		return WorkspaceState{}, fmt.Errorf("%s is not a folder", root)
	}
	if a := h.activeRun(); a != nil {
		// the folder already open (the window reloaded while a step runs
		// or waits for approval) stays open as it is
		if cur, err := h.Workspace(); err == nil && cur.Root == abs {
			return cur, nil
		}
		return WorkspaceState{}, errors.New("finish or cancel the running step before switching workspace")
	}
	if err := notFlowWrightsOwn(abs, h.Store.Dir()); err != nil {
		return WorkspaceState{}, err
	}
	mode := storage.Mode(abs)
	fresh := mode == storage.None
	movedOut := ""
	if h.dataOutOfProjects && mode != storage.Local {
		dst, err := storage.MakeLocal(abs)
		if err != nil {
			return WorkspaceState{}, fmt.Errorf("keeping Flow Studio's files for %s in %s: %w", filepath.Base(abs), apphome.ProjectsDir(), err)
		}
		if mode == storage.Project {
			movedOut = dst
		}
	}
	if err := storage.Repair(abs); err != nil { // its files' folder on this computer was cleared
		return WorkspaceState{}, fmt.Errorf("Flow Studio's folder for %s: %w", filepath.Base(abs), err)
	}
	// its flows, knowledge bases and tools are the shared library's
	var lib *library.Report
	if h.dataOutOfProjects {
		var rep library.Report
		if t := storage.Target(abs); t != "" && !library.Linked(t) {
			r, err := library.Join(t, library.Dir(), abs)
			if err != nil {
				return WorkspaceState{}, fmt.Errorf("sharing %s's flows, knowledge bases and tools with every folder (%s): %w", filepath.Base(abs), library.Dir(), err)
			}
			keepChoices(t, r)
			rep = r
		}
		// and those of every other project kept on this computer, so a
		// project moved out earlier is shared without being opened again
		others, err := joinKeptProjects(library.Dir())
		if err != nil {
			h.Bus.Publish(bus.Event{Type: "library.error", Summary: "Some projects' flows, knowledge bases and tools could not join the shared library: " + err.Error()})
		}
		rep.Added += others.Added
		rep.Renamed = append(rep.Renamed, others.Renamed...)
		// and the folders Flow Studio worked in before (its runs' folders,
		// the folders this one is inside) whose .codegen is still in them
		known, moved, err := h.bringInKnownFolders(abs)
		if err != nil {
			h.Bus.Publish(bus.Event{Type: "library.error", Summary: "Some folders' flows, knowledge bases and tools could not join the shared library: " + err.Error()})
		}
		rep.Added += known.Added
		rep.Renamed = append(rep.Renamed, known.Renamed...)
		rep.From = moved
		if rep.Added+len(rep.Renamed) > 0 {
			lib = &rep
		}
	}
	prof, err := workflow.LoadProfile(abs)
	if err != nil {
		return WorkspaceState{}, fmt.Errorf("profile: %w", err)
	}
	// the selected Spec Kit project's workflow (each project has its own)
	wf, err := workflow.LoadProject(abs, prof.SpecProject, nil, true)
	if err == nil && workflow.TrackByID(prof.Track) != nil { // another track was open (tracks.go)
		wf, err = workflow.LoadTrack(abs, prof.SpecProject, prof.Track, wf)
	}
	if err != nil {
		return WorkspaceState{}, fmt.Errorf("workflow: %w", err)
	}
	// a step left running or paused by a previous app session cannot resume
	if h.runnerFlow == "" { // a runner window leaves the main window's workflow alone
		interrupt(wf)
	}
	h.mu.Lock()
	if h.stopWatch != nil {
		h.stopWatch()
	}
	h.root, h.profile, h.wf = abs, prof, wf
	h.exts = extension.NewStore(abs)
	h.pkgs = extension.NewPackageStore(abs)
	h.runner = &workflow.Runner{Bus: h.Bus, Store: h.Store, Agents: h.Agents, Workspace: abs,
		Env: h.childEnv, MCPConfig: h.mcpConfigFor, OnStatus: h.onStepStatus,
		ToolsReached: func(since time.Time) bool { return h.Bridge.LastContact().After(since) },
		AskPermission: func(ctx context.Context, agentID, tool string, input map[string]any) (bool, string) {
			a := h.AskPermission(ctx, extension.PermissionRequest{Agent: agentID, Tool: tool, Input: input})
			return a.Allow, a.Message
		},
		AutoAllow: func(dirs []string) func(string, map[string]any) bool {
			return func(tool string, input map[string]any) bool { return extension.AutoAllowCopilot(tool, input, dirs) }
		},
		AskUser: h.askAgentQuestion}
	rn := h.runner // the side runner: the same settings, its own runs (sideai.go)
	h.side = &workflow.Runner{Bus: rn.Bus, Store: rn.Store, Agents: rn.Agents, Workspace: rn.Workspace, Env: rn.Env, MCPConfig: rn.MCPConfig,
		OnStatus: rn.OnStatus, ToolsReached: rn.ToolsReached, AskPermission: rn.AskPermission, AutoAllow: rn.AutoAllow, AskUser: rn.AskUser}
	h.tools.SetRoot(abs)
	h.watcher = watch.New(abs, time.Second)
	h.watcher.SetIdle(idleScanEvery, h.filesBusy)
	w0 := h.watcher
	h.runner.Flush = func() {
		if ch := w0.Poll(); len(ch) > 0 {
			h.onFiles(ch)
		}
	}
	h.side.Flush = h.runner.Flush
	wctx, stop := context.WithCancel(h.ctx)
	h.stopWatch = stop
	w := h.watcher
	h.mu.Unlock()
	// the baseline scan of a large project took seconds before the folder
	// opened: it is taken in the background (Run starts with it); what
	// needs it waits for w.Ready() (P6)
	go w.Run(wctx, h.onFiles)
	ts := h.triggers(abs)
	ts.mu.Lock()
	ts.projW = w // its scan is kept for files triggers that count changes made while closed
	// this opening's scheduler is the current one from now, not from when
	// its goroutine happens to run: a slower, older one must not take over
	ts.ctx = wctx
	ts.mu.Unlock()
	if h.runnerFlow == "" && !h.noTriggers { // the main window (or headless -serve) runs the triggers, once
		takeTriggers(h.triggerClaim(abs)) // now, so a change seen before the scheduler starts already counts
		h.sched.Add(1)
		go func() { // the project's triggers (schedules, files, after flows); triggers.go
			defer h.sched.Done()
			h.runScheduler(wctx, abs)
		}()
	}
	h.Bus.Publish(bus.Event{Type: "workspace.opened", Summary: abs, Data: map[string]any{"root": abs}})
	st, err := h.Workspace()
	st.Fresh, st.MovedOut, st.Library = fresh, movedOut, lib
	return st, err
}

// SetStorage moves the open folder's Flow Studio files: "local" keeps them
// on this computer (the folder keeps only a link that git ignores), and
// "project" puts them back in the folder as .codegen. Every file moves;
// the workspace is opened again on its files' new place.
func (h *Hub) SetStorage(mode string) (WorkspaceState, error) {
	root, err := h.need()
	if err != nil {
		return WorkspaceState{}, err
	}
	if a := h.activeRun(); a != nil {
		return WorkspaceState{}, errors.New("finish or cancel the running step before moving Flow Studio's files")
	}
	h.mu.Lock()
	if h.stopWatch != nil { // nothing watches or schedules while the files move
		h.stopWatch()
		h.stopWatch = nil
	}
	h.mu.Unlock()
	waitTimeout(&h.sched, 5*time.Second) // as at shutdown: never hang on a stuck trigger
	if h.dataOutOfProjects && mode == storage.Project {
		return WorkspaceState{}, fmt.Errorf("Flow Studio keeps its working files in %s, never in your project; "+
			"Spec Kit's files, the specs, the code and the agent's instructions and skills stay in the project", apphome.ProjectsDir())
	}
	switch mode {
	case storage.Local:
		_, err = storage.MakeLocal(root)
	case storage.Project:
		err = storage.MakeProject(root)
	default:
		err = fmt.Errorf("keep the files %q? Choose local or project", mode)
	}
	st, oerr := h.OpenWorkspace(root)
	if err != nil {
		return st, err
	}
	st.Fresh = false
	return st, oerr
}

// Workspace returns the current workspace state.
func (h *Hub) Workspace() (WorkspaceState, error) {
	h.mu.RLock()
	root, prof, wf, es := h.root, h.profile, h.wf, h.exts
	h.mu.RUnlock()
	if root == "" {
		return WorkspaceState{}, errors.New("no workspace is open")
	}
	exts, err := es.List()
	if err != nil {
		return WorkspaceState{}, err
	}
	sk := h.SpecKitInfo()
	return WorkspaceState{Root: root, Name: filepath.Base(root), Profile: prof, Libraries: h.libsFor(root, prof), Workflow: wf,
		Extensions: exts, FileCount: h.fileCount(root), SpecKit: sk.Initialized, SpecKitSet: sk, Projects: h.projectsOrNil(),
		Storage: storage.Mode(root), DataDir: storage.Target(root)}, nil
}

// idleScanEvery: how often the project is scanned while nothing runs (every
// second while something does).
const idleScanEvery = 4 * time.Second

// filesBusy says whether a run (the spec workflow's or a flow's) is going,
// which the watcher scans for every second.
func (h *Hub) filesBusy() bool {
	if h.activeRun() != nil {
		return true
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.flowRuns) > 0
}

// fileCount is the number of files in the project: the watcher's last scan
// when it has one (P7: no second walk of the tree), else a walk of up to
// 20,000 files. The scan leaves out hidden files and the run history.
func (h *Hub) fileCount(root string) int {
	h.mu.RLock()
	w := h.watcher
	h.mu.RUnlock()
	if w != nil && w.Root() == root {
		if n := w.Len(); n >= 0 {
			return n
		}
	}
	return len(watch.ListFiles(root, 20000))
}

func (h *Hub) need() (string, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.root == "" {
		return "", errors.New("open a workspace first")
	}
	return h.root, nil
}

func (h *Hub) onFiles(chs []watch.Change) {
	h.mu.RLock()
	r := h.runner
	h.mu.RUnlock()
	var free []watch.Change // changes no step run made
	for _, c := range chs {
		if r != nil && r.FileChanged(c) {
			continue
		}
		free = append(free, c)
	}
	h.Bus.Publish(bus.Event{Type: "workspace.files", Summary: fmt.Sprintf("%d file(s) changed", len(chs)), Data: map[string]any{"changes": chs, "unattributed": len(free)}})
	h.mu.RLock()
	root := h.root
	h.mu.RUnlock()
	h.noteFileChanges(root, free) // "files" triggers (triggers.go)
}

// SaveProfile stores the wizard profile.
func (h *Hub) SaveProfile(p workflow.Profile) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	if err := workflow.SaveProfile(root, &p); err != nil {
		return err
	}
	h.mu.Lock()
	h.profile = &p
	h.mu.Unlock()
	return nil
}

// BuildRules materializes one wizard compartment on disk: the rules file,
// the folder layout, or the selected skills index. Incremental writes only
// what changed; bulk rewrites everything.
func (h *Hub) BuildRules(section, mode string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	h.mu.RLock()
	p := *h.profile
	h.mu.RUnlock()
	bulk := mode == "bulk"
	written, same := 0, 0
	write := func(rel, content string) error {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if old, err := os.ReadFile(abs); err == nil && string(old) == content && !bulk {
			same++
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return err
		}
		written++
		return os.WriteFile(abs, []byte(content), 0o644)
	}
	rulesDir := apphome.ProjectDirName + "/rules"
	for _, f := range p.Folders {
		if strings.HasSuffix(f.Path, "rules") {
			rulesDir = f.Path
		}
	}
	switch section {
	case "wizard.foldersMode", "folders":
		for _, f := range p.Folders {
			if err := write(f.Path+"/.keep", ""); err != nil {
				return "", err
			}
		}
	case "wizard.globalMode", "wizard.projectMode", "skills":
		libs := h.libsFor(root, &p)
		var b strings.Builder
		b.WriteString("# Selected skills and scripts\n\n")
		for _, l := range libs {
			for _, id := range append(append([]string{}, p.Global...), p.Project...) {
				if id == l.ID {
					fmt.Fprintf(&b, "- **%s** (%s, %s): %s\n", l.Name, l.Kind, l.Scope, l.Path)
					for _, f := range l.Files {
						fmt.Fprintf(&b, "  - %s/%s\n", l.Dir, f)
					}
				}
			}
		}
		if err := write(rulesDir+"/skills.md", b.String()); err != nil {
			return "", err
		}
	}
	if err := write(rulesDir+"/rules.md", workflow.RulesMarkdown(p.Rules)); err != nil {
		return "", err
	}
	if bulk {
		return fmt.Sprintf("Bulk load: rewrote %d file(s) in %s.", written, rulesDir), nil
	}
	return fmt.Sprintf("Incremental: %d file(s) updated, %d unchanged.", written, same), nil
}

// SaveRulesDoc writes the rules document the bulk editor produced into the
// rules compartment: rules.md (Markdown) or rules.html (rich text). The
// profile keeps the rules themselves; this is the readable/shareable copy.
func (h *Hub) SaveRulesDoc(format, content string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	name := map[string]string{"md": "rules.md", "markdown": "rules.md", "html": "rules.html", "rich": "rules.html"}[format]
	if name == "" {
		return "", fmt.Errorf("unknown rules format %q (want md or html)", format)
	}
	if len(content) > 4<<20 {
		return "", errors.New("the rules document is too large")
	}
	h.mu.RLock()
	rulesDir := apphome.ProjectDirName + "/rules"
	for _, f := range h.profile.Folders {
		if strings.HasSuffix(f.Path, "rules") {
			rulesDir = f.Path
		}
	}
	h.mu.RUnlock()
	rel := strings.TrimSuffix(filepath.ToSlash(rulesDir), "/") + "/" + name
	abs, err := h.inside(root, rel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	return rel, os.WriteFile(abs, []byte(content), 0o644)
}

// ListFiles lists workspace files (relative, slash-separated).
func (h *Hub) ListFiles() ([]string, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	fs := watch.ListFiles(root, 5000)
	sort.Strings(fs)
	return fs, nil
}

// ReadFile returns a workspace file's text (max 2 MiB), refusing paths
// that escape the workspace.
func (h *Hub) ReadFile(rel string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	abs, err := h.inside(root, rel)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if fi.Size() > 2<<20 {
		return "", fmt.Errorf("%s is too large to show (%d KB)", rel, fi.Size()/1024)
	}
	b, err := os.ReadFile(abs)
	return string(b), err
}

func (h *Hub) inside(root, rel string) (string, error) {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	r, err := filepath.Rel(root, abs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is outside the workspace", rel)
	}
	return abs, nil
}

// SetDiagram records an input diagram path (or "" to remove).
func (h *Hub) SetDiagram(kind, rel string) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	if rel != "" {
		if _, err := h.inside(root, rel); err != nil {
			return err
		}
	}
	h.mu.Lock()
	p := *h.profile
	p.Diagrams = map[string]string{}
	for k, v := range h.profile.Diagrams {
		p.Diagrams[k] = v
	}
	if rel == "" {
		delete(p.Diagrams, kind)
	} else {
		p.Diagrams[kind] = rel
	}
	h.mu.Unlock()
	return h.SaveProfile(p)
}

// ImportDiagram copies a file the user picked into <workspace>/inputs/.
func (h *Hub) ImportDiagram(kind, src string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	rel := "inputs/" + kind + "-diagram" + filepath.Ext(src)
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(abs, b, 0o644); err != nil {
		return "", err
	}
	return rel, h.SetDiagram(kind, rel)
}

// Workflow returns the open workflow.
func (h *Hub) Workflow() (*workflow.Workflow, error) {
	if _, err := h.need(); err != nil {
		return nil, err
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	cp := *h.wf
	cp.Steps = append([]workflow.Step(nil), h.wf.Steps...)
	return &cp, nil
}

// SaveWorkflow stores the user-editable parts of each step (inputs,
// instructions, options, feedback, gate, retries) and the budget. Status
// stays under the runner's control.
func (h *Hub) SaveWorkflow(in workflow.Workflow) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range in.Steps {
		i := h.wf.Index(s.ID)
		if i < 0 {
			continue
		}
		d := &h.wf.Steps[i]
		d.Input, d.Instructions, d.Options, d.Feedback = s.Input, s.Instructions, s.Options, s.Feedback
		d.Gate, d.Retries = s.Gate, max(0, min(s.Retries, 5))
	}
	h.wf.Budget = in.Budget
	h.wf.Model = strings.TrimSpace(in.Model) // "" = the app-wide model
	h.wf.AutoModels = in.AutoModels
	h.wf.Context = in.Context

	return workflow.Save(root, h.wf)
}

// ResetWorkflow sets every step back to pending (keeps inputs).
func (h *Hub) ResetWorkflow() error {
	root, err := h.need()
	if err != nil {
		return err
	}
	if h.activeRun() != nil {
		return errors.New("a step is still running")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.wf.Steps {
		h.wf.Steps[i].Status = "pending"
	}
	h.wf.Since = time.Now() // what it spends counts again from here
	h.resetTrackLocked()    // a track's next bug or change: its folder closed, inputs back to their defaults
	h.Bus.Publish(bus.Event{Type: "workflow.changed"})
	return workflow.Save(root, h.wf)
}

func (h *Hub) onStepStatus(stepID, status, runID string) {
	if h.queueRunStatus(stepID, status, runID) { // a run of open items (queue.go)
		if status != "running" {
			h.specReadDone(stepID, runID)
		}
		return
	}
	h.phaseRunStatus(stepID, status, runID) // a tracked step's items (queue.go)
	if stepID == PlaygroundStep {
		h.Bus.Publish(bus.Event{Type: "playground.changed", RunID: runID, Step: stepID, Summary: status, Data: map[string]any{"status": status}})
		return
	}
	rejected := false
	if status == "failed" {
		r, err := h.Store.GetRun(runID) // saved just before this call
		rejected = err == nil && r.Reason == "rejected"
	}
	h.mu.Lock()
	root := h.root
	if i := h.wf.Index(stepID); i >= 0 {
		h.wf.Steps[i].Status = status
		h.wf.Steps[i].Rejected = rejected
		h.wf.Steps[i].LastRun = runID
		h.saveWorkflowNoted(root, h.wf)
	}
	h.mu.Unlock()
	if status != "running" {
		h.specReadDone(stepID, runID)
	}
	if status == "paused" && h.harnessOn() {
		h.onGate(stepID, runID) // the step's reviewers review its work, in the background (reviews.go)
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed", RunID: runID, Step: stepID, Summary: status, Data: map[string]any{"status": status}})
}

// emitRun records e as an event of the run a, with the run's next sequence
// number: the live view keeps a run's events by number, so an event without
// one (0) was dropped once the run had another.
func (h *Hub) emitRun(a *workflow.Run, e bus.Event) {
	h.mu.RLock()
	r := h.runner
	h.mu.RUnlock()
	if r == nil {
		e.RunID, e.Step = a.Session.ID, a.Session.Step
		_ = h.Store.Append(h.Bus.Publish(e))
		return
	}
	r.Emit(a, e.Type, e.Summary, e.Data)
}

// runOf is the step run a tool call comes from: the one its bridge token
// was made for (a parallel run, StartOptions.Scope), else the active run.
func (h *Hub) runOf(ctx context.Context) *workflow.Run {
	if scope := extension.ScopeOf(ctx); scope != "" {
		h.mu.RLock()
		r := h.runner
		h.mu.RUnlock()
		if r != nil {
			if a := r.ByKey(scope); a != nil && !a.Session.State().Terminal() {
				return a
			}
		}
	}
	return h.activeRun()
}

func (h *Hub) activeRun() *workflow.Run {
	h.mu.RLock()
	r := h.runner
	h.mu.RUnlock()
	if r == nil {
		return nil
	}
	if a := r.Active(); a != nil && !a.Session.State().Terminal() {
		return a
	}
	return nil
}

// Compose returns the prompt step stepID would be sent with.
func (h *Hub) Compose(stepID, feedback string) (string, error) {
	extra, _, _ := h.personaPrompt(stepID)
	return h.composeWith(stepID, feedback, extra)
}

// composeWith composes a step's prompt with the persona layer's part
// (personas.go) added to its guide.
func (h *Hub) composeWith(stepID, feedback, extra string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	// The Document step's guide reads the reviews, the record and the step
	// titles, which take h.mu themselves: build it before taking the lock.
	// A read lock is not re-entrant: a writer waiting between the two read
	// locks blocks both for ever.
	docGuide := ""
	h.mu.RLock()
	isDoc := h.wf != nil && h.wf.Index(stepID) >= 0 && h.wf.Steps[h.wf.Index(stepID)].Cmd == workflow.DocumentCmd
	docProject := h.profile.SpecProject
	var step workflow.Step
	if i := h.wf.Index(stepID); i >= 0 {
		step = h.wf.Steps[i]
	}
	h.mu.RUnlock()
	brief := h.baselineBrief(root, docProject, step)            // takes h.mu itself (baselinekb.go)
	if lb := h.lessonsBrief(root, docProject, step); lb != "" { // slicelessons.go
		brief = strings.TrimSpace(brief + "\n\n" + lb)
	}
	if bb := buildBrief(root, docProject, step.Cmd); bb != "" { // buildcheck.go
		brief = strings.TrimSpace(brief + "\n\n" + bb)
	}
	lessons := h.workLessonsFor(root, docProject, step, stepID) // the work's last check (worklessons.go)
	var files []string                                          // a slice's files: its prompt gives only the rules for them (workflow/rules.go)
	if step.Cmd == workflow.SliceCmd {
		files = h.sliceFileList()
	}
	if isDoc {
		docDir := root
		if docProject != "" {
			docDir = filepath.Join(root, filepath.FromSlash(docProject))
		}
		docGuide = h.documentGuide(docDir, docProject)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	i := h.wf.Index(stepID)
	if i < 0 {
		return "", fmt.Errorf("no step %q", stepID)
	}
	// Spec Kit steps run the project's installed command and its guide
	w := *h.wf
	w.Steps = slices.Clone(h.wf.Steps)
	project := h.profile.SpecProject
	dir := root
	if project != "" {
		dir = filepath.Join(root, filepath.FromSlash(project))
	}
	specKitStep(dir, speckit.Status(dir).Integration, project, &w.Steps[i])
	switch w.Steps[i].Cmd {
	case workflow.VerifyCmd:
		w.Steps[i].Guide = verifyGuide(dir, project)
	case workflow.DocumentCmd:
		w.Steps[i].Guide = docGuide
	}
	if workflow.IsTrackCmd(w.Steps[i].Cmd) {
		w.Steps[i].Guide = trackGuide(dir, project, workflow.TrackOf(w.ID), w.Steps[i].Cmd)
		if brief != "" {
			w.Steps[i].Guide += "\n\n" + brief
		}
	} else {
		// the Spec workflow's own steps work in parallel too (track
		// steps have it in their guide: runCmds)
		w.Steps[i].Guide = strings.TrimSpace(w.Steps[i].Guide + "\n\n" + inParallel)
		if brief != "" { // the lessons, for Plan, Tasks and Implement
			w.Steps[i].Guide += "\n\n" + brief
		}
	}
	if lessons != "" {
		w.Steps[i].Guide = strings.TrimSpace(w.Steps[i].Guide + "\n\n" + lessons)
	}
	if ps := h.perspectivesFor(root, stepID); ps != "" { // every later persona's questions (perspectives.go)
		w.Steps[i].Guide = strings.TrimSpace(w.Steps[i].Guide + "\n\n" + ps)
	}
	if extra = strings.TrimSpace(extra); extra != "" {
		w.Steps[i].Guide = strings.TrimSpace(w.Steps[i].Guide + "\n\n" + extra)
	}
	w.Steps[i].Files = files
	libs, prof := rebased(project, h.libsFor(root, h.profile), h.profile)
	return workflow.Compose(&w, i, prof, libs, h.toolRefs(), feedback), nil
}

func (h *Hub) toolRefs() []workflow.ToolRef {
	var out []workflow.ToolRef
	for _, e := range h.callableLocked() {
		var sec []string
		for _, s := range e.Secrets {
			sec = append(sec, s.Name)
		}
		out = append(out, workflow.ToolRef{Name: e.Name, Desc: e.Desc, Secrets: sec})
	}
	// built-ins: Compose lists the ones chosen on Choose input
	for _, t := range h.FlowBuiltinTools() {
		_, desc, _ := strings.Cut(t.Desc, ": ") // drop the "Title: " the designer shows
		out = append(out, workflow.ToolRef{Name: t.Name, Desc: desc})
	}
	// knowledge bases and connectors: Compose lists the chosen ones
	if root := h.root; root != "" {
		for _, kb := range h.loadKBs(root) {
			out = append(out, workflow.ToolRef{Kind: "knowledge", Name: kb.ID, Desc: textutil.FirstNonEmpty(kb.Desc, kb.Name)})
		}
		for _, c := range h.loadConnectors(root) {
			out = append(out, workflow.ToolRef{Kind: "connector", Name: c.ID, Desc: textutil.FirstNonEmpty(c.Desc, c.Name), Sets: c.Dynamic})
		}
	}
	return out
}

// RunStep starts step stepID with the chosen agent and returns the run id.
func (h *Hub) RunStep(stepID string) (string, error) { return h.runStep(stepID, "") }

// runStep: RunStep, with feedback for the step's first attempt (a
// person's answers to its open questions: openquestions.go).
func (h *Hub) runStep(stepID, feedback string) (string, error) {
	if _, err := h.need(); err != nil {
		return "", err
	}
	h.prepareLibraries()
	h.mu.RLock()
	i := h.wf.Index(stepID)
	if i < 0 {
		h.mu.RUnlock()
		return "", fmt.Errorf("no step %q", stepID)
	}
	if why := h.wf.CanRun(i); why != "" {
		h.mu.RUnlock()
		return "", fmt.Errorf("cannot run %s: %s", h.wf.Steps[i].Title, why)
	}
	gateCmd, gateTitle := h.wf.Steps[i].Cmd, h.wf.Steps[i].Title
	h.mu.RUnlock()
	if why := h.buildGate(gateCmd); why != "" { // buildcheck.go
		return "", fmt.Errorf("cannot run %s yet: %s", gateTitle, why)
	}
	h.mu.RLock()
	i = h.wf.Index(stepID)
	if i < 0 {
		h.mu.RUnlock()
		return "", fmt.Errorf("no step %q", stepID)
	}
	specRun := strings.HasPrefix(h.wf.Steps[i].Cmd, "/speckit") || h.wf.Steps[i].Cmd == workflow.VerifyCmd || h.wf.Steps[i].Cmd == workflow.DocumentCmd
	h.mu.RUnlock()
	dir := h.specDir()
	if specRun && !speckit.Status(dir).Initialized {
		return "", errors.New("this project is not set up for Spec Kit yet: use Set up Spec Kit on Spec workflow › Input first")
	}
	h.mu.RLock()
	st := h.wf.Steps[i]
	o := workflow.StartOptions{Agent: h.agentName, Model: textutil.FirstNonEmpty(h.wf.Model, h.model), Budget: h.wf.Budget, Retries: st.Retries, Gate: st.Gate,
		Title: st.Title, Ask: strings.TrimSpace(st.Input)}
	o.Model = h.stepModel(st.Cmd, o.Model)       // Auto models: the step's tier (automodels.go)
	autoCheck := h.autoCheckFor(st.Cmd, o.Model) // and the check of a step that changes code (autocheck.go)
	if h.wf.Autopilot && workflow.ReadOnlyCmd(st.Cmd) {
		o.Gate = false // Autopilot: a step that only reads and writes documents does not stop (autopilot.go)
	}
	if h.wf.SliceLoop && slices.Contains(sliceLoop, st.Cmd) {
		o.Gate = false // Run all slices: the slice and its check do not stop (sliceloop.go)
	}
	if specRun {
		o.ListTools = extension.SpecTools
	}
	if (specRun || workflow.IsTrackCmd(st.Cmd)) && dir != h.root { // the agent works in the project folder and may read the workspace
		o.Dir, o.AddDirs = dir, []string{h.root}
	}
	// a step that starts a new piece of work: note where the code was, to
	// compare with later (codechanges.go)
	var start *WorkStart
	kind := ""
	if t := workflow.TrackByID(workflow.TrackOf(h.wf.ID)); t != nil && workflow.IsTrackCmd(st.Cmd) && currentWork(dir, t.Folder) == "" {
		kind = t.Folder
		start = gitStart(dir, kind)
	}
	runner := h.runner
	h.mu.RUnlock()
	_, _ = h.writeAgentContext() // the agent's instruction file follows Choose input
	if specRun {
		_, _ = speckit.EnsureTemplates(dir) // EARS spec, plan design elements, tagged tasks (speckit/templates.go)
	}
	extra, persona, used := h.personaPrompt(stepID)
	prompt, err := h.composeWith(stepID, feedback, extra)
	if err != nil {
		return "", err
	}
	o.Prompt = prompt
	o.Recompose = func(fb string) string {
		p, _ := h.composeWith(stepID, fb, extra)
		return p
	}
	if autoCheck != nil {
		o.Wrap = autoCheck
	}
	if checksItself(st.Cmd) {
		o.Wrap = h.appCheckFor() // the build and the tests without AI first (appcheck.go)
	}
	if st.Cmd == workflow.DiscoverCmd {
		// several modules, no baseline yet: their pages in parallel runs
		// first (discoversplit.go)
		pdir, project := h.trackProjectDir(h.Root())
		base := baselineDir + "/"
		if project != "" {
			base = project + "/" + base
		}
		if split := h.discoverSplitFor(pdir, base, st.Input); split != nil {
			o.Wrap = split
		}
	}
	if st.Cmd == workflow.SliceCmd {
		// the agent edits and compiles; the app runs the tests (slicetest.go);
		// the slice's files are named (slicefiles.go), and the conversation
		// goes on from the capability's slice before (sliceconvo.go)
		test, warm, files := h.sliceTestFor(), h.sliceWarmFor(), h.sliceFilesFor()
		shape := func(p string) string {
			if test != nil {
				p = appTested(p)
			}
			if files != "" {
				p += "\n\n" + files
			}
			return p
		}
		o.Prompt = shape(o.Prompt)
		o.Recompose = func(fb string) string {
			p, _ := h.composeWith(stepID, fb, extra)
			return shape(p)
		}
		o.Wrap = func(d agent.Driver) agent.Driver {
			d = &ownUsage{Driver: d, convos: h.slices.convos}
			if test != nil {
				d = test(d)
			}
			if warm != nil {
				d = warm(d)
			}
			return d
		}
	}
	// innermost: a model the account cannot use is remembered, and on
	// Auto models the run goes on with the next one (modelfallback.go)
	fallback, outer := h.modelFallbackFor(st.Cmd), o.Wrap
	o.Wrap = func(d agent.Driver) agent.Driver {
		d = fallback(d)
		if outer != nil {
			d = outer(d)
		}
		return d
	}
	var kept func()
	if st.Cmd == workflow.SliceCmd {
		kept = h.watchSliceChanges(dir, stepID) // were its changes rolled back? (slicekept.go)
	}
	run, err := runner.Start(h.ctx, h.wf.ID, stepID, o)
	if err != nil {
		return "", err
	}
	track := !h.harnessOn()
	if !track {
		h.recordConsulted(stepID, run.Session.ID, persona, used)
	}
	h.mu.Lock()
	h.runs[run.Session.ID] = run
	h.mu.Unlock()
	h.afterRun.Add(1)
	go func() {
		defer h.afterRun.Done()
		<-run.Done()
		if track {
			// a track step's work folder may be made by this run: its
			// record is written once the run is over
			h.recordConsulted(stepID, run.Session.ID, persona, used)
		}
		h.mu.Lock()
		delete(h.runs, run.Session.ID)
		h.mu.Unlock()
		if writesBaseline(st.Cmd) {
			h.indexBaseline() // the baseline as a knowledge base (baselinekb.go)
		}
		if writesLessons(st.Cmd) {
			h.indexLessons() // a lesson the run wrote (slicelessons.go, worklessons.go)
		}
		recordStart(dir, kind, start)
		if kept != nil {
			kept()
		}
		h.autopilotNext(stepID)
	}()
	return run.Session.ID, nil
}

// PlaygroundStep is the step id (and workflow id) of playground runs.
const PlaygroundStep = "playground"

// PromptOptions tune one playground run.
// answerStyle: how a conversation's answers are written (Ask AI, the
// Start page, Chats): what matters most in bold, so the answer can be read
// at a glance. Not for flows' AI steps: their output is data.
const answerStyle = "\n\nHOW TO WRITE YOUR ANSWER: in Markdown, in short paragraphs (lists or a table when that is clearer). Put in **bold** the few words that matter most to this conversation: the direct answer, key terms, names, numbers, dates, files and decisions — two or three per paragraph at most, never whole sentences or headings. When you save files (charts, tables, reports), name each with its full path and extension, e.g. `out/charts/sales.svg`, so the person can open it.\n"

type PromptOptions struct {
	Model string `json:"model,omitempty"` // overrides the agent's model for this run
	Tools bool   `json:"tools"`           // offer the project's approved tools (extension_managed)
	// Parents are earlier runs (any kind) this prompt continues from: their
	// questions, answers and results folders are added as context.
	Parents []string `json:"parents,omitempty"`
	// Title and Ask describe the run in history when the prompt is composed
	// by the app (Files › Ask AI); default: the prompt itself.
	Title string `json:"title,omitempty"`
	Ask   string `json:"ask,omitempty"`
	// Interactive: you answer the agent's permission questions in the app
	// (on by default in the Playground): Copilot asks before editing files
	// outside the project or running commands, instead of refusing them.
	Interactive bool `json:"interactive,omitempty"`
	// ReadDirs: the folders of the conversation's sources (a connected
	// folder, a file's folder, a skill's folder). Those outside the project
	// are opened to the agent for reading (readDirs).
	ReadDirs []string `json:"readDirs,omitempty"`
	// Memory: add the preferences learned in chats for every Chatflow
	// (the Flow designer's start page answers with them)
	Memory bool `json:"memory,omitempty"`
	// NoPreferences leaves the person's preferences out (a conversation
	// that turned them off)
	NoPreferences bool `json:"noPreferences,omitempty"`
	// Permissions: the conversation's permission mode (approvals.go): ask,
	// reads (default) or all. Web: its Web access switch (nil = on).
	Permissions string `json:"permissions,omitempty"`
	Web         *bool  `json:"web,omitempty"`
	// Work: the conversation is about a piece of Spec workflow work (its
	// folder): the work tools are listed to the agent in full
	Work string `json:"work,omitempty"`
	// Dashboard: a dashboard is connected (Ask AI's dashboard source): the
	// dashboard tools are listed to the agent in full
	Dashboard bool `json:"dashboard,omitempty"`
}

// RunPrompt sends a free-form prompt to the chosen agent in the workspace
// and returns the run id. It goes through the same runner as workflow
// steps (streamed events, budgets, loop detection, history) without an
// approval gate.
func (h *Hub) RunPrompt(prompt string, o PromptOptions) (string, error) {
	if _, err := h.need(); err != nil {
		return "", err
	}
	h.prepareLibraries()
	if strings.TrimSpace(prompt) == "" {
		return "", errors.New("type a prompt first")
	}
	ask := textutil.FirstNonEmpty(o.Ask, strings.TrimSpace(prompt))
	if len(o.Parents) > 0 {
		ctx, err := h.continuationContext(o.Parents)
		if err != nil {
			return "", err
		}
		prompt = ctx + prompt
	}
	if root, err := h.need(); err == nil {
		if !o.NoPreferences {
			prompt += h.preferencesBlock(root, nil, false) // preferences.go: the question in history stays as asked
		}
		if o.Memory {
			prompt += h.everywhereMemory(root) // flowintent.go
		}
		prompt += answerStyle
	}
	h.mu.RLock()
	so := workflow.StartOptions{Agent: h.agentName, Model: textutil.FirstNonEmpty(o.Model, h.model, h.wf.Model), Budget: h.wf.Budget, Prompt: prompt, NoTools: !o.Tools,
		Title: textutil.FirstNonEmpty(o.Title, firstLine(ask)), Ask: ask, Parents: o.Parents, Interactive: o.Interactive, ReadDirs: h.readDirs(o.ReadDirs)}
	if o.Work != "" {
		so.ListTools = extension.WorkTools // workrecord.go
	}
	if o.Dashboard {
		so.ListTools = append(slices.Clone(so.ListTools), extension.DashboardTools...) // dashaiedit.go
	}
	runner := h.runner
	h.mu.RUnlock()
	run, err := runner.Start(h.ctx, PlaygroundStep, PlaygroundStep, so)
	if err != nil {
		return "", err
	}
	h.setConvPolicy(run.Session.ID, o.Parents, o.Permissions, o.Web) // approvals.go
	h.mu.Lock()
	h.runs[run.Session.ID] = run
	h.mu.Unlock()
	go func() {
		<-run.Done()
		h.mu.Lock()
		delete(h.runs, run.Session.ID)
		h.mu.Unlock()
	}()
	return run.Session.ID, nil
}

// Decide answers the approval gate of a paused run: approve, changes or
// reject, as git's user.name (DecideAs names the person; harness.go).
func (h *Hub) Decide(runID, kind, feedback string) error {
	return h.DecideAs(runID, kind, feedback, "")
}

// CancelRun stops a live run.
// SteerRun gives a running step's agent an instruction: it stops its
// current turn and goes on in the same conversation with the instruction.
func (h *Hub) SteerRun(runID, text string) error {
	h.mu.RLock()
	run := h.runs[runID]
	h.mu.RUnlock()
	if run == nil {
		return workflow.ErrNotSteerable
	}
	return run.Steer(text)
}

func (h *Hub) CancelRun(runID string) error {
	h.mu.RLock()
	run := h.runs[runID]
	h.mu.RUnlock()
	if run == nil {
		return h.stopStuckRun(runID)
	}
	run.Cancel()
	return nil
}

// stuckGrace: a run this young that is not live yet may be starting.
const stuckGrace = 30 * time.Second

// liveHere reports whether this app runs the run.
func (h *Hub) liveHere(id string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.runs[id] != nil || h.flowRuns[id] != nil
}

// stopStuckRun: Stop on a run this app does not run. One that nothing runs
// any more (Flow Studio closed or crashed during it) is ended, so it no
// longer shows running and can be continued; one another Flow Studio window
// runs is stopped there.
func (h *Hub) stopStuckRun(runID string) error {
	r, err := h.Store.GetRun(runID)
	if err != nil {
		return fmt.Errorf("run %s is not live", runID)
	}
	if !store.Orphaned(r, h.liveHere, 0) {
		if r.State == "running" || r.State == "paused" || r.State == "idle" {
			return fmt.Errorf("this run belongs to another Flow Studio window (a flow's own window): stop it there")
		}
		return nil // it has ended already
	}
	return h.Store.EndRun(r, "interrupted", "stopped: it was no longer running (Flow Studio closed or stopped during it)", h.Bus.Publish)
}

// LiveRun describes the run in progress, if any.
type LiveRun struct {
	ID    string      `json:"id"`
	Step  string      `json:"step"`
	State string      `json:"state"`
	Gate  string      `json:"gate,omitempty"`
	Usage store.Usage `json:"usage"`
}

// Live returns the current run or nil.
func (h *Hub) Live() *LiveRun {
	a := h.activeRun()
	if a == nil {
		return nil
	}
	return &LiveRun{ID: a.Session.ID, Step: a.Session.Step, State: string(a.Session.State()), Gate: a.Session.GateKind(), Usage: a.Usage()}
}

// Runs lists run history for the open workspace (all when none is open).
func (h *Hub) Runs(limit int) ([]store.Run, error) {
	h.mu.RLock()
	root := h.root
	h.mu.RUnlock()
	return h.runsOf(root, limit)
}

// AllRuns lists the runs of every folder, newest first (Activity ›
// History): the history is Flow Studio's, kept in its own folder, so
// opening another folder does not hide the runs made in the others.
func (h *Hub) AllRuns(limit int) ([]store.Run, error) { return h.runsOf("", limit) }

func (h *Hub) runsOf(root string, limit int) ([]store.Run, error) {
	runs, err := h.Store.Runs(root, limit)
	// a run that shows running but that nothing runs any more (the app
	// crashed during it) is ended, so it can be continued
	for i, r := range runs {
		if store.Orphaned(r, h.liveHere, stuckGrace) {
			if h.Store.EndRun(r, "interrupted", "it stopped without finishing: Flow Studio closed or stopped during it", h.Bus.Publish) == nil {
				if fresh, e := h.Store.GetRun(r.ID); e == nil {
					runs[i] = fresh
				}
			}
		}
	}
	return runs, err
}

// RunEvents returns the recorded events of a run (for replay and debug).
func (h *Hub) RunEvents(runID string) ([]bus.Event, error) { return h.Store.Events(runID) }

// UseWorkflow replaces the open workflow (e.g. one loaded from a file by
// the headless runner) and saves it into the workspace.
func (h *Hub) UseWorkflow(w *workflow.Workflow) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	if h.activeRun() != nil {
		return errors.New("a step is still running")
	}
	h.mu.Lock()
	h.wf = w
	h.mu.Unlock()
	return workflow.Save(root, w)
}

// waitTimeout waits for wg, at most d.
func waitTimeout(wg *sync.WaitGroup, d time.Duration) {
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
	}
}
