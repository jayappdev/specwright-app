# Spec workflow: EARS requirements, queued items and traceability

Status: **built (M1–M6) and followed up.** Since: clarifications as items (CLR-###), a cost cap per item, Home lists tracked items waiting for you, and the templates as a Spec Kit preset (checked with Spec Kit's own resolver). ReqIF export added too. Parallel runs of [P] tasks added (up to 4; each run has its own bridge token, so tool calls find their own run). Still open: a real run that can build, to see tasks reported verified.
Date: 2026-12-03.

## 1. What we want

1. **EARS requirements.** Specify writes each requirement in EARS form.
2. **Indexed items.** Every requirement is its own indexed item. Traceability links run from requirement to design, task, code and test.
3. **A queue in every phase.** Each phase works through its items one at a time. A run loads only that item and the items linked to it, never the whole spec or plan again.
4. **Recorded results.** When an item is fully dealt with (clarified, designed, implemented, verified), that result is written into the trace.
5. **Phase completion.** A phase succeeds only when every queued item in it is done.
6. **Spec Kit fit.** How much of this can live inside Spec Kit itself (§8).

## 2. Where we are today

- **A step is one agent run over the whole feature.** `workflow.SpecKit()` (`internal/workflow/workflow.go`) defines Constitution → Specify → Clarify → Plan → Tasks → Analyze → Implement.
  - Each step invokes the installed Spec Kit skill (`speckit.StepFor`, `core/specKitStep`).
  - Each run reads every file: `spec.md`, `plan.md`, `tasks.md`, the research files.
  - A human gate follows each step.
- **Requirements have ids, but nothing links to them.** Spec Kit 1.4's `spec-template.md` writes `FR-001…` and `SC-001…` in "System MUST …" style.
  - `tasks.md` tags tasks with user stories (`[US1]`), never with requirements.
  - In `~/Documents/test/test-service` (feature `001-portfolio-valuation`), the spec has FR-001… but `tasks.md` mentions none of them. The chain from requirement to task is broken from the start.
- **Analyze only reads.** `/speckit-analyze` reports coverage gaps by reading everything again. Nothing is recorded or enforced.
- **Done is all or nothing.** A step is `done` when its one run ends and is approved. Nothing says which requirements were actually handled.

## 3. The model

### 3.1 Items

Every unit of work is an **item** with a stable id. The kinds:

| Kind | Id | Made by | Example |
|---|---|---|---|
| Requirement | `FR-012` (Spec Kit's own scheme) | Specify | `IF a valuation request contains an unknown symbol, THEN THE SYSTEM SHALL reject the request with error PRICE_NOT_FOUND.` |
| Success criterion | `SC-003` | Specify | measurable outcome |
| Clarification | `CLR-004` | Clarify | question, answer, the requirements it changed |
| Design element | `DES-007` | Plan | a component, contract, data entity or decision, with rationale |
| Task | `T021` (Spec Kit's own scheme) | Tasks | `[FR-012] [DES-007]` tags on the task line |
| Code link | `CODE:path#symbol` | Implement (from the run's file changes) | `src/valuation/PriceService.java#reject` |
| Test | `TST-015` | Tasks / Implement | a test case and its file, plus pass/fail from the last run |

We keep Spec Kit's own `FR-###` and `T###` ids rather than new ones. That way the stock `/speckit-analyze`, `/speckit-checklist` and `/speckit-converge` still understand the files.

### 3.2 EARS

Every requirement follows EARS's fixed order: **precondition → trigger → system response**. Each one uses one of these patterns, with the keywords in capitals so they stand out and parse exactly:

| Pattern | Form | Use for | Example |
|---|---|---|---|
| Ubiquitous | `THE SYSTEM SHALL <response>` | always-on behaviour | THE SYSTEM SHALL hash passwords using bcrypt with cost factor 12. |
| Event-driven | `WHEN <trigger>, THE SYSTEM SHALL <response>` | a response to an event | WHEN a payment webhook is received, THE SYSTEM SHALL verify the HMAC signature. |
| State-driven | `WHILE <state>, THE SYSTEM SHALL <response>` | behaviour that holds during a state | WHILE the system is in maintenance mode, THE SYSTEM SHALL return HTTP 503. |
| Optional feature | `WHERE <feature>, THE SYSTEM SHALL <response>` | behaviour that applies only when a feature or module is enabled | WHERE the enterprise SSO module is enabled, THE SYSTEM SHALL validate tokens against the SAML IdP. |
| Unwanted behaviour | `IF <condition>, THEN THE SYSTEM SHALL <response>` | errors, conflicts, edge cases | IF a requested time slot overlaps an existing booking, THEN THE SYSTEM SHALL reject the reservation. |
| Complex | clauses combined in order (`WHERE`, then `WHILE`, then `WHEN` / `IF … THEN`), or a timing clause, before `THE SYSTEM SHALL <response>` | preconditions plus a trigger; timing constraints | WITHIN 500 ms of receiving a query, THE SYSTEM SHALL return ranked results. · WHILE in offline mode, WHEN a sale is recorded, THE SYSTEM SHALL queue it for sync. |

`THE SYSTEM` may name the system or component (`THE VALUATION SERVICE SHALL …`). The spec names it once per feature, and the lint checks that every requirement uses that name or `THE SYSTEM`.

**The EARS lint.** A deterministic check in Go (no AI) parses each requirement into its parts and records its pattern. It flags:
- **Response:**
  - no `SHALL`, or more than one (one requirement, one response; split it otherwise);
  - an empty response;
  - `SHALL NOT` as the only response, written as a warning. It is often better as an unwanted-behaviour (`IF … THEN`) requirement.
- **Pattern:**
  - none recognised;
  - clauses out of order (a trigger before a precondition, e.g. `WHEN … WHILE …`);
  - `IF` without `THEN`;
  - a `WHERE` that names no feature.
- **Vague wording:** "fast", "user-friendly", "appropriate", "as needed", "etc.", "and/or", and a `WITHIN` clause with no number and unit.
- **Open questions:** `[NEEDS CLARIFICATION]` markers.
- **Untestable conditions:** a trigger or state with no observable condition. This is a warning only.

- **Keyword case:** EARS keywords not in capitals (`When`, `the system shall`, `if … then`). Capitals are required (decided 2026-12-03).
  - A requirement written in lower case is still parsed, so its pattern and links are known.
  - It stays a finding until it is fixed.
  - The fix is one click and needs no AI: "Capitalise the keywords" rewrites only the keywords, never the rest of the sentence.
  - The EARS template tells the AI to write capitals from the start.

Each lint finding becomes a **Clarify queue item**. The lint runs every time `spec.md` changes, so the index never trusts the AI's formatting.

Spec Kit has an open discussion about EARS support (github/spec-kit#1356, cited in the EARS reference this section follows). M1 checks it, and if Spec Kit adopts a format of its own, the preset follows that format rather than inventing another (§8).

### 3.3 Links (the trace graph)

Each link is directed and typed:

- `FR → CLR` (clarified by)
- `FR → DES` (satisfied by)
- `DES → T` (built by)
- `FR → T` (implemented by; required so a task can never float free)
- `T → CODE` (changed)
- `FR → TST` (verified by)
- `TST → CODE` (tests)

With these, both directions can be answered:
- **Forward:** "what implements FR-012?"
- **Backward:** "why does `PriceService.reject` exist?" leads to T021, then DES-007, then FR-012.

### 3.4 Status per item, per phase

Each item has a status in every phase that applies to it:

- **queued**: waiting in the phase's queue.
- **running**: a run is working on it.
- **review**: the run finished, and the result is waiting for the person to accept it (or the AI check, if auto-accept is on).
- **done**: accepted. The run, the diff, who accepted it and when are recorded.
- **blocked**: waiting on another item, or on a clarification.
- **waived**: deliberately skipped. A reason is required, and it is shown in the matrix.

**Phase rule:** a phase is complete only when every one of its items is `done` or `waived`. Only then does the step's gate open (the requirement in point 5). A requirement changed after a later phase finished reopens that requirement's items downstream (§3.6).

### 3.5 Storage

| What | Where | Why |
|---|---|---|
| Requirements, design, tasks (the text) | `spec.md`, `plan.md`, `tasks.md`, as Spec Kit writes them | Spec Kit stays the source of the documents, so humans read and edit them as before |
| The trace (items, links, status per phase, history) | `specs/<feature>/trace.json`, committed with the feature | Reviewable in a PR, travels with the branch, diff-friendly (sorted, one item per line block) |
| The index for queries and search | `.codegen/trace/<feature>.db` (SQLite, FTS5), rebuilt from the files and `trace.json` whenever they change | Fast lookups and full-text search; disposable. Same engine as the knowledge bases (`chat.Index`) |

**Parsing.** A parser in Go (`internal/trace`) reads the three Markdown files into items:
- requirement lines (`- **FR-012**: …`);
- clarifications (Spec Kit's `## Clarifications` section);
- design elements (`### DES-007 …` headings, which our plan template adds);
- task lines with their `[FR-…]` / `[DES-…]` tags.

It then merges them with `trace.json`:
- new items are queued;
- removed ones are marked `removed`, never silently dropped;
- changed text reopens the item (§3.6).

### 3.5a The document index: read a section, not the whole file

This is a requirement of its own, not a side effect of the queue. **No run should read the same document again and again.**

**What is indexed.** Every document of a feature is cut into **sections** at its headings:
- `spec.md`, `plan.md`, `research.md`, `data-model.md`, `quickstart.md`, `tasks.md`;
- each file in `contracts/` and `checklists/`;
- the constitution.

Each section is stored with:
- its path (`plan.md › Technical Context › Storage`);
- its own text, and the items it mentions (`FR-012`, `T021`…);
- its size in tokens, and a hash.

Each item is also its own entry (§3.1).

**The SQLite index.** Every `spec_index` answer is a query on `.codegen/trace/<feature>/index.db`; no whole file is ever read to answer one.

**Tables:**
- `docs`: name, size, time;
- `sections`: place, heading, text, tokens, size with subsections, ids mentioned;
- `mentions`: item to section;
- `items`: requirements with their EARS check;
- `sections_fts`: FTS5, Porter-stemmed, headings weighted highest.

**What each operation does:**
- **Sync:** before each answer, only documents whose size or time changed are read and cut again. An unchanged file is not opened.
- **Outline:** reads headings and sizes only, never section text.
- **Section:** found by its heading among the document's headings, then only that section and its subsections are fetched.
- **Search:** returns the best sections' places, sizes and a ~24-word excerpt around the match (`snippet()`), not their text, so the AI reads a whole section only once it has chosen one.
- **Item:** the sections that mention it, from `mentions`, each with the one line that does.

**How the AI uses it.** A built-in tool, `spec_index`, used by every Spec workflow step, not only queued ones:
- `outline(doc?)`: the headings of one document, or of all of them, with sizes and the items each mentions. Costs a few hundred tokens, instead of reading the files.
- `section(doc, heading)`: one section's text.
- `item(id)`: one item with the sections it appears in (later also its links, M2).
- `search(text)`: the best sections and items for some words.

**The rule each run is given.** The step's guide says:
- read the document you are writing as Spec Kit asks;
- for every other document, start from `outline` and read only the sections you need.

Spec Kit's skills tell the agent to read whole files, so the guide overrides that: *"Spec Kit's instruction to load plan.md, research.md… means: use spec_index to read the parts that matter."*

**What it measures.** Each run records the tokens it read through `spec_index` against the size of the whole documents. The step's run view shows "read 4.1 k of 38 k tokens of the feature's documents". That gives the saving a real number from M1 on.

Queued item runs (M3) build on this: their slice (§4.2) is a fixed set of index entries chosen ahead of time, rather than ones the agent asks for.

### 3.6 Changes after the fact

Each item's text has a hash.

- **A requirement changes after Plan:** its `DES`, `T` and `TST` items go back to `queued` in their phases, marked "requirement changed". Nothing else is reopened.
- **A requirement is removed:** its downstream items are flagged. The person decides whether to remove or waive them.

## 4. The queue engine

> **Changed by measurement (§9a).** Phases run as one run, as before. Their items are tracked over that run, and the phase rule holds the gate. Runs of single items or small groups are only for open items: a redo, or work left over. Read §4.1–4.4 with that in mind:
> - **§4.1:** the queue tables say what each phase tracks and when an item is done. "One item run" now applies only to open items.
> - **§4.2:** slices are for runs of open items. Phase runs read through `spec_index`.
> - **§4.3:** the review modes became the Implement and Verify reports (`spec_report`) with Accept, plus "Accept verified tasks". Clarify, Plan and Tasks are decided by checks.
> - **§4.4:** batching is the default (together, per requirement, or one per item).


### 4.1 Phases and what each one queues

| Phase | How the queue is filled | What one item run does | Item done when |
|---|---|---|---|
| **Specify** | one whole-feature run (as now), with the EARS template | writes `spec.md` with EARS requirements | the parser indexed the requirements, the lint ran, and the person approved |
| **Clarify** | one item per lint finding, per `[NEEDS CLARIFICATION]`, and per ambiguity the AI flags in a quick whole-spec scan | asks the person or proposes an answer for that one requirement; rewrites only that requirement; records a `CLR` | the requirement passes the lint and the answer is accepted |
| **Plan (design)** | first one **skeleton** run (architecture, stack, constitution check: `plan.md` without the per-requirement sections), then one item per `FR` | designs only that requirement: adds or updates its `DES` sections, `data-model`/`contracts` entries, linked to the FR | every FR has at least one `DES` (or is waived) |
| **Tasks** | one item per `FR` (with its DES) | writes that FR's tasks into `tasks.md` with `[FR-…][DES-…]` tags and test tasks | every FR has at least one task and one test task |
| **Implement** | one item per task, ordered by dependency and `[P]` | implements that task only; the run's file changes become `CODE` links | the build or test command the task names passes, and the result is accepted |
| **Verify** (new) | one item per `FR` | runs or writes the acceptance tests for that FR; records `TST` with pass/fail | every FR has a passing test, or is waived |

**Analyze changes role.** It becomes a computed **coverage check**: FRs with no DES, no task or no test; tasks with no FR; failing tests. This needs no AI. The stock `/speckit-analyze` stays as an optional read-only review.

### 4.2 A run's context: only the item and what it links to

Each item run gets a **context slice** built from the index:

- the item itself (full text);
- its linked items, up and down one hop. For example, an Implement run for T021 gets FR-012 (EARS text and acceptance scenarios), DES-007, the clarifications on FR-012, and the files already linked to the task;
- the constitution's principles that apply. Indexed by heading and matched by the item's words, as Context steps rank text today (`flow.BuildContext`);
- a one-paragraph feature summary, written once in Specify.

The prompt says: *work only on T021; do not open `spec.md`, `plan.md` or `tasks.md` whole; use the `trace` tool if you need another item.*

A new built-in tool, **`trace`** (registered like `search_knowledge`), gives the agent controlled access:

- `trace.get(id)`: one item with its links.
- `trace.related(id, depth)`
- `trace.search(text)`: full-text search over the feature's items.
- `trace.link(from, to, kind)` and `trace.note(id, text)`: record links and notes the run discovers.
- **Status is not settable by the agent.** It returns a result, and the engine decides.

**Expected effect:** a 40-requirement feature's Implement run today reads ~30–60 k tokens of documents for every task. An item run reads ~2–5 k. To be measured in M3 (§9).

### 4.3 Running the queue

- One queue per phase, persisted in `trace.json`. The workflow runner (`internal/workflow/runner.go`) gains an **item loop**: take the next `queued` item whose blockers are `done`, compose its prompt and run it, then move the item to `review`.
- **Review modes, chosen per phase:**
  - **Each item:** the person accepts or redoes each one. Redo sends feedback, as step feedback does today.
  - **Batch:** items finish to `review`, and the person accepts a page of them at once.
  - **Auto:** an AI check accepts the item when its done-condition (§4.1) holds. Anything it rejects goes back once, then waits for the person.
  - **Defaults (§10):**
    - **Each item:** Clarify and Implement.
    - **Batch:** Plan and Tasks.
    - **Auto:** Verify.

    Each can be changed on its step.
- **Limits:**
  - Budgets: today's per-step budget (tokens, USD, premium requests) becomes the phase budget, with an optional per-item cap.
  - Retries: per item.
  - Pause/stop: per phase.
- **Parallelism:** off at first, one item at a time. Later, items marked `[P]` with no shared files could run side by side; Implement in particular. Not in the first version.
- **Gate:** the step's existing human gate stays, after the queue. It cannot open while any item is `queued`, `running`, `review` or `blocked`.

### 4.4 Batching (cost guard)

Very small items, such as a one-line clarification or a trivial task, can be grouped: up to *k* items of the same phase, which share a parent FR, in one run. Each still gets its own status and record. Default *k* = 1, configurable per phase.

## 5. What the person sees (UI)

- **Spec workflow › step page:** the step's queue as a list. Each row shows the item id, its title, its status chip, the linked items as chips, and its run.
  - Filters: status, kind, requirement.
  - Pager, like other lists.
  - Actions: Run next, Run all, Pause, Accept, Redo with feedback, Waive (asks for a reason), Open run.
- **Requirements tab** (new, in the Spec workflow section): every FR with its EARS pattern and lint state. Opening one shows its chain: clarifications, design, tasks, code, tests, each with status.
- **Traceability matrix:** FR rows against Clarify, Design, Tasks, Code and Test columns.
  - Cells are ticks, counts or gaps.
  - Export to CSV and Markdown. ReqIF is later, if needed for regulated customers.
- **Coverage banner** on the step page: "3 requirements have no test", linking to the matrix filtered to those.
- **Home** "needs you": items waiting in `review` or `blocked` on a person.

## 6. What changes in the code

| Area | Change |
|---|---|
| `internal/trace` (new) | Item and link types; Markdown parsers for spec/plan/tasks; EARS lint; merge with `trace.json`; change detection; coverage; slice builder; SQLite/FTS index (reusing `chat.Index` or a small schema of its own). Pure Go, fully unit-tested. |
| `internal/workflow` | `Step` gains `Queue` settings (review mode, batch size, per-item budget); phase completion rule; Verify step; Analyze becomes coverage; `Compose` gains an item variant that uses the slice. Migration for saved workflows, like `addAnalyze`. |
| `internal/workflow/runner.go` | Item loop: pick, run, record, review; per-item retries and budget; events `trace.item` for the UI. |
| `internal/core` | Hub methods: `TraceItems`, `TraceItem`, `AcceptItem`, `RedoItem`, `WaiveItem`, `RunQueue`, `PauseQueue`, `Coverage`, `ExportTrace`; re-index on file change (the watcher already sees spec edits); the `trace` built-in's hooks. |
| `internal/builtin` | `trace` tool (get, related, search, link, note); read-only except link/note. |
| `internal/speckit` | Install the FlowWright preset and extension (§8) with `Init`, and keep it on upgrade; detect a project without it and offer to add it. |
| Frontend | Queue list on step pages; Requirements tab; matrix; coverage banner; Home entries; mock backend; guide pages (`spec-and-runs.md`, new `traceability.md`). |
| Tests | Parser/lint/merge/coverage tables in Go; a runner test with a scripted agent running a 3-FR feature through every phase; frontend tests for the matrix and queue states. |

## 7. Milestones

Each milestone ends with `make check` passing and is its own PR.

1. **M1: EARS and the document index.**
   - The EARS spec template.
   - The `internal/trace` parser and lint.
   - The **document index** of every feature document, by section (§3.5a).
   - The `spec_index` tool, and the step guidance to read sections rather than whole files.
   - `trace.json` with the requirements.
   - A Requirements view.
   - *Usable alone:* better requirements, a clear view of them, and every existing step reading less.
2. **M2: Links and the matrix.**
   - Plan template with `DES` sections.
   - Tasks template with `[FR][DES]` tags.
   - Parsing of both.
   - Traceability matrix and coverage, replacing Analyze's role.
   - Export.
   - *Usable alone:* traceability for features made the normal whole-file way.
3. **M3: The queue engine on Implement.**
   - Item loop, statuses, review modes and the per-task context slice (built from the M1 index).
   - `spec_index` gains `related` / `link` / `note` (the `trace` operations of §4.2).
   - Measure tokens per task against today.
   - *Implement goes first:* it has the most items and gains the most.
4. **M4: Queues for Clarify, Plan and Tasks.** The phase rule enforced at every gate; change detection reopening items downstream.
5. **M5: Verify phase.** Test items with pass/fail, and code links from run file changes.
6. **M6: Packaging and migration.**
   - Spec Kit extension commands (§8).
   - Upgrade path across Spec Kit versions.
   - Turning an existing feature into tracked items: parse, add missing tags through a one-off AI pass, review.
   - Guide pages.

Rough size: M1 and M2 are about a week each. M3 is the largest, about two weeks. M4 to M6 are about a week each.

## 8. How much fits inside Spec Kit (question 6)

Spec Kit 1.4, as installed by FlowWright, has three ways to extend it without forking:

1. **Template override stack** (`.specify/scripts/bash/common.sh: resolve_template_content`).
   - The stack: project overrides in `.specify/templates/overrides/<name>.md`, then installed presets (`.specify/presets/`, with a priority registry), then the core templates.
   - Spec, plan, tasks and checklist all resolve through it.
2. **Extension hooks.** Its commands read `.specify/extensions.yml` and run `hooks.before_*` and `after_*` (e.g. `before_tasks`) as extra commands. Hooks can be optional or mandatory.
3. **Commands are skills** (`.claude/skills/speckit-*/SKILL.md`, `.github/skills/…`). A project can add its own skills alongside them.

What goes where:

| Capability | Inside Spec Kit | Where FlowWright must do it |
|---|---|---|
| EARS requirements in `spec.md` | **Fully:** a `flowwright-ears` **preset** overriding `spec-template.md` (EARS section, FR ids kept, examples, lint rules written into the template's guidance) | the deterministic lint (Spec Kit has no code that checks templates) |
| `DES` sections in `plan.md`, `[FR][DES]` tags in `tasks.md` | **Fully:** the same preset overrides `plan-template.md` and `tasks-template.md` | nothing |
| Per-item commands (clarify one FR, design one FR, implement one task) | **Mostly:** an **extension** providing skills `speckit-clarify-item`, `speckit-plan-item`, `speckit-tasks-item`, `speckit-implement-item`, `speckit-verify-item`, written in Spec Kit's own command style and usable from any agent (Claude Code, Copilot) even without FlowWright | building each run's context slice (Spec Kit commands read files, they have no index) |
| Recording into the trace after each command | **Partly:** `after_*` hooks in `extensions.yml` can call a `speckit-trace-sync` skill that updates `trace.json` | the hooks are followed by the AI, not enforced by code, so FlowWright re-parses after every run and treats its own parse as the truth |
| The queue, item statuses, review, "phase complete only when all done" | **No:** Spec Kit's `workflow.yml` engine has steps and gates, but no fan-out over items, no item state, no retries per item | the workflow runner (§4.3) |
| Index, search, matrix, coverage, export, UI | **No** | `internal/trace` + UI |

**Answer: about 60–70 % of the behaviour can live in Spec Kit's own extension points.** That covers the documents, their format, the per-item commands and best-effort sync. The rest has to be FlowWright:
- the enforcement (queue, phase rule, deterministic parse and lint);
- the index and context slicing;
- the UI.

**Benefits of the split:**
- A team member working in plain Claude Code or Copilot, without FlowWright, still writes EARS specs and tagged tasks and can run the per-item commands.
- FlowWright adds the guarantees and the view.
- The preset and extension could later be offered upstream, to Spec Kit's preset and extension catalog, with no FlowWright dependency.

**Risks with Spec Kit:**
- **Upgrades may change template names or the override mechanism.** `speckit.Init` already keeps local changes. We pin a tested Spec Kit version range and add a check that fails loudly if the override stack is missing.
- **Mandatory hooks are prompt-level.** That is why the parse after each run is authoritative.

## 9. Risks and how we handle them

- **The AI drops or renumbers ids.** The parser compares with `trace.json`:
  - a vanished id is reported, never silently deleted;
  - renumbering is refused, and the run is redone with the error.
- **Many runs per phase cost more in total, though less per run.** Mitigations:
  - batching (§4.4);
  - per-item budget;
  - M3 measures tokens and wall-clock time against today's whole-file runs, on the test-service feature, before M4 commits to queues everywhere.
- **Design per requirement fragments the architecture.** Plan keeps one skeleton run first (§4.1), and every item run gets the skeleton in its slice.
- **Review fatigue.** Batch and auto review modes, plus a clear queue view. The phase gate stays human.
- **Existing features.** M6 migration; until then, features made before the change keep working the old way. The queue is opt-in per feature at first.

## 9a. Measured (2026-12-04): Implement, one run against one run per task

**Setup:**
- Two scratch copies of `test-service`, each given the same new 5-task feature (`002-holding-weights`): 3 EARS requirements, 3 design elements, 5 tagged tasks. The feature's documents come to about 1.9k tokens.
- Same agent and model for both arms: Claude Code, `haiku`.
- File edits allowed; shell commands refused for both arms. Maven isn't installed there, so neither arm could build or test.

| | A: one run, all tasks | B: queue, one run per task |
|---|---|---|
| Runs | 1 | 5 |
| Input tokens (cached) | 1.39M (1.33M) | 2.99M (2.82M); 0.39–0.81M per run |
| Cost (as reported) | $0.035 | $0.084 |
| Time | 92 s | 224 s |
| Feature documents read | 781 tokens through `spec_index` | 3.1k through `spec_index`, plus 1.3k of slices |
| Files written | the same 6 source and test files | the same 6 |
| Tasks ticked | 5, none verified | 1; the other 4 left unticked because they couldn't be built or tested, as the item prompt asks |

An earlier Copilot run (`claude-haiku-5.5`, 6 premium requests) wrote nothing: edits needed approval and nobody was there to give it. FlowWright's tool bridge also didn't reach the agent in that run (a fault in the measuring harness). Its overhead pointed the same way: 0.64M input tokens for A against 1.70M for B, 5 premium requests against 1.

**What it shows:**
- **Feature documents are not the cost.** Each run's input (0.4–1.4M tokens, mostly cached) is the agent's own loop: its instructions, reading code, and re-sending context on every tool call. The feature documents are a rounding error. §4.2's estimate ("~30–60k tokens for every task, ~2–5k with a slice") was wrong about where the tokens go.
- **One run per task pays that fixed cost each time.** About 2.2× the tokens, 2.4× the cost and 2.4× the time; with Copilot, one premium request per task.
- **`spec_index` is used** when the tool bridge is present, and reading through it is small (0.3–1k tokens per run).
- **The queue was more honest about "done".** B did not tick work it could not verify; A ticked everything. Done should mean verified, not ticked.

**What changes:**
1. **Track per item, run per phase.** A phase runs as one run, or a few batches, as Spec Kit does today. The queue tracks every item's state and enforces the phase rule: complete only when every item is done or waived. Runs are per item only for **redo**, the items that failed, changed or were sent back. That targeted rework is where a slice saves: one item redone, not the whole phase.
2. **Batching by default when a phase does run as a queue:** one run per requirement (its tasks together), or *k* tasks per run. M3's one-task-per-run stays as a mode for risky work.
3. **"Done" needs verification:** a task counts as done when its run reports its build and tests passed (or the person accepts it), not when it is ticked.
4. **M4 is re-scoped:** Clarify, Plan and Tasks get per-item tracking and the phase rule over their normal runs, plus targeted per-item redo. They do not get one run per item.

## 10. Decisions (taken 2026-12-03)

All nine are settled; the plan above is written to match them.

1. **Requirement ids:** Spec Kit's own `FR-###` (and `SC-###`), so the stock analyze, checklist and converge commands keep working.
2. **Design granularity:** one `DES` per component, contract, data entity or decision, linked to every FR it serves (many-to-many). The Plan queue's item is still one FR: its run adds or updates the `DES` items that FR needs.
3. **Implement unit:** one task per item run.
4. **Default review mode per phase:**
   - **Each item:** Clarify and Implement.
   - **Batch:** Plan and Tasks.
   - **Auto, with the done-condition checked:** Verify.

   Each phase's mode can be changed on its step.
5. **Code links:** taken automatically from each run's file changes. `// FR-012` comments in code are not required. A project may turn them on later as an extra check.
6. **Verify phase:** a new step after Implement, with one item per FR.
7. **Where the trace lives:** `specs/<feature>/trace.json`, committed with the feature. The SQLite index in `.codegen/trace/` is rebuilt from it and never committed.
8. **Order:** M1 (EARS and the index), then M2 (links and the matrix), then M3 (the queue on Implement), as in §7.
9. **EARS keyword case:** capitals are required (`WHEN … THE SYSTEM SHALL …`). Lower case is parsed but flagged, with a fix that doesn't use the AI (§3.2).
