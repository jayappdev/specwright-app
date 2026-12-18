# Architecture

Flow Studio is one Go program with a React UI inside a Wails window. Everything the UI can do goes through one object, `core.Hub`; everything that happens comes back as events on one bus.

## The parts

```
frontend/src (React)          the UI: views, the store (store.js), api/backend.js
   │  window.go.main.App.X()      ▲  "hub:event" (Wails events)
   ▼                              │
app*.go (package main)        App: one bound method per UI call, most one line
   │                              ▲
   ▼                              │
internal/core  ── Hub ──────► internal/bus ──► subscribers: app.go, the store's
   │  wires every package below          recorder, the attention loop, headless
   ▼
agent · workflow · session · flow · flowrun · extension · builtin · store · watch · …
```

- **`main.go`** starts the window, or one of the helper modes the same binary has: `tool` (the agents' tool command where MCP is not available), `agentbridge` (the MCP server), `aishim`, `copilot-hook`, `browser-read`, `runner` (a window for one flow), `devserver`.
- **`app.go`** is the Wails binding: the `App` type, its start and its shutdown. Its methods, about 380 and most a one-line call to the Hub, are in `app_<area>.go` by area (`app_flows.go`, `app_chats.go`, `app_workflow.go`, …); put a new one in the file for its area. `App` stays in `package main` because Wails names the binding after its package (`window.go.main.App`), and moving it would change every call the page makes. `devserver_smoke_test.go` calls the read-only methods through the dev server's dispatcher on a new project. `nonnil.go` turns nil slices into empty ones for the UI. `devserver.go` serves the same methods over HTTP for the browser preview (`make devserver`).
- **`cmd/headless`** runs Spec workflows with no window (CI, SSH) and replays runs.
- **`internal/core`** is the Hub: the open workspace and the wiring. It is large (about 160 files); see the M8 backlog item for the plan to split it.
- **Services and the Hub.** Some areas are services the Hub holds (`flowsService`, `resultsService`, `librariesService`, `adminService`), with a Hub method in a `*_hub.go` file for each service method. Do not add to that pattern: a service method then exists three times (service, Hub, App). For a new area, write its service in a package of its own under `internal/` with narrow interfaces for what it needs from the Hub (`internal/flowrun` is the model), and let the Hub hand `App` the service, so `App` calls it directly. The three `*_hub.go` files go when their services move out of `core` (M8 step b).

## How a call travels

1. A view calls `backend.Save…(…)` (`frontend/src/api/backend.js`). In the desktop app that is `window.go.main.App.Save…`; in the browser preview it is the dev server over HTTP, or `mockBackend.js` when there is none. The names are listed in `METHODS` in `backend.js`; `app_methods_test.go` checks them against `App`.
2. Wails calls the bound method on `App` (`app_<area>.go`), which calls the Hub.
3. The Hub does the work, usually through one of the packages below, and returns. Errors come back to the view as a rejected promise.

## How events travel back

1. Anything that happens (a run's step, a file change, a permission request, a flow's state) is a `bus.Event`, published on `Hub.Bus` (`internal/bus`). The bus's filter redacts secrets before anyone sees the event.
2. Run events are also appended to the run's history (`internal/store`: one JSONL file per run, plus the SQLite history database for lists and search).
3. `App.startup` subscribes to the bus and sends every event to the window as `hub:event`.
4. In the UI, `queueHubEvent` (`frontend/src/store.js`) collects them and, once a frame, hands each to `onHubEvent`, which updates the store `S`; then the app renders once.

## Packages

| Package | What it does |
|---|---|
| `agent` | Drives the agent CLIs (Claude Code, Copilot CLI, a mock) as child processes and turns what they print into events. Never stores their credentials. |
| `aishim` | Counts the AI a tool uses on its own (a tool that calls `claude -p` itself). |
| `apphome` | Where Flow Studio keeps its own files (`~/.flowwright`), and moving them from where earlier versions kept them. |
| `bigout` | Tool results too large to hand to an agent whole: saved to a file, with a summary. |
| `browser` | Reads pages of sites the person is signed in to, read-only, on allowed domains (`browse_page`). |
| `builtin` | The built-in agent tools (`registry.go`): files, search, edit, commands, web, charts. The list is in `docs/guide/builtin-tools.md`. |
| `bus` | The in-process event bus. |
| `chat` | Chatflow sessions, and the per-session search index of their data. |
| `chatusage` | What a chat answer takes (prompts, model calls, premium requests, tokens, cost), measured from the agent's events. |
| `core` | The Hub: wires everything, the open workspace, and most features' logic. |
| `crashlog` | Keeps why the app last closed unexpectedly. |
| `extension` | Tools (`extensions.json`), their approval, the loopback bridge the agents call, the MCP server and the `tool` command. |
| `features` | Which optional features this build has (dashboards, knowledge base creation, chats, Ask AI, automate, the AI Flow Designer), fixed at build time by `-ldflags` from `scripts/edition`; an owner build with every feature needs the owner's signature. `app_features.go` gates the App calls (`featureOf`), `core` the agent tools and schedules, `store.featureOn` the UI. |
| `flow` | The flow model: inputs, steps, edges, loops, decisions, output shapes, validation, dry runs. |
| `flowinputs` | Checks and builds a flow's inputs from what the runner sent, attached files included. |
| `flowrun` | Runs a flow: its state and the walk over its steps. UI-free (a `Host` interface). |
| `flowsql` | The Query with SQL step: one read-only query over the steps before it, in a database of its own. |
| `harness` | The Spec workflow's rules: who does and who approves each step, document versions, the approval record. |
| `htmlsel` | CSS selectors over parsed HTML, for `html_extract`. |
| `kbfiles` | Reads files as text for knowledge bases and `read_document`: any text file, UTF-16, PDF, Word (tables kept), Excel and PowerPoint; and the reason for each file it leaves out. |
| `library` | The one shared library of flows, knowledge bases, tools, skills and scripts in `~/.flowwright/library`. |
| `loop` | Notices an agent repeating itself. |
| `memory` | What Chatflows remember between sessions (`.codegen/memory.db`). |
| `pdffonts` | The widths of the standard PDF fonts, shared by the PDF writer and the PDF reader. |
| `safeenv` | Keeps secrets out of the environment of commands the app starts. |
| `schemacheck` | Checks JSON against a JSON Schema and lists every failure in plain words, for `validate_data`. |
| `secretscan` | Key- and token-shaped strings: the patterns the run store redacts and the wider set `secret_scan` reports. |
| `session` | The state machine of one run of one step. |
| `speckit` | Downloads GitHub Spec Kit and sets a project up with it. |
| `sqlitex` | Safe SQLite file names. |
| `storage` | Where a folder's `.codegen` files live (in `~/.flowwright/projects`, linked from the folder). |
| `store` | Run history (JSONL and SQLite), the usage ledger, search, replay. Everything written is redacted. |
| `texttpl` | The template language `template_render` fills: flow-style `{{…}}` tags with `#each`, `#if`, `#unless` and `else`. |
| `textutil` | String helpers shared by every package (`Clip`, `ClipLine`, `FirstLine`, `ContentExt`, …). Look here before writing another. |
| `trace` | Indexes a Spec Kit feature's documents by section and keeps its items (requirements, design, tasks) with their checks. |
| `watch` | Polls the workspace for file changes and attributes them to the running step. |
| `wincred` | Windows Credential Manager, for secrets kept in the system's store (the Keychain's counterpart). |
| `workflow` | Spec workflows: steps, approval gates, budgets, prompt composition, the step runner. |

## Where things are kept

- **Flow Studio's own data:** `~/.flowwright/data` (history, settings, the Spec Kit download). See `internal/apphome`.
- **A project's working files:** `<project>/.codegen`, a link to `~/.flowwright/projects/<…>` (`internal/storage`). The project keeps its code, specs, `record.jsonl` and the agents' instructions.
- **The shared library:** `~/.flowwright/library`, linked from each project's `.codegen`.

## Frontend

- `frontend/src/App.jsx` holds the screens (`VIEWS`, `SECTIONS`), the sidebar and the global dialogs.
- `store.js` is the one store: a mutable object `S`, `update()` to re-render, and the handlers of backend events.
  - A plain `update()` redraws the whole app. `update("canvas")` or `update("designer")` redraws only the components that follow that area with `useArea` (the Flow designer, its canvas), for changes made many times a second: a drag, typing in the inspector. An untagged update always redraws everything, so tagging is only ever an optimisation.
  - `useStore(select)` redraws a `memo` component only when the values it selects change (compared one level deep).
  - Repeating work runs on one timer, `lib/poller.js`: `usePoll` (lists that reload, and once more when the window comes back to the front), `useEvery` and `useClock` (a run's elapsed time) in `ui.jsx`. Do not add a `setInterval`.
  - Screens most visits never open (Metrics, Dashboards, History, Admin and a few more) load on first use: `later()` in `App.jsx`.
  - Long lists draw only the rows on screen with `useWindowed` (`ui/parts.jsx`, maths in `lib/windowing.js`), as the data tables in `ContentView.jsx` do.
- `views/` are the screens; `components/` and the root hold shared pieces. There is no router and no state library.
- `ui/parts.jsx` holds the shared parts (Badge, Spinner, Window, Drawer, Field, ListRow, StateView, Stepper, Toolbar, SearchBox, SidePanel, Kbd); `ui.jsx` re-exports them beside Modal, Tabs, Menu and the rest, so a screen imports every part from `ui.jsx`. A part takes words and data, never colours or sizes. `frontend/scripts/parts-check.mjs` (part of `npm run lint`) fails on a hand-made badge, spinner, tab row or dialog scrim.
- `api/` is the way to the backend: `backend.js`, the generated method list and types (`make api`), and `mockBackend.js` with its `mock/` data, which stands in for the Hub in the browser preview and is loaded only there.
- `lib/` holds plain helpers, each with its test next to it. A `lib/` file imports only other `lib/` files: no store, no backend, no components.
- The layout is moving, one area at a time (M10 in `docs/backlog/2026-12-14-whole-project-review.md`), towards `state/` (the store, a file per feature), `features/<name>/` (a screen and its parts) and `ui/` (shared components). Until then, new files go in `api/`, `lib/`, `views/` or `components/`, never the `src` root: `frontend/scripts/layout.mjs` (part of `npm run lint`) lists the files still in the root and fails on a new one.
- Built by esbuild (`frontend/build.mjs`) into `frontend/dist`, which `main.go` embeds.

## Tests

- Go: `go test ./...`; most of `internal/core`'s tests start a real Hub on a temporary folder (`newHub`).
- End to end: `make e2e` drives the app layer with a fake `claude` (`e2e/fakeclaude`).
- UI: Vitest (`npm --prefix frontend test`): mostly pure logic, plus `src/views/render.test.js`, which renders the largest screens on an empty store (server rendering, so effects do not run). `npm --prefix frontend run typecheck` checks `api/` and `lib/` against their JSDoc types and the generated `api.generated.d.ts`.
- `make check` runs what CI runs.
