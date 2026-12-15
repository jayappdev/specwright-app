# Flows (workflows)

A **flow** is a workflow you can run again and again: a set of **steps**
on a canvas, connected so that data flows from one to the next. It starts
with **Inputs** (what you give it each run), does work with **tools**,
**AI** and data steps, and ends in **outputs** (a report shown, a file
saved, a tool called).

Flows are made in the designer (**Flows › Designer** › open or New),
by describing them to the AI (**Flows › Start**, or **New with AI**), or
from a chat (a chat's steps can be saved as a flow).

## How data moves

- Each step gets the output of the steps connected into it.
- `{{inputs.<name>}}` is an input's value; `{{<step id>.buffer_output}}`
  is a step's result; `{{<step id>.buffer_output.json.<path>}}` reads a
  field of its JSON; `{{date}}` and `{{now}}` use your timezone.
- The designer checks the flow as you edit: missing tools, unknown
  variables, steps used before they run.

## Running a flow

- **By hand**: Flows › Runs (or **Run** on a flow's card): fill the
  inputs, choose when to pause for review, run.
- **On a schedule**: Triggers (in the flow's Inputs step): once, every N
  minutes/hours/days, daily or weekly.
- **After another flow** finishes, or **when files change**.
- Runs can pause after AI steps for your review: accept, edit, refine
  with AI or stop.
- Runs › **Keep as a test** saves a finished run as a test of its flow,
  run with sample data (no tools, no AI) each time the flow is saved, and
  in CI with `headless -test all`.
- A Loop can run up to 8 items at once (Items at once); results stay in
  order.
- An AI step can answer each item of its input on its own (lines, a JSON
  array or CSV rows), 20 items to a prompt by default, instead of a Loop
  around it; its result is a JSON array of `{"item", "answer"}`.
- A Tool, AI, Context or AI Decision step can try again when it fails
  (Advanced › If it fails: up to 5 retries, each wait twice the last),
  then stop the steps after it or go on with a fallback result
  (`{{error}}` is what went wrong).

Every run writes its results to `.codegen/runs/<date>/<run id>/`
(summary, each step's input and output, the outputs).

## Example: weekly blockers report

1. **Inputs**: `project` (text, default "ABC").
2. **Tool** `gate-scan` with `{{inputs.project}}`: prints the issues as JSON.
3. **Filter**: keep `severity = BLOCKER`.
4. **Aggregate**: group by `file`, count.
5. **Output**: Markdown table, saved to `reports/blockers.md`.
6. **Trigger**: weekly, Monday 9:00.

No AI is needed: it runs the same way every time, offline and free.

## Example: summarise new tickets

Inputs (`since`) → tool `jira-search` → **AI prompt** "Summarise these
tickets for the team, grouped by priority" → Output (shown and saved).

## With or without AI

Prefer tools and data steps (Filter, Aggregate, Transform, Decision): they
are exact and free. Use an AI step for judgement and writing. A flow can
be made to work without AI at all (the flow wizard's "Should it work
when AI is unavailable?").
