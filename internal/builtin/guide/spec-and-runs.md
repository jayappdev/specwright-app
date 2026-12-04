# Spec workflow, Ask AI, runs and history

## Spec workflow
Turns a written spec into working code with GitHub Spec Kit:
constitution → specify → clarify → plan → tasks → implement, each step run
by the AI with an approval gate after it. Tabs: Setup (the development
wizard: language, libraries, rules), Input (the spec), Run, Requirements.

### Requirements in EARS

Specify writes each functional requirement in **EARS** form, with the
keywords in capitals and Spec Kit's `FR-###` ids kept:

- `THE SYSTEM SHALL <response>`
- `WHEN <trigger>, THE SYSTEM SHALL <response>`
- `WHILE <state>, THE SYSTEM SHALL <response>`
- `WHERE <feature>, THE SYSTEM SHALL <response>`
- `IF <condition>, THEN THE SYSTEM SHALL <response>`
- clauses combined in that order, or a timing clause (`WITHIN 500 ms of
  …`).

The EARS template is a Spec Kit project override
(`.specify/templates/overrides/spec-template.md`), made from Spec Kit's own
template the first time a step runs. An override the project wrote itself
is kept.

The **Requirements** tab lists a feature's requirements with what the EARS
check found:
- no `SHALL`, or more than one;
- no pattern, or clauses out of order;
- `IF` without `THEN`;
- a `WITHIN` with no number and unit;
- vague words;
- open `[NEEDS CLARIFICATION]` questions;
- keywords not in capitals. **Capitalise** fixes this without the AI, and
  changes nothing else.

The check runs in the app; no AI is involved. Clarify is given its
findings to resolve. Each requirement is kept in the feature's
`trace.json`, committed with it: when it was added, last changed, or
removed. Removed requirements stay listed, marked.

### Traceability

**Plan** numbers its design elements in `plan.md`. Each one is a component,
contract, data entity or decision:

- a `### DES-001: Name` heading;
- a `**Satisfies**: FR-001, FR-004` line.

**Tasks** tags every task with the requirements it builds or tests
(`[FR-001]`) and the design elements it builds (`[DES-001]`). Every
requirement gets at least one test task. Both rules come from FlowWright's
plan and tasks templates, which are Spec Kit project overrides like the
EARS one.

**Requirements › Traceability** shows, for each requirement:
- its design elements, its tasks (how many are done) and its tests;
- a status: specified, designed, planned, building or built.

It also lists the **gaps**:
- a requirement with no design, no task or no test;
- a task in a user story that names no requirement;
- a design element that satisfies none;
- a link to a requirement that was removed or never existed.

**Analyze** is given these gaps to report first. **Export Markdown** and
**Export CSV** save the matrix as `traceability.md` or `.csv` next to the
spec. `spec_index` with `item` shows an item's links both ways ("Points
to", "Linked from"), and `trace.json` keeps design elements and tasks with
their links too.

### Implement, one task per run

On the Implement step, **One task per run** turns the step into a
**queue**. Instead of one run working through all of `tasks.md`:
- each open task runs on its own, in `tasks.md` order;
- each run is given only that task, the requirements and design elements
  it links to (the **context slice**, from the feature's index), and the
  ids of the other tasks for the same requirements;
- for anything else it uses `spec_index`.

Each run ticks its task in `tasks.md` when it is done and its build and
tests pass.

Every task has a state: queued, running, review, done, failed or waived.
How a finished run is reviewed depends on the mode:
- **Each task** (the default): every run waits at its gate. Approve marks
  the task done; Request changes runs it again with your feedback.
- **Batch:** the tasks run one after another and wait for you. You can
  **Accept** a task, **Redo** it with feedback, or **Waive** it (with a
  reason).
- **Auto:** a task is done when its run ticked it in `tasks.md`; otherwise
  it waits for you.

A failed task stops the queue. **Stop after this task** stops it by hand.
The states are kept in the feature's `trace.json`. A task whose text
changes goes back in the queue. Tasks already ticked before the queue
count as done.

**Approve the phase** is possible only when every task is done or waived.
Then Implement is approved and the workflow moves on. Each run's history
records the size of its slice against the whole documents.

### Reading by section

A feature's documents are indexed by section:
- `spec.md`, `plan.md`, `research.md`, `data-model.md`, `contracts/`,
  `quickstart.md`, `tasks.md`, `checklists/`;
- the constitution.

Steps read them through the `spec_index` tool:
- the outline first (headings, sizes, the ids each mentions);
- then only the sections, requirements or tasks the work needs;
- not whole files again and again.

The Requirements tab shows each document's size and what the last step
runs read against the whole. Each run's history records it too.

## Ask AI
A free conversation with the AI about the project, with the project's
tools. Add files, folders, web pages or earlier runs as context; continue
any earlier run; the AI asks before it edits files or runs commands.

## Runs, history and results
Every run (a prompt, a flow run, a workflow step) has an id and a results
folder, `.codegen/runs/<date>/<run id>/`: `summary.md`, the prompt, the
answer, each tool call's input and output, and for flows each step's
input and output. **History** lists them all; **Metrics** counts runs, AI
calls, tokens, cost and hours saved.

## Permissions
When the AI wants to do something it has no standing permission for
(edit outside the project, run a command), the app asks: allow once,
allow for this run, or deny.
