package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"workflowstudio/internal/apphome"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/textutil"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/speckit"
	"workflowstudio/internal/workflow"
)

// Spec Kit setup. Workflow Studio carries Spec Kit's project template
// (internal/speckit) and sets a project up with it — no `specify` CLI or
// network needed — then keeps the project ready for the Spec workflow:
//
//  1. the template: .specify/ (constitution, scripts, templates) and the
//     agent's speckit-* skills (.claude/skills or .github/skills);
//  2. the project context: the selected corporate and project skills,
//     rules, tools and diagrams, in a managed block of CLAUDE.md or
//     .github/copilot-instructions.md, refreshed before every step;
//  3. each step runs its own Spec Kit command (/speckit-<step>) with a
//     note to follow that command's skill file and stay within its scope.

// SpecKitSetup is what InitSpecKit did.
type SpecKitSetup struct {
	speckit.Result
	Context []string     `json:"context"` // agent instruction files written
	Info    speckit.Info `json:"info"`
}

// SpecKitInfo describes the open project's Spec Kit setup and the
// download on this computer.

// skDownload is the state of the Spec Kit download (one at a time), apart
// from the hub's lock: it is read by the UI while the download runs.
type skDownload struct {
	mu       sync.Mutex
	running  bool
	progress string
	err      string
	done     chan struct{}
}

func (h *Hub) SpecKitInfo() speckit.Info {
	var in speckit.Info
	if h.Root() != "" {
		in = speckit.Status(h.specDir())
		in.Project = h.specRel()
	}
	in.Available = h.skCache().Latest()
	h.sk.mu.Lock()
	in.Downloading, in.Progress, in.Error = h.sk.running, h.sk.progress, h.sk.err
	h.sk.mu.Unlock()
	return in
}

// --- downloading Spec Kit ---------------------------------------------------------------

// Workflow Studio does not ship Spec Kit: it is downloaded on this computer,
// through the configured proxy, the first time it is needed.

func (h *Hub) skCache() speckit.Cache {
	return speckit.Cache{Dir: filepath.Join(h.Store.Dir(), "speckit")}
}

// skNet is how the download reaches the internet: the workspace's proxy,
// CA bundle and package index (or the machine's when no workspace is open).
func (h *Hub) skNet() speckit.Net {
	ps := h.packageSettings()
	eff := ps.Effective(detectedPackages())
	env := eff.Env("") // no workspace caches: Spec Kit's CLI is not a project dependency
	if eff.CAFile != "" {
		env = append(env, "UV_NATIVE_TLS=1")
	}
	return speckit.Net{Env: env, Client: eff.HTTPClient(20 * time.Second)}
}

// DownloadSpecKit fetches the latest Spec Kit release in the background
// (force: even when a version is already downloaded). Progress shows in
// SpecKitInfo.
func (h *Hub) DownloadSpecKit(force bool) speckit.Info {
	if force || h.skCache().Latest() == "" {
		h.startSpecKitDownload()
	}
	return h.SpecKitInfo()
}

// startSpecKitDownload runs one download at a time; done is closed when it
// ends.
func (h *Hub) startSpecKitDownload() chan struct{} {
	h.sk.mu.Lock()
	defer h.sk.mu.Unlock()
	if h.sk.running {
		return h.sk.done
	}
	h.sk.running, h.sk.err, h.sk.progress = true, "", "Looking up the latest Spec Kit release…"
	h.sk.done = make(chan struct{})
	done := h.sk.done
	go func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(h.ctx, 15*time.Minute)
		defer cancel()
		n := h.skNet()
		v := speckit.LatestRelease(ctx, n)
		log := func(l string) {
			h.sk.mu.Lock()
			h.sk.progress = l
			h.sk.mu.Unlock()
			h.Bus.Publish(bus.Event{Type: "speckit.download", Summary: l})
		}
		err := h.skCache().Download(ctx, v, n, log)
		h.sk.mu.Lock()
		h.sk.running = false
		if err != nil {
			h.sk.err = h.Store.Redactor().String(err.Error())
			h.sk.progress = ""
		}
		h.sk.mu.Unlock()
		if err != nil {
			h.Bus.Publish(bus.Event{Type: "speckit.download", Summary: "Spec Kit download failed", Data: map[string]any{"error": h.sk.err}})
		}
	}()
	return done
}

// ensureSpecKit returns the downloaded version, downloading it now if
// needed.
func (h *Hub) ensureSpecKit() (string, error) {
	if v := h.skCache().Latest(); v != "" {
		return v, nil
	}
	<-h.startSpecKitDownload()
	if v := h.skCache().Latest(); v != "" {
		return v, nil
	}
	h.sk.mu.Lock()
	msg := h.sk.err
	h.sk.mu.Unlock()
	return "", fmt.Errorf("Spec Kit could not be downloaded: %s (check the proxy under Packages & proxy)", textutil.FirstNonEmpty(msg, "unknown error"))
}

// specRel is the Spec Kit project folder, relative to the workspace ("" =
// the workspace itself).
func (h *Hub) specRel() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.profile == nil {
		return ""
	}
	return h.profile.SpecProject
}

// specDir is the Spec Kit project folder (absolute).
func (h *Hub) specDir() string {
	root := h.Root()
	if rel := h.specRel(); rel != "" && root != "" {
		return filepath.Join(root, filepath.FromSlash(rel))
	}
	return root
}

// rebase makes a workspace-relative path relative to the project folder,
// where the agent runs ("../.codegen/…" for a project in a subfolder).
func rebase(project, p string) string {
	if project == "" || p == "" || filepath.IsAbs(p) {
		return p
	}
	r, err := filepath.Rel(filepath.FromSlash(project), filepath.FromSlash(p))
	if err != nil {
		return p
	}
	return filepath.ToSlash(r)
}

// rebased returns the libraries and profile with their paths relative to
// the project folder.
func rebased(project string, libs []workflow.Library, p *workflow.Profile) ([]workflow.Library, *workflow.Profile) {
	if project == "" || p == nil {
		return libs, p
	}
	out := make([]workflow.Library, len(libs))
	for i, l := range libs {
		l.Path, l.Dir = rebase(project, l.Path), rebase(project, l.Dir)
		out[i] = l
	}
	cp := *p
	cp.Diagrams = map[string]string{}
	for k, v := range p.Diagrams {
		cp.Diagrams[k] = rebase(project, v)
	}
	return out, &cp
}

// ProjectNameRE is a valid Spec Kit project folder name.
var ProjectNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// InitSpecKit sets Spec Kit up in the project folder project of the
// workspace (like `specify init <project>`): a new folder, or one that
// already holds code, which stays where it is. "." is the workspace's own
// folder (code that is already there, as for a bugfix or a modernization),
// "" the folder chosen before. It installs the bundled
// template for integration (claude | copilot; "" = the agent Workflow Studio
// runs) and writes the project context for the agent.
func (h *Hub) InitSpecKit(project, integration string) (SpecKitSetup, error) {
	root, err := h.need()
	if err != nil {
		return SpecKitSetup{}, err
	}
	project = strings.Trim(strings.TrimSpace(filepath.ToSlash(project)), "/")
	if project == "." { // the workspace's own folder
		project = ""
		if err := h.selectProject(""); err != nil {
			return SpecKitSetup{}, err
		}
	} else if project == "" {
		project = h.specRel()
	}
	if project != "" {
		if !ProjectNameRE.MatchString(project) || project == apphome.ProjectDirName || project == ".specify" || strings.HasPrefix(project, ".") {
			return SpecKitSetup{}, fmt.Errorf("%q is not a good project folder name: use letters, digits, - . _ (e.g. orders-service)", project)
		}
		if err := os.MkdirAll(filepath.Join(root, project), 0o755); err != nil {
			return SpecKitSetup{}, err
		}
		// a new project gets its own workflow; the one being left keeps its progress
		if err := h.selectProject(project); err != nil {
			return SpecKitSetup{}, err
		}
	}
	dir := h.specDir()
	if integration == "" {
		h.mu.RLock()
		integration = h.agentName
		h.mu.RUnlock()
		if !slices.Contains(speckit.Integrations, integration) {
			integration = "claude"
		}
	}
	v, err := h.ensureSpecKit()
	if err != nil {
		return SpecKitSetup{}, err
	}
	res, err := speckit.Init(dir, h.skCache().Source(v, integration), integration)
	if err != nil {
		return SpecKitSetup{}, err
	}
	h.prepareLibraries() // corporate libraries synced into .codegen/skills/global
	files, err := h.writeAgentContext()
	out := SpecKitSetup{Result: res, Context: files, Info: h.SpecKitInfo()}
	if project != "" { // paths as the workspace sees them
		for _, l := range []*[]string{&out.Created, &out.Updated, &out.Kept, &out.Context} {
			for i := range *l {
				(*l)[i] = project + "/" + (*l)[i]
			}
		}
	}
	return out, err
}

const (
	ctxBegin = "<!-- SPECWRIGHT:BEGIN — managed by Workflow Studio (Choose input); edits inside this block are replaced -->"
	ctxEnd   = "<!-- SPECWRIGHT:END -->"
)

// agentFiles are the instruction files of each integration.
var agentFiles = map[string]string{"claude": "CLAUDE.md", "copilot": ".github/copilot-instructions.md"}

// writeAgentContext refreshes the Workflow Studio block in the instruction file
// of every installed integration. It does nothing for a project without
// Spec Kit.
func (h *Hub) writeAgentContext() ([]string, error) {
	root, dir, project := h.Root(), h.specDir(), h.specRel()
	if root == "" {
		return nil, nil
	}
	info := speckit.Status(dir)
	if !info.Initialized {
		return nil, nil
	}
	h.mu.RLock()
	wf, prof := h.wf, h.profile
	var doc string
	if wf != nil && prof != nil {
		libs, p := rebased(project, h.libsFor(root, prof), prof)
		doc = workflow.ContextDoc(wf, p, libs, h.toolRefs())
		if project != "" {
			doc += "\nWorkflow Studio's skills, rules and inputs live in the workspace one level up (`../.codegen/`); this project folder is `" + project + "/`.\n"
		}
	}
	h.mu.RUnlock()
	if doc == "" {
		return nil, nil
	}
	integs := info.Integrations
	if len(integs) == 0 && info.Integration != "" {
		integs = []string{info.Integration}
	}
	var written []string
	var errs []error
	for _, in := range integs {
		rel, ok := agentFiles[in]
		if !ok {
			continue
		}
		changed, err := upsertBlock(filepath.Join(dir, filepath.FromSlash(rel)), doc)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if changed {
			written = append(written, rel) // relative to the project folder
		}
	}
	return written, errors.Join(errs...)
}

// ctxBeginPrefix: the start of the begin marker, whatever its words (they
// named SpecWright before the rename): a block is found by it.
const ctxBeginPrefix = "<!-- SPECWRIGHT:BEGIN"

// replaceBlocks puts block in place of the first Workflow Studio block of s and
// drops any others (a file the old marker's words left with two).
func replaceBlocks(s, block string) (string, bool) {
	var b strings.Builder
	found := false
	for {
		i := strings.Index(s, ctxBeginPrefix)
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], ctxEnd)
		if j < 0 {
			break
		}
		end := i + j + len(ctxEnd)
		if end < len(s) && s[end] == '\n' {
			end++
		}
		head := s[:i]
		if found { // a second block: dropped, with the blank lines before it
			if head = strings.TrimRight(head, "\n"); head != "" {
				head += "\n"
			}
		}
		b.WriteString(head)
		if !found {
			b.WriteString(block)
			found = true
		}
		s = s[end:]
	}
	b.WriteString(s)
	return b.String(), found
}

// upsertBlock puts body between the Workflow Studio markers of file, keeping
// everything else; it reports whether the file changed.
func upsertBlock(file, body string) (bool, error) {
	block := ctxBegin + "\n" + strings.TrimSpace(body) + "\n" + ctxEnd + "\n"
	cur, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	s := string(cur)
	next, found := replaceBlocks(s, block)
	if !found {
		switch {
		case s == "":
			next = block
		case strings.HasSuffix(s, "\n"):
			next = s + "\n" + block
		default:
			next = s + "\n\n" + block
		}
	}
	if next == s {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(file, []byte(next), 0o644)
}

// stepScope is what each Spec Kit step may produce, so a step does its
// own job only.
var stepScope = map[string]string{
	"constitution": "Only create or update `.specify/memory/constitution.md` (with its Sync Impact Report). Do not create specs, plans, tasks or code; list anything else as Next Actions. If the project has a minimum test coverage, state it on a line of its own as `Minimum test coverage: 80%` (your number): Workflow Studio's Verify step enforces it.",
	"specify":      "Create this feature's spec only: the feature folder under `specs/` (made by `.specify/scripts/bash/create-new-feature.sh`), its `spec.md` and requirements checklist. No plan, tasks or code.",
	"clarify":      "Only update the current feature's `spec.md` (its Clarifications and the sections the answers touch). This run is not interactive: use the answers given above, and record any question still open in the spec instead of waiting for a reply.",
	"plan":         "Only write the plan documents in the current feature folder: `plan.md`, `research.md`, `data-model.md`, `contracts/` and `quickstart.md`. No tasks or code.",
	"tasks":        "Only write `tasks.md` in the current feature folder.",
	"analyze":      "Read-only: report findings; do not change any file.",
	"checklist":    "Only write the checklist file under the current feature's `checklists/`.",
	"implement":    "Implement the open tasks in `tasks.md` in order (skip the ones already ticked [X]). Stop at the first failing build or test and report it.",
}

// specKitStep fills in how step i of the Spec workflow runs in this
// project: the installed command and its guide. root is the project folder
// (the agent's working directory).
func specKitStep(root, integration, project string, s *workflow.Step) {
	if !strings.HasPrefix(s.Cmd, "/speckit") {
		return
	}
	st := speckit.StepFor(root, integration, s.ID)
	s.Cmd = st.Invoke
	var g []string
	if st.Skill != "" {
		g = append(g, "This is the Spec Kit command `"+st.Invoke+"`: read `"+st.Skill+"` and follow it exactly, with the text after the command above as its input ($ARGUMENTS).")
	}
	if sc := stepScope[s.ID]; sc != "" {
		g = append(g, sc)
	}
	if project != "" {
		g = append(g, "Your working directory is the project folder `"+project+"/` (where `.specify/` is): keep every spec, plan and source file inside it. Workflow Studio's skills and inputs are one level up, in `../.codegen/`.")
	}
	if s.ID != "constitution" {
		g = append(g, specIndexGuide(s.ID))
	}
	if s.ID != "constitution" {
		g = append(g, obsoleteGuide)
	}
	if s.ID == "clarify" || s.ID == "analyze" || s.ID == "specify" {
		g = append(g, proposeGuide)
	}
	if s.ID == "implement" {
		g = append(g, specReportGuide)
	}
	if s.ID == "analyze" {
		if gs := coverageGaps(root); gs != "" {
			g = append(g, "Workflow Studio's traceability check (no AI) found these gaps between requirements, design elements (DES-###) and tasks. Report them first, in your own findings, with how to close each:\n"+gs)
		} else {
			g = append(g, "Workflow Studio's traceability check (no AI) found no gaps: every requirement has a design element, tasks and a test task.")
		}
	}
	if s.ID == "clarify" {
		g = append(g, "In each `- Q: … → A: …` line you add under Clarifications, name the requirements it changes, e.g. `- Q: Which currency? → A: EUR only (FR-004).`, so the clarification is traced to them.")
		if fs := earsFindings(root); fs != "" {
			g = append(g, "The EARS check (Workflow Studio's, no AI) found these problems in the requirements. Resolve them first: rewrite each requirement in EARS with the keywords in capitals, or ask the person where the answer is not in the spec:\n"+fs)
		}
	}
	g = append(g, "You run without a person at the keyboard: where the command would ask and wait, use the input above or make a reasonable assumption and say so.")
	s.Guide = strings.Join(g, "\n")
}

// obsoleteGuide: every step ignores superseded and obsolete items
// (harness.go; design §7).
const obsoleteGuide = "Items struck through and tagged **[OBSOLETE…]** in spec.md (e.g. `- ~~**FR-004**: …~~ **[OBSOLETE: superseded by FR-012 …]**`) are no longer valid: ignore them. Do not design, plan, build or test for them, do not link tasks or design elements to them, and never remove or reword them: they stay for the audit trail. Use the item that supersedes one instead. Leave the `## Document control` section at the end of a document as it is: Workflow Studio writes it."

// proposeGuide: the AI proposes; a person confirms (harness.go).
var proposeGuide = "When a clarification, an answer or a conflict makes an existing requirement (FR-…) or success criterion (SC-…) wrong or replaces it, keep the old item as it is, write the new one with a new id, and propose the old one with the `spec_propose_obsolete` tool (if it is not among your tools, " + builtin.HowToRun("spec_propose_obsolete") + "): the item, the one that supersedes it (if any) and the reason. A person confirms or declines it; do not strike it through yourself."

// specWrites is the document each Spec Kit step writes (it reads that one
// as the command says; the others through spec_index).
var specWrites = map[string]string{
	"specify": "spec.md", "clarify": "spec.md", "plan": "plan.md (and research.md, data-model.md, contracts/, quickstart.md)",
	"tasks": "tasks.md", "analyze": "nothing (it only reads)", "implement": "the code, and the task marks in tasks.md", "checklist": "a checklist",
}

// specIndexGuide tells a step to read the feature's documents by section
// (spec_index) rather than whole, again and again (specindex.go).
func specIndexGuide(id string) string {
	w := textutil.FirstNonEmpty(specWrites[id], "its own document")
	return "The feature's documents are indexed by section: use the `spec_index` tool to read them. This step writes " + w + "; for every other document " +
		"(spec.md, plan.md, research.md, data-model.md, contracts/, quickstart.md, tasks.md, checklists/, the constitution), start from " +
		"`spec_index` with no arguments (the outline: headings, sizes, the FR/SC/T ids each mentions), then read only the sections the work needs " +
		"(`doc` and `heading`), one requirement or task with `item`, or `query` to search. Where the Spec Kit command says to load or read those files, " +
		"that means reading the parts that matter through spec_index, not whole files; read a whole file only when the step must rewrite it."
}
