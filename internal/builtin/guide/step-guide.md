# Flow step guide

How to use each kind of flow step, with examples (the same guide as Help ›
Flow step guide in the app). Generated from frontend/src/views/flowGuide.js
by frontend/scripts/gen-guide.mjs: do not edit by hand.

## AI prompt (step type ai)

Asks the AI agent to write, summarise, classify or decide something, using the flow's context and skills.

When to use it:
- Turn a tool's raw output into a readable summary or report.
- Draft text (a spec, acceptance criteria, release notes) from the flow's inputs.
- Classify or extract data and return JSON that later steps (Filter, Decision, Aggregate) can work on.

How to use it:
- Write the prompt. Use the Insert buttons to add variables: {{inputs.<name>}} for an input, {{<step id>.buffer_output}} for an earlier step's result, {{context}} and {{skills}}.
- Whatever is connected into the step is added to the prompt automatically when the prompt does not mention it, under “Input from the previous step”.
- The flow's custom context and skills are always added, and files given as inputs (images, PDFs) are opened by the agent.
- Guidance for this step: instructions written for this step alone (tone, format, what to include or avoid; variables work) and skill files only it follows, on top of the flow's. Untick “Also follow the flow's skills” to leave the flow's skills out of this step. Improve, AI decisions and AI transforms have the same section.
- The step's result is the agent's answer. Ask for “only JSON” when a later step should read it as data.
- AI steps pause for your review when the run asks for it: accept, edit, refine with AI or stop.
- To do the same thing to every row or line (classify, tag, summarise each), tick “Answer each item of the input on its own” instead of putting the step in a Loop: up to 100 items go in one prompt, and the result is a JSON list of each item with its answer. Items the AI leaves out are asked again once.

Settings:
- **Prompt**: What to ask; variables are filled in when the step runs.
- **Model**: A model for this step only; empty uses the one chosen for the run.
- **Instructions**: Guidance for this step: how to answer (tone, format, limits).
- **Skills for this step**: Skill files this step follows, with or without the flow's.
- **Answer each item on its own**: Split the input into items (lines, a JSON array, CSV rows) and answer them several to a prompt (20 by default); the result is [{item, answer}].
- **Pause for review**: Stop after this step so you can check or refine the answer.
- **If it fails (Advanced)**: Try again up to 5 times, waiting longer each time; then stop the steps after it, or go on with a fallback result ({{error}} is what went wrong).

Examples: Summarise a tool's result for the team; Draft from the flow's inputs; Return JSON for the next steps.

## AI prompt example: Summarise a tool's result for the team

The step before produced a list of TODOs. The prompt refers to it by step id, so the agent gets the list and the instruction together.

Steps: TODOs found → Summarise → Report

The step's settings: `{"type":"ai","title":"Summarise","prompt":"Summarise the open TODOs below for the team, grouped by folder, most urgent first (FIXME before TODO).\n\n{{todos.buffer_output}}"}`

Result:

## src/order
- **FIXME** OrderService.java:88 — retry on timeout
- TODO OrderService.java:42 — validate stock

## src/billing
- TODO Invoice.java:17 — round per currency

## AI prompt example: Draft from the flow's inputs

Inputs are filled in when the flow runs (Flows › Runs asks for them). Here the ticket text becomes acceptance criteria.

Inputs: ticket (multiline)

Steps: Acceptance criteria → Criteria

The step's settings: `{"type":"ai","title":"Acceptance criteria","prompt":"Write acceptance criteria for this ticket as a Markdown checklist in Given / When / Then form. Mark anything unclear as [NEEDS CLARIFICATION].\n\nTicket:\n{{inputs.ticket}}"}`

Result:

- [ ] **Given** a customer with items in the cart **When** they place the order **Then** stock is reserved
- [ ] **Given** an item is out of stock **When** … [NEEDS CLARIFICATION: partial orders?]

## AI prompt example: Return JSON for the next steps

Asking for only JSON lets a Filter, Decision or Aggregate after it work on the answer. Here the bugs are kept.

Steps: Issues → Classify → Bugs only → Bugs

The step's settings: `{"type":"ai","title":"Classify","prompt":"Classify each issue below as bug, feature or chore. Reply with only a JSON array of {\"n\": <number>, \"title\": <text>, \"type\": <bug|feature|chore>}, no explanation.\n\n{{issues.buffer_output}}"}`

Result:

[
  {"n": 1, "title": "Checkout crashes when the cart is empty", "type": "bug"},
  {"n": 2, "title": "Add dark mode", "type": "feature"},
  {"n": 3, "title": "Update the README badges", "type": "chore"},
  {"n": 4, "title": "Totals are off by one cent", "type": "bug"}
]

## Improve until done (step type improve)

Pairs the AI with a tool and repeats until the result is good enough: the AI fixes how the tool runs, or the tool checks what the AI wrote.

When to use it:
- A search or query that needs a few tries to get right: too many matches, an error, the wrong rows.
- Writing something a tool can check: code or config with tests, a linter or a validator after it.
- Any fix-and-check work you would otherwise repeat by hand until it passes.

How to use it:
- Choose what it works with. “The tool before it”: connect one tool step into it. The tool runs; the AI judges the result and, when it is not good enough, changes the tool's arguments (or the input it gets) and runs it again.
- “The tool after it”: connect it to one tool step. The AI produces a result (say what in the prompt); the tool checks it, and its findings go back to the AI, which revises the result.
- Write “Done when”: what a good result looks like. Every round the AI judges against it and says why it is or is not done.
- Choose who decides: the AI alone, the AI then a person confirms, or a person after every round. A person can approve, edit the result, stop, or send feedback for another round.
- With the tool after it, the flow runs the tool; the AI does not. When a person edits the result, the tool runs once more on the edit, so its output is for the version that goes on. When a person approves a result the tool still refused, the tool's output says so to the steps after it.
- Its result is the final one: the tool's last output (tool before) or the AI's last version (tool after). Steps after it get that.
- Each round the AI gets the goal, the current result and findings, and a short note per earlier round, not their full text, so long runs stay within its context window. Every round's result is saved in the run's results folder.

Settings:
- **Works with**: The tool before it (fix its run) or the tool after it (it checks the AI's result).
- **Prompt**: Tool after: what the AI should produce. Tool before: optional instructions.
- **Done when**: What a good enough result is; the AI judges every round against it.
- **At most**: How many rounds it may take (5 by default, up to 20).
- **Who decides it is done**: The AI alone; the AI, then a person confirms; or a person after every round.
- **When it never gets there**: The step fails, or (if ticked) the flow goes on with the last result.

Examples: Narrow a search until it finds the right place; Write JSON until the validator accepts it.

## Improve until done example: Narrow a search until it finds the right place

Search text runs first with a broad query. The step judges the matches and changes the query (or the folder) until it points at where order totals are rounded; then the matches go on to the report. Below: round 1 found 214 matches, mostly Math.round in UI code and tests, so the AI changed the query and the path; round 2 found these 3 and was done.

Inputs: topic (text)

Steps: Search the code → Until it finds it → Where it is

The step's settings: `{"type":"improve","title":"Until it finds it","pair":"before","prompt":"Prefer a more exact query or a narrower path over raising max_results.","goal":"The matches show {{inputs.topic}}, with at most 20 matches and none from tests.","rounds":5,"approve":"done"}`

Result:

src/billing/Invoice.java
  17: return total.setScale(2, RoundingMode.HALF_EVEN);
src/billing/Totals.java
  41: BigDecimal rounded = sum.setScale(2, RoundingMode.HALF_UP);
  58: // round per currency

## Improve until done example: Write JSON until the validator accepts it

The AI writes a config file; Run command checks it with Python's JSON validator. Any error goes back to the AI, which fixes the JSON and the check runs again, until it passes.

Inputs: service (text)

Steps: Write the config → Validate JSON → Config

The step's settings: `{"type":"improve","title":"Write the config","pair":"after","prompt":"Write the JSON health-check config for the {{inputs.service}} service: name, url, interval_seconds, timeout_seconds and a list of alerts (each with channel and after_failures). Reply with only the JSON.","goal":"The check prints the JSON back with no error, and every field above is present.","rounds":4,"approve":"none"}`

Result:

{
  "name": "orders",
  "url": "https://orders.internal/health",
  "interval_seconds": 30,
  "timeout_seconds": 5,
  "alerts": [
    {"channel": "#orders-oncall", "after_failures": 3}
  ]
}

## Context (step type context)

Gathers what the AI steps after it should know — files, notes, inputs, past runs, lessons, web pages and the results of the steps connected into it — keeps what matters for its purpose within a budget, and hands it over.

When to use it:
- An AI step has to decide or write something and needs the project's rules, docs or history, not just the data.
- Several tools produced material and only the parts about one question matter.
- Large files would overflow the AI's context window: give it the relevant parts only.

How to use it:
- Say what the context is for: its words rank every part. Parts that say nothing about it are left out; each source keeps its start.
- Add sources: files (patterns, read in full), text, the flow's inputs, past runs (history search), lessons from reviews, a web page, a knowledge base (its passages that best match the source's words or the step's purpose: {"kind":"kb","kb":"<id>","query":"…"}). Steps connected into it are sources too.
- Each source gets a share of the budget by its priority (high, normal, low); what one does not need goes to the others. Repeated parts are dropped, secrets removed.
- The pack has one section per source, labelled [S1], [S2] …, so the AI can say where a fact came from.
- Condense (optional) asks the AI for a short brief for the purpose, keeping the labels: one AI call.
- The AI and Improve steps after it get the pack in their prompt by themselves; the run shows what each source gave and what was cut.

Settings:
- **What is it for**: The purpose; its words decide what is relevant. Can use {{inputs.x}}.
- **Sources**: Files, text, inputs, past runs, lessons, web page; each with a name, a priority and words to focus on.
- **Budget**: Tokens for the whole pack (about 4 characters each); default 8,000.
- **Condense**: One AI call that turns the pack into a short brief.
- **If it fails (Advanced)**: Try again up to 5 times, waiting longer each time; then stop the steps after it, or go on with a fallback result ({{error}} is what went wrong).

Examples: A whole flow: handle a refund request.

## Context example: A whole flow: handle a refund request

The ticket, the refund policy, the support docs, past runs and lessons go into one context; only what is about the refund is kept, within 4,000 tokens. The AI decides between approving and escalating (asking you when it is less than 70% sure), and the AI step on the path taken writes the reply or the note. Both get the context by themselves, because it comes before them. In your own flow, replace the sample ticket with a Jira tool or an input. Try it in the designer to see the whole flow.

Steps: Ticket → Refund context → Approve or escalate → Reply to the customer → Note for the manager → Reply → Approval request

The step's settings: `{"type":"context","title":"Refund context","goal":"decide the refund for this ticket, and who may approve it","budget":4000,"sources":[{"kind":"text","label":"Refund policy","priority":"high","text":"Refunds up to 500 EUR are approved by support.\n\nRefunds over 500 EUR need a manager's approval.\n\nDouble charges are always refunded in full.\n\nInvoices are sent on the 1st of each month."},{"kind":"files","label":"Support docs","paths":["docs/support/**/*.md"],"query":"refund approval"},{"kind":"history","label":"Past refund runs","query":"refund","priority":"low"},{"kind":"lessons","priority":"low"}]}`

## Merge (step type merge)

Combines the outputs of several steps into one: joined text, a JSON object or array, or a template.

When to use it:
- Two or more steps ran side by side and the next step needs all their results.
- Build one JSON document from several tools' outputs.
- Lay several results out in a fixed document structure.

How to use it:
- Connect every step to combine into the Merge. Their order is the order of the connections, shown in the inspector.
- Join as text puts the outputs one after another with a separator (\n is a new line).
- JSON object uses each step's title as the key; outputs that are JSON stay JSON, others become strings.
- Template lets you write the document yourself with {{<step id>.buffer_output}} for each part.
- After a Decision, only the steps on the path taken are merged.

Settings:
- **How to merge**: Join as text, JSON object, JSON array or Template.
- **Separator**: For Join as text; default a blank line.
- **Template**: For Template; any variables.

Examples: Join two reports as text; One JSON object from several steps; Release notes from a template.

## Merge example: Join two reports as text

Lint and test results, one after the other with a divider.

Steps: Lint → Tests → Both → Report

The step's settings: `{"type":"merge","title":"Both","mode":"concat","separator":"\\n---\\n"}`

## Merge example: One JSON object from several steps

Each step's title becomes a key. JSON outputs are kept as JSON, so the next step can read {{both.buffer_output.json.Coverage.percent}}.

Steps: Coverage → Outdated → Status → Status

The step's settings: `{"type":"merge","title":"Status","mode":"json-object"}`

## Merge example: Release notes from a template

The template places each part where it belongs.

Steps: Changes → Known issues → Release notes → Notes

The step's settings: `{"type":"merge","title":"Release notes","mode":"template","template":"# Release {{date}}\n\n## What's new\n{{changes.buffer_output}}\n\n## Known issues\n{{issues.buffer_output}}"}`

## Transform (step type transform)

Reshapes data: pick JSON values, reshape JSON with a template, convert CSV, Markdown and HTML, find and replace, run a command, or ask AI.

When to use it:
- Take one value (or a list) out of a JSON result.
- Turn one JSON shape into another, including nested lists.
- Clean up text: keep matching lines, extract with a pattern, find and replace.
- Convert between CSV, JSON, Markdown, HTML and text.

How to use it:
- Choose the transformation; the fields it needs appear below it.
- The input is the output of the steps connected into it; “Input › Use instead” lets you take any variable instead.
- Paths look like items[0].name, items[*].id or $.data.total (a key on a list, items.id, collects it from every element).
- JSONata expression: query and reshape JSON in one expression (jsonata.org) — filters [status = "open"], sorting ^(>total), totals $sum(total), groups {region: $sum(total)}, new objects .{"order": id}, chains ~> $map(…). The flow's inputs are $inputs; the whole input is also $input. To total a calculation per group, write {region: $sum($.(price * quantity))}.
- JSON → JSON (template): write the JSON to produce with {{this.<path>}}; a whole-string placeholder keeps its type; {"{{#each this.lines}}": {…}} repeats for nested lists, with {{parent.…}} and {{root.…}}.
- Run a command passes the data on standard input (e.g. jq '.items', sort -u); Ask AI describes the change in words.
- Query with SQL joins and totals the tables of the steps before it in one query: it has its own section below.
- Use “Try it with sample data” in the inspector to check the result before running the flow.
- Values from outside the flow work in every step's fields: {{env.NAME}} (a variable), {{project_secret.NAME}} and {{keychain.NAME}} (secrets from Settings › Secrets, looked up when the run starts and hidden in results and history).

Settings:
- **Transformation**: What to do; grouped as Text, JSON, Convert, Command and AI.
- **Path / pattern / fields**: What the transformation needs (shown per transformation).
- **Template**: For Fill a template and JSON → JSON.
- **Input › Use instead**: A variable to transform instead of the connected output.

Examples: Pick values out of JSON; Totals per group with JSONata; Sort and reshape with JSONata; Reshape JSON, nested lists included; Keep matching lines; CSV → JSON.

## Transform example: Pick values out of JSON

items[*].sku collects the sku of every item of every order.

Steps: Orders → All SKUs → SKUs

The step's settings: `{"type":"transform","title":"All SKUs","op":"json-path","expr":"[*].items[*].sku"}`

## Transform example: Totals per group with JSONata

One expression filters the open orders and totals them per region: $[status = "open"]{region: $sum(total)}.

Steps: Orders → Open revenue by region → Totals

The step's settings: `{"type":"transform","title":"Open revenue by region","op":"jsonata","expr":"$[status = \"open\"]{region: $sum(total)}"}`

Result:

{
  "EU": 360.5,
  "US": 310
}

## Transform example: Sort and reshape with JSONata

The open orders, biggest first, each as a small object of its own: sorting ^(>total) and an object constructor .{…}.

Steps: Orders → Open orders, biggest first → Orders

The step's settings: `{"type":"transform","title":"Open orders, biggest first","op":"jsonata","expr":"$[status = \"open\"]^(>total).{\"order\": id, \"customer\": customer.name, \"total\": total}"}`

Result:

[
  { "customer": "Dee", "order": "A-1005", "total": 310 },
  { "customer": "Ana", "order": "A-1004", "total": 200 },
  { "customer": "Ana", "order": "A-1001", "total": 120.5 },
  { "customer": "Cy", "order": "A-1003", "total": 40 }
]

## Transform example: Reshape JSON, nested lists included

One entry per order with its lines; each line knows its order through {{parent.id}}.

Steps: Orders → Reshape → Orders

The step's settings: `{"type":"transform","title":"Reshape","op":"json-template","expr":"[*]","template":"{\n  \"order\": \"{{this.id}}\",\n  \"customer\": \"{{this.customer.name}}\",\n  \"lines\": { \"{{#each this.items}}\": { \"sku\": \"{{this.sku}}\", \"qty\": \"{{this.qty}}\", \"order\": \"{{parent.id}}\" } }\n}"}`

## Transform example: Keep matching lines

Only the ERROR lines of a log.

Steps: Log → Errors → Errors

The step's settings: `{"type":"transform","title":"Errors","op":"filter-lines","expr":"ERROR"}`

## Transform example: CSV → JSON

The header line becomes the keys; the result can go into a Filter or Aggregate.

Steps: Export → As JSON → Products

The step's settings: `{"type":"transform","title":"As JSON","op":"csv-to-json"}`

## Loop (for each) (step type loop)

Splits a list into items and runs the steps after it once per item, until a Gather collects the results.

When to use it:
- Run a tool or an AI prompt for each file, symbol, ticket or row.
- Process the elements of a JSON array one at a time.
- Nested work: for each file, for each symbol in it.

How to use it:
- Connect the step whose output is the list into the Loop (or write the list in “The list”).
- Choose how to split it: one per line, a JSON array, CSV rows or the matches of a pattern; Detect picks JSON or lines.
- When the list arrives inside a JSON object — connected to the Inputs step, the loop gets {"stocks": "AMZN\nMSFT"} — set “List from” to the field that holds it (stocks, or a path like data.items). Empty: the object's only field, or its only list. Connected to Inputs, the loop picks the input itself.
- Every step connected after the Loop runs once per item, up to a Gather step, which you must add to collect the results.
- Inside the loop use {{item}} (and {{item.json.name}} for JSON items), {{item_index}} and {{item_count}}. With loops inside loops, use the loop's step id: {{files.item}}.
- Options: keep only items matching a pattern, at most N items, skip repeats, keep going when an item fails.
- A tool or AI step connected directly after the Loop gets the current item as its input.

Settings:
- **Split the list into items**: Detect, lines, JSON array, CSV rows or pattern matches.
- **Keep only items matching**: A regular expression; empty keeps all.
- **At most**: Items to run (up to 1000).
- **Skip repeated items / Keep going**: Unique items; continue when an item fails (its error is gathered).
- **Items at once**: Run up to 8 items side by side (results keep their order). A loop with a review, an Improve step, a loop inside it or a question for you runs one at a time.

Examples: One AI prompt per line; A JSON array, filtered; Loops inside loops.

## Loop (for each) example: One AI prompt per line

Each class name is explained separately; Gather puts the answers under ## headings.

Steps: Classes → Each class → Explain → All answers → Classes

The step's settings: `{"type":"loop","title":"Each class","split":"lines","max":100}`

## Loop (for each) example: A JSON array, filtered

Only open orders' ids, at most 3. Each item is a JSON object, so later steps can read {{item.json.customer.name}}.

Steps: Orders → Each open order → Line → Lines → Open orders

The step's settings: `{"type":"loop","title":"Each open order","split":"json","filter":"\"status\":\"open\"","max":3}`

## Loop (for each) example: Loops inside loops

For each file, for each of its symbols. The inner steps name each loop by its step id: {{files.item}} and {{syms.item}}.

Steps: Each file → Each symbol → Pair → Symbols → Files → Pairs

The step's settings: `{"type":"loop","title":"Each file","source":"a.go\nb.go","split":"lines"}`

## Gather (step type gather)

Ends a loop: collects what every item produced, as joined text, ## sections, a JSON array or object, or a template per item.

When to use it:
- Every Loop needs one, after the steps it repeats.
- Turn per-item results into one report or one JSON document.

How to use it:
- Connect the last step(s) of the loop into the Gather; the steps after the Gather run once, with the collected result.
- Sections writes “## <item>” and then that item's result; JSON object keys the results by item.
- Template per item: {{item}} is the item, {{input}} its result, {{item_index}} its position; the lines are joined with new lines.
- With “keep going” on the Loop, a failed item's error is gathered as “ERROR: …”.

Settings:
- **How to gather**: Join as text, Sections, JSON array, JSON object or Template per item.
- **Separator**: For Join as text.
- **Template for each item**: For Template per item.

Examples: A section per item; A JSON array of results; A bullet per item.

## Gather example: A section per item

The preview uses three sample items; in a run they are the loop's items and results.

Steps: Modules → Each module → Check → Report → Report

The step's settings: `{"type":"gather","title":"Report","mode":"sections"}`

## Gather example: A JSON array of results

Results that are JSON stay JSON, so an Aggregate or Filter can follow.

Steps: Modules → Each module → Result → Results → Results

The step's settings: `{"type":"gather","title":"Results","mode":"json-array"}`

## Gather example: A bullet per item

Template per item: - **{{item}}**: {{input}}.

Steps: Modules → Each module → Result → Summary → Summary

The step's settings: `{"type":"gather","title":"Summary","mode":"template","template":"- **{{item}}** ({{item_index}}): {{input}}"}`

## Decision (step type decision)

Checks the data and sends the flow down a path: only the steps on the path taken run. Conditions can nest to any depth.

When to use it:
- Do different things depending on a result: errors found or not, a big order or a small one.
- Stop a flow early (a path with nothing connected) when there is nothing to do.
- Notify several teams when several conditions hold (“every one that matches”).

How to use it:
- Add paths; each has a condition. Paths are checked in order (↑ moves one earlier); Otherwise is taken when none matches.
- Connect the steps that follow from the Decision. Each connection is on a path: new ones go on the next free path; click a connection to change it.
- A condition is all of / any of / none of its rules, and + Group adds a nested group. A rule compares a field — a path into the data, e.g. summary.errors or items[*].qty — with =, >, contains, is one of, is empty, count >, and more.
- The data passes on unchanged, so the steps on the path get what the Decision got. Steps on other paths show “not on the path the flow took”.
- Where paths meet again (a Merge or an Output), the step runs with what the path taken produced.
- Inside a loop, each item takes its own path.

Settings:
- **When several paths match**: Take the first one, or every one that matches.
- **Paths**: A name and a condition each, checked in order.
- **Otherwise**: Taken when no path matches; connect a step on it, or leave it empty to stop.
- **Input › Use instead**: Check a variable instead of the connected output.
- **If it fails (when the AI decides)**: Try again up to 5 times, waiting longer each time; then stop the steps after it, or go on with a fallback result ({{error}} is what went wrong).

Examples: Let the AI decide, and ask when unsure; Errors found, or all clear; Nested conditions; Every path that matches; On text: did the build fail?.

## Decision example: Let the AI decide, and ask when unsure

The AI reads the test summary and chooses Ship it or Hold, with a reason and how sure it is. Below 70% sure it asks you to choose; your choice is kept as a lesson for later runs.

Steps: Test summary → Ship or hold → Release notes → Why we hold

The step's settings: `{"type":"decision","title":"Ship or hold","decide":"ai","prompt":"Can this build be released today?","confidence":70,"branches":[{"id":"ship","label":"Ship it","hint":"every check passed, or only known-flaky tests failed"},{"id":"hold","label":"Hold","hint":"a real failure, or not enough information"}]}`

## Decision example: Errors found, or all clear

A quality gate's summary decides between asking AI for fixes and an “all clear” output.

Steps: Quality gate → Any errors? → Suggest fixes → All clear

The step's settings: `{"type":"decision","title":"Any errors?","mode":"first","branches":[{"id":"errors","label":"Has errors","when":{"match":"all","rules":[{"field":"summary.errors","op":"gt","value":"0"}]}}]}`

## Decision example: Nested conditions

Escalate when the ticket is open AND (priority ≥ 3 OR labelled urgent). The inner group is “any of”.

Steps: Ticket → Triage → Page on-call → Normal queue

The step's settings: `{"type":"decision","title":"Triage","mode":"first","branches":[{"id":"escalate","label":"Escalate","when":{"match":"all","rules":[{"field":"status","op":"eq","value":"open"},{"group":{"match":"any","rules":[{"field":"priority","op":"gte","value":"3"},{"field":"labels","op":"contains","value":"urgent"}]}}]}}]}`

## Decision example: Every path that matches

A big EU order notifies both finance and the EU team. Mode: take every one that matches.

Steps: Order → Who to tell → Finance → EU team

The step's settings: `{"type":"decision","title":"Who to tell","mode":"all","branches":[{"id":"big","label":"Big order","when":{"match":"all","rules":[{"field":"total","op":"gte","value":"300"}]}},{"id":"eu","label":"EU","when":{"match":"all","rules":[{"field":"region","op":"in","value":"EU, UK"}]}}]}`

## Decision example: On text: did the build fail?

When the data is not JSON, leave the field empty to check the whole text. “ignore case” matches FAILED and failed.

Steps: Build log → Failed? → Alert → Passed

The step's settings: `{"type":"decision","title":"Failed?","mode":"first","branches":[{"id":"fail","label":"Failed","when":{"match":"all","rules":[{"field":"","op":"contains","value":"build failed","ignoreCase":true}]}}]}`

## Filter (step type filter)

Keeps (or drops) the rows that match a condition; can also drop repeats, sort and limit.

When to use it:
- Keep only the open orders, the errors, the files that changed.
- Drop rows with missing data.
- Top N: sort by a field and keep the first rows.

How to use it:
- The input is a list of rows: a JSON array (or an object holding one), CSV with a header line, or one row per line.
- Build the condition like a Decision's: all of / any of / none of, with nested groups. Fields are paths into each row: status, customer.tier, items[*].qty.
- For a list field, a rule holds when any element matches; tick “every element” to require all of them.
- Sort by fields (-total sorts high to low), keep at most N rows, drop repeated rows.
- JSON and CSV come out as a JSON array; lines come out as lines.

Settings:
- **Rows that match**: Keep or Drop.
- **Conditions**: Rules and nested groups.
- **Sort by / At most**: Order and limit the result.
- **Drop repeated rows**: Identical rows once.
- **Rows**: How to read the input: Detect, JSON, CSV or lines.

Examples: Open orders over 100, biggest first; Nested rules and lists; Drop rows, then the top 2; Lines of text.

## Filter example: Open orders over 100, biggest first

Two rules (all of), sorted by -total.

Steps: Orders → Big open orders → Big orders

The step's settings: `{"type":"filter","title":"Big open orders","mode":"keep","orderBy":["-total"],"cond":{"match":"all","rules":[{"field":"status","op":"eq","value":"open"},{"field":"total","op":"gt","value":"100"}]}}`

## Filter example: Nested rules and lists

Gold customers in the EU, or any order with an item of quantity 5 or more (items[*].qty).

Steps: Orders → Pick → Picked

The step's settings: `{"type":"filter","title":"Pick","mode":"keep","cond":{"match":"any","rules":[{"group":{"match":"all","rules":[{"field":"customer.tier","op":"eq","value":"gold"},{"field":"region","op":"eq","value":"EU"}]}},{"field":"items[*].qty","op":"gte","value":"5"}]}}`

## Filter example: Drop rows, then the top 2

Drop the orders without items, sort by date (newest first) and keep two.

Steps: Orders → Recent with items → Recent

The step's settings: `{"type":"filter","title":"Recent with items","mode":"drop","orderBy":["-date"],"max":2,"cond":{"match":"all","rules":[{"field":"items","op":"empty"}]}}`

## Filter example: Lines of text

With one row per line, leave the field empty to test the line itself.

Steps: Log → Errors → Errors

The step's settings: `{"type":"filter","title":"Errors","mode":"keep","split":"lines","cond":{"match":"all","rules":[{"field":"","op":"contains","value":"error","ignoreCase":true}]}}`

## Aggregate (step type aggregate)

Groups rows and calculates values — count, sum, average, min, max, distinct count — or adds window values to every row (rank, running sum, % of total, previous row).

When to use it:
- Totals and counts per region, customer, status.
- A one-row summary of everything (no group fields).
- Rank rows within their group, running totals, compare each row with the previous one.

How to use it:
- The input is rows, as for Filter. Group by lists the fields that make a group (region, customer.tier); with none, all rows are one group.
- Add the values to calculate: a function, the field it works on, and the name of the result. A list path like items[*].qty counts every element, so nested values can be summed.
- One row per group (like SQL GROUP BY) gives a row per group; Sort the result by orders it (-revenue for high to low).
- Every row, with its group's values (like SQL OVER (PARTITION BY … ORDER BY …)) keeps every row and adds the values; window functions — rank, running sum, lag / lead, % of total, ntile — follow “Order within the group”.
- Numbers are added up as numbers; min and max also work on text and dates.

Settings:
- **Result**: One row per group, or every row with its group's values.
- **Group by / Partition by**: Fields that form a group.
- **Values to calculate**: Function, field, name (and an option for join, lag / lead, ntile).
- **Sort / Order within the group**: Fields; -field for descending.
- **At most**: Rows to keep.

Examples: Revenue per region; One row of totals; Distinct counts and nested values; Window: rank and running total per region.

## Aggregate example: Revenue per region

Count, sum and average per region, biggest revenue first.

Steps: Orders → By region → Revenue

The step's settings: `{"type":"aggregate","title":"By region","mode":"group","groupBy":["region"],"orderBy":["-revenue"],"measures":[{"fn":"count","as":"orders"},{"fn":"sum","field":"total","as":"revenue"},{"fn":"avg","field":"total","as":"average"}]}`

## Aggregate example: One row of totals

No group fields: everything is one group. Min and max work on dates too.

Steps: Orders → Totals → Totals

The step's settings: `{"type":"aggregate","title":"Totals","mode":"group","groupBy":[],"measures":[{"fn":"count","as":"orders"},{"fn":"sum","field":"total","as":"revenue"},{"fn":"min","field":"date","as":"first"},{"fn":"max","field":"date","as":"last"},{"fn":"median","field":"total","as":"median"}]}`

## Aggregate example: Distinct counts and nested values

Per customer tier: how many different customers, all units across the nested items, and the SKUs bought.

Steps: Orders → By tier → Tiers

The step's settings: `{"type":"aggregate","title":"By tier","mode":"group","groupBy":["customer.tier"],"measures":[{"fn":"count_distinct","field":"customer.name","as":"customers"},{"fn":"sum","field":"items[*].qty","as":"units"},{"fn":"distinct","field":"items[*].sku","as":"skus"},{"fn":"concat","field":"id","arg":" | ","as":"orders"}]}`

## Aggregate example: Window: rank and running total per region

Every order is kept, with its rank in its region (biggest first), the running total, its % of the region and the previous order's id.

Steps: Orders → Ranked → Ranked

The step's settings: `{"type":"aggregate","title":"Ranked","mode":"window","groupBy":["region"],"orderBy":["-total"],"measures":[{"fn":"rank","as":"rank"},{"fn":"running_sum","field":"total","as":"running"},{"fn":"pct_of_total","field":"total","as":"pct"},{"fn":"lag","field":"id","as":"bigger_order"},{"fn":"sum","field":"total","as":"region_total"}]}`

## Query with SQL (step type sqlquery)

One SQL query over the steps before it: each step whose result is a table (CSV, a JSON array, a Markdown table) is a table named after its id. Joins, groups, sorts and filters in one step, built in (no tool to install); the rows come back as a JSON array for the next steps.

When to use it:
- Join what two steps produced: a tool's rows with a file, a list with its targets.
- Group and total in one statement when a Filter and an Aggregate would take several steps.
- Run a query that answered a question in a Chatflow, as a flow: Make a flow on a saved query (Chats › Memory) builds one around it.

How to use it:
- Add a Transform step, choose Query with SQL and connect the steps it reads into it (every step before it is readable, not only the ones connected).
- Write one SELECT (or WITH … SELECT) in SQLite's SQL. The step ids are the table names: a step sales is FROM sales (lower case; other characters become _). The box lists the tables it can use.
- It only reads: no INSERT, UPDATE or DELETE, one query at a time, 15 seconds at most. It runs in a database of its own, removed afterwards.
- {{…}} is not filled in: the query is the same on every run, so no input can change it. To filter by an input, add a Filter step after it.
- The result is a JSON array of rows (plain numbers stay numbers), at most 1,000. Follow it with JSON array → Markdown table, a chart, a Filter or an Output.
- For files, cloud storage or databases outside the flow, use Data query (DuckDB) instead.

Settings:
- **SQL query**: One read-only SELECT or WITH … SELECT (SQLite).
- **Tables**: The steps before it whose result is a table, by id.

Examples: Revenue against target; A Chatflow's saved query, as a report.

## Query with SQL example: Revenue against target

Two steps give orders (CSV) and targets (JSON); one query joins them, totals per region and says whether each met its target. A Markdown table follows.

Steps: Orders → Targets → Revenue vs. target → Table → Report

The step's settings: `{"type":"transform","op":"sql","title":"Revenue vs. target","template":"SELECT o.region, sum(o.total) AS revenue, t.target,\n       sum(o.total) >= t.target AS met\nFROM orders o JOIN targets t ON t.region = o.region\nGROUP BY o.region, t.target\nORDER BY revenue DESC"}`

## Query with SQL example: A Chatflow's saved query, as a report

What Make a flow builds from a saved query: the Chatflow's setup step (here, sample sales), the query the chat ran, a table and a report. Give it a trigger to have it every Monday.

Steps: Load sales → Query → Table → Report

The step's settings: `{"type":"transform","op":"sql","title":"Query","template":"SELECT region, sum(amount) AS total\nFROM sales\nGROUP BY region\nORDER BY total DESC"}`

## Data query (DuckDB) (step type dataquery)

Queries data with DuckDB SQL: files (CSV, JSON, Parquet, Excel), URLs, S3 and Azure, the previous step's output, and databases (Postgres, MySQL, SQLite, SQL Server, Oracle). One query reads, joins, transforms and aggregates; the rows come back as JSON for the next steps.

When to use it:
- Summarise or join files: CSV exports, JSON from an API, Parquet in a data lake.
- Read a database (read-only) and combine it with a file or an earlier step's result.
- Prepare rows for a chart, a report table or a decision.

How to use it:
- Add a Tool step and choose duckdb_data_query (an admin publishes it to every project from library/tools; Admin › Import a tool file to publish).
- sql is the query. Name the inputs: sources ({"orders": "data/orders.csv"}; globs, s3:// paths, and folders ending in / — every data file under it, sub-folders too, as one table with a filename column, year=2026/ folders as columns), connections ([{"name": "pg", "type": "postgres", "dsn": "…"}], read-only unless "read_only": false), and input: {{input_file}} makes the previous step's output the table input.
- Passwords never go in the flow: give each connection its own as ${DB_<NAME>} ("password": "${DB_SALES}"): Flow Studio asks for it once and keeps it as a secret (Flows › Runs lists them, to save in the keychain for scheduled runs). PGPASSWORD and MYSQL_PWD are read by the drivers when a connection gives none. S3 uses AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY when set, otherwise your AWS profile or SSO; AWS_REGION, and AWS_ENDPOINT_URL for S3-compatible storage (MinIO, R2, Ceph).
- format: json (default; numbers stay numbers), csv or markdown. save_to also writes the whole result to .csv, .json, .jsonl or .parquet, locally or on s3://; save_mode append adds the rows to what the file already holds, so a scheduled flow builds up a history; max_rows (default 1000) caps what the next step gets.
- Extensions (S3, Postgres, Excel, Oracle…) install the first time they are needed. Where the network blocks them, set DUCKDB_EXTENSION_REPOSITORY (a mirror) or DUCKDB_HTTP_PROXY.

Settings:
- **sql**: The DuckDB SQL; several statements run in turn, the last one's rows are the result.
- **sources**: Tables from files, globs, folders (path/), URLs or cloud paths.
- **connections**: Databases to attach: postgres, mysql, sqlite, sqlserver, oracle, duckdb.
- **input**: {{input_file}}: the previous step's output as the table input.
- **format, save_to, save_mode, max_rows**: How the rows come back, where to save all of them (overwrite, or append to accumulate), how many to pass on.
- **extensions**: Extra DuckDB extensions (most load by themselves).

Examples: Summarise a CSV export; Join the previous step's output with a file; Postgres, read-only, password from a secret; Two Postgres databases and Oracle, each with its own password; Kerberos: Oracle and Postgres without passwords; Oracle (needs Oracle Instant Client); Parquet on S3, the whole result saved as CSV; A whole S3 folder as one table; Accumulate results across runs; Query, then a chart.

## Data query (DuckDB) example: Summarise a CSV export

Revenue and order count per region from a CSV file, largest first. The rows feed a Filter, an Aggregate or a chart.

Steps: Revenue by region

The step's settings: `{"type":"tool","title":"Revenue by region","tool":"duckdb_data_query","args":{"sql":"SELECT region, round(sum(total), 2) AS revenue, count(*) AS orders\nFROM orders\nGROUP BY region\nORDER BY revenue DESC","sources":"{\"orders\": \"data/orders.csv\"}"}}`

Result:

[
  {"region": "EU", "revenue": 360.5, "orders": 3},
  {"region": "US", "revenue": 390, "orders": 2},
  {"region": "APAC", "revenue": 212, "orders": 2}
]

## Data query (DuckDB) example: Join the previous step's output with a file

A tool returned this month's targets as JSON; the query joins them with the orders file (input is the step before) and returns a Markdown table for a report.

Steps: Targets → Revenue vs. target

The step's settings: `{"type":"tool","title":"Revenue vs. target","tool":"duckdb_data_query","args":{"sql":"SELECT o.region, sum(o.total) AS revenue, t.target,\n       round(100 * sum(o.total) / t.target) AS pct\nFROM orders o JOIN input t USING (region)\nGROUP BY o.region, t.target\nORDER BY pct DESC","sources":"{\"orders\": \"data/orders.csv\"}","input":"{{input_file}}","format":"markdown"}}`

Result:

| region | revenue | target | pct |
| --- | --- | --- | --- |
| EU | 360.5 | 300 | 120 |
| APAC | 212 | 200 | 106 |
| US | 390 | 450 | 87 |

## Data query (DuckDB) example: Postgres, read-only, password from a secret

The connection is attached read-only; the password comes from the secret PGPASSWORD (Tools › Secrets or the keychain), never from the flow. {{inputs.days}} is an input of the flow.

Inputs: days (text)

Steps: Top customers

The step's settings: `{"type":"tool","title":"Top customers","tool":"duckdb_data_query","args":{"sql":"SELECT c.name, count(*) AS orders, sum(o.amount) AS spent\nFROM pg.public.orders o JOIN pg.public.customers c ON c.id = o.customer_id\nWHERE o.created_at >= now() - INTERVAL {{inputs.days}} DAY\nGROUP BY c.name ORDER BY spent DESC LIMIT 10","connections":"[{\"name\": \"pg\", \"type\": \"postgres\", \"dsn\": \"host=db.internal port=5432 dbname=sales user=reporter\"}]"}}`

Result:

[
  {"name": "Acme GmbH", "orders": 42, "spent": 18250.5},
  {"name": "Northwind", "orders": 31, "spent": 12990},
  {"name": "Globex", "orders": 18, "spent": 9100.25}
]

## Data query (DuckDB) example: Two Postgres databases and Oracle, each with its own password

Any number of connections, each with its own connect string (parts, or a JDBC string) and its own password secret: DB_SALES, DB_CRM and DB_HR are asked for once. One query joins across them.

Steps: Revenue, managers, headcount

The step's settings: `{"type":"tool","title":"Revenue, managers, headcount","tool":"duckdb_data_query","args":{"sql":"SELECT o.region, sum(o.total) AS revenue, r.manager, h.headcount\nFROM sales.public.orders o\nJOIN crm.crm.regions r USING (region)\nJOIN hr.HR.REGION_HEADCOUNT h ON h.REGION = o.region\nGROUP BY ALL ORDER BY revenue DESC","connections":"[{\"name\": \"sales\", \"type\": \"postgres\", \"host\": \"pg1.internal\", \"database\": \"sales\", \"user\": \"reporter\", \"password\": \"${DB_SALES}\"},\n {\"name\": \"crm\", \"type\": \"postgres\", \"dsn\": \"jdbc:postgresql://pg2.internal:5432/crm\", \"user\": \"reporter\", \"password\": \"${DB_CRM}\"},\n {\"name\": \"hr\", \"type\": \"oracle\", \"dsn\": \"jd…`

Result:

[
  {"region": "EU", "revenue": 320.5, "manager": "Ana", "headcount": 42},
  {"region": "US", "revenue": 80, "manager": "Bob", "headcount": 17}
]

## Data query (DuckDB) example: Kerberos: Oracle and Postgres without passwords

auth kerberos logs in with a Kerberos ticket (here from a service keytab, for scheduled runs). Oracle is attached live as /@service; DuckDB's Postgres driver has no Kerberos, so the Postgres tables listed in tables are read with psql and queried as sales.public.orders.

Steps: Headcount and revenue

The step's settings: `{"type":"tool","title":"Headcount and revenue","tool":"duckdb_data_query","args":{"sql":"SELECT h.REGION AS region, h.HEADCOUNT AS headcount, sum(o.total) AS revenue\nFROM hr.HR.REGION_HEADCOUNT h\nJOIN sales.public.orders o ON o.region = h.REGION\nGROUP BY ALL ORDER BY revenue DESC","connections":"[{\"name\": \"hr\", \"type\": \"oracle\", \"auth\": \"kerberos\", \"host\": \"ora1.corp\", \"service\": \"HRPDB\", \"keytab\": \"/etc/security/reporting.keytab\", \"principal\": \"reporting@CORP.EXAMPLE\"},\n {\"name\": \"sales\", \"type\": \"postgres\", \"auth\": \"kerberos\", \"host\": \"pg1.corp\", \"database\": \"sales\", \"user\": \"reporting\", \"keytab\": \"/etc/security/reporting.keytab\",…`

Result:

[
  {"region": "EU", "headcount": 42, "revenue": 320.5},
  {"region": "US", "headcount": 17, "revenue": 80}
]

## Data query (DuckDB) example: Oracle (needs Oracle Instant Client)

The oracle community extension installs by itself; the machine needs Oracle Instant Client (19c, 21c or 23ai). ${ORACLE_PASSWORD} in the dsn is filled from that secret.

Steps: Open invoices

The step's settings: `{"type":"tool","title":"Open invoices","tool":"duckdb_data_query","args":{"sql":"SELECT status, count(*) AS invoices, sum(amount) AS total\nFROM ora.FIN.INVOICES\nWHERE status <> 'PAID'\nGROUP BY status","connections":"[{\"name\": \"ora\", \"type\": \"oracle\", \"dsn\": \"user=REPORTER password=${ORACLE_PASSWORD} dbq=//ora.internal:1521/FINPDB\"}]"}}`

Result:

[
  {"status": "OPEN", "invoices": 128, "total": 412900},
  {"status": "OVERDUE", "invoices": 17, "total": 58210.4}
]

## Data query (DuckDB) example: Parquet on S3, the whole result saved as CSV

A glob over a month of Parquet files in S3 (your AWS profile or SSO signs the requests). save_to writes every row to a CSV file; the next step gets the first 100 (max_rows).

Steps: Errors by service

The step's settings: `{"type":"tool","title":"Errors by service","tool":"duckdb_data_query","args":{"sql":"SELECT service, date_trunc('day', ts) AS day, count(*) AS errors\nFROM events\nWHERE level = 'ERROR'\nGROUP BY ALL ORDER BY day, errors DESC","sources":"{\"events\": \"s3://acme-logs/2026/11/*.parquet\"}","save_to":"out/errors-by-service.csv","max_rows":"100"}}`

Result:

[
  {"service": "billing", "day": "2026-11-01T00:00:00.000Z", "errors": 214},
  {"service": "orders", "day": "2026-11-01T00:00:00.000Z", "errors": 97}
]

## Data query (DuckDB) example: A whole S3 folder as one table

A source ending in / reads every Parquet, CSV and JSON file under the prefix (sub-folders too) as one table: columns are matched by name, filename says which file a row came from, and hive folders such as region=eu/ become columns.

Steps: Events by region

The step's settings: `{"type":"tool","title":"Events by region","tool":"duckdb_data_query","args":{"sql":"SELECT region, count(*) AS events, count(DISTINCT filename) AS files\nFROM events\nGROUP BY region ORDER BY events DESC","sources":"{\"events\": \"s3://acme-lake/events/\"}"}}`

Result:

[
  {"region": "eu", "events": 182344, "files": 31},
  {"region": "us", "events": 97012, "files": 31}
]

## Data query (DuckDB) example: Accumulate results across runs

Each run adds today's totals to one Parquet file on S3 (save_mode append), then a second query reads the whole history. Schedule the flow to build it up day by day; a new column in a later run is added, earlier rows get null.

Steps: Add today's totals → The last 7 days

The step's settings: `{"type":"tool","title":"The last 7 days","tool":"duckdb_data_query","args":{"sql":"SELECT day, sum(errors) AS errors\nFROM read_parquet('s3://acme-reports/errors-history.parquet')\nWHERE day > current_date - 7\nGROUP BY day ORDER BY day"}}`

Result:

[
  {"day": "2026-11-20", "errors": 311},
  {"day": "2026-11-21", "errors": 287},
  {"day": "2026-11-22", "errors": 254}
]

## Data query (DuckDB) example: Query, then a chart

The query's rows go straight into a Visualization step (builtin:chart) that reads {{revenue.buffer_output}}.

Steps: Revenue by month → Revenue chart

The step's settings: `{"type":"tool","title":"Revenue by month","tool":"duckdb_data_query","args":{"sql":"SELECT strftime(order_date, '%Y-%m') AS month, region, sum(total) AS revenue\nFROM read_csv('data/orders-*.csv')\nGROUP BY ALL ORDER BY month"}}`

Result:

[
  {"month": "2026-09", "region": "EU", "revenue": 18200},
  {"month": "2026-10", "region": "EU", "revenue": 21450},
  {"month": "2026-11", "region": "EU", "revenue": 19900}
]

## Visualization (step type visualization)

Draws data as a chart: bar, horizontal bar, stacked bar, line, multi-line, area, stacked area, scatter, pie, donut, heatmap, KPI tiles, gauges, bullet charts or sparklines, from the rows a tool, a query or an Aggregate returned. It is a tool step with the built-in chart tool (builtin:chart); the chart shows as a picture, with Export PNG.

When to use it:
- Show the rows a tool or a query returned as a bar chart (test results by suite, revenue by region).
- Show a trend over time as a line, one line per series (orders per month by region).
- Show shares of a whole as a pie or donut (failures by cause, spend by team).
- Find patterns: a scatter of two numbers (size against defects), a heatmap of a grid (failed builds by day and hour).
- Show headline numbers against last period or a target: KPI tiles, gauges (SLOs, utilisation) or bullet charts (progress to target).
- Show many small trends at once: sparklines, a line per service, region or metric.
- Save a chart as SVG and PNG for a report, an email or a slide.

How to use it:
- Add a Tool step and choose builtin:chart (in the Charts group). Its parameters show as fields; fill them with text and variables, such as {{<step id>.buffer_output}} for an earlier step's rows.
- builtin:chart takes rows (a JSON array of objects) with x (the label field) and y (the number fields; empty: every number field), or labels and series. type: bar, line, multiline or stacked_bar. It saves the chart in out/charts (or path) and returns it as SVG, shown as a picture with Export PNG; format png or both also saves a PNG.
- pie and donut draw the first series, a slice per label, with the share on each slice and the values in the legend (a donut shows the total in its hole). hbar puts the labels down the side, for long names. scatter needs numbers on x: name the x field. heatmap takes rows with x (the columns), y (the rows) and value (repeated cells are added up).
- kpi, gauge and bullet show each label's value; a second y field (last month, the target) is what it is compared with: the change in % on a tile, a target mark on a gauge or bullet. bands are the thresholds between bad, so-so and good ([90, 98]); lower_is_better turns them round (latency, cost); unit is written with the values ($, %, " ms").
- sparklines: a small line per series with its last value and its change since the first; from long rows, x (the points), y (the field naming each line) and value.
- show_values writes each value on its bar, point, slice or cell, so a PNG reads without the grid.
- Connect an Output step with HTML format to put the chart on a page of its own, saved where you like.

Settings:
- **type**: bar, hbar, stacked_bar, line or multiline, area, stacked_area, scatter, pie, donut, heatmap, kpi, gauge, bullet, sparklines.
- **bands, lower_is_better, unit, min, max**: kpi, gauge, bullet: thresholds, which way is good, the unit, the scale.
- **show_values**: Write each value on the chart.
- **value**: heatmap with rows: the number field (y is the row field).
- **rows, x, y**: The data as a JSON array of objects, the label field, and the number field(s).
- **labels, series / data**: Or the labels and the series ([{name, values}]), or both in one JSON object.
- **title, x_label, y_label**: The chart's title and axis captions.
- **format, path**: svg (default), png or both; where to save (default out/charts).

Examples: Bar chart: test results by suite; Multi-line chart: orders per month by region; Donut: failures by cause; Horizontal bars with values: the slowest tests; Scatter: file size against defects; Heatmap: failed builds by day and hour; Totals by region, saved as PNG too; A chart on its own page (Output, HTML); KPI tiles: this month against last month; Gauges: SLOs against their targets; Bullet chart: latency against its budget; Sparklines: a trend per service.

## Visualization example: Bar chart: test results by suite

Rows from a test run become a grouped bar chart: x is the label field, and every number field (passed, failed) is a bar colour.

Steps: Test results → Results chart

The step's settings: `{"type":"tool","title":"Results chart","tool":"builtin:chart","args":{"type":"bar","title":"Test results by suite","rows":"{{suites.buffer_output}}","x":"suite"}}`

## Visualization example: Multi-line chart: orders per month by region

One line per region: y names the series to draw, x_label and y_label caption the axes.

Steps: Orders by month → Orders trend

The step's settings: `{"type":"tool","title":"Orders trend","tool":"builtin:chart","args":{"type":"multiline","title":"Orders per month","rows":"{{orders.buffer_output}}","x":"month","y":"EU, US, APAC","x_label":"Month","y_label":"Orders"}}`

## Visualization example: Donut: failures by cause

Shares of a whole: one slice per cause, the share on each slice, the count and share in the legend, the total in the middle.

Steps: Failures by cause → Causes donut

The step's settings: `{"type":"tool","title":"Causes donut","tool":"builtin:chart","args":{"type":"donut","title":"Failures by cause","rows":"{{causes.buffer_output}}","x":"cause","y":"n","y_label":"failures"}}`

## Visualization example: Horizontal bars with values: the slowest tests

Long names read best down the side; show_values writes each duration at the end of its bar.

Steps: Slowest tests → Slowest tests chart

The step's settings: `{"type":"tool","title":"Slowest tests chart","tool":"builtin:chart","args":{"type":"hbar","title":"Slowest tests (s)","rows":"{{slow.buffer_output}}","x":"test","show_values":"true"}}`

## Visualization example: Scatter: file size against defects

Two numbers per row: x is lines of code, y the defects found; each point is a file.

Steps: Files → Size vs. defects

The step's settings: `{"type":"tool","title":"Size vs. defects","tool":"builtin:chart","args":{"type":"scatter","title":"File size vs. defects","rows":"{{files.buffer_output}}","x":"loc","y":"defects","x_label":"Lines of code","y_label":"Defects"}}`

## Visualization example: Heatmap: failed builds by day and hour

x is the columns (hour), y the rows (day), value the number; darker is more. Rows for the same cell are added up.

Steps: Failed builds → Failures heatmap

The step's settings: `{"type":"tool","title":"Failures heatmap","tool":"builtin:chart","args":{"type":"heatmap","title":"Failed builds","rows":"{{builds.buffer_output}}","x":"hour","y":"day","value":"fails","show_values":"true"}}`

## Visualization example: Totals by region, saved as PNG too

Rows that an Aggregate step (or a query) returns, one per region, become a bar chart; with format both a PNG is saved next to the SVG, for an email or a slide.

Steps: Totals by region → Region chart

The step's settings: `{"type":"tool","title":"Region chart","tool":"builtin:chart","args":{"type":"bar","title":"Revenue by region","rows":"{{totals.buffer_output}}","x":"region","y":"revenue","format":"both","path":"out/charts/revenue-by-region"}}`

## Visualization example: A chart on its own page (Output, HTML)

labels and series given as one JSON object (data). The chart step's SVG then goes into an Output step with HTML format: a page with the chart, saved as out/burn-up.html and shown in the run (with Export PNG).

Steps: Sprint → Burn-up chart → Burn-up (html)

The step's settings: `{"type":"tool","title":"Burn-up chart","tool":"builtin:chart","args":{"type":"line","title":"Sprint burn-up","data":"{{sprint.buffer_output}}"}}`

## Visualization example: KPI tiles: this month against last month

A tile per metric: the value, and the change against the second y field (last month), green when it is better. lower_is_better would make a fall green (costs, refunds).

Steps: Metrics → KPI tiles

The step's settings: `{"type":"tool","title":"KPI tiles","tool":"builtin:chart","args":{"type":"kpi","title":"November","rows":"{{kpis.buffer_output}}","x":"metric","y":"[\"now\", \"last_month\"]"}}`

## Visualization example: Gauges: SLOs against their targets

A half dial per SLO: the arc is the value, coloured by bands (below 90 bad, 90 to 98 so-so, above good), the mark is the target.

Steps: SLOs → SLO gauges

The step's settings: `{"type":"tool","title":"SLO gauges","tool":"builtin:chart","args":{"type":"gauge","title":"SLOs","unit":"%","bands":"[90, 98]","rows":"{{slo.buffer_output}}","x":"slo","y":"[\"value\", \"target\"]"}}`

## Visualization example: Bullet chart: latency against its budget

A bar per endpoint over green / amber / red zones, the budget as a mark. lower_is_better: under 200 ms is good.

Steps: p95 latency → Latency bullets

The step's settings: `{"type":"tool","title":"Latency bullets","tool":"builtin:chart","args":{"type":"bullet","title":"p95 latency","unit":" ms","bands":"[200, 400]","lower_is_better":"true","rows":"{{lat.buffer_output}}","x":"endpoint","y":"[\"p95\", \"budget\"]"}}`

## Visualization example: Sparklines: a trend per service

Long rows (day, service, errors) become a small line per service with its last value and change; lower_is_better makes a rise red.

Steps: Errors per day → Error trends

The step's settings: `{"type":"tool","title":"Error trends","tool":"builtin:chart","args":{"type":"sparklines","title":"Errors this week","rows":"{{errs.buffer_output}}","x":"day","y":"service","value":"errors","lower_is_better":"true"}}`

## Formatted table (step type formattedtable)

Turns rows (a query's or a tool's JSON) into a formatted HTML table: chosen columns with labels, numbers, currency, percent, dates, bytes and durations formatted, sorted, with a totals row, cells coloured by thresholds or rules, data bars and sparklines. A tool step with builtin:table; saved under out/tables and shown in Flow Studio (opened in a browser, its headers sort).

When to use it:
- A report needs the rows themselves, readable: money as money, shares as %, the worst ones red.
- Show a ranking with data bars (revenue by customer) or a trend per row (a sparkline of the last 30 days).
- Put a table on a Dashboard next to charts, or send it as Markdown (format markdown).

How to use it:
- Add the Formatted table step (or a Tool step with builtin:table) and set rows to an earlier step's output: {{<step id>.buffer_output}}.
- columns picks and orders the columns: names ("region, revenue"), or objects: {"field": "revenue", "label": "Revenue", "format": "currency", "decimals": 0}. Without columns every field shows, its format guessed.
- Formats: number, integer, percent (0.25 or 25 → 25%), currency (unit $ by default), date, datetime, bytes, duration_ms, bar (a data bar), sparkline (a list of numbers, e.g. DuckDB list()), json, text.
- Colours: bands on a number column ([0.2, 0.3]: below red, between amber, above green; lower_is_better turns them round), or rules: [{"op": ">", "value": 300, "color": "bad"}] (good, warn, bad, info or #hex; "row": true colours the row).
- sort: a field, -field for largest first. totals: true sums the number columns, or {"orders": "sum", "margin": "avg"}.

Settings:
- **rows**: The data: a JSON array of objects.
- **columns**: Which columns, in order, and how each looks.
- **sort, totals**: The order, and a totals row.
- **title, caption**: Above the table.
- **formats**: A shortcut: {"field": "format"}.
- **max_rows, format, path**: How many rows (default 500); html or markdown; where to save.

Examples: Regions: currency, data bars, colours and a sparkline; Failed tests, the failing rows red.

## Formatted table example: Regions: currency, data bars, colours and a sparkline

Revenue as currency, orders as data bars, margin coloured by bands, p95 red over 300 ms, and the orders per day as a sparkline; largest revenue first, with totals.

Steps: By region → Regions table

The step's settings: `{"type":"tool","title":"Regions table","tool":"builtin:table","args":{"title":"Regions","caption":"November, month to date","rows":"{{regions.buffer_output}}","sort":"-revenue","totals":"true","columns":"[\"region\", {\"field\": \"revenue\", \"format\": \"currency\", \"decimals\": 0}, {\"field\": \"orders\", \"format\": \"bar\"}, {\"field\": \"margin\", \"format\": \"percent\", \"bands\": [0.2, 0.3]}, {\"field\": \"p95_ms\", \"label\": \"p95\", \"format\": \"duration_ms\", \"rules\": [{\"op\": \">\", \"value\": 300, \"color\": \"bad\"}]}, {\"field\": \"per_day\", \"label\": \"Orders / day\", \"format\": \"sparkline\"}]"}}`

## Formatted table example: Failed tests, the failing rows red

Every field, formats guessed; a rule colours the whole row when status is failed.

Steps: Test results → Results table

The step's settings: `{"type":"tool","title":"Results table","tool":"builtin:table","args":{"title":"Test results","rows":"{{tests.buffer_output}}","columns":"[\"test\", {\"field\": \"status\", \"rules\": [{\"op\": \"=\", \"value\": \"failed\", \"color\": \"bad\", \"row\": true}]}, {\"field\": \"ms\", \"label\": \"Time\", \"format\": \"duration_ms\"}]"}}`

## JSON report (step type jsonreport)

Turns any JSON array into a well-presented report, saved as both an HTML page and a Markdown file (out/reports). It reads the data's shape: records with a few fields become a table (nested objects as columns like customer.name, lists of values as tags, lists of records as a count that opens a small table), records with many fields become cards, plain values a numbered list, and a single object (a config, an API response) a document: its fields, then each nested object as a section and each list of records as a table. In Flow Studio the page takes the app's own colours, light or dark.

When to use it:
- An API, a query or an AI step gave JSON and you want it readable without describing every column.
- The JSON is nested (orders with a customer and lines) or wide (records with many fields).
- You need the same result as an HTML page to share and as Markdown for a wiki, a PR or Confluence.

How to use it:
- Add the JSON report step (or a Tool step with builtin:json_report) and set json to an earlier step's output: {{<step id>.buffer_output}}.
- Give it a title, and an intro line if it helps. Every field shows, in the order the JSON has them; columns picks and labels them: "name, customer.email as Email, total".
- layout: auto (a table, cards past 10 fields, a document for a single object), table, cards or document. flatten: how many levels of nested objects become columns (default 2: customer.address.city; deeper ones show their JSON).
- In the Markdown, each record's list of records is a small table under the main one. The plain fields beside a list (total, page) show as facts over it. format markdown returns the Markdown instead of the page; both files are saved either way.
- Use Formatted table instead when you need number formats, colours by thresholds, totals or sparklines on flat rows.

Settings:
- **json**: The data: any JSON array, or an object holding one (items, rows, data…).
- **title, intro**: Above the report.
- **columns**: Which fields, in order, with labels (optional).
- **layout**: auto, table, cards or document.
- **flatten**: Levels of nested objects made columns (0–4, default 2).
- **max_rows, format, path**: How many records (default 500); what it returns (html or markdown); where to save.

Examples: Orders with a customer and lines; One document: a service's settings; A plain list.

## JSON report example: Orders with a customer and lines

Nested objects become columns (Customer name, Customer city), the lines open as a small table, tags show as chips, paid as Yes/No.

Steps: Orders → Orders report

The step's settings: `{"type":"tool","title":"Orders report","tool":"builtin:json_report","args":{"title":"Orders","intro":"This week's orders.","json":"{{orders.buffer_output}}"}}`

## JSON report example: One document: a service's settings

A single object is laid out as a document: its fields, then Owner and its Lead as sections, and the endpoints as a table.

Steps: Service settings → Service report

The step's settings: `{"type":"tool","title":"Service report","tool":"builtin:json_report","args":{"title":"Orders service","json":"{{svc.buffer_output}}"}}`

## JSON report example: A plain list

A list of values (not records) becomes a numbered list.

Steps: Names → Failing tests

The step's settings: `{"type":"tool","title":"Failing tests","tool":"builtin:json_report","args":{"title":"Failing tests","json":"{{names.buffer_output}}"}}`

## Dashboard (step type dashboard)

Puts several results on one HTML page: charts, formatted tables, JSON rows (shown as a table), Markdown and text, in a grid under a title, an intro and when it was made. A tool step with builtin:dashboard; saved under out/dashboards and shown in Flow Studio.

When to use it:
- A weekly or daily report: KPI tiles, a trend, a table and a few notes on one page.
- Bring the results of a flow's branches together for a person to read.
- Run it on a schedule so the latest page is always in out/dashboards.

How to use it:
- Connect the steps to show into the Dashboard step, then set panel_1 … panel_8 to their outputs: {{<step id>.buffer_output}}.
- Charts and formatted tables show their own titles; titles names the others, in order, separated by | (leave a place empty to keep a panel's own).
- columns: panels per row (default 2). wide: the panels that take a whole row ([3]); a wide table does by itself.
- intro is Markdown under the title, e.g. what the page shows and for whom. path saves it where you like (the default has the time in its name, so each run keeps its page).

Settings:
- **panel_1 … panel_8**: Earlier steps' outputs.
- **title, intro**: The page's title and an introduction (Markdown).
- **titles**: Panel titles, separated by |.
- **columns, wide**: The grid: panels per row, and the panels that take a whole row.
- **path**: Where to save the page.

Examples: A sales page: tiles, a table and notes.

## Dashboard example: A sales page: tiles, a table and notes

KPI tiles and a formatted table are drawn from the same rows, then the dashboard puts them on one page with the notes.

Steps: Sales → Notes → Revenue tiles → Sales table → Sales dashboard

The step's settings: `{"type":"tool","title":"Sales dashboard","tool":"builtin:dashboard","args":{"title":"Sales — November","intro":"Month to date, by region.","panel_1":"{{tiles.buffer_output}}","panel_2":"{{table.buffer_output}}","panel_3":"{{notes.buffer_output}}","titles":"||Notes","wide":"[1]"}}`

## Presentation (step type presentation)

Makes a slide deck: one HTML page in a style you pick, saved under out/presentations. Flow Studio shows every slide on one scrolling page; opened in a browser, Present (or P) shows one at a time, moved with the arrow keys, and printing or saving as PDF gives a slide per page. A tool step with builtin:presentation.

When to use it:
- Turn a flow's results into slides for a meeting: the numbers, a chart, a table and what to do next.
- Let an AI step write the deck as Markdown, then lay it out here in your style.
- Run it on a schedule so this week's deck is ready before the review.

How to use it:
- Give slides (a list) or markdown (slides separated by a line of ---). A slide's layout follows from what it holds: a title alone is a statement; text or bullets, cards, stats, a quote, a picture, or a panel with an earlier step's chart or table.
- Put an earlier chart or table on a slide with panel: {{<step id>.buffer_output}}. A chart is redrawn in the deck's colours. With text or bullets on the same slide, the words go on the left and the panel on the right.
- image is a picture file of the project (written into the page) or an https link; image_at puts it right, left or full (behind the slide). columns takes two or three, each with its own title, text, bullets, cards, stats, panel or image.
- Pick the style in the step's settings: studio, midnight, plain, or one of your own (a small .json file in the folder the picker names). accent gives any style another accent colour.
- Slides do not scroll and nothing shrinks. When a slide holds too much, the result says which one, under the slide: split it.

Settings:
- **slides, markdown**: The slides: a list, or Markdown with --- between slides.
- **title, subtitle**: The deck's title and the line under it: its opening slide.
- **style, accent**: The look, and another accent colour for it (#d4002a).
- **size**: 16:9 (default) or 4:3.
- **embed_fonts, web_fonts**: The style's typefaces: written into the page (default), or linked from Google Fonts.
- **path**: Where to save the page.

Examples: A review deck: numbers, a chart and the next step; A deck written as Markdown.

## Presentation example: A review deck: numbers, a chart and the next step

The chart is drawn from the same rows, then the deck puts the numbers, the chart beside what it shows, and the next step on four slides.

Steps: Sales → Revenue chart → Review deck

The step's settings: `{"type":"tool","title":"Review deck","tool":"builtin:presentation","args":{"title":"Sales review","subtitle":"November, month to date","style":"studio","slides":"[{\"eyebrow\": \"In numbers\", \"title\": \"Revenue is up in two of three regions\", \"stats\": [{\"value\": \"$391k\", \"label\": \"revenue\"}, {\"value\": \"+13%\", \"label\": \"EU on last month\"}, {\"value\": \"2,882\", \"label\": \"orders\"}], \"source\": \"Source: orders database\"}, {\"title\": \"Revenue by region\", \"bullets\": [\"**EU** leads for the third month\", \"**US** is down: two large customers paused\", \"**APAC** keeps growing\"], \"panel\": \"{{chart.buffer_output}}\"}, {\"title\": \"Next: win back the two pause…`

## Presentation example: A deck written as Markdown

Markdown is what an AI step writes most easily: a heading per slide, --- between slides, Notes: for what to say.

Steps: Draft → Deck

The step's settings: `{"type":"tool","title":"Deck","tool":"builtin:presentation","args":{"style":"midnight","markdown":"{{draft.buffer_output}}"}}`

## Chat (Chatflows) (step type chat)

Makes the flow a Chatflow: people chat with it on the Chats screen. The steps before the Chat step set up a session once (load data, gather documents); each path after it is a tool the chat's AI runs only when a question needs it. Sessions keep their data and their conversation, so follow-up questions do not load anything again.

When to use it:
- People ask many questions about the same data: sales numbers, a runbook, an incident's logs.
- Some questions need fresh work (a query, a chart, a web page) and most do not.
- The data needs secrets or settings the person chatting should never see.

How to use it:
- Add a Chat step after the steps that load what a session needs; connect the Inputs step (directly or through them) into it.
- Connect steps after the Chat step: each path out of it is one tool, named after its first step. Leave a tool's fields empty for the AI to fill from the question, or set them; {{chat.message}} is what the AI passes on, {{chat.result}} the rows of the chat's last data query (as JSON: a chart or a table of what it just worked out), {{session.<step id>}} a setup step's result.
- In the Chat step: the instructions (what the assistant is for), starter questions, a model and a cost limit per session; and the Chatflow's environment: variables (values) and secrets (names only: their values come from the keychain or are asked for once, and never show in the chat).
- Keep the chat on topic in its instructions: say what it answers, that it should decline other questions in a sentence and offer ones it can answer, and that it should ask one short question when a question is unclear (the examples below do).
- Any field can read them: {{env.NAME}} for a variable (the environment's value of the same name wins), {{project_secret.NAME}} for a secret kept encrypted in the project, {{keychain.NAME}} for one in your computer's keychain (both set in Settings › Secrets, looked up when a session starts, hidden everywhere; keep them out of what the AI reads).
- Chat on the Chats screen: + New session asks for the inputs and runs the setup once. Tools that only read run at once; anything that writes asks you first. /refresh runs the setup again, /data and /steps show what the session holds and can run.
- A Chatflow remembers, from one session to the next (this project, this computer): preferences you state (a “Remember:” chip under the answer: Keep or Not this), arguments and questions used before (one-click in the start form and as starters), what earlier sessions found and left open (“Left open last time”), and the queries that answered a question (saved queries).
- Typing a question like one a saved query answered offers “Run it, no AI”: the query runs on this session's data, with no AI call. A saved query that stops working is marked “needs a check” and not offered again until it works.
- Chats › Memory (in the panel) lists it all: search it, pin, edit or forget an item, open the session it came from. On a saved query, Make a flow builds a flow from it (see Query with SQL); on a preference, Use in all Chatflows applies it to every Chatflow of the project. /memory lists it in the chat; /forget <words> forgets what matches.
- A new preference that differs from an earlier one (€ and $, include and leave out, April and July) asks which one wins; until you choose, the newer one is used. In Memory, Export saves everything as a Markdown file, Forget everything… deletes it, and “Remember this Chatflow's sessions” turns memory off for the Chatflow (nothing learned or sent; what it holds stays).

Settings:
- **instructions**: What the assistant is for and how it answers.
- **starters**: Questions shown on an empty session.
- **model, costLimit**: The model, and a cost limit per session (USD).
- **vars, secrets**: The Chatflow's environment, given to every step a session runs.

Examples: Chat about sales rows, with a chart tool; Docs Q&A that looks up a live page.

## Chat (Chatflows) example: Chat about sales rows, with a chart tool

The setup loads the rows once. The chart draws {{chat.result}}, the rows of the chat's last query, so the AI totals first (revenue per region) and then charts; its type and fields are left empty, so the AI fills them from the question ("chart revenue by region").

Steps: Sales rows → Sales assistant → Draw a chart

The step's settings: `{"type":"chat","title":"Sales assistant","instructions":"You answer questions about these orders. Show numbers in tables; draw a chart when asked: query the numbers to chart first (for example one row per region with its total), then run Draw a chart, which draws your last query's rows.\n\nStay on topic: only answer questions about these orders. If a question is unrelated (general knowledge, coding, other data), say in one sentence that this chat only covers these orders, and offer two questions you can answer as the follow-ups.\n\nAsk when unclear: if a question could mean different things (which measure, period, region or customer), ask one short clarifying question instead of guessing, an…`

Result:

🧑 Which region has the most revenue?
🤖 US: 390.00 over 2 orders (one of them closed), then EU with 360.50 over 3.

🧑 Chart revenue by region
🤖 ▸ ran Query the session data (revenue per region)
   ▸ ran Draw a chart · 0.2 s  (bar · x region · y revenue)
   [the chart, with Export PNG]

## Chat (Chatflows) example: Docs Q&A that looks up a live page

Most questions are answered from a document loaded once per session (a runbook). For what a document cannot know — is a provider down right now? — the runbook lists the pages to check, and the chat fetches one only when a question needs it. Fetch a page's address is left empty, so the AI fills it, from the runbook's links.

Steps: Runbook → Runbook help → Fetch a page

The step's settings: `{"type":"chat","title":"Runbook help","instructions":"Answer from the runbook and quote the command to run.\n\nFor something the runbook cannot know (is Stripe or GitHub having problems right now?), run Fetch a page with the address the runbook gives for it, and say which page you read. Only fetch addresses written in the runbook: never guess one.\n\nStay on topic: if a question is not about running or fixing this service, say so in one sentence and offer two questions you can answer as the follow-ups. If a question is unclear (which environment, which error), ask one short clarifying question first.","starters":["How do I restart the invoice worker?","Is Stripe having problems right now?"]}`

Result:

🧑 How do I restart the invoice worker?
🤖 Run `svc restart invoices` (Billing runbook). Nothing fetched: the runbook covers it.

🧑 Is Stripe having problems right now?
🤖 ▸ ran Fetch a page · 1.1 s  (url: https://status.stripe.com, the address in the runbook)
   Stripe's status page says all systems are operational. If invoices still fail, page #billing-oncall.

## Output (step type output)

The end of a path: formats the result as Markdown, text, HTML, CSV or JSON, then saves it, passes it to a tool, copies it or shows it.

When to use it:
- Save a report into the project (out/report-{{date}}.md).
- Turn JSON rows into a CSV file, or an HTML or Markdown table.
- Show the result in Flows › Runs, or copy it to the clipboard.

How to use it:
- Choose the format. Content is converted: a JSON array becomes a CSV table, Markdown becomes HTML, and so on.
- A list of records (a JSON array of objects, or an object holding one, like a Gather's {"rows": [...]}) becomes a table in HTML and Markdown, its columns in the order the JSON has them; other JSON stays a code block. To choose or rename the columns, put a Transform › JSON array → HTML table (or → Markdown table) before it.
- Content (optional) is a template; empty uses the output of the steps connected into it.
- Actions: Save (a project path; variables allowed), Call a tool with the content ({{output}}), Copy to the clipboard, Show in the run.
- Each Output appears in Flows › Runs with its saved files; a flow can have several outputs.

Settings:
- **Format**: md, txt, html, csv or json.
- **Content**: A template; empty: the connected output.
- **Actions**: Save, call a tool, copy, show.

Examples: Save a Markdown report; JSON rows as CSV; Gathered rows as an HTML table; Markdown shown as HTML.

## Output example: Save a Markdown report

The content template adds a heading; Save writes it to out/report-<date>.md.

Steps: Summary → Report (md)

The step's settings: `{"type":"output","title":"Report (md)","format":"md","template":"# Weekly report ({{date}})\n\n{{summary.buffer_output}}","actions":[{"type":"save","path":"out/report-{{date}}.md"},{"type":"show"}]}`

## Output example: JSON rows as CSV

A JSON array of objects becomes a CSV table with a header.

Steps: Stock → Stock (csv)

The step's settings: `{"type":"output","title":"Stock (csv)","format":"csv","actions":[{"type":"save","path":"out/stock.csv"},{"type":"show"}]}`

## Output example: Gathered rows as an HTML table

The rows a Gather collects ({"rows": [...]}) are saved as an HTML page with a table: one row per record, the columns in the order the JSON has them, nested values as compact JSON. The run view shows the same table.

Steps: Gathered rows → Orders (html)

The step's settings: `{"type":"output","title":"Orders (html)","format":"html","actions":[{"type":"save","path":"out/orders-{{date}}.html"},{"type":"show"}]}`

## Output example: Markdown shown as HTML

The result is converted to HTML and shown in the run.

Steps: Notes → Notes (html)

The step's settings: `{"type":"output","title":"Notes (html)","format":"html","actions":[{"type":"show"}]}`
