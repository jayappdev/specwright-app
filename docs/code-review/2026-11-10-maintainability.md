# Code review: structure and maintainability (2026-11-10)

A whole-codebase review of Workflow Studio (then SpecWright), recorded as a backlog to work through. Tick items off as they land; add a short note with the commit or PR.

**Verdict:** the backend is in decent shape and the frontend needs restructuring. The internal Go packages are well separated and tested, but most new features have landed in one large Go type and a few very large React files. No git repository, linting or CI means changes aren't tracked or checked automatically.

## Measurements at the time of review

| | Value |
|---|---|
| Go | ~19,000 lines in 14 packages, one direct dependency (Wails) |
| Frontend JS/JSX | ~6,100 lines, but 480 KB: 450+ lines over 200 characters (up to 907) |
| CSS | `styles.css`, 953 lines, 85 KB, one file |
| Browser mock | `mockBackend.js`, 115 KB |
| `core.Hub` | 155 methods, 39 fields, one `sync.RWMutex`, 70+ lock sites, 15 files |
| Largest files | `core/flowrun.go` 1,456 · `core/hub.go` 834 · `flow/flow.go` 821 · `flow/transform.go` 766 · `views/Flows.jsx` 49 KB |
| Go functions over 80 lines | 16 (largest: `TestExtensionWith` 230, `flow.Validate` 174, `execStep` 153, `WriteRunResults` 150) |
| Ignored errors (`_ = …`) | 85 |
| Test coverage | flow 78% · loop 83% · session 82% · core 70% · builtin 68% · watch 64% · store 61% · extension 52% · agent 26% · workflow, app layer (`app.go`), `cmd/headless` 0% · frontend: no tests |
| Tooling | no git repository, no linter or formatter config, no CI, no Makefile |

## What is good (keep it)

- Clear lower layers: `agent`, `bus`, `session`, `loop`, `store`, `watch`, `builtin`, `flow`, `extension` each do one job, and none import `core`.
- One outside dependency (Wails); JSON, signing, diffing and CSV use the standard library.
- Real tests with good coverage of the core and end-to-end tests for runs, flows, secrets, admin signing and results folders.
- Security built in: secret redaction, no-shell tool execution, workspace sandboxing, signed admin tools, token-protected loopback bridge.

---

## Top priorities

| # | Problem | Effort |
|---|---|---|
| P1 | No version control | 10 min |
| P2 | Browser mock duplicates backend logic | 1–2 days |
| P3 | `Hub` does everything | 3–5 days, incremental |
| P4 | Flow executor is one 1,456-line file | 1–2 days |
| P5 | Frontend files with very long lines | 1 day |
| P6 | Frontend re-renders everything and saves on every change | ½ day |
| P7 | Imported flows can run commands without a warning | ½ day |

### P1. No version control
- **Evidence:** the folder is not a git repository. A stray 12 MB `headless` binary (from a test build) and `.DS_Store` sit in the repo root.
- **Why it matters:** no history, no undo, no review, no branches; every other change is riskier without it.
- **Fix:**
  - [x] `git init`, first commit, pushed to github.com/jayappdev/specwright-app (`5e710b8`).
  - [x] Extend `.gitignore`: binaries, `.DS_Store`, `frontend/node_modules`, `frontend/.dev`, `frontend/dist` (built; a `.gitkeep` keeps `go:embed` compiling), `build/bin`, `design/`, `.claude/`.
  - [x] Delete the stray `headless` binary (moved to the Trash, 2026-12-11).

### P2. The browser mock duplicates backend logic
- **Evidence:** `frontend/src/mockBackend.js` reimplements flow validation, transforms, format conversion, the flow executor, the results writer, conversation context, secrets resolution and library scanning (`validateFlow`, `transform`, `convert`, `render`, `jpath`, `startFlowRun`, `writeResults`, `contextFor`, `resolveSecrets`, …).
- **Why it matters:** every feature is written twice and the copies already differ (the mock's validation misses checks the Go code has). The preview can pass while the desktop app is broken; the Create-a-flow `prompt()` bug was exactly this.
- **Fix:**
  - [x] Run the browser preview against the real Go backend (done: `go run . devserver`, `make devserver`; the preview connects with `#devbackend=…&token=…`). Was:: use `wails dev`'s browser mode, or a small dev-only HTTP/JSON-RPC bridge over the `App` methods plus an event stream for `hub:event`.
  - [x] Shrink the mock to fixtures (2026-12-11): the sample data is in `frontend/src/mock/fixtures/`, the helpers in `frontend/src/mock/`, and the copies of the Go flow engine (templating, transforms, format conversion, validation, trial runs, the Context step, loop splitting, built-in tools, results folders) are canned stand-ins. `mockBackend.js` went from 13,599 to 10,389 lines (12,357 with fixtures and helpers); the method bodies that drive the previews (scripted agent, flow runs, chats, harness) are still there.

### P3. `Hub` does everything
- **Evidence:** `internal/core.Hub` has 155 methods and 39 fields guarded by one lock used at 70+ places, across 15 files: workspace, profile, workflow runs, playground, extensions, secrets, keychain, admin, managed tools, libraries, flows, flow runs, results, metrics, attachments, preview, built-ins, packages.
- **Why it matters:** unrelated features share state and a lock. It's hard to test one part alone, lock-ordering mistakes are easy, and every feature touches the same type.
- **Fix:** split into services behind small interfaces, one area at a time, keeping tests green after each:
  - [x] `SecretsService` (session values, environment, keychain, asking, redaction registration) (2026-12-11: `secretsService` in `secrets.go`, own lock; depends on the redactor, the bus, a `projectSecretSource` and a run-of-context func; the Hub's secret methods delegate)
  - [x] `AdminService` (key, unlock, trust, managed tool catalog) (2026-12-11: `adminService` in `admin.go`, own lock; depends on the store folder and the managed-tools catalog; the Hub's admin methods delegate)
  - [x] `Libraries` (corporate catalog + sync, project skills/scripts) (2026-12-13: `librariesService` in `libraries.go`, `skillfiles.go` and `skillversions.go`; it reads the open project through a small `libraryWorkspace` view instead of `h.mu`. GitHub import, library zips and script generation stay on `Hub` and call it)
  - [x] `Flows` (designer CRUD, import/export, validation, preview) (2026-12-13: `flowsService` in `flows.go`, stateless; it sees the rest of the app through `flowWorkspace`, `flowTooling` and `flowRunHistory`. The AI designer and wizard stay on `Hub`)
  - [x] `Results` (run results folders, digests, threads, continuation) (2026-12-13: `resultsService` in `results.go`; it owns the closing flag and the wait for folders being written, under its own lock instead of `h.mu`, and sees the app through `resultsWorkspace`. `RevealPath` moved to `preview.go`, since it is not about results)
  - [ ] `Hub` keeps the workspace and wiring; the app layer (`app.go`) stays a thin binding layer.
    Not yet (2026-12-13): the five areas above are services, but `Hub` still holds workflow runs, the playground, extensions, flow runs, metrics, chats and more, with 814 methods counting the façades.
    2026-12-13: Run all slices' state (failures in a row, last slice, solving again, the last passing run per work, the conversations Next slice continues) moved to `sliceRuns` (`sliceruns.go`) under its own lock. The project's tool store is read through `extStore()`, under the lock (two callers read it unlocked). Chat memory and compaction already had their own locks and stay in their files. Left: workflow runs (`runner`, `runs`, `queue`, `perms`, `runCover`), flow runs and the playground, which every part of the app reaches; they need a design of their own (a runs service the steps, flows and chats call), not another field move.

### P4. The flow executor is one 1,456-line file
- **Evidence:** `internal/core/flowrun.go` holds the run API, scheduling, items/repeat, step execution, reviews and iteration, tool calls, agent calls, shell commands, input/output files and keychain-free credential plumbing. Functions: `execStep` 153 lines, `execFlow` 97, `reviewStep` 96, `flowTool` 93, `flowAgent` 85.
- **Fix:**
  - [x] Extract `internal/flowrun`, depending on small interfaces (`ToolRunner`, `AgentRunner`, `SecretResolver`, `ResultsSink`, `Publisher`) instead of `*core.Hub` (2026-12-11: `flowrun.Runner` runs passes, items and every step type (`exec.go`) through those interfaces plus a `Reviewer` (`services.go`); core's `flowServices` implements them, and the tool, agent, Improve, Context, AI-decision and review internals stay in `core`; fake-runner tests in `exec_test.go`).
  - [x] Split by concern (done in `core`: `flowrun.go` is 390 lines, plus 13 `flowrun_*.go` files): `run.go` (API, lifecycle, items/repeat), `step.go` (per-type execution), `review.go`, `tools.go`, `agent.go`, `files.go`.
  - [x] Unit-test steps with fake runners (no full app): `internal/flowrun/walk_test.go`.

### P5. Frontend files with very long lines
- **Evidence:** 450+ lines over 200 characters (up to 907); `Flows.jsx` 49 KB in 623 lines, `FlowRun.jsx` 31 KB, `Tools.jsx` 33 KB, `Workflow.jsx` 29 KB. Much of this came from scripted edits.
- **Why it matters:** hard to read, review or diff; a one-word change rewrites a 600-character line.
- **Fix:**
  - [x] Add Prettier (print width ~110) and run it once over `frontend/src`.
  - [x] Split large views into folders (see Frontend details).

### P6. Frontend re-renders everything and saves on every change
- **Evidence:** `update()` (214 call sites) bumps a global version, re-renders the whole tree, and calls `savePrefs()`, which writes `localStorage`, on every call, including each streamed agent event and each keystroke.
- **Why it matters:** the UI will get sluggish on long runs and big flows.
- **Fix:**
  - [x] Coalesce `update()` into one render per microtask (typing still renders at once).
  - [x] Save preferences only when the persisted fields change (or debounce them).
  - [x] Drop `S.events` for runs that aren't on screen (`pruneEvents`).

### P7. Imported flows can run commands without a warning
- **Evidence:** the transform op `command` (and review "Run a command" saved into the flow) runs any shell command; flows can be imported from a `.flow.json`. Project tools need approval before agents can run them; flow commands don't.
- **Why it matters:** someone else's flow file can carry `rm -rf …` or worse and it runs when you click Run.
- **Fix:**
  - [x] Treat command steps like tools: approve them (hash of the command) per project; imported flows start with their commands unapproved.
  - [x] Show all commands on import and before the first run.

---

## Backend details

- [x] **Ignored errors that hide data loss.** Store writes report through `Store.SetOnWriteError` (`storeerrors.go`: logged, and a `store.error` event the UI shows); the four `workflow.Save` calls with no caller to tell now use `saveWorkflowNoted`, which does the same (2026-12-11). `_ = Store.SaveRun(...)`, `Store.Ledger(...)`, `Store.Append(...)` in flow runs (`flowrun.go`), results writes, `workflow.Save` in `hub.go`. If the disk is full, history and metrics silently drop runs. Log them, or publish a `*.error` event as the results writer does.
- [x] **Regexes compiled on every call.** (hoisted; the three left compile the user's own expression) 21 in `flow/transform.go` (the Markdown converter compiles several per line), plus `builtin/search.go:292`. Move to package-level variables.
- [x] **Unbounded growth.** (2026-12-11: Settings › Housekeeping can delete results folders after N days, off by default; runs are in SQLite with an index.)
  - Run results folders (`.codegen/runs/`) and store run files are never cleaned up: add a retention setting (e.g. keep 90 days or N runs).
  - `Store.Runs()` reads every run file on each call: add an index once runs number in the thousands.
- [x] **Hand-written mirrors between Go and JS.** Checked now: `app_methods_test.go` fails when `backend.js` misses an `App` method, and content detection (Go `contentExt`, JS `contentFormat` in `content.js`) is tested by both sides against `testdata/content-formats.json` (2026-12-11).
  - Content-type detection (`contentExt` / `contentFormat`) and file-reference detection exist in both.
  - The 89 app methods are listed again by hand in `frontend/src/backend.js`; currently in sync, but a forgotten entry fails silently. Generate the list (or use the bindings Wails generates).
- [x] **Long functions to break up:** `TestExtensionWith` (230), `flow.Validate` (174, split per node type), `Mock.Run` (156), `WriteRunResults` (150, one writer per file kind), `Metrics` (120), `cmd/headless` `run` (119), `handleMCP` (114).
  2026-12-13: they had grown since (`Validate` 402, `Mock.Run` 203, `TestExtensionWith` 196, `MetricsIn` 172, `WriteRunResults` and `run` 160). Now `Validate` 36 with a `validator` and a method per step type, `Mock.Run` 36 with `mockRun`, `TestExtensionWith` 69 with `toolTest`, `MetricsIn` 37 with `metricsTally`, `WriteRunResults` 49 with `resultsWriter` (one writer per file kind), and `run` 57 with `options`, `setUp` and `prepareWorkflow`. `handleMCP` was already down to 85 and stays. The messages are unchanged (checked string by string).
- [x] **Keychain write passes the secret on the command line** (now sent on stdin to `security -i`) (`security add-generic-password … -w <value>`, macOS), briefly visible in the process list. Use a Keychain API via cgo-free tooling or an interactive/stdin form if one becomes available; at least document it.
- [x] **Naming.** 2026-12-13: the product is Workflow Studio (SpecWright was its earlier name); the prose that still said SpecWright now says Workflow Studio, and the names saved on disk or in the system stay (keychain service, admin policy path, signing certificate). The Go module is `flowwright`. The other words are mapped, not renamed: [docs/glossary.md](../glossary.md).
  - **Old name:** module `codegen`, store folder `codegen`, `.codegen/` and the `codegen.prefs.v1` storage key, while the product is SpecWright.
  - **Two workflows:** `workflow` (the Spec workflow) vs `flow` (designed flows).
  - **Tools vs extensions:** UI "Tools" vs code `Extension` / `extensions.json`.
  - **Plan:** pick one vocabulary, rename in code gradually, and keep on-disk names (or migrate them) so existing projects keep working.

## Frontend details

- [ ] **Declare all state in one place.** Slices created on the fly: `S.fl`, `S.frun`, `S.pg`, `S.fa`, `S.rulesUi`, and also `S.preview`, `S.dialog`, `S.libEdit`, `S.pgPicker`, `S.recentRuns`, `S.bt`, `S.tb`. Declare them in `store.js` with their shape; move feature actions into feature modules (e.g. `flows/store.js`, `flowrun/store.js`).
  2026-12-13: declared. The slices named here already were; 75 more used on the fly (`S.kn`, `S.wiz`, `S.mx`, `S.harness`, …) are now listed in `S`, grouped by feature, each `undefined` until first use (as before: `S.connectors` is fetched while undefined). A check finds no `S.*` used and not declared. Still open: moving feature actions into feature modules.
- [x] **Split large views into folders:**
  - [x] `views/Flows.jsx` → `flows/Canvas.jsx`, `Palette.jsx`, `Inspector.jsx`, `InputsEditor.jsx`, `ArgsEditor.jsx`, `Preview.jsx`, `graph.js`
  - [x] `views/FlowRun.jsx` → `flowrun/Setup.jsx`, `Review.jsx`, `Steps.jsx`, `Outputs.jsx`, `Sidebar.jsx`
  - [x] `views/Tools.jsx` (stages: describe, review, test, save)
  - [x] `views/Workflow.jsx` → `workflow/Lifecycle.jsx`, `LifecycleCard.jsx`, `StepList.jsx`, `StepHeader.jsx`, `GateCard.jsx`, `StepEditor.jsx`, `ReadyCard.jsx`, `notes.jsx`, `tracks.jsx`, `steps.jsx`, `actions.js` (2026-12-11; the view itself is 183 lines)
- [x] **Styles.** (2026-12-11: each cascade layer is a folder under `frontend/src/styles/`, one file per feature (144 files), imported by `styles.css` in the old order, so the bundled rules are identical; 152 repeated inline styles are `u-*` classes in `styles/utilities.css`, unlayered so they win as inline styles did; 121 left, 76 computed and 45 one-offs.) `styles.css` is one 85 KB file with skin overrides throughout; 178 inline `style={{…}}` uses. Split CSS by feature (or CSS modules) and turn repeated inline styles into classes.
- [x] **Duplicated label maps.** (`labels.js`) `STATUS_LABEL` (`ui.jsx`, `FlowRun.jsx`), `KIND` (`History.jsx`, `Playground.jsx`), `PG_LABEL`, the mock's `kindLabel`. Define once in a `labels.js`.
- [x] **No checks.** ESLint and Prettier run in `make check` and CI. Add ESLint (react-hooks rules would catch several patterns used here) and Prettier; consider JSDoc types or a gradual move to TypeScript for `store.js`, `backend.js` and the flow model.
- [x] **No tests.** Vitest runs in `make check` (29 test files). Add Vitest + Testing Library: the flow designer (connect, auto-wire, rename), the content viewer (format detection, Preview/Raw), `filerefs.js` (the detector already has an ad-hoc test), `richtext.js` (Markdown ⇄ HTML).

## Testing and tooling

- [x] `internal/workflow` (Spec workflow runner) has no tests of its own; it's only covered through `core`.
- [x] `internal/agent` is at 26% (37% on 2026-12-11, 89% on 2026-12-11 after): table tests for the Claude stream-json and Copilot JSON/text parsers, argument building, errors, cancellation, usage accounting and the mock, using fake CLI scripts. Still open: `runSDK` (needs a Copilot SDK runtime).
- [x] The app layer (`app.go`) and the command-line runner (`cmd/headless`) are untested.
  2026-12-13: `cmd/headless` 0% → 74%: flags, gate decisions, permission modes, the printer, a prompt run, `-runs`, a bad `-input`, and a Spec step approved with `-approve auto`. That test found a bug: an unattended approval was refused while the step's persona reviews still ran, so headless stopped with an error; it now waits for them (`Hub.ReviewsRunning`). `app.go`: `LastCrash` shown once, `OpenURL` refuses non-web addresses, `shutdown` before `startup`, and a prompt run through the bindings (on top of the method-list and no-null-lists tests already there). Most of `app.go` forwards to the hub, which has its own tests.
- [x] Add a `Makefile` or `Taskfile`: `test`, `test-race`, `lint` (golangci-lint, ESLint), `fmt`, `build`, `dev`.
- [x] Add CI running those on every push.
- [x] Check in the real-CLI smoke tests (the temporary `cmd/flowtest`, `cmd/attachtest` programs written during development) behind a build tag (e.g. `//go:build e2e`), so the Claude/Copilot checks are repeatable. (2026-12-11: `e2e/`, `make e2e`: the hub on a temp project with a fake `claude` CLI (`e2e/fakeclaude`) printing canned stream-json; open a project, a Spec step to its gate and approval, a Bugfix step after a passing build check, a flow, Ask AI, history and results. ~4 s. No real CLI is run.)

---

## Status on 2026-12-11
Everything in "This week" and P6 has landed, and half of P2 and most of P4.
The open items, in the suggested order: P2 (cut the mock down to
fixtures), P3 (split `Hub`: now 137 files in `core`), the rest of P4,
then the ongoing list: long functions, naming, the CSS split, `internal/agent`
coverage, and e2e smoke tests behind a build tag. Ignored errors,
results retention, the method-list check and shared content-detection
cases were done on 2026-12-11.

## Suggested order

1. **This week**
   - [x] P1: `git init`, `.gitignore` (stray binary still to delete locally)
   - [x] P5: Prettier + ESLint, one formatting pass
   - [x] Makefile + CI
   - [x] P7: approval for flow commands from imported flows
2. **Next**
   - [x] P2: browser preview against the real Go backend; cut the mock down to fixtures
   - [x] P6: batch re-renders, save prefs only on change, evict old events
3. **Then**
   - [x] P4: extract `internal/flowrun` behind interfaces
   - [ ] P3: split `Hub` into services, one area at a time (partly: `SecretsService` and `AdminService` on 2026-12-11, `Libraries`, `Flows` and `Results` on 2026-12-13; the five areas this review named are done, and the rest of `Hub` (runs, extensions, flow runs, chats) is still one type, and they share `h.mu` with the workspace and profile)
4. **Ongoing**
   - [ ] Split large React views and the CSS by feature
   - [x] Unify naming (glossary, module `flowwright`)
   - [x] Retention for run results
   - [x] Fix ignored errors and hoist regexes
