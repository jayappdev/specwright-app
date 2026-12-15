# Workflow Studio

Workflow Studio (formerly FlowWright, and SpecWright before that) is a desktop app for building and running AI flows: you design flows step by step (tools, AI steps, decisions, loops, reports), run them by hand, on a schedule or on a trigger, chat with their data in Chatflows, and ask the AI about the project, with your approval where it matters. It also turns a written spec into working code: its "Spec workflow" is built on GitHub Spec Kit (`/speckit.constitution` → `/speckit.specify` → `/speckit.clarify` → `/speckit.plan` → `/speckit.tasks` → `/speckit.implement`) through the Claude Code CLI or the GitHub Copilot CLI, with a human approval gate after every step.

## Build and run

```bash
npm --prefix frontend install
npm --prefix frontend run build
wails build
```

On macOS build with `scripts/build-mac.sh`, on Windows with `scripts\build-windows.ps1` (see [Building](docs/guide/building.md)). `wails dev` runs the app for development; `make dev` runs the UI in a browser with a mock backend on http://localhost:5173. `make check` runs what CI runs.

## Documentation

- [The guide](docs/guide/README.md): what Workflow Studio does and how to use it.
- [Architecture](docs/architecture.md): the packages, and how a call and an event travel between the UI and the Hub.
- [Glossary](docs/glossary.md), [the backlog](docs/backlog/), and dated [code](docs/code-review/), [security](docs/security/) and [UI](docs/ui-review/) reviews.
