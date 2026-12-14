# Backlog: whole-project review (2026-12-14)

Findings from a read-only review of the whole project on 2026-12-14, in five areas: UI experience, performance, maintainability, new capabilities and new tools. Nothing here is built yet. Each item has an id (U… UI, P… performance, M… maintainability, C… capabilities, N… new tools) so it can be referred to and marked **Done** here, with its commit.

## How to read and work this backlog

- **Where the findings come from:** reading the code and `frontend/dist`. The app was not run and nothing was measured, so time savings are estimates. Check an item against the code before starting it: line numbers move, and items have landed before without being ticked.
- **What is left out:** anything the earlier reviews already list as done. Items still open from them carry the earlier id in brackets (X-…, FL-…, FR-… from `docs/ui-review/2026-11-15-ui-ux-design.md`; H…, L… from `docs/code-review/2026-11-15-code-optimization.md`; D…, T… from `docs/backlog/2026-11-18-history-database-and-triggers.md`). The maintainability backlog in `docs/code-review/2026-11-10-maintainability.md` stays the checklist for its own items; section M here adds what it misses.
- **Priority:** as in the other backlogs. **High:** fixes a gap people hit, or pays back on every start or run. **Medium:** clear value, no hurry. **Low:** when touching the area.
- **Effort:** S (hours), M (a day or two), L (a week or more, or needs a design first).
- **Order:** work the areas in the order of "Suggested order" at the end. Inside an area, High before Medium, S before M. One reviewable batch per branch and pull request.
- **Checks before a batch is done:** `make check` (what CI runs). For UI changes also look at them in the browser preview (`make dev`, mock backend), at the 900 px minimum window width and in one light and one dark theme.

## Do not redo (already good)

- **Navigation and keys:** grouped resizable sidebar, Back/Forward, section tabs with badges, Home checklist, command palette (⌘K), ⌘1–9, `?` shortcut sheet, central `shortcuts.js`.
- **Flow canvas:** undo/redo (60 steps), zoom/fit, keyboard move and connect, 700 ms autosave with status, on-disk conflict handling.
- **Feedback and accessibility:** persistent error toasts with `role="alert"`, bell with recent messages, `ErrorBoundary` per view, modal focus trap (`a11y.js`), `prefers-reduced-motion` rules, in-app `confirmDialog`.
- **Performance:** history in SQLite with WAL and FTS5; redactor with a cheap pre-check; incremental knowledge indexing; lazy Mermaid, elk and katex; `usePoll` pauses when hidden; bus publish never blocks; UI event memory bounded at 30 runs.
- **Structure:** no package cycles; leaf packages (`flow`, `bus`, `loop`, `session`, `safeenv`, `sqlitex`, `bigout`) import nothing internal; `flowrun` behind interfaces; about one test file per source file; `e2e/` with `fakeclaude`; the generators and lint scripts (`gen-builtins`, `gen-guide --check`, `import-cycles.mjs`, `dynamic-imports.mjs`); the layered `styles/` folders; one Go dependency.

## U: UI experience

Paths are under `frontend/src/` unless they start with `internal/` or are a root file.

| Id | Priority | Effort | Problem | Evidence | Change |
|---|---|---|---|---|---|
| U1 | High | S | **"Library" names two places:** the sidebar section (Tools, Knowledge, Skills, Personas, Files) and the Flow designer's tab. The wizard adds "Corporate libraries". Help text like "Library › Knowledge" is ambiguous. | `App.jsx` `VIEWS` (`flows`, `tab: "Library"`) and `SECTIONS.library`; `views/Inputs.jsx:235` | Rename the flows tab ("Designer" or "My flows"). Update the `SectionTabs` comment, help texts, the mock and the flow guide where they name it. **Done** (branch `ui/quick-wins`): the flows tab is now **Designer** ("Flows › Designer" outside the tabs). Updated the `SectionTabs` and `FlowIntro` comments, `Pager.jsx`, and the built-in guide (`overview.md`, `flows.md`). The mock and `flowGuide.js` had no "Library" for the tab; "Library › Knowledge" now means only the sidebar section. "Corporate libraries" in Setup is another concept (skill libraries) and was left. |
| U2 | High | S | **A screen has two names:** the palette, tooltips and Back/Forward use `label`, the tabs use `tab`. "Development wizard" / "Setup", "Choose input" / "Input", "Run spec workflow" / "Run", "What's on your mind" / "Start", "Run flows" / "Runs". | `App.jsx` `VIEWS` | One name per screen. Where the short tab name needs its section to make sense, show "Section › Tab" in the palette and history instead of a second name. **Done** (branch `ui/quick-wins`): `VIEWS` keeps one `label` per screen (the old short tab name); `placeLabel()` in `App.jsx` gives "Section › Name" for the palette, Back/Forward, the `?` sheet and the error boundary. Screen headings follow (Setup, Input), and the visible texts that sent people to "Run flows", "Flow designer", "Choose input", "Development wizard" or "Run spec workflow" now say "Flows › Runs", "Flows › Designer", "Spec workflow › Input / Setup / Run", in the UI, the mock and Go error messages. Kept: the Start screen's greeting "What's on your mind?", the metrics source label "Flow designer" (a kind of AI use, also in `ailedger.go`), and the Spec Kit block marker in `speckit.go` (it finds blocks in existing files). |
| U3 | High | S | **Spec tabs are numbered 1–6 as if all were steps.** Requirements, Change report and Code map are not steps. | `App.jsx` `SectionTabs` (`section-tab-num`) | Number only Setup, Input and Run. Separate the other three visually (a divider or a lighter group). **Done** (branch `ui/quick-wins`): only Setup, Input and Run carry numbers (`SECTIONS.spec.steps = 3`); Requirements, Change report and Code map follow a divider in a lighter weight (`styles/shell/section-tabs.css`). |
| U4 | High | S | **Legacy and internal names on screen:** "keychain service SpecWright"; `.codegen/…` paths in help beside `~/.flowwright`; an activity filter "Extensions" where the rest of the app says Tools. | `components/SecretsSettings.jsx:272`, `views/Packages.jsx:104`, `views/RunHousekeeping.jsx:380`, `components/FolderStorage.jsx:14`, `components/RunPanel.jsx:54` | Fix the strings. Explain `.codegen` once (Settings › This folder) and refer to "FlowWright's files for this project" elsewhere. Do not rename the keychain service itself without a migration: only its label. **Done** (branch `ui/quick-wins`): the keychain text says the entry is listed under SpecWright, the app's earlier name (service unchanged); the Runs filter "Extensions" is "Project tools"; toasts and help that only reported a `.codegen/…` path (packages, personas, secrets, housekeeping, profile, rules counts) now say "FlowWright's files for this project", and Settings › This folder explains the `.codegen` link once. Paths kept where they name a file to open or edit (rules.md, preferences.md, SKILL.md, scripts, a tool's command, a flow's file in the delete and rename dialogs). |
| U5 | High | S | **Chats and Ask AI are three fixed columns with no narrow-window rule.** At the 900 px minimum window the conversation gets about 320 px. | `styles/runs/chats.css:181`, `styles/runs/context-panel.css:2,143`, `main.go:100` | Collapse the context panel automatically below about 1100 px, with its toggle still available. **Done** (branch `ui/quick-wins`): below 1100 px the Context panel of Chats and Ask AI folds away whatever was chosen; its toggle opens it over the conversation's right side until the window is resized past the line (`ContextPanel.jsx` `contextShown`, `styles/runs/context-panel.css`). The wide-window choice is not changed. Runs' Progress panel already had its own narrow rules and was left. The panel's own × and the Chats "open the panel" link use the same narrow-aware setter (`showContext`). In the same narrow window the Spec workflow's tabs stay on one line: the section title hides (the sidebar names it), gaps tighten, and the tabs scroll sideways as a fallback. |
| U6 | High | S | **Stopping a flow run has no confirmation** (FR-6). | `views/flowrun/RunView.jsx:773` | `confirmDialog` when the run has been going for more than a few seconds or has AI steps done. **Done** (branch `ui/quick-wins`): Stop asks first (`confirmDialog`, danger) when the run has gone over 5 s or has AI steps done, naming how many (`views/flowrun/RunView.jsx` `stopRun`). The "Stop the flow" buttons on a review pause are a deliberate choice there and stay without a second question. |
| U7 | High | M | **No OS notification for the commonest waits.** Only open questions and the slice loop notify. | `internal/core/questions.go:64`, `openquestions.go:183`, `sliceloop.go:124,224` | Notify on flow review pauses, approval gates, permission prompts, and long runs that finish or fail while the window is not focused. One setting per kind under Settings. **Done** (branch `ui/notifications`): one listener in the Hub (`internal/core/attention.go`) turns bus events into OS notifications: `flow.review` (review pauses and path choices), `permission.request`, a Spec step whose status becomes `paused` (its approval gate), and `run.end` of runs longer than N minutes that finished or failed (stopped runs say nothing). The UI reports window focus (`SetWindowFocused`), and nothing is sent while the window is in front unless asked. Each wait is notified once. Settings › Runs › Notifications has one switch per kind, the minutes, and "also while in front" (`notifications.json` in the app data folder). Runner windows notify for their own run. The existing notifications for questions and the slice loop are unchanged; they also show in the app, and still notify while the window is focused. |
| U8 | Medium | M | **Toasts carry validation and cannot carry an action.** 413 `toast(` calls; `toast()` takes a string. About 15 are "do X first" messages (X-3). | `store.js:302`, `views/Playground.jsx:284` | Add an optional action to `toast` (Undo, Go to…). Move validation inline with `aria-invalid` and a message by the field. |
| U9 | Medium | M | **The palette finds only views, flows, chats and settings** (X-2). | `CommandPalette.jsx:16-144` | Add tools, knowledge bases, personas, skills, history runs and project files, loaded lazily when the palette opens. |
| U10 | Medium | M | **Help covers only flow steps.** The sidebar Help button and F1 open the flow step guide from every view. | `App.jsx:187-195, 490` | Make help contextual per section, or name it "Flow step help" and show it only in Flows. |
| U11 | Medium | M | **Key handling is fragmented.** 20 files add their own `window` keydown listeners, so their keys are missing from the `?` sheet and Esc layering is ad hoc. | `views/flows/Canvas.jsx:165-215`, `LinkPanel.jsx:88`, `views/RulesEditors.jsx:45`, `FilePreview.jsx:36` | Move them to `register()` in `shortcuts.js`, with a scope (view or dialog) so Esc closes the top layer only. |
| U12 | Medium | M | **Tabs differ for keyboard users.** Of 11 `role="tablist"` groups only Settings has roving tabindex and arrow keys; `SectionTabs` has neither, nor a `tabpanel` (X-11). | `views/Appearance.jsx:89-104`, `App.jsx` `SectionTabs` | One shared `Tabs` component; move the 11 groups to it. |
| U13 | Medium | M | **No shared Modal.** 11 components hand-roll `modal-backdrop dlg-backdrop`. `Menu` is used in 2 places against 197 `className="link"` text buttons (X-6). | `views/Playground.jsx:938,1737`, `views/flowrun/Rerun.jsx:310,423`, `components/ConnectTool.jsx:145,215` | One `Modal` (title, body, footer, sizes) on top of `a11y.js`; move the 11 to it. Group secondary row actions into `Menu`. |
| U14 | Medium | M | **The step inspector is one flat form** of about 700 lines, while flow settings use the collapsible `InspSection` (FL-4, half done). No minimap, no Space-drag pan on the canvas. | `views/flows/Inspector.jsx:778-1462` | Group the step form into `InspSection`s (What it does, Input, Output, Advanced), remembering what was open. Then Space-drag pan; minimap last. |
| U15 | Medium | S | **Newer views skip the shared empty and loading states.** Knowledge, Personas and Skills use muted paragraphs; 27 "Loading…" texts against 6 `Skeleton` uses. | `views/Knowledge.jsx:456,675`, `views/Personas.jsx:746`, `views/Skills.jsx:172` | Use `EmptyState` (with the first action as its button) and `Skeleton`. |
| U16 | Low | L | **Design-token debt.** One `--fs-*` token against 533 px font sizes, 14 distinct px radii, 12 breakpoints, 128 hex colours outside skins, no contrast check in the theme build (X-4, X-5, X-10). | `styles/`, `scripts/build-themes.mjs` | A type scale, radius and breakpoint tokens, applied folder by folder. A contrast check in `build-themes.mjs` that fails the build. |
| U17 | Low | S–M | **Long chat transcripts and History are not virtualised.** See P13. | | |

Not verified: whether error toasts offer a way to recover (only 6 "Retry / Try again" strings exist); contrast across themes.

## P: Performance

| Id | Priority | Effort | Problem | Evidence | Fix |
|---|---|---|---|---|---|
| P1 | High | S | **The login shell runs before the window exists:** `zsh -ilc`, synchronously, 4 s timeout, ahead of `wails.Run`. Slow shell start-up files delay every launch. | `app.go` `newAppWith` (`core.UseLoginShellPath()`), `internal/core/secrets.go:208-236` | Keep the last PATH on disk, use it at once, refresh it in a goroutine and apply it when it differs. |
| P2 | High | S | **`Info()` blocks first paint.** It runs `claude --version`, `copilot --version` and `java -version` one after another, uncached, and `boot()` awaits it before opening the workspace. | `internal/core/hub.go` `Info`, `internal/agent/agent.go:164`, `internal/core/extensions.go:461-470`, `frontend/src/App.jsx:228` | Probe in parallel; cache by binary path and mtime; return at once and send versions as a later event. |
| P3 | High | S | **The mock backend ships in the production bundle** (10k lines, about 22% of the start-up JavaScript). | `frontend/src/backend.js:3` (static import); marker `codegen.mock.admin.v1` in a 446 KB start-up chunk of `frontend/dist` | `await import("./mockBackend.js")` only outside the desktop shell, or drop it with an esbuild `define`. Keep `dynamic-imports.mjs` passing. |
| P4 | High | M | **Every backend event renders the whole app.** `useApp()` is used once, at the root; no `React.memo` anywhere; each Wails event is its own task, so the microtask batch in `update()` gives one full render per event. View chunks are stubs because views are also imported statically (H5, part open). | `frontend/src/App.jsx:266`, `frontend/src/store.js:265` | Batch hub events per `requestAnimationFrame`. Memoise the heavy views (Canvas, RunPanel, Metrics) or give them selector subscriptions. Load views with `React.lazy`. |
| P5 | High | M | **`flow.state` carries the whole run state every time.** Each of 15 call sites deep-copies the state through JSON, every step's output included; it is marshalled again for the JSONL file and for Wails, appended to disk and kept in `S.events`. Disk and memory grow with the square of the step count. | `internal/flowrun/run.go:65-72`, `internal/core/flowrun.go:351-369`, `frontend/src/store.js:573` | Emit per-step deltas. Until then: keep only the newest `flow.state` in the UI, and persist the final one plus checkpoints. Replay and re-run from a step must keep working. |
| P6 | High | M | **The watcher walks the whole project every second,** stats every file and keeps a line multiset of every text file up to 1 MiB in memory. No file cap on the project root; the first scan is synchronous in `openWorkspace`. | `internal/watch/watch.go:36,170-196`, `internal/core/hub.go:581-594` | Poll every 3–5 s when no run is active; skip subtrees whose directory mtime is unchanged; load line sets lazily (when a file first changes); honour `.gitignore`; first scan in the background. |
| P7 | Medium | S | **`Workspace()` walks the tree again** (up to 20,000 files) only for `FileCount`, and calls `SpecKitInfo()` twice. `MetricsIn` also calls `ListFiles`. | `internal/core/hub.go:667`, `internal/core/system.go:301` | Take the count from the watcher's snapshot; call `SpecKitInfo()` once. |
| P8 | Medium | S–M | **Metrics reads the whole ledger on every call** and filters dates in Go, although `usage_by_at` exists. The view calls both `MetricsIn` and `MetricsRowsPacked`, and recomputes `pivot` and `series` on every render. | `internal/store/db.go:244`, `internal/core/system.go:285`, `internal/core/metricsrows.go:57`, `frontend/src/views/Metrics.jsx:405-568` | `WHERE at BETWEEN`; cache the parsed ledger keyed by the highest `n`; `useMemo` in the view. D7 (daily rollups) would replace this. |
| P9 | Medium | M | **Each recorded event is redacted twice** (bus filter, then store), reopens the run's JSONL file and does one autocommit FTS insert under `s.mu`. The bus filter runs inside the bus lock. | `internal/store/store.go:319-339`, `internal/core/hub.go:187`, `internal/bus/bus.go:132-136` | Skip the second redaction for events that came off the bus; one file handle per running run; batch FTS inserts in a 100–250 ms transaction; redact before taking the bus lock. |
| P10 | Low | S | **`saveRun` reads the old run file, indents, writes atomically and upserts** on every save. | `internal/store/store.go:216-255` | Read the old run from the database or a cache; drop the indent. |
| P11 | Medium | S | **The knowledge index is built with default pragmas and one commit per document,** although it is built in a throwaway `.new` folder. | `internal/chat/index.go:85,193-202`, `internal/core/knowledge.go:336-372` | `synchronous(OFF)` and `journal_mode(OFF)` for the temporary build, or one transaction per N documents. |
| P12 | Medium | S | **Dragging on the canvas calls the global `update()` on every `mousemove`.** | `frontend/src/views/flows/Canvas.jsx:88-110` | Keep the drag position in Canvas-local state, throttled with `requestAnimationFrame`; write to the store on mouse-up. |
| P13 | Low | S–M | **Long lists are not virtualised.** RunPanel caps at 300 rows; History and chat transcripts do not. | no hits for windowing or `content-visibility` | `content-visibility: auto` first; windowing if that is not enough. |
| P14 | Low | S | **Opening a workspace loads every run** to find known folders. | `internal/core/libraryjoin.go:168` (`Store.Runs("", 0)`) | `SELECT DISTINCT workspace FROM runs`. |
| P15 | Low | M | **`app.css` is 309 KB with every skin; five font families are bundled** (380 KB). | `frontend/dist` | Load the CSS and fonts of the active skin only. |

Smaller: `focusLoop` wakes every 700 ms (`internal/core/windows.go:87`); a few `regexp.MustCompile` calls remain inside functions on cold paths (`internal/core/codemap.go:454`, `builtins.go:255`).

Not checked: the per-call cost of starting the agent CLIs and the MCP agentbridge; re-condensing in `kbcondense.go`; goroutine leaks.

Measure first where the estimate matters: time from launch to first paint before and after P1–P3; render count and CPU during a 50-step flow before and after P4–P5; idle CPU on a large repository before and after P6.

## M: Maintainability

The checklist in `docs/code-review/2026-11-10-maintainability.md` is still open where it says so; its numbers are out of date (Hub now has 824 methods and 376 `h.mu` sites in 52 files). The items below are what that checklist does not have.

| Id | Priority | Effort | Problem | Evidence | Change |
|---|---|---|---|---|---|
| M1 | High | S | **An untracked 1.0 GB clone of the Wails repository sits at the root** (`wails/`). `go.mod` has no `replace`; the build uses v2.17.1 from the module cache. It slows every search and tool. | `du -sh wails`, `go.mod` | **Ask the owner before deleting.** Move it outside the repository or delete it; either way add `/wails/` to `.gitignore`. |
| M2 | High | S | **Ignore rules:** the unanchored `codegen` line in `.gitignore` covers the 51 MB root binary but would also silently ignore any future path named `codegen`. | `.gitignore` | Anchor it (`/codegen`), add `/FlowWright`. |
| M3 | High | M | **The API contract is kept by hand in three places:** 364 bound `App` methods (200 are one-line delegations), the same names in `METHODS` in `frontend/src/backend.js`, and about 357 implementations in `mockBackend.js`. Only Go against `METHODS` is tested (`app_methods_test.go`); about 8 methods look absent from the mock (e.g. `ArchiveChatSession`, `ExportChatSession`, `RequestHomeMove`; whether a fallback covers them was not checked). Wails' generated `App.d.ts` is ignored and unused. | `app.go`, `frontend/src/backend.js`, `frontend/src/mockBackend.js` | A `go generate` step that reflects over `App` and writes `methods.generated.js` and `types.d.ts` (like `gen-builtins`, with a `--check` in lint). A Vitest test that the mock's keys equal `METHODS`. |
| M4 | High | S | **No architecture document, no project `CLAUDE.md`, and the README is a 46 KB manual.** Its package list names 9 of 27 packages and says 16 built-in tools where the registry has about 40. | `README.md`, `internal/builtin/registry.go` | `docs/architecture.md` (packages, layering, how a call travels from UI to Hub, how events travel back), a short `CLAUDE.md` (commands, conventions, where backlogs live), and the feature manual moved to `docs/guide/`. Generate the built-in tool list from the registry. |
| M5 | Medium | M | **`app.go` is 69 KB in `package main`,** referencing 135 `core` identifiers, untested. | `app.go` | Split by area (`app_flows.go`, `app_chats.go`, …) and move to `internal/app`; then a table-driven smoke test over the dev server's reflection dispatcher covers the "app.go untested" item. |
| M6 | Medium | S | **Duplicated private helpers:** `firstNonEmpty` ×6, `clip` ×5, `firstLine` ×5, `contains` ×5, `copyTree` ×4, `copyFile` ×4, `writeJSON` ×3, `writeAtomic` ×2, `slugify` ×2. | grep across `internal/` | Small `internal/textutil` and `internal/fsutil` packages, each with tests. |
| M7 | Medium | S–M | **Paths are spelled out everywhere:** `.codegen` literals in 64 non-test Go files; `UserHomeDir` and similar at 45 sites outside `apphome`. | grep | Path helpers in `apphome` (`ProjectDir(root)` and friends). This is the precondition for renaming `.codegen`. |
| M8 | Medium | L | **`internal/core` is one package of 156 source files and 64,891 lines** importing 23 of the 26 other internal packages. Clusters by prefix: flow* 52 files, knowledge* and kb* 18, chat* 17, librar* and skill* 15, slice* 14, tool*, triggers, tracks. Only 17 files (2.3k lines) never mention `Hub`. All 372 core tests are in-package, so a move takes tests and helpers along. | `internal/core` | In order: (a) the pure files (`kbfiles`, `flowinputs`, `flowsql`, `formatslice`, `chatusage`, `wincred*`); (b) the five existing services (secrets, admin, libraries, flows, results), which already use narrow interfaces; (c) a runs service, which needs its own design and gates chats, flow runs and slices. `flowrun` is the model. |
| M9 | Medium | S | **Stop extending the `*_hub.go` façade pattern.** Each service method then exists three times: service, Hub façade, App one-liner. | the 3 `*_hub.go` files (182 lines) | Have `App` hold the services directly (`a.flows.Save`). Do it with M5. |
| M10 | Medium | M | **`frontend/src` has no layout rule:** 95 files in the root (34 components mixed with pure helpers), `components/` 31, `views/` 53 flat with 4 feature folders. `flowGuide.js` is 2,419 lines of data; `mockBackend.js` is 10,451 lines. | `frontend/src` | `api/` (backend, generated methods, mock split by area), `state/` (store and one slice file per feature), `features/<name>/`, `ui/` (shared components), `lib/` (pure helpers with their tests), `styles/` as now. Split `flowGuide.js` per step. Move in several pull requests, one feature at a time. |
| M11 | Medium | M | **No types and no render tests in the frontend:** 0 JSDoc annotations, no `jsconfig`, 417 `backend.X` call sites, 785 `update(` sites; 34 Vitest files, all pure logic, so the five largest views have none. | `frontend/src` | `checkJs` on `api/`, `state/` and `lib/` only, using the generated `types.d.ts` (M3). A few mock-driven render smoke tests for the largest views. No full TypeScript migration. |
| M12 | Medium | S | **CI and tooling gaps:** `make e2e` (about 4 s) is not run; no staticcheck or golangci-lint; no Windows or macOS job despite `wincred_windows.go` and `detach_windows.go`; logging is ad hoc (21 writes to stderr, 5 `log.Printf`, no `slog`); 301 `_ =` discards against 47 `%w`. | `.github/`, grep | Add `make e2e`, a lint job and a Windows build-and-test job to CI. Adopt `slog` in new code; an errcheck lint with the present discards allow-listed. |
| M13 | Low | L | **Three names for one product:** `codegen` in 432 tracked files, `FlowWright` in 205, `specwright` in 66. | grep | After M7. Module and binary name first, then `.codegen` with a migration. Already on the maintainability checklist; listed here for its ordering. |

Target layout, for reference:

```
cmd/flowwright/        main.go, menu.go, runner.go
cmd/headless/
internal/app/          App bindings by area, devserver, nonnil
internal/core/         Hub: the workspace and wiring only
internal/runs/         runner, queue, permissions, run events
internal/flowsvc/      flows, wizard, designer, flow runs, triggers
internal/chatsvc/      chats, chat memory
internal/knowledge/    knowledge bases, condense, code map, lessons
internal/slices/       slices, tracks, spec index
internal/toolsvc/      extensions, tools, libraries, skills
internal/textutil, internal/fsutil
frontend/src/api, state, features/<name>, ui, lib, styles
docs/architecture.md, docs/guide/, docs/design/, docs/code-review/, docs/backlog/
```

Leave alone: the small single-purpose packages (`loop`, `session`, `safeenv`, `sqlitex`, `crashlog`); the dev server; the dated docs. One smell to look at when near it: `builtin` imports `chat` and `flow`.

## C: New capabilities

Who the product seems to be for: developers and analysts in locked-down companies who already have Claude Code or Copilot CLI licences, plus an IT admin who governs them. Its strengths are AI through the user's own signed-in CLIs (no API keys, no cloud), deterministic-first flows, learning from reviews, governance, and the Spec workflow's traceability.

| Id | Priority | Effort | Capability | Value | Builds on |
|---|---|---|---|---|---|
| C1 | High | M | **Run flows headless and in CI:** `headless -flow <id> -input k=v`, exit codes, JSON output. | Flows are the core product, but `cmd/headless` only runs Spec workflows and `-prompt`. Unlocks CI, servers and cron, and is the base for C2 and C5. | `internal/flowrun` (its Host interface is UI-free), `internal/core/flowrun.go`, secrets from environment variables |
| C2 | High | M | **A background runner for schedules and triggers:** a tray or login item, or `headless -serve`. | Triggers fire only while the app is open (near T5, T10). | `internal/core/triggers.go`, `trigger_queue.go`, the catch-up logic, C1 |
| C3 | High | M | **Parallel loop items and parallel branches.** | Loops run serially; AI-per-item loops are the slowest path. Spec tasks already run 4 at once. | `internal/flowrun/walk.go`, `internal/flow/loop.go`, per-run bridge tokens |
| C4 | High | S–M | **Step-level retry, backoff and error paths.** | Only loop "keep going" exists; retries exist for triggered runs only (D3). One flaky HTTP call fails the run. | `internal/flowrun/walk.go`, Decision paths, tool reliability figures (D2) to suggest retries |
| C5 | High | M | **Saved flow tests and AI-step evaluations:** fixtures and expectations stored with the flow; run on save, on a model change, and in CI. | `DryTest` exists but only the AI designer uses it and it is not kept. Regression safety when prompts, models or tools change. | `internal/flow/dryrun.go`, `TryVersionOnRun`, C1 |
| C6 | Medium | M | **Import existing MCP servers as tools.** | Tool kinds are script, npm and Copilot only; the wider ecosystem needs a wrapper each. | `internal/extension` (approval by hash, the `copilottools.go` pattern), `mcp.go` |
| C7 | Medium | M | **A flow as a step (sub-flow), and a flow published as an MCP tool.** | Reuse today is only "after another flow" or the agent's `run_flow`. Publishing lets Claude Code and Copilot outside the app call approved flows. | `internal/core/runflow_agent.go`, `internal/extension/mcp.go`, Flow settings › Interface |
| C8 | Medium | S–M | **Cost budgets and alerts for flow runs** (D7, raise its priority). | Budgets exist for workflow steps, chats and spec items, not for flow runs. Unattended AI loops are the cost risk. | `internal/workflow` budgets, `internal/core/ailedger.go`, `notify` |
| C9 | Medium | M | **"New item" and "watched value" triggers** (T3 with D4, T4; T2 git events next). | Covers Jira, pull requests and CI with no inbound networking. | `internal/flow/trigger.go`, connectors, the trigger queue, N11 |
| C10 | Medium | S–M | **An exportable record of approvals and admin actions** (D6). | The Spec side has `record.jsonl`; flows have no single trail. | `internal/store/db.go`, `approvals.go`, `internal/harness/record.go` |
| C11 | Medium | M | **A human task step:** a form or approval in a flow, assignable, with a timeout and a default (near T7). | Review gates and `ask_user` exist, but a flow cannot wait for structured input from a named person. | the Review host method in `flowrun`, `internal/builtin/ask.go`, `internal/harness/people.go` |
| C12 | Medium | M | **A batched AI step:** N loop items in one prompt, with a structured answer per item. | Every AI step starts a CLI process; a 200-row classify loop is 200 starts. A step option, not a tool. | the AI step in `internal/flowrun`, output shapes in `internal/flow/shapes.go` |
| C13 | Low | L | **A direct-API or local-model driver** (an Anthropic-compatible endpoint, Ollama) for cheap classify and extract steps. | Per-step model choice exists, but every AI step is a CLI start. Changes the "no API keys" stance: decide first. | `agent.Driver` and its registry in `internal/agent/agent.go` |
| C14 | Low | L | **Hybrid knowledge retrieval and scheduled refresh.** | Search is FTS5/BM25 only; no embeddings. Needs an embedding source (C13). | `internal/chat/index.go`, `internal/core/knowledge.go`, `kbcondense.go` |
| C15 | Low | S–M | **Auto-update and Linux packaging.** | No updater; build scripts for macOS and Windows only, though Linux secrets are supported and CI runs on Ubuntu. | `scripts/`, `build/` |

Considered and left out: inbound webhooks (T9; reachability and security cost on a desktop app, polling covers most of it); a public marketplace, team sync and a Postgres backend (D15; the signed managed catalog and shared library serve the company case); OS-level sandboxing of tools (high cost across platforms against an approval model that works; finish the security review's "not reviewed yet" list instead); interface translations and telemetry (no sign of demand; telemetry clashes with local-only).

## N: New tools

There are 41 built-in tools today (`internal/builtin/registry.go`). Tool names and descriptions were read, not every argument, so check that a tool does not partly exist before building it (`edit_file` may already take several edits; `read_file` may already take a line range). After changing the registry, run `go run ./scripts/gen-builtins`.

### For the Spec workflow (the coding agent)

| Id | Priority | Effort | Tool | What it does | Why |
|---|---|---|---|---|---|
| N1 | High | M | `read_outline` / `read_symbol` | A file's outline (functions, classes, line ranges), or one named function. | The largest token saving: no more reading a 1,500-line file to change one function. Reuse the heuristics behind `find_usages` and `code_map`. |
| N2 | High | S–M | `apply_edits` | Several edits across several files in one call, all or nothing. | Fewer round trips per change. |
| N3 | High | M | `affected_tests` | Runs only the tests touched by the current changes. | Faster feedback than a full `test_runner` pass each round; the full run stays at the gate. Builds on `workspace_changes` and `code_map`. |
| N4 | Medium | S–M | `lint_format` | Runs the project's own linter and formatter; issues with file and line. | `get_problems` covers compile errors only. |
| N5 | Medium | M | `coverage` | Coverage of changed lines, per requirement. | Traceability: a requirement with code but no covered test shows in `spec_report`. |
| N6 | Medium | S–M | `dependency_audit` | Outdated and vulnerable packages (`npm audit`, `govulncheck`, …) through Packages & proxy. | Governance; useful in the Modernize and Migrate tracks. |
| N7 | Medium | S | `secret_scan` | Scans the change for keys and tokens before a gate. | Reuses the patterns in `internal/store/redact.go`. |
| N8 | Medium | M | `git_commit` (with approval) | Commit, branch, open a pull request, each behind an approval. | `git` is read-only, so every run ends in manual work. |
| N9 | Low | M | `page_screenshot` | A picture of a local dev-server page. | Lets the implement step check UI work; `browse_page` returns text only. |
| N10 | Low | S | `openapi_inspect` | Endpoints and schemas of an OpenAPI file, compactly. | No need to load a large spec to find one endpoint. |

### For flows

| Id | Priority | Effort | Tool | What it does | Why |
|---|---|---|---|---|---|
| N11 | High | S–M | `state_store` | A small key-value store kept between runs of a flow ("last seen id", "already handled"). | Scheduled flows handle only what is new. The base for C9 (D4 is its table). |
| N12 | High | S | `html_extract` | Fields from a fetched page by CSS selector. | Replaces an AI step with a fixed one: faster, free, repeatable. |
| N13 | High | S–M | `template_render` | Fills a Markdown, HTML or Word template with data. | Reports with a fixed layout need no AI step. |
| N14 | High | M | `read_document` | Text and tables from PDF, Word, Excel and PowerPoint files. | Analysts' inputs are mostly these. Writers exist (`pdf.go`, `docx.go`); no readers were seen. |
| N15 | Medium | M | `spreadsheet` | Read and write `.xlsx` (sheets, ranges). | `export_doc` writes HTML, Word and PDF, not Excel. |
| N16 | Medium | S–M | `http_batch` | Many requests in parallel, with a rate limit and retries. | A loop over `http_request` is serial; parallelism before C3 lands. |
| N17 | Medium | S | `data_diff` | Rows added, removed and changed between two datasets, by key. | "What changed since yesterday"; `file_compare` is for files. |
| N18 | Medium | S | `validate_data` | Checks JSON against a schema; returns the failures. | A gate after AI steps, so a bad answer fails early. |
| N19 | Low | S | `wait_until` | Polls an address or query until a condition holds, with a timeout. | Flows that start a job and need its result. |
| N20 | Low | S | `date_calc` | Date arithmetic, working days, time zones. | AI steps get this wrong. |
| N21 | Low | M | `redact_pii` | Masks names, e-mail addresses and ids before data reaches an AI step. | Governance. |

## Suggested order

1. **UI quick wins:** U1–U6, one batch. Then U7, then U8–U15 one or two per batch.
2. **Start-up and run speed:** P1, P2, P3, P12, P8, P7, P14 (all small). Then P4, P5, P6, each on its own with a measurement before and after.
3. **Housekeeping and contract:** M1 (ask first), M2, M4, M3. Then M6, M7, M12.
4. **Capabilities and tools that open the most:** C1, then N1 and N11, C4, C12, C3, C2, C5.
5. **Structure:** M5 with M9, M10 with M11, then M8 step by step.

The rest when their area is touched.
