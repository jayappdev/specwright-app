# Spec workflow, Ask AI, runs and history

## Spec workflow
Turns a written spec into working code with GitHub Spec Kit:
constitution → specify → clarify → plan → tasks → implement, each step run
by the AI with an approval gate after it. Tabs: Setup (the development
wizard: language, libraries, rules), Input (the spec), Run, Requirements.

### Rules for some files

A functionality rule can name the files it is for (**Only for files** in
its panel; in the bulk editor, a first line such as
``Files: `**/*.java`, `db/**` ``). A pattern without a folder (`*.sql`)
matches a file's name anywhere; `**` stands for any number of folders.
A slice gets such a rule only when it changes a matching file; a step whose
files are not known gets it marked with its files; the agent's instruction
file (CLAUDE.md, copilot-instructions) only lists it. Rules naming no files
go to every step, as before.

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

On the other kinds of work (Bugfix, Change, Refactor, Modernize,
Migrate), the **Requirements** tab lists the project's baseline
requirements, from `baseline/requirements.md`, grouped by module. Each
shows its code and its tests, and what the piece of work does to it:
**Added**, **Changed**, **Removed** or **Kept**, from the work's
`impact.json`. **No test** marks one that nothing would catch breaking.
The filters show only what the work touched, or only what has no test.
Without a baseline yet, the tab says to run Discover.

On the New feature track, the **Requirements** tab lists a feature's
requirements with what the EARS check found:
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
requirement gets at least one test task. Both rules come from Workflow Studio's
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

**Analyze** is given these gaps to report first. **Export Markdown**,
**Export CSV** and **Export ReqIF** save it as `traceability.md`, `.csv` or
`.reqif` next to the spec. ReqIF (the requirements interchange format) is
for tools such as DOORS, Polarion or Jama: every item, with its links as
satisfies, implements, verifies and clarifies relations. `spec_index` with `item` shows an item's links both ways ("Points
to", "Linked from"), and `trace.json` keeps design elements and tasks with
their links too.

### Items and the phase rule

**Clarify, Plan, Tasks and Implement** track their items. Each step page
shows them under the step:

- **Clarify, Plan, Tasks:** the requirements. A check on the documents
  decides each one:
  - **Clarify:** done when its EARS check finds no error;
  - **Plan:** done when a design element (`DES-###`) satisfies it;
  - **Tasks:** done when it has a task and a test task.
- **Implement:** the tasks. The run reports each one with the
  `spec_report` tool: done, partial or blocked; **verified** when its build
  and tests ran and passed; and the evidence ("mvn test: 14 passed").
  - A task reported verified waits for you to **Accept** it.
  - With **Accept verified tasks**, it is done at once.
  - A tick in `tasks.md` alone is not enough.

**The phase rule:** a step's approval refuses while an item is open, at
its gate or with **Approve the phase**. Every item must be done or
**waived** (with a reason).

A step still runs as one run over the whole phase. Measured, that costs
about 2.4× less than one run per item for the same work. Its items are
tracked over that run.

**Redo** opens an item again, with your feedback. **Run open items** runs
only the open ones, each run given its items and what they link to, as:
- **Together:** one run (the default);
- **Per requirement:** Implement only, one run per requirement and its
  tasks;
- **One per item:** the most careful, and the most costly.

**At once** (Implement, when open items run per requirement or one per
item) lets up to four runs of open **`[P]` tasks** go side by side. These
are tasks marked `[P]` in `tasks.md`: they touch other files and need none
of the others. A task not marked `[P]` always runs alone, once the others
are done.

Each run has its own token for Workflow Studio's tools, so its reports,
questions, permission prompts and reading are its own. Runs in parallel
finish sooner but cost the same; one run for everything open costs the
least.

A requirement or task whose text changes is opened again. Item states are
kept in the feature's `trace.json`.

### Verify, code and tests

**Verify** comes after Implement, a step of Workflow Studio's own. It runs
each requirement's tests and reports the requirement with `spec_report`
(verified, with the evidence). A requirement reported verified is done by
itself; the step is approved when every requirement is done or waived.

When an Implement run reports a task, it names the files it changed for
it. These are the task's **code links**. **Requirements › Traceability**
shows, for each requirement:
- its code, and how many of its test tasks are verified;
- **Verified** as its status, once its tasks are done and its tests pass
  (or Verify passed it).

The exports include the code too.

### Clarifications, costs and Home

- **Clarifications:** Clarify's `- Q: … → A: …` lines are items too,
  numbered `CLR-001…` in order. Each is linked to the requirements it
  names. Clarify is asked to name them, e.g. `(FR-004)`. Requirements lists
  them, and Traceability shows which clarifications changed a requirement.
- **Cap per item:** on a tracked step's items card, this limits what a run
  of open items may spend: the cap times the items in the run, never more
  than the step's budget.
- **Home:** under **needs you**, Home lists the tracked steps with items to
  review or that failed.

### Clarifying from every perspective
Clarify, and on the other tracks the steps that ask you questions
(Specify the change, Inventory, Map data and contracts, Reproduce), is
run by one persona, but the personas of the steps after it each need
things settled first. The step is told who they are and what each one
needs: the Architect the design's constraints, the Developer edge cases
and errors, QA how it is verified, DevOps how it runs, the Tech
Documentor who reads about it. It asks their questions too, settles what
the documents and the code can settle, and writes a **Clarifications by
perspective** table: each persona, each question, and how it was
settled. A question nobody answered stays as `[NEEDS CLARIFICATION]`,
which holds the approval. The Architect and QA Engineer also review
Clarify at its gate.

### What a step will cost
Each step's header shows the premium requests it is likely to use with
GitHub Copilot, e.g. **≈ 3 premium requests**. Hover over it to see why.
Copilot counts about one premium request per prompt, times the model's
multiplier; the agent's tool calls are free. So a step costs its runs:
the step itself, one per persona review at its gate, Discover's parts,
and Next slice's fix rounds (shown as a range). The Lifecycle card shows
**Steps left** with the total, and each step's share.

What one run costs comes from your own history once a model has 3 runs.
Before that, it comes from the multiplier set in **Settings › Agent and
model › Premium request multipliers**, or 1×. With Claude Code the
estimate is in dollars, from the history only.

### A Spec Kit preset

**Spec Kit preset** (Requirements › Traceability) writes Workflow Studio's
three templates (EARS spec, design elements, tagged tasks) as a Spec Kit
preset in `.codegen/exports/flowwright-trace/`. A team that uses Spec Kit
without Workflow Studio can install it in its own project:
1. copy the folder to `.specify/presets/`;
2. list it in `.specify/presets/.registry`.

Its README says how.

### Features from before traceability

A feature planned before these templates has a plan without numbered
design elements, or tasks that name no requirement. Requirements offers
**Prepare for tracking**: one AI run (in Ask AI) that:
- numbers the design elements the plan already describes;
- tags the tasks;
- changes nothing else.

Workflow Studio also checks that the project's Spec Kit still has the template
override stack its templates need, and says when its version is newer
than the one they were tested with (1.x).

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

### Discover in parts
On a project with several modules (Maven modules, Gradle subprojects, npm
workspaces, or a Go project's packages) and no baseline yet, **Discover**
writes the module pages in `code-units/` in parts: up to six runs, three
at a time, each in a conversation of its own. Then the step's own run
writes the rest of the baseline (current-state, requirements,
conventions, the index and the glossary) from those pages, and writes any
page a part did not. Small projects (under about 80 source files), a
single module, and updating an existing baseline keep one run. Each part
is a run of the agent: with Copilot, each costs premium requests, and the
step's budget covers them all.

### Build check (existing projects)
Before a step that changes or tests code (Reproduce, Characterize, Fix,
Implement, a slice), the project must build. The **Build check** card on
those steps (and on Discover) shows:
- the build systems found in the project's files (Go, Node.js, Python,
  Maven, Gradle, .NET, Rust, Ruby, PHP, Make; Python sources without a
  manifest too);
- the tools they need and the lowest version the project asks for
  (go.mod, .nvmrc, engines, .python-version, pom.xml, global.json…),
  which are installed, and for each missing one the command to install
  it on this computer (Homebrew, winget or apt) and its download page.
  Workflow Studio does not install software itself;
- the commands that install the dependencies, build and test (Python in
  a `.venv`). **Change** replaces them with your own.
- a **Format a slice's files** command, when the project has a formatter:
  gofmt, or Prettier, Ruff or Black, Spotless (Maven) and `dotnet format`
  when the project uses them. `{files:.java}` in it names the files a
  slice changed, `{regex:.java}` lists them as regexes (Spotless).

**Run the build check** runs them in the project folder, one after
another (all but the format command); the first that fails stops it and shows its last lines. **Ask AI
for help** opens Ask AI with the failure, to explain it and what to
install. The steps wait until a check passes, or until you choose **Go
ahead without a working build** and say why. The agent is told the
result (and your reason), and a later passing check clears the skip.

### Slices tested by the app
With build and test commands in the build check, **Next slice** does not
leave the building or the testing to the agent. The agent only makes the
slice's change; then the app formats the files the slice changed (when
the build check has a format command) and runs the build and test
commands itself, without AI. When one fails, the agent gets the failing command and its
last lines in the same conversation and fixes it: up to 3 times for the
build and 3 times for the tests. When it still fails, the agent's most
capable model (Opus, for Claude Code) gets one more go before the slice
is left NOT DONE, so **Next slice** can run on a faster model without
losing slices to it. While
it fixes failing tests, the app reruns the build and just those tests
(Maven, Gradle, go test, pytest, Jest and Vitest, when the test command
is a single command), and the whole suite once they pass. A slice
that passes is ticked and logged by the app; one that still fails is left
NOT DONE, its changes kept. **Verify slice** does not run the same
commands again while the project has not changed since. The run's "Where
the time went" bar shows the commands the app ran. Without build
commands, the agent tests each slice itself, as before.

### Models per step
Each step's header has one **Model** picker, for the whole workflow.
Pick a model and every step runs on it, or pick **Auto** and the app
chooses per step. The pill shows the model the open step will use, e.g.
**Auto · Opus** on Specify and **Auto · Sonnet** on Implement.

Auto runs these steps on the agent's most capable model (Opus for Claude
Code), because the steps after them build on their reasoning: Specify
and Plan; Root cause; Specify the change and Plan; Inventory; Map data
and contracts; Plan slices. Every other step runs on its everyday model
(Sonnet), and so do persona reviews.

For the steps that change code on the everyday model (Implement, Fix,
Reproduce, Pin behaviour), the app builds the project and runs the tests
when the agent is done (only the build for Reproduce, whose new test
fails on purpose). If they fail, the most capable model makes one more
pass in the same conversation, told what failed. This needs the build
check's commands; without them, the step runs as before. Next slice has
its own fix rounds, with the most capable model making the last one.

With Copilot's own **Auto** as the model, Copilot keeps choosing.

### Commands without asking during Run all slices
Next to **Run all slices**, **Run the build check's commands and
read-only git without asking** is off unless you turn it on. While the
loop runs, its steps (Next slice and its check) then run the build
check's own commands, exactly as written there, and git commands that
only read (status, log, diff, show, blame, grep…) without asking you.
Any other command, and every command outside the loop, still asks.

### Slices that go on from the one before
Within a capability (a "## C…" heading in slices.md), **Next slice**
continues the agent's conversation from the slice before, so the agent
does not read the plan, the conventions and the code again for every
slice. A new capability, a slice that did not pass, another agent or
model, a pause of a few hours or six slices in one conversation start a
new one. Each slice's prompt also names the files the plan says it
changes (its line in slices.md and impact.json), with what the code map
says of each, so the agent reads them at once instead of searching.

### What a piece of work teaches the next one
When the work's last check passes (Verify, Verify change, the last Verify
slice or Compare, or Feature's Verify), the AI compares what was planned
with what the work actually took. It adds to the project's
`lessons/lessons.md` what the next piece of the same kind should know
from the start:
- what the plan missed;
- what it took;
- what to check next time.

When the work went as planned, it adds nothing. The app indexes the file
as the **Lessons learned** knowledge base. The next work's planning steps
(Plan, Plan slices, Inventory, Map, Root cause, Specify the change), and
the steps that change code, get the lessons a search for their work finds.

When the work drew on a knowledge base of yours, such as a migration
guide, and needed steps the guide doesn't have, the AI writes an add-on
page for that knowledge base in `lessons/addons/`. It shows on the Change
report under **Knowledge base add-ons**: **Review** opens it, and **Add to
knowledge base** adds it as one more source of that knowledge base. The
knowledge base's own documents are never changed.

The last check also brings the baseline up to date, when the project has
one:
- **Bugfix:** a "Known pitfalls" entry, and the expected behaviour as a
  requirement when none said it.
- **Feature:** its requirements, code units and terms.

The baseline's knowledge base is indexed again after every last check.

### Chat about the work afterwards
When a piece of work is done (or at any time), **Chat about this work**
on the Change report and on Requirements, and **Chat about the code** on
the Code map, open Ask AI with that work as a source (the + menu has it
too, under **Spec workflow work**: a Feature, a bug, a change or the
baseline). In that chat the AI has three tools:
- `work_record`: the work's documents, who leads each step (the persona,
  its knowledge bases and standards) and its record: approvals, requests
  for changes and why, rejections, answers to open questions, the persona
  version and knowledge each run drew on, documents revised later, and
  the commits. Ask "why did we choose X?" or "who approved the plan?".
- `code_map`: the baseline's index of the code: a unit's purpose and what
  is special about it, who mentions it, its requirements, tests and
  glossary terms, and the changes and bugs that touched it, with the
  persona that led each and the knowledge it drew on.
- `propose_revision`: when the chat finds a document wrong or out of date
  (spec.md, plan.md, a baseline page, the glossary…), the AI proposes the
  change. Nothing is written until you **Apply** it (it shows under
  things that need you, and on the work's tab, with the change line by
  line). Applying checks the document has not changed since, records a
  new version by you with the reason (an approved Feature document needs
  approving again) and names the documents written after it to check.
  **Decline** keeps the document as it is.

Track steps (Discover, Plan, Fix…) now record their decisions in the
work's own `record.jsonl` (the baseline's for Discover); work done
before this has no record, and the tool says so.

## Ask AI
A free conversation with the AI about the project, with the project's
tools. The **+** button adds the same sources as Flows › Start
(connectors, knowledge bases, project tools, files, folders, web pages)
plus earlier runs; continue any earlier run; the AI asks before it edits
files or runs commands. Under a conversation, **Automate this as a
flow** opens the same wizard as on Start, built on what the conversation
used and ran. The model pill beside **+** picks the AI model for the
conversation (also under Context › Model and settings); Default is the
app's model.

## Runs, history and results
Every run (a prompt, a flow run, a workflow step) has an id and a results
folder, `.codegen/runs/<date>/<run id>/`: `summary.md`, the prompt, the
answer, each tool call's input and output, and for flows each step's
input and output. **History** lists them all; **Metrics** counts runs, AI
calls, tokens, cost and hours saved.

## Permissions
When the AI wants to do something it has no standing permission for
(edit outside the project, run a command), the app asks:
- **Allow once**.
- **Allow in this conversation** (Ask AI, Flows › Start): not asked again
  for that tool in any later message of the conversation, Continue in
  Ask AI included. Elsewhere: **Allow for this run**.
- **Always allow in this project**: any use of the tool, or only this
  host (web), this command's start (`npm test`) or this folder. Saved in
  `.codegen/permissions.json`; every run in the project follows it.
  **Settings › Approvals** lists the rules and removes them.
- **Deny**, with a note telling the AI what to do instead.

**A conversation's permission mode** (the shield beside the model in Ask
AI and on Flows › Start) decides what needs no question:
- **Ask every time**: every tool without standing permission asks.
- **Allow reads and web** (the default): reading files and, with **Web
  access** on, the web need no question; changes and commands ask.
- **Allow all in this project**: commands and changes in the project need
  no question; changes outside it still ask.

With Web access off, web tools are refused without asking. A tool's
changed version that is not approved yet always asks (approve it on the
Tools screen).
