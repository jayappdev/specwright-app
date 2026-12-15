# From chat to automation

Status: agreed and built 2026-12-02 on branch feature/chat-memory: step 1 3020ee2, step 2 7faf6ae, step 3 297a8eb. Not done: renaming a step does not rename its table in a Query with SQL step.

Chatflow memory knows which questions are asked again and how they were
answered (saved queries). This note turns that into automation: a saved
query becomes a normal flow that can be run, scheduled and chained, and a
preference can apply to every Chatflow in the project.

## Decisions

| Question | Decision |
|---|---|
| What a saved query turns into | A new flow: the Chatflow's inputs and setup steps, a step that runs the saved SQL, and a Markdown report. A normal flow: run it, schedule it (triggers), chain it. |
| How a preference applies everywhere | Opt-in, per preference: "Use in all Chatflows" in the Memory section. Off by default. |

## 1. A flow step that runs SQL over the steps before it

A Transform operation, **Query with SQL** (`sql`, group Data), so the
designer, the guide and validation get it like the others:

- The step's text is one read-only query (SELECT or WITH), SQLite, as in
  the chat (`data.query`).
- Tables: every step before it that ran and whose output is a table (CSV,
  JSON array, Markdown table): one table per step, named after the step's
  id (`sales`, `orders`; the same rule as the chat's tables). The Inputs
  step is not a table.
- The SQL is not a template: `{{…}}` is not filled in, so values cannot
  change the query.
- The result is a JSON array of rows (objects), so the JSON steps after
  it (`json-md-table`, `json-html-table`, charts) work on it. At most
  1,000 rows; 15 seconds at most, as in the chat.
- It runs in a temporary database for the step, removed afterwards.

## 2. "Make a flow" from a saved query

On a saved query (Memory section, Recipes; and under an answer from a
saved query): **Make a flow**. It creates a new flow:

- Name: the question ("Which region has the highest sales?"); id from
  the name; it says where it came from in its description.
- Inputs and context: the Chatflow's.
- Steps: the Chatflow's setup steps (those before the Chat step, as they
  are), then **Query** (Query with SQL, fed by every setup step), then
  **Table** (JSON array → Markdown table), then **Report** (Markdown
  output, saved to `out/<flow id>.md` and shown).
- The SQL's chat table names (`setup_<step>`) are rewritten to the flow's
  (`<step>`).
- Not the Chat step, nor the chat's tools.
- Nothing runs and nothing is scheduled: the designer opens on the new
  flow, and a note says it can be run or given a trigger.

## 3. Preferences for every Chatflow

- In the Memory section, a preference has **Use in all Chatflows**; such
  a preference is marked "all Chatflows" and can be set back to **Only
  this Chatflow** (it then belongs to the Chatflow where that was done).
- Every Chatflow's first prompt includes them, with its own preferences.
- The same preference said again in a Chatflow counts as used again; it
  is not stored twice.
- Stored as family `*` in the same `memory.db` (still this project only,
  on this computer).

## Build steps

1. The `sql` Transform operation, with tests.
2. Make a flow from a saved query (backend, Memory section, under the
   answer), with tests.
3. Preferences for all Chatflows, with tests.
