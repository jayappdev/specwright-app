# Workflow Studio: notes for coding agents

A Go (Wails) desktop app with a React UI. Read `docs/architecture.md` first: how a UI call reaches `core.Hub` and how events come back.

## Commands

- `make check`: what CI runs (gofmt, vet, Go tests, UI lint, format, tests and build). Run it before calling work done.
- `go test ./internal/core -run Name`: one Go test. `make e2e`: the end-to-end tests (fake agent CLI).
- `make lint`: staticcheck (CI runs it and `make e2e` too; settings in `staticcheck.conf`).
- `npm --prefix frontend test`, `npm --prefix frontend run lint` (includes `npm run typecheck`: JSDoc types on `frontend/src/api` and `lib`, `frontend/jsconfig.json`, and the `src` layout check).
- `make dev`: the UI in a browser on http://localhost:5173 with the mock backend. `make devserver` then `make dev`: the real Go backend.
- After changing `internal/builtin/registry.go`: `go run ./scripts/gen-builtins` (the browser preview's copy and `docs/guide/builtin-tools.md`).

## Conventions

- A new UI call: a method on `App` in the `app_<area>.go` file for its area, `make api` (regenerates `METHODS` and the types in `frontend/src`), and an implementation in `frontend/src/api/mockBackend.js`. `app_methods_test.go` checks the first two. Do not add `*_hub.go` façade methods for a new service (see `docs/architecture.md`).
- Everything that happens is a `bus.Event`. Run events are also recorded by `internal/store`, which redacts them.
- Paths an agent or tool gives are confined to the workspace. Secrets never go to disk or into child processes' environments unasked (`internal/safeenv`).
- UI text: plain words, sentence case, no jargon; the person is "you".
- Comments say why, in full sentences. Tests sit next to the code.
- New Go code logs with `log/slog`, not `fmt.Fprintln(os.Stderr, …)` or `log.Printf`.
- Paths into a project's Workflow Studio folder go through `apphome.ProjectDir`, `ProjectRel` or `ProjectDirName`, never a `".codegen/…"` string (a test checks).
- Shared helpers: `internal/textutil` (strings) and `internal/fsutil` (copying, atomic writes). Check there before writing another private copy.
- Check UI changes in the browser preview at 900 px wide, in one light and one dark theme.

## Where things are

- `docs/backlog/`: the work lists, with a Done note on each finished row.
- `docs/guide/`: the user manual. `docs/code-review/`, `docs/security/`, `docs/ui-review/`: dated reviews.
- `docs/glossary.md`: the product's words.
