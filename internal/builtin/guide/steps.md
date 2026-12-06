# Flow steps

Every step type, in a sentence or two. The **Flow step guide** (Help, or
"How to use" in the designer) has settings and live examples for each.

## Inputs
What the flow asks for each run: text, long text, number, yes/no, choice,
multiple choice, date, file(s), clipboard, and **secrets** (passwords,
tokens: masked, never saved, from the keychain, the environment or asked).
Running again from a step, trying a fix or a new version on an earlier run
reuses that run's secret values while the app is open; after a restart
they are read again from the keychain or the environment, or asked for
when the trial starts.

## Tool
Runs a project tool or a built-in tool with arguments (templates such as
`{{inputs.repo}}`). Or "describe it": the AI works out the arguments.

## AI prompt
Asks the AI to write, summarise, classify or decide. Give it an **Expected
reply** (a JSON shape) when later steps read its fields.

## Improve until done
Runs a tool again with better arguments, or fixes a result until a check
passes (tests, a linter): fix-and-check loops.

## Context
Gathers what the AI steps after it should know (project files, notes,
inputs, past runs, lessons from reviews, web pages, connected steps),
keeps what matters within a budget, and hands it over.

## Transform
Changes data: fill a template, JSON path or pick, **JSONata** (query and
reshape JSON in one expression, e.g. `$[status = "open"]{region:
$sum(total)}`), CSV ⇄ JSON, Markdown → HTML, regex, **Query with SQL**
(one SELECT over the steps before it, each a table), or Ask AI.

## Filter
Keeps (or drops) the rows that match a condition; can sort and keep the
top N. Example: keep orders with `status = open`, sorted by `-total`.

## Aggregate
Groups rows and calculates (count, sum, average, min, max, median…), or
adds running values per group (rank, running sum, % of total).

## Decision
Sends the flow down a path by condition ("Big order" when `total > 100`,
otherwise "Small"). Steps on paths not taken are skipped.

## Loop and Gather
Loop runs the steps after it once per item (lines, a JSON array, CSV
rows); Gather collects the results again.

## Merge
Combines several steps' results (as text, a JSON object or array, or a
template).

## Output
Ends a path: Markdown, text, HTML, CSV or JSON, shown, saved to a file,
copied, or passed to a tool. A flow can have several.

## Chat
Makes the flow a **Chatflow** (see Chatflows): the steps before it set up
the data, the paths after it are what the chat can run.
