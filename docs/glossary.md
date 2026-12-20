# Glossary: the app's words and the code's

The app is **Flow Studio** (it was called FlowWright until 2026-12-14, and
SpecWright before that). The code and the files
it keeps on disk still use some older or different names. This page maps
each word the app shows to where it lives in the code, so either one leads
to the other. When you write new code, use the name in the *Code* column
that is already there. Don't rename something on disk: existing projects
and settings must keep working.

## Names kept on disk

| Name | Where | Why it stays |
|---|---|---|
| `.codegen/` | a project's working data, and the tool files under `~/.flowwright/projects` | existing projects keep their data |
| `codegen.prefs.v1` | the window's saved preferences (`frontend/src/store.js`) | the app keeps people's layout and settings |
| `<user config>/codegen` | where data lived before `~/.flowwright` (`internal/apphome`, `internal/store`) | moving out of it is an admin action |
| keychain service `SpecWright` | Flow Studio's own secrets (`flow.DefaultKeychainService`) | saved secrets are found under it |
| `/Library/Application Support/SpecWright/policy.json` (Windows: `%ProgramData%\SpecWright\policy.json`) | the admin policy (`internal/core/admin.go`) | IT deploys it there; used only when an administrator (root, Administrators, SYSTEM) owns the file and its folder |
| `~/.flowwright` (`FLOWWRIGHT_HOME`) | Flow Studio's home: data, projects' working files, the library (`internal/apphome`); in code `FlowWrightHome` | every install has its files there, and moving them is an admin action |
| `<user config>/FlowWright/projects` | where projects' working files lived before `~/.flowwright` (`apphome.LegacyProjects`) | an install from then is still found |
| `FLOWWRIGHT_WORK_DIR`, `FLOWWRIGHT_WORKSPACE`, `FLOWWRIGHT_HOME` | what a tool is told about where it runs | saved tools read them |
| `/flowwright.*` commands, the `flowwright-trace` preset, `flowwright-library` and `specwright-flow` / `specwright-tools` formats | Spec Kit commands and presets in projects, exported files | projects and exported files from before still work |
| keychain account `FlowWright trigger secrets key` | the key for trigger secrets (`internal/core/secretkey.go`) | the saved key is found under it |
| macOS bundle id `com.wails.specwright` | `build/darwin/Info.plist` | macOS keeps the permissions it gave |
| `extensions.json` | the tools of a project or the library | existing tools load |
| `CODEGEN_*` environment variables | e.g. `CODEGEN_AGENT_TOKEN` for `cmd/headless`, `CODEGEN_BRIDGE_*` for the agent bridge | scripts and CI set them |

The Go module is `workflowstudio` (it was `flowwright`, and `codegen` until
2026-12-13). The binary is `WorkflowStudio`; the macOS bundle is
`Flow Studio.app`.

## The two kinds of workflow

| In the app | Code | What it is |
|---|---|---|
| **Spec workflow** (and its kinds of work: Feature, Bugfix, Change, Refactor, Modernize, Migrate) | `internal/workflow` (`Workflow`, `Step`, `TrackDef` / `Tracks`), run by `core` and `internal/session` | fixed steps with approval gates, built on GitHub Spec Kit (`internal/speckit`) |
| step of the Spec workflow | `workflow.Step` | Constitution, Specify, Plan, Tasks, Implement, … |
| **slice** | `core/slice*.go`, `sliceRuns` | one part of Implement, built and tested on its own |
| **Flow** | `internal/flow` (`Flow`, `Node`, `Edge`), run by `internal/flowrun` | a pipeline the person designs from tools, AI steps, decisions and loops |
| step of a flow | `flow.Node` | a box on the designer's canvas |
| **Chatflow** | a `flow.Flow` whose `IsChatflow()` is true; sessions in `internal/chat`, what it remembers in `internal/memory` | a flow you talk to |
| **Run** | `store.Run` | one execution of a Spec step, a flow, a chat turn or a playground prompt |

"Workflow" alone in the code means the Spec workflow; "flow" means a
designed flow.

## Tools and the rest of the library

| In the app | Code | What it is |
|---|---|---|
| **Tool** | `extension.Extension` (`internal/extension`), saved in `extensions.json` | a command or script the AI can call, with parameters and secrets |
| tool test | `extension.TestResult`, `Hub.TestExtensionWith` | asking the agent something that should make it call the tool |
| **Built-in tools** | `internal/builtin` | file, search, edit, command and web tools that Flow Studio gives the agent |
| agent bridge | `extension.ServeMCP`, `agentbridge` | the MCP server through which the agent calls the tools |
| **Copilot extension** | `core/copilotext.go` | a tool offered to GitHub Copilot |
| **Library** | `internal/library`, `~/.flowwright/library` | flows, knowledge bases, tools, skills and scripts shared by every project |
| skill, script | `workflow.Library` (`Kind`: `skill` or `script`) | files given to the AI as instructions or helpers |
| **Knowledge base** | `core/knowledge*.go` | documents the AI reads from, condensed and searchable |
| **Knowledge Builder** (Build tab) | `core/kbbuild.go`, `internal/kbbuild` | a knowledge base's five steps: Sources, Gather, Shape, Structure, Publish; its workspace is `.codegen/knowledge/.build/<id>.json` |
| **Gather** | `kbbuild.Gather`, `internal/ctxfit` | chooses the passages that fit a budget of tokens per AI call and a most number of calls; the Context step fits the same way |
| **Shape** | `core/kbshape.go`, `kbbuild/shape.go` | the step after Gather: edit passages (with earlier versions), correct them with AI and check the before and after, find and fix across passages, order them, and settle conflicts |
| **Diagrams and pictures** | `core/kbdiagram.go`, `kbbuild/diagram.go`, `views/KnowledgeDiagrams.jsx` | in the builder's Sources: a picture of a diagram read by the AI into words (its kind, what it shows, a Mermaid version) and questions you answer; the words are a source named "Diagram: …" |
| **Knowledge tools, knowledge trigger** | `core/kbtools.go`, `core/kbtrigger.go`, `flow.OnKnowledge` | `knowledge_gather`, `knowledge_structure`, `knowledge_publish`: the builder's steps as tools a flow can use; a "When a knowledge base changes" trigger starts a flow when one is published or indexed |
| **Build a knowledge base from this** | `core/kbchat.go`, `views/flows/BuildFromChat.jsx` | on Flows › Start and in Ask AI: the conversation saved as a source of a knowledge base, and the builder opened at Shape on it |
| **Structure** | `core/kbstructure.go`, `kbbuild/structure.go` | the step after Shape: each kept passage gets an entry type, passages are planned into entries (within each document, or across documents), written in their templates and checked as saving checks them; each entry keeps its earlier versions |
| **Publish** | `core/kbpublish.go`, `kbbuild/publish.go` | the builder's last step: the written entries as drafts in a knowledge base, a folder or zip, Confluence pages (update, overwrite, append or skip when a page is there) or a connector, with a dry run and a report |
| **Metadata pack** | `kbskill` pack `metadata` | entry types about data itself: data ownership, data classification, data lineage |
| **Business knowledge**, **technical knowledge** | `internal/kbskill` (`Business`, `Technical`, `Types`, `ClassifyDoc`) | the two kinds of section in a knowledge base: what the business does and why (capabilities, entities, rules), and how the systems do it (systems, components, APIs, runbooks) |
| **Knowledge skill** | `internal/kbskill/skills/*.md` (`kbskill.Prompt`) | the app's own instructions for writing knowledge, given to the AI when it condenses or prepares pages; not shown in Skills |
| **Section marker**, **page index** | `kbskill.Marker`, `kbskill.WithIndex` | the `<!-- kb: … -->` comment that labels a section, and the properties and section table at the top of a condensed document or page |
| **Knowledge index** (Confluence) | `internal/kbpages` (`MasterIndex`), `core/kbconfluence.go` | the top page that Prepare for Confluence writes: every business capability and technical system, with links to their pages |

## People and approvals

| In the app | Code | What it is |
|---|---|---|
| **Persona** (Product Owner, Architect, Developer, …) | `harness` persona ids | a role that leads a step or reviews it |
| **Harness** | `internal/harness` | who is responsible for each Spec step, who approves it, reviews, document versions |
| review, finding | `harness.Review`, `harness.Finding` | a persona's read of a step's work; a CRITICAL finding blocks approval |
| approval gate | `gate.wait` events, `Hub.Decide` | where a Spec step stops for a person |

## Other words

| In the app | Code | What it is |
|---|---|---|
| **Playground** | `Hub.RunPrompt`, `PromptOptions` | one free-form prompt with the tools |
| **Agent** | `internal/agent` (`Driver`: `claude`, `copilot`, `mock`) | the AI command-line tool that does the work |
| **Metrics**, hours saved | `core/system.go` (`Metrics`, `MetricsIn`), the ledger in `internal/store` | usage, cost and time saved |
| results folder | `core/results.go` (`WriteRunResults`) | a run's prompt, answer, tool calls and outputs as files |
| **Dashboard**, tile, page | `internal/dashboard` (`Dashboard`, `Tile`, `Resolve`), `core/dashboards.go` | pages of tiles that show what flows published |
| **Dataset** | `flow.Publish`, `dashboard.Record` | a step's result, kept from each run under a name, for dashboards |
| **Alert** (on a dashboard) | `dashboard.Alert`, `core/dashalerts.go` | a rule on a tile's data that tells you or starts a flow when it holds |
| **Note** (on a tile) | `dashboard.Note`, `dashboard/notes.go` | a few words someone left on a tile or one point of a chart |
| **Pin** | `core.Pin`, `core/dashextras.go` | a dashboard tile or page shown on Home |
| **Edition**, **Owner edition**, **Core** | `internal/features` (`Edition`, `Current`, `On`), `scripts/edition`, Settings › About (`components/EditionAbout.jsx`) | which optional features a build has, chosen when it is built; the Owner edition has all of them and is signed with the owner's key; Core has none |
| **Dashboard run** | `dashboard.Run`, `core/dashruns.go` (`recordRun`, `DashboardRuns`) | one time a dashboard ran its flows, with its own id (`dr-…`) and its flow runs |
| **Snapshot** | `core/dashsnapshot.go`, the `dashboard_snapshot` tool | a dashboard with its data now, as one HTML, PDF or PNG file |
| **Runner window** | `Hub.OpenRunnerWindow`, `RunnerFlow` | a window that runs a single flow |
