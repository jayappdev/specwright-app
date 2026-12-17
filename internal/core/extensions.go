package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"workflowstudio/internal/apphome"
	"workflowstudio/internal/procutil"
	"workflowstudio/internal/textutil"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/aishim"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/store"
)

// --- extension.Provider -------------------------------------------------

// Callable implements extension.Provider: approved, runnable extensions.
func (h *Hub) Callable() []extension.Extension {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.callableLocked()
}

// ChangedTools implements extension.ChangedTools: tools of the project's
// Copilot extensions and MCP servers approved before whose files changed
// since.
func (h *Hub) ChangedTools() []extension.Extension {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.exts == nil {
		return nil
	}
	all, err := h.exts.List()
	if err != nil {
		return nil
	}
	managed := map[string]bool{}
	for _, e := range h.managedTools() {
		managed[e.Name] = true
	}
	var out []extension.Extension
	for _, e := range all {
		if (e.Kind == extension.KindCopilot || e.Kind == extension.KindMCP) && e.Scope == "project" && e.Approved && e.Hash != e.Fingerprint() && !managed[e.Name] {
			out = append(out, e)
		}
	}
	return out
}

// extStore: the open project's tool store, read under the lock (a
// project opening at the same time replaces it). Callers holding h.mu
// use h.exts.
func (h *Hub) extStore() *extension.Store {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.exts
}

func (h *Hub) callableLocked() []extension.Extension {
	// verified managed tools (global, admin-signed) come first and cannot be
	// shadowed by a workspace tool of the same name
	out := h.managedRunnable()
	managed := map[string]bool{}
	for _, e := range h.managedTools() {
		managed[e.Name] = true
	}
	if h.exts == nil {
		return out
	}
	all, err := h.exts.List()
	if err != nil {
		return out
	}
	for _, e := range all {
		if !managed[e.Name] && e.Runnable() == nil {
			out = append(out, e)
		}
	}
	return out
}

// Root implements extension.Provider.
func (h *Hub) Root() string { h.mu.RLock(); defer h.mu.RUnlock(); return h.root }

// testCall is one bridge call seen while "Test with AI" runs.
type testCall struct {
	name string
	args map[string]any
	res  extension.RunResult
}

// Observe implements extension.Provider: every bridge call becomes an
// ext.result event on the live run, and is captured during a test.
func (h *Hub) Observe(name string, args map[string]any, res extension.RunResult) {
	h.mu.RLock()
	tc := h.testCalls
	h.mu.RUnlock()
	h.recordToolCall(store.ToolCall{Tool: name, Source: "agent", OK: res.OK, DurationMS: res.DurationMS, Args: args,
		Error: textutil.FirstNonEmpty(res.Error, map[bool]string{true: "", false: fmt.Sprintf("exit code %d", res.ExitCode)}[res.OK])}) // toolstats.go
	if tc != nil {
		select {
		case tc <- testCall{name: name, args: args, res: res}:
		default:
		}
	}
	e := bus.Event{Type: "ext.result", Summary: fmt.Sprintf("%s → exit %d", name, res.ExitCode),
		Data: map[string]any{"name": name, "args": args, "ok": res.OK, "exit_code": res.ExitCode, "duration_ms": res.DurationMS, "output": trunc(res.Output, 2000)}}
	u, ev, used := toolAIUsage(name, res.AI)
	if a := h.activeRun(); a != nil {
		h.emitRun(a, e)
		if used { // the AI the tool used itself counts towards the run
			a.AddUsage(u)
			h.emitRun(a, ev)
		}
		return
	}
	h.Bus.Publish(e)
	if used {
		h.Bus.Publish(ev)
		// outside any run (a chat, a flow's AI step, a test): its own line
		h.ledgerAI(h.Root(), ledgerToolAI, name, "", false, u) // ailedger.go
	}
}

// AllowedNow implements extension.ToolFilter: during a spec workflow step,
// only the tools chosen on Choose input (when a choice was made).
func (h *Hub) AllowedNow(name string) bool {
	a := h.activeRun()
	if a == nil || a.Session.Step == PlaygroundStep {
		return true
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.wf == nil || h.wf.Context.Tools == nil {
		return true
	}
	return slices.Contains(*h.wf.Context.Tools, name)
}

// Prepare implements extension.Provider: install a saved tool's packages.
func (h *Hub) Prepare(ctx context.Context, e extension.Extension) error {
	root := h.Root()
	dir := e.Dir
	if dir == "" {
		dir = extension.ToolDir(e.Scope, e.Name)
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, filepath.FromSlash(dir))
	}
	return extension.Install(ctx, root, dir, e, h.packageSettings(), func(l string) {
		h.Bus.Publish(bus.Event{Type: "ext.install.line", Summary: l})
	})
}

// Env implements extension.Provider.
func (h *Hub) Env() []string {
	env := h.packageSettings().Env(h.Root())
	if h.aiShimDir != "" {
		env = append(env, aishim.EnvDir+"="+h.aiShimDir)
	}
	return append(env, h.toolPlaces()...)
}

// toolPlaces tells a tool where it works: in the Spec workflow's folder
// (extension.WorkDir), with Flow Studio's home for anything it keeps of its
// own.
func (h *Hub) toolPlaces() []string {
	env := []string{"FLOWWRIGHT_HOME=" + apphome.Home()}
	if d := h.specDir(); d != "" {
		env = append(env, extension.WorkDirEnv+"="+d)
	}
	return env
}

func (h *Hub) mcpConfig(extensions bool) (string, func(), error) {
	return h.mcpConfigToken(extensions, "")
}

// mcpConfigToken is mcpConfig with a scoped bridge token (Bridge.NewScope).
func (h *Hub) mcpConfigToken(extensions bool, token string) (string, func(), error) {
	return h.mcpConfigFor(extensions, token, nil)
}

// mcpConfigFor is mcpConfigToken that also lists listTools in full
// (a Spec step's spec_index and spec_report).
func (h *Hub) mcpConfigFor(extensions bool, token string, listTools []string) (string, func(), error) {
	h.ensureCopilotTools()
	p, err := h.Bridge.WriteMCPConfigFor(filepath.Join(h.Store.Dir(), "tmp"), extensions, token, listTools)
	if err != nil {
		return "", nil, err
	}
	return p, func() { _ = os.Remove(p) }, nil
}

// --- extensions API ------------------------------------------------------

// Extensions lists the workspace's extensions (saved + ext:* npm scripts).
// Managed (admin) tools are listed too, read-only, in scope "managed".
func (h *Hub) Extensions() ([]extension.Extension, error) {
	if _, err := h.need(); err != nil {
		return nil, err
	}
	mine, err := h.extStore().List()
	if err != nil {
		return nil, err
	}
	managed := h.managedTools()
	names := map[string]bool{}
	for _, e := range managed {
		names[e.Name] = true
	}
	out := append([]extension.Extension{}, managed...)
	for _, e := range mine {
		if !names[e.Name] { // a managed tool of the same name wins
			out = append(out, e)
		}
	}
	return out, nil
}

// ManagedTools lists the admin-published tools (no workspace needed).
func (h *Hub) ManagedTools() []extension.Extension {
	out := h.managedTools()
	if out == nil {
		out = []extension.Extension{}
	}
	return out
}

// SaveExtension stores (and so approves) an extension the user reviewed.
func (h *Hub) SaveExtension(e extension.Extension) (extension.Extension, error) {
	if _, err := h.need(); err != nil {
		return e, err
	}
	if extension.IsManagedScope(e.Scope) || e.Managed != nil || h.isManagedName(e.Name) {
		return e, managedRefusal(e.Name)
	}
	if e.Kind == extension.KindCopilot {
		return e, errors.New(e.Name + " comes from a Copilot extension: change its files in " + e.Dir + ", then approve it again")
	}
	if e.Kind == extension.KindMCP {
		return e, errors.New(e.Name + " comes from the MCP server " + e.Entry + ": import the server again to change it")
	}
	if e.Scope == "global" && (e.LastTest == nil || !e.LastTest.Pass) {
		return e, errors.New("global tools must pass a test before they can be submitted")
	}
	saved, err := h.extStore().Save(e)
	if err != nil || !extension.HasDeps(saved) {
		return saved, err
	}
	// install now so the first agent call does not wait for downloads
	ctx, cancel := context.WithTimeout(h.ctx, 10*time.Minute)
	defer cancel()
	if err := h.Prepare(ctx, saved); err != nil {
		return saved, fmt.Errorf("%s was saved, but installing its dependencies failed (it will retry on first use): %v", saved.Name, err)
	}
	return saved, nil
}

// approveExtension approves an ext:* npm script at its current contents.
func (h *Hub) approveExtension(name string) (extension.Extension, error) {
	if _, err := h.need(); err != nil {
		return extension.Extension{}, err
	}
	if h.isManagedName(name) {
		return extension.Extension{}, managedRefusal(name)
	}
	if e, err := h.extStore().Get(name); err == nil && e.Kind == extension.KindMCP {
		// approving one tool of an MCP server approves the server: its
		// tools are read again from the server
		return h.reimportMCP(e)
	}
	if e, err := h.extStore().Get(name); err == nil && e.Kind == extension.KindCopilot {
		// approving one tool of a Copilot extension approves the extension:
		// its tools are read again from its current files
		x, err := extension.CopilotExtOf(h.Root(), e)
		if err != nil {
			return e, err
		}
		tools, err := h.approveCopilotExt(h.Root(), x.Name)
		if err != nil {
			return e, err
		}
		for _, t := range tools {
			if t.Tool == e.Tool {
				return t, nil
			}
		}
		return tools[0], nil
	}
	return h.extStore().Approve(name)
}

// deleteExtension removes an extension from extensions.json.
func (h *Hub) deleteExtension(name string) error {
	if _, err := h.need(); err != nil {
		return err
	}
	if h.isManagedName(name) {
		return managedRefusal(name)
	}
	return h.extStore().Delete(name)
}

// SetSecret keeps a secret value in memory for this session.
func (h *Hub) SetSecret(name, value string) {
	h.sec.setSessionValue(name, value)
}

// GenerateRequest asks the agent to write an extension.
type GenerateRequest struct {
	Prompt   string               `json:"prompt"`
	RunsIn   string               `json:"runsIn"`
	Connects []string             `json:"connects"`
	Draft    *extension.Extension `json:"draft,omitempty"` // for refinement
	Change   string               `json:"change,omitempty"`
	// Failure and Question ask the agent to fix a draft that failed "Test with AI".
	Failure  *extension.TestResult `json:"failure,omitempty"`
	Question string                `json:"question,omitempty"`
	// Attachments are the files attached to Question (workspace paths).
	Attachments []string `json:"attachments,omitempty"`
	// Model writes the tool; empty: the session's model.
	Model string `json:"model,omitempty"`
	// History is what was tried before on this draft (oldest first), so a
	// revision does not repeat a fix that did not work.
	History []GenTurn `json:"history,omitempty"`
}

// GenTurn is one earlier attempt at a draft: what was asked, what the agent
// said it changed, and how the test after it went.
type GenTurn struct {
	Revision int    `json:"revision"`
	Ask      string `json:"ask,omitempty"`
	Why      string `json:"why,omitempty"`
	Test     string `json:"test,omitempty"` // "passed", or "failed: <checks and summary>"
}

// GenTrace is a generated draft with how it came about: the prompt the
// agent got, its whole reply, and its own account of what it changed.
type GenTrace struct {
	Tool   extension.Extension `json:"tool"`
	Prompt string              `json:"prompt"`
	Reply  string              `json:"reply"`
	Why    string              `json:"why,omitempty"`
	Model  string              `json:"model,omitempty"`
	Ms     int64               `json:"ms"`
}

// historyNote lists the earlier attempts for a revision prompt (the last
// eight, each clipped, so it stays small).
func historyNote(hs []GenTurn) string {
	if len(hs) == 0 {
		return ""
	}
	if len(hs) > 8 {
		hs = hs[len(hs)-8:]
	}
	var b strings.Builder
	b.WriteString("\n\n## What was tried before (oldest first). Do not repeat a change that did not make the test pass; try a different cause.\n")
	for _, t := range hs {
		fmt.Fprintf(&b, "- revision %d", t.Revision)
		if t.Ask != "" {
			fmt.Fprintf(&b, ", asked: %s", clipText(t.Ask, 300))
		}
		if t.Why != "" {
			fmt.Fprintf(&b, "; the agent changed: %s", clipText(t.Why, 300))
		}
		if t.Test != "" {
			fmt.Fprintf(&b, "; test after it: %s", clipText(t.Test, 400))
		}
		b.WriteString("\n")
	}
	return b.String()
}

const genInstructions = `You write small, safe developer tools that an AI coding agent can call.
MAKE THE TOOL REUSABLE: write it for the general job, driven by its parameters,
not for the one case in the request. Every specific value the request names
(a project key, a status, a component, a label, an assignee, a date range, a
folder, a URL, a limit, an output format) is a PARAMETER with that value as its
default, never a constant in the script. Name and describe the tool for the
general job ("pull-jira-issues": "Lists Jira issues of a project, filtered by
status and component", not "pull-done-abc-issues"). Prefer one general tool
with optional filters over several narrow ones; a filter left empty means "no
filter". Put the request's specific values in "call" (the example arguments)
and in "sampleTest", where they show how it is used.
Write the tool in the language given under "Runs in". The language priority is
Node.js, then Go, then Java, then Bash: only move down the list when the one
above cannot do the job.
Reply with ONE JSON object and nothing else, with these fields:
{"name": kebab-case (max 40 chars), "desc": one sentence the agent sees,
 "lang": "Node.js"|"Go"|"Java"|"Bash"|"Python",
 "params": [{"name", "type": "string|integer|number|boolean|json", "required", "desc",
             "default": the value used when it is left out (e.g. the request's value),
             "enum": [allowed values, when it is a fixed set], "format": "path|directory|url|date|date-time|multiline|email|" ,
             "example": a typical value}],
 "secrets": [{"name": ENV_VAR, "desc"}], "perms": ["read files", ...], "deps": [...],
 "command": how to run it, with {{param}} placeholders:
   Node.js "node .codegen/tools/<name>.js {{param}}" (standard library only, Node 18+),
   Go      "go run .codegen/tools/<name>.go {{param}}" (package main, standard library only),
   Java    "java .codegen/tools/<name>.java {{param}}" (one source file, JDK 11+ launcher, no dependencies),
   Bash    "bash .codegen/tools/<name>.sh {{param}}",
 "script": full source text, "sampleTest": a question a developer would ask,
 "call": example arguments object}
Prefer the standard library. When a package is needed (a database driver, an
SDK), list it in "deps" with an exact version; it is installed into the tool's
own folder from the company's registry (proxy and registry URLs are set by the
app, never by the script):
   Node.js "pg@8.13.1" · Go "github.com/jackc/pgx/v5@v5.7.1" ·
   Java "org.postgresql:postgresql:42.7.4" · Python "psycopg[binary]==3.2.3".
Bash tools cannot have deps. With deps, the script is the entry file
(Node.js index.js CommonJS, Go main.go package main, Java Tool.java,
Python main.py) and the app writes the command; arguments arrive in the order
of "params".
Arguments arrive as separate command-line arguments in the order of the
command's {{param}} placeholders; an optional one may be missing.
Arguments, file names and folder names may contain spaces, quotes, $, &, #,
parentheses and non-ASCII letters, and the tool may live in a folder whose
path has them too. Treat every argument as data:
  Bash: quote every expansion ("$1", "$path"), use -- before file arguments,
        never eval or build command strings;
  Node.js: child_process.execFile/spawn with an argument array, never exec;
  Go: exec.Command(name, args...) with separate arguments;
  Python: subprocess.run([...]) with a list, never shell=True;
  Java: ProcessBuilder with a list.
Resolve files relative to the working directory (the workspace) or to the
script's own folder (__dirname, os.Executable, Path(__file__)), not a
hard-coded path. In "command", quote a path that has spaces.
Never put secret values in the script; read them from environment variables.
Print the result to stdout and exit non-zero on failure.
Do not create or modify files; only answer.`

// RuntimePriority is the order "Auto" tries tool languages in.
var RuntimePriority = []struct{ Lang, Bin string }{{"Node.js", "node"}, {"Go", "go"}, {"Java", "java"}, {"Bash", "bash"}}

// Runtimes lists the tool languages installed on this machine, in priority order.
func Runtimes() []string { return runtimes(false) }

// runtimes: with cachedOnly, a check that would start a process (java's)
// and has not run yet counts as not installed (Hub.Info answers at once
// and asks again once the checks are done).
func runtimes(cachedOnly bool) []string {
	var out []string
	for _, r := range RuntimePriority {
		if runtimeInstalled(r.Bin, cachedOnly) {
			out = append(out, r.Lang)
		}
	}
	return out
}

// javaChecks caches the `java -version` check by path, size and mtime.
var javaChecks sync.Map

func javaKey(p string) string {
	fi, err := os.Stat(p)
	if err != nil {
		return p
	}
	return fmt.Sprintf("%s|%d|%d", p, fi.Size(), fi.ModTime().UnixNano())
}

// runtimeNeedsProbe reports whether a runtime check has not run yet.
func runtimeNeedsProbe() bool {
	p, err := exec.LookPath("java")
	if err != nil {
		return false
	}
	_, ok := javaChecks.Load(javaKey(p))
	return !ok
}

func runtimeInstalled(bin string, cachedOnly bool) bool {
	p, err := exec.LookPath(bin)
	if err != nil {
		return false
	}
	if bin == "java" { // macOS ships a /usr/bin/java stub that fails without a JDK
		key := javaKey(p)
		if v, ok := javaChecks.Load(key); ok {
			return v.(bool)
		}
		if cachedOnly {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ok := procutil.CommandContext(ctx, p, "-version").Run() == nil
		javaChecks.Store(key, ok)
		return ok
	}
	return true
}

// pickRuntime resolves "Auto" to the first installed language in RuntimePriority.
func pickRuntime(runsIn string) (lang, note string) {
	if runsIn != "" && runsIn != "Auto" {
		return runsIn, ""
	}
	var skipped []string
	for _, r := range RuntimePriority {
		if runtimeInstalled(r.Bin, false) {
			if len(skipped) > 0 {
				note = fmt.Sprintf(" (%s not installed on this computer)", strings.Join(skipped, ", "))
			}
			return r.Lang, note
		}
		skipped = append(skipped, r.Lang)
	}
	return "Bash", ""
}

// fixRequest describes a failed test so the agent can repair the draft.
func fixRequest(r GenerateRequest) string {
	var b strings.Builder
	if ch := strings.TrimSpace(r.Change); ch != "" {
		b.WriteString("## The developer's instructions (the most important part: do what they say, even if it means rewriting the script)\n" + ch)
	}
	if f := r.Failure; f != nil {
		if b.Len() == 0 {
			b.WriteString("Fix the tool so the test passes.")
		}
		fmt.Fprintf(&b, "\n\nThe test failed.\nDeveloper question: %s\n", r.Question)
		if len(r.Attachments) > 0 {
			fmt.Fprintf(&b, "Files attached to the question (workspace paths; the tool may need to accept a file path): %s\n", strings.Join(r.Attachments, ", "))
		}
		for _, c := range f.Checks {
			if !c.OK {
				fmt.Fprintf(&b, "- failed check: %s\n", c.Label)
			}
		}
		if f.Summary != "" {
			fmt.Fprintf(&b, "Summary: %s\n", f.Summary)
		}
		for _, st := range f.Steps {
			if st.K == "run" || st.K == "out" || st.K == "install" {
				fmt.Fprintf(&b, "%s:\n%s\n", map[string]string{"run": "Command", "out": "Output", "install": "Dependency install log"}[st.K], trunc(st.V, 3000))
			}
		}
		b.WriteString("If an error shows a path cut off at a space or quote (for example \"Cannot find module\" or \"No such file\" with a partial path), the script is splitting or unquoting an argument: quote it or pass arguments as an array. ")
		b.WriteString("If the output shows a missing module or package, add it to deps with an exact version. If the dependency install failed, fix the package name or version (check the log). ")
		b.WriteString("Keep the tool's purpose. Fix the script, command, parameters or description so the agent picks the tool and it exits 0 with a useful answer. A missing secret cannot be fixed in code: never hard-code one.")
	}
	b.WriteString(historyNote(r.History))
	return b.String()
}

// GenerateExtension asks the agent for a draft (or a revised draft).
func (h *Hub) GenerateExtension(r GenerateRequest) (extension.Extension, error) {
	t, err := h.GenerateExtensionTrace(r)
	return t.Tool, err
}

// whyAsk asks for the agent's own account of a revision.
const whyAsk = "\n\nAlso give, in the same JSON object, \"why\": one to three sentences on what you changed and why (what you think the cause was)."

// GenerateExtensionTrace is GenerateExtension with how the draft came
// about, for the tool builder's "How it was decided".
func (h *Hub) GenerateExtensionTrace(r GenerateRequest) (GenTrace, error) {
	root, err := h.need()
	if err != nil {
		return GenTrace{}, err
	}
	var prompt string
	if r.Draft != nil {
		b, _ := json.MarshalIndent(toolForPrompt(*r.Draft), "", "  ")
		prompt = genInstructions + "\n\nRevise this tool. Runs in: " + textutil.FirstNonEmpty(r.Draft.Lang, "Node.js") + "\n\n" + fixRequest(r) + "\n\nCurrent tool:\n" + string(b) + whyAsk
	} else {
		if strings.TrimSpace(r.Prompt) == "" {
			return GenTrace{}, errors.New("describe what the tool should do")
		}
		lang, note := pickRuntime(r.RunsIn)
		prompt = fmt.Sprintf("%s\n\nDescription: %s\nRuns in: %s%s\nConnects to: %s", genInstructions, r.Prompt, lang, note, strings.Join(r.Connects, ", "))
	}
	h.mu.RLock()
	name := h.agentName
	model := textutil.FirstNonEmpty(strings.TrimSpace(r.Model), h.model)
	h.mu.RUnlock()
	drv, err := h.Agents.Get(name)
	if err != nil {
		return GenTrace{}, err
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(h.ctx, 4*time.Minute)
	defer cancel()
	var text strings.Builder
	meter := &aiMeter{}
	res, err := drv.Run(ctx, agent.Request{Purpose: "generate", Prompt: prompt, Dir: root, Model: model, Env: h.childEnv()}, func(ev agent.Event) {
		meter.Event(ev)
		if ev.Type == "model.text" {
			if t, _ := ev.Data["text"].(string); t != "" {
				text.WriteString(t + "\n")
			}
		}
		h.Bus.Publish(bus.Event{Type: "gen." + ev.Type, Summary: ev.Summary})
	})
	h.ledgerAI(root, ledgerTools, "generate", textutil.FirstNonEmpty(res.Model, model), err != nil, meter.usage(res, time.Since(start)))
	if err != nil {
		return GenTrace{}, err
	}
	out := res.Text
	if out == "" {
		out = text.String()
	}
	tr := GenTrace{Prompt: prompt, Reply: out, Model: model, Ms: time.Since(start).Milliseconds()}
	d, why, err := toolFromText(out)
	if err != nil {
		return tr, err
	}
	tr.Why = why
	tr.Tool = finishDraft(d, r.Prompt, r.Draft)
	return tr, nil
}

// toolForPrompt is a draft without what the agent has no use for (its last
// test, approval and hashes), so the prompt stays small.
func toolForPrompt(e extension.Extension) extension.Extension {
	e.LastTest, e.Hash, e.Approved, e.ApprovedAt, e.Tree = nil, "", false, time.Time{}, ""
	return e
}

// toolFromText reads a tool definition (and its "why") from model text.
func toolFromText(out string) (extension.Extension, string, error) {
	js := firstJSON(out)
	var d extension.Extension
	if err := json.Unmarshal([]byte(js), &d); err != nil {
		return d, "", fmt.Errorf("the agent did not return a tool definition: %v", err)
	}
	if strings.TrimSpace(d.Name) == "" && strings.TrimSpace(d.Script) == "" && strings.TrimSpace(d.Command) == "" {
		return d, "", errors.New("the agent did not return a tool definition: the JSON has no name, script or command")
	}
	var w struct {
		Why string `json:"why"`
	}
	_ = json.Unmarshal([]byte(js), &w)
	return d, strings.TrimSpace(w.Why), nil
}

// ToolFromReply reads a revised tool from a Prompt Playground answer and
// makes it the next revision of draft (keeping its name, scope and
// description when the answer leaves them out).
func (h *Hub) ToolFromReply(text string, draft extension.Extension) (GenTrace, error) {
	d, why, err := toolFromText(text)
	if err != nil {
		return GenTrace{}, errors.New("no tool in this answer: ask the AI to end with the whole tool as one JSON object")
	}
	if d.Name == "" {
		d.Name = draft.Name
	}
	if d.Desc == "" {
		d.Desc = draft.Desc
	}
	if d.Lang == "" {
		d.Lang = draft.Lang
	}
	if d.Script == "" && d.Command == "" {
		d.Script, d.Command = draft.Script, draft.Command
	}
	return GenTrace{Tool: finishDraft(d, draft.Prompt, &draft), Reply: text, Why: why}, nil
}

// finishDraft fills a generated draft's defaults and its revision.
func finishDraft(d extension.Extension, prompt string, from *extension.Extension) extension.Extension {
	if d.Kind == "" {
		d.Kind = "script"
	}
	if d.Params == nil {
		d.Params = []extension.Param{}
	}
	if d.Secrets == nil {
		d.Secrets = []extension.Secret{}
	}
	d.Prompt = prompt
	d.Status = "untested"
	d.Revision = 1
	if from != nil {
		d.Revision = max(from.Revision, 1) + 1 // a tool saved by hand starts at 0
		d.Prompt = from.Prompt
		d.Scope = from.Scope
		if d.TestPrompt == "" {
			d.TestPrompt = from.TestPrompt
		}
	}
	if d.TestPrompt == "" {
		d.TestPrompt = d.SampleTest
	}
	return d
}

var fenceRE = regexp.MustCompile("(?s)```(?:json)?\\s*(\\{.*?\\})\\s*```")

// firstJSON extracts the first JSON object from model text.
func firstJSON(s string) string {
	if m := fenceRE.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	if i := strings.IndexByte(s, '{'); i >= 0 {
		depth, inStr, esc := 0, false, false
		for j := i; j < len(s); j++ {
			c := s[j]
			switch {
			case esc:
				esc = false
			case c == '\\' && inStr:
				esc = true
			case c == '"':
				inStr = !inStr
			case !inStr && c == '{':
				depth++
			case !inStr && c == '}':
				depth--
				if depth == 0 {
					return s[i : j+1]
				}
			}
		}
	}
	return s
}

// TestExtension asks the agent a developer question with only this draft
// available, then checks that it picked the tool, the call succeeded and
// no secret leaked.
func (h *Hub) TestExtension(d extension.Extension, question string) (extension.TestResult, error) {
	return h.TestExtensionWith(d, question, nil, "")
}

// stageMu: one tool is staged at a time, so two calls of a tool at once
// do not write and install into its folder together.
var stageMu sync.Mutex

// stageTool prepares a tool that may not be saved yet to run: a script is
// written to a temporary file, a tool with packages to a temporary folder
// with its packages installed (the install log goes into tr's steps). It
// returns the tool to run, the temporary path and the path to show instead,
// a cleanup, and a finished result when installing failed.
func (h *Hub) stageTool(root string, d extension.Extension, tr *extension.TestResult) (td extension.Extension, sp, shown string, done func(), fail *extension.TestResult, err error) {
	tmp := filepath.Join(h.Store.Dir(), "tmp", "test-"+d.Name)
	td = d
	var installLog []string
	var cleanups []func()
	done = func() {
		for _, c := range cleanups {
			c()
		}
	}
	switch {
	case d.Kind == extension.KindCopilot:
		// runs from its extension folder; packages are installed there on first use
	case d.Kind != "npm" && extension.HasDeps(d):
		// folder layout: write the tool and its manifest, then install its
		// packages through the workspace's proxy and registries. The folder
		// is kept while the packages stay the same: a connector runs this
		// way on every call, and installing them again each time (a new
		// Python environment, an npm install) took seconds to minutes a
		// call. Other packages: a clean folder, so none is left from before.
		stageMu.Lock()
		defer stageMu.Unlock()
		settings := h.packageSettings()
		kept := extension.Installed(tmp, d, settings)
		if !kept {
			_ = os.RemoveAll(tmp)
		}
		if td, err = extension.WriteTool(tmp, tmp, d); err != nil {
			return td, sp, shown, done, nil, err
		}
		sp, shown = filepath.ToSlash(tmp), extension.ToolDir(d.Scope, d.Name)
		if !kept {
			h.Bus.Publish(bus.Event{Type: "ext.install", Summary: "Installing dependencies for " + d.Name})
		}
		ierr := extension.Install(h.ctx, root, tmp, td, h.packageSettings(), func(l string) {
			installLog = append(installLog, strings.ReplaceAll(l, sp, shown))
			h.Bus.Publish(bus.Event{Type: "ext.install.line", Summary: l})
		})
		if len(installLog) > 60 {
			installLog = append([]string{"…"}, installLog[len(installLog)-60:]...)
		}
		tr.Steps = append(tr.Steps, extension.TestStep{K: "install", V: strings.Join(installLog, "\n")})
		if ierr != nil {
			tr.Steps = append(tr.Steps, extension.TestStep{K: "out", V: "error: " + strings.ReplaceAll(ierr.Error(), sp, shown)})
			tr.Output = ierr.Error()
			tr.Checks = []extension.Check{{Label: "Dependencies installed", OK: false}}
			tr.Summary = "Failed: installing " + strings.Join(d.Deps, ", ") + " did not work. Check the package names and versions, or the proxy and registry under Packages & proxy."
			return td, sp, shown, done, tr, nil
		}
	case d.Kind != "npm" && d.Script != "":
		ext := extension.ScriptExt(d.Lang)
		if err := os.MkdirAll(tmp, 0o700); err != nil {
			return td, sp, shown, done, nil, err
		}
		sp = filepath.Join(tmp, d.Name+ext)
		shown = apphome.ProjectDirName + "/tools/" + d.Name + ext
		if err := os.WriteFile(sp, []byte(d.Script), 0o700); err != nil {
			return td, sp, shown, done, nil, err
		}
		cleanups = append(cleanups, func() { os.RemoveAll(tmp) })
		td.Command = extension.RepointScript(d.Command, d.Name, sp)
	}
	return td, sp, shown, done, nil, nil
}

// TestExtensionWith is TestExtension with files attached to the question
// (workspace paths returned by SaveAttachment).
// model overrides the agent's model for this test ("" = the app's setting).
func (h *Hub) TestExtensionWith(d extension.Extension, question string, files []string, model string) (extension.TestResult, error) {
	root, err := h.need()
	if err != nil {
		return extension.TestResult{}, err
	}
	if strings.TrimSpace(question) == "" {
		return extension.TestResult{}, errors.New("write what you would ask the agent")
	}
	tr := extension.TestResult{At: time.Now()}
	td, sp, shown, cleanup, fail, err := h.stageTool(root, d, &tr)
	if err != nil {
		return extension.TestResult{}, err
	}
	defer cleanup()
	if fail != nil {
		return *fail, nil
	}
	release := h.Bridge.AllowTemporary(td)
	defer release()
	calls := make(chan testCall, 8)
	h.mu.Lock()
	h.testCalls = calls
	name := h.agentName
	model = textutil.FirstNonEmpty(model, h.model)
	h.mu.Unlock()
	defer func() { h.mu.Lock(); h.testCalls = nil; h.mu.Unlock() }()

	drv, err := h.Agents.Get(name)
	if err != nil {
		return extension.TestResult{}, err
	}
	mcp, done, err := h.mcpConfig(true)
	if err != nil {
		return extension.TestResult{}, err
	}
	defer done()
	ctx, cancel := context.WithTimeout(h.ctx, 3*time.Minute)
	defer cancel()

	t := &toolTest{h: h, d: d, tr: &tr, sp: sp, shown: shown}
	atts := h.checkAttachments(files)
	if len(atts) > 0 {
		var names []string
		for _, a := range atts {
			names = append(names, a.Path)
		}
		tr.Steps = append(tr.Steps, extension.TestStep{K: "attach", V: strings.Join(names, "\n")})
	}
	tr.Steps = append(tr.Steps, extension.TestStep{K: "say", V: fmt.Sprintf("Read the tool schema for %s (%d parameter%s).", d.Name, len(d.Params), plural(len(d.Params)))})
	start := time.Now()
	meter := &aiMeter{}
	res, runErr := drv.Run(ctx, agent.Request{Purpose: "test", Prompt: question + attachmentPrompt(atts) + "\n\nAnswer using the extension_managed tool from the agentbridge MCP server (tool name: " + d.Name + ").",
		Dir: root, Model: model, Env: h.childEnv(), MCPConfig: mcp, AllowTools: []string{"mcp__agentbridge"},
		Hints: []agent.ToolHint{{Name: d.Name, Args: d.Call}}}, func(ev agent.Event) {
		meter.Event(ev)
		t.event(ev)
	})
	elapsed := time.Since(start)
	h.ledgerAI(root, ledgerTools, "test", textutil.FirstNonEmpty(res.Model, model), runErr != nil, meter.usage(res, elapsed))
	t.drain(calls)
	t.showRun(runErr)
	t.showAnswer(res)
	t.check(res)
	t.summarize(question, elapsed, runErr)
	if saved, err := h.extStore().Get(d.Name); err == nil && saved.Kind == d.Kind {
		_ = h.extStore().SetTest(d.Name, tr)
	}
	return tr, nil
}

// toolTest is one run of TestExtensionWith: the tool, what the agent did
// with it, and the result being written.
type toolTest struct {
	h         *Hub
	d         extension.Extension
	tr        *extension.TestResult
	sp, shown string // the staged script's temp path, and the path to show instead

	picked    bool           // the agent called the tool
	callArgs  map[string]any // with these arguments
	agentText strings.Builder
	call      extension.RunResult // what the bridge ran
	got       bool                // the bridge ran it
}

// event notes the agent's call of the tool and its text.
func (t *toolTest) event(ev agent.Event) {
	switch ev.Type {
	case "tool.call":
		if tl, _ := ev.Data["tool"].(string); strings.HasSuffix(tl, extension.ToolName) {
			if a, ok := ev.Data["args"].(map[string]any); ok {
				if n, _ := a["name"].(string); n == t.d.Name {
					t.picked = true
					t.callArgs, _ = a["arguments"].(map[string]any)
					b, _ := json.MarshalIndent(map[string]any{"tool": t.d.Name, "arguments": t.callArgs}, "", "  ")
					t.tr.Steps = append(t.tr.Steps, extension.TestStep{K: "call", V: string(b)})
				}
			}
		}
	case "model.text":
		if tx, _ := ev.Data["text"].(string); tx != "" {
			t.agentText.WriteString(tx + "\n")
		}
	}
}

// drain reads what the bridge ran. The bridge is the ground truth for
// what the agent called: CLIs differ in how (or whether) they report MCP
// tool calls in their output.
func (t *toolTest) drain(calls chan testCall) {
	for {
		select {
		case c := <-calls:
			if c.name != t.d.Name {
				continue
			}
			t.call, t.got = c.res, true
			if !t.picked {
				t.picked, t.callArgs = true, c.args
				b, _ := json.MarshalIndent(map[string]any{"tool": t.d.Name, "arguments": c.args}, "", "  ")
				t.tr.Steps = append(t.tr.Steps, extension.TestStep{K: "call", V: string(b)})
			}
			if t.callArgs == nil {
				t.callArgs = c.args
			}
		default:
			return
		}
	}
}

// showRun adds the command the bridge ran and its output (the workspace
// path instead of the temp copy), or the agent's error.
func (t *toolTest) showRun(runErr error) {
	tr, call, sp, shown := t.tr, t.call, t.sp, t.shown
	if t.got {
		cmd := call.Command
		if sp != "" && len(call.Argv) > 0 {
			argv := make([]string, len(call.Argv))
			for i, a := range call.Argv {
				argv[i] = strings.ReplaceAll(a, sp, shown)
			}
			cmd = extension.JoinWords(argv)
		}
		tr.Steps = append(tr.Steps, extension.TestStep{K: "run", V: "$ " + cmd})
		out := call.Output
		if sp != "" {
			out = strings.ReplaceAll(out, sp, shown)
		}
		if call.Error != "" {
			out = "error: " + call.Error + "\n" + out
		}
		tr.Steps = append(tr.Steps, extension.TestStep{K: "out", V: out})
		tr.Output = out
	} else if runErr != nil {
		tr.Steps = append(tr.Steps, extension.TestStep{K: "out", V: "error: " + runErr.Error()})
	}
}

// showAnswer adds the agent's own answer (what it concluded, including
// what it saw in attached images and PDFs), with any secret value masked.
func (t *toolTest) showAnswer(res agent.Result) {
	ans := strings.TrimSpace(res.Text)
	if ans == "" && t.agentText.Len() == 0 {
		return
	}
	if ans == "" {
		ans = strings.TrimSpace(t.agentText.String())
	}
	for _, s := range t.d.Secrets {
		if v := t.h.sec.resolvedValue(s.Name); v != "" {
			ans = strings.ReplaceAll(ans, v, "[REDACTED]")
		}
	}
	t.tr.Steps = append(t.tr.Steps, extension.TestStep{K: "answer", V: trunc(ans, 4000)})
}

// check works out the test's checks.
func (t *toolTest) check(res agent.Result) {
	d, tr, call, got := t.d, t.tr, t.call, t.got
	argsOK := t.picked
	for _, p := range d.Params {
		if p.Required {
			if v, ok := t.callArgs[p.Name]; !ok || fmt.Sprint(v) == "" {
				argsOK = false
			}
		}
	}
	leak := false
	all := t.agentText.String() + res.Text + tr.Output
	for _, s := range d.Secrets {
		v := t.h.sec.resolvedValue(s.Name)
		if v != "" && strings.Contains(all, v) {
			leak = true
		}
	}
	tr.Checks = []extension.Check{}
	if extension.HasDeps(d) {
		tr.Checks = append(tr.Checks, extension.Check{Label: "Dependencies installed", OK: true})
	}
	tr.Checks = append(tr.Checks, []extension.Check{
		{Label: "Agent picked this tool for the request", OK: t.picked},
		{Label: "Arguments match the parameter schema", OK: argsOK},
		{Label: "Exit code 0", OK: got && call.OK && call.Error == ""},
		{Label: "Output answers the request", OK: got && strings.TrimSpace(call.Output) != "" && call.OK},
		{Label: "No secret values in prompt or output", OK: !leak},
		{Label: "Finished within 30 s", OK: got && call.DurationMS < 30_000},
	}...)
}

// summarize sets whether the test passed and says why not.
func (t *toolTest) summarize(question string, elapsed time.Duration, runErr error) {
	tr := t.tr
	tr.Pass = true
	var failed []string
	for _, c := range tr.Checks {
		if !c.OK {
			tr.Pass = false
			failed = append(failed, strings.ToLower(c.Label))
		}
	}
	if tr.Pass {
		tr.Summary = fmt.Sprintf("The tool answered “%s” correctly in %s.", strings.TrimSpace(question), elapsed.Round(100*time.Millisecond))
		return
	}
	var missing []string
	for _, st := range t.h.SecretInfo(t.d.Secrets) {
		if st.Via == "missing" {
			missing = append(missing, st.Name)
		}
	}
	tr.Summary = "Failed: " + strings.Join(failed, "; ") + "."
	if len(missing) > 0 {
		tr.Summary += " " + strings.Join(missing, ", ") + " has no value: set the environment variable, enter it under Secrets, or switch its source to “Ask me”."
	}
	if runErr != nil {
		tr.Summary += " Agent error: " + trunc(runErr.Error(), 200)
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// ensureCopilotTools keeps Flow Studio's own Copilot extension in the
// user's Copilot folder up to date when the agent is Copilot, so its
// tools reach Copilot even where its MCP server is not loaded.
func (h *Hub) ensureCopilotTools() {
	h.mu.RLock()
	name := h.agentName
	h.mu.RUnlock()
	if name != "copilot" {
		return
	}
	if _, err := extension.EnsureCopilotSelfExt(); err != nil {
		h.Bus.Publish(bus.Event{Type: "warn", Summary: "Could not write Flow Studio's Copilot extension (its tools without MCP): " + err.Error()})
	}
}
