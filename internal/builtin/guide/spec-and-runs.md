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
