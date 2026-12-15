# Tools

A **tool** is something the AI and flows can run: a script, a command, an
API call. Tools have parameters, an output (often JSON with a declared
shape) and are tested before use.

## Categories

Every tool belongs to one of four categories; the Tools screen, the Flow
designer's palette and the Start page's + menu group tools by them.

- **Connectors** reach systems outside the project to **fetch or post
  data**: web pages, APIs (Jira, GitHub, a CRM), databases (Postgres,
  MySQL, Snowflake, BigQuery…), files in S3. Built in: `fetch_webpage`,
  `http_request`, `query_data`, `notify`.
- **Data transformers** turn data into another form: a diagram into text
  or text into a diagram, Markdown into HTML, rows into a table, chart or
  document. Built in: `chart`, `table`, `dashboard`, `presentation`,
  `json_report`,
  `export_doc`, `file_compare`, `jsonata` (a JSONata expression on JSON:
  exact totals, lists and shapes — the AI uses it in chats on large tool
  results; flows have Transform › JSONata).
- **Knowledge** finds and reads what the project knows: files, docs,
  knowledge bases, the Workflow Studio guide. Built in: `read_file`,
  `list_directory`, `file_search`, `text_search`, `find_usages`, `git`,
  `app_guide`.
- **Actions** change the workspace or run something: edit files, run
  commands and tests.

A project tool's category is worked out from its name, description and
parameters ("orders-db: runs SQL on Postgres" is a Connector); change it
on the tool's page (Category, next to Tags). Built-in tools' categories
are fixed. A category is a label: it does not change what a tool may do
or its approval.

## Kinds

- **Project tools** (Tools screen): made by you or the AI (Node.js, Go,
  Java or Bash), saved in `.codegen/extensions.json`. A tool must be
  **approved** before agents or flows can run it; editing it withdraws
  approval. **Test with AI** checks it; **Fix with AI** repairs a failing
  test.
- **Built-in tools** (compiled into the app, read-only to change):
  read and search files (`read_file`, `list_directory`, `file_search`,
  `text_search`, `find_usages`, `git`), edit (`create_file`,
  `edit_file`, `move_path`, `delete_path`), run (`run_command`,
  `test_runner`), web (`fetch_webpage`, `http_request`), data
  (`query_data`), charts and reports (`chart`, `table`, `dashboard`,
  `presentation`, `json_report`, `export_doc`), `notify`, `ask_user`, `app_guide`,
  `find_tools` (the index of every tool the AI can call).
- **Managed tools**: published by an admin for everyone; read-only.
- **Copilot CLI extensions** loaded into a project become project tools.

## Secrets

A tool that needs a password or token names it; the value comes from the
keychain, the environment, or is asked once. It is never saved in the
tool or shown to the AI, and is redacted from outputs.

## Example: a database tool

A tool `orders-db` (Node.js) with parameter `sql`, which runs a read-only
query against Postgres using `PG_URL` (a secret) and prints JSON rows.
Approve and test it, then use it in a flow step or connect it to a chat.

## How the AI finds tools

The AI does not get every tool's full description on every turn: that
would cost thousands of tokens each time. Workflow Studio's MCP server
(agentbridge) lists a **core set** with their arguments — `read_file`,
`list_directory`, `file_search`, `text_search`, `edit_file`,
`create_file`, `run_command`, `get_command_output`, `search_knowledge`,
`app_guide`, `ask_user`, `use_connector`, `find_tools` and
`extension_managed`. Every other tool is an **index entry**:

- `find_tools` with `query` (e.g. "draw a chart") returns the matching
  tools, a line each; with `names` (e.g. `["chart"]`) their full
  descriptions and arguments; with no arguments, every tool.
- `extension_managed` runs any of them by name: `{"name": "chart",
  "arguments": {…}}`. Its description lists the project's tools by name
  and a short description; their arguments come from `find_tools`.

So the AI reads a tool's arguments once, when it needs the tool. Setting
`CODEGEN_BRIDGE_ALL_TOOLS=1` in the environment lists every tool in full
again, for an agent that cannot work with the index.

## Built-in tool: chart

Draws a chart and saves it (out/charts/…, or `path`) as SVG, which
Workflow Studio shows as a picture (with Export PNG); `format` png or both
also saves a PNG.

- Types: bar, hbar (horizontal bars, for long labels), stacked_bar, line
  (one line per series: multiline), area, stacked_area, scatter, pie,
  donut, heatmap, kpi (a tile per label: its value, and its change against
  a second series such as last month or the target), gauge (a half dial
  per label), bullet (a bar per label over its bands, the second series
  as a target mark) or sparklines (a small trend line per series, with
  its last value and change).
- Data: `labels` and `series` (`[{name, values}]`), or `rows` (a JSON
  array of objects, e.g. a tool's or a query's result) with `x` (the label
  field) and `y` (the number field or fields; empty: every number field).
- pie and donut draw the first series, a slice per label. scatter needs
  numbers on x (name the x field). heatmap: rows with x (the columns), y
  (the rows) and `value`, or labels (columns) and series (rows).
- kpi, gauge and bullet: `bands` are the thresholds between bad, so-so and
  good (e.g. [90, 98]; `lower_is_better` turns them round), `unit` is
  written with the values ($, %, " ms"), `min` and `max` set the scale.
  sparklines from long rows: x (the points), y (the field naming each
  line) and value.
- `show_values` writes each value on its bar, point, slice or cell.

Example: `{"type": "bar", "title": "Revenue by region", "rows":
[{"region": "EU", "revenue": 120}, {"region": "US", "revenue": 180}],
"x": "region", "y": "revenue", "unit": "$", "show_values": true}`.

Example: KPI tiles, this month against last: `{"type": "kpi", "labels":
["Uptime", "p95 ms"], "series": [{"name": "Now", "values": [99.2, 310]},
{"name": "Last month", "values": [98.7, 350]}], "bands": [98, 99.5]}`.

## Built-in tool: table

Makes a formatted HTML table from `rows` (a JSON array of objects, e.g. a
query's result) and saves it (out/tables/…, or `path`). Workflow Studio shows
the page; opened in a browser, its headers sort. `format` markdown
returns a Markdown table instead.

- `columns` picks and orders them: names, or objects `{field, label,
  format, decimals, unit, align, bands, lower_is_better, rules, total}`.
- Formats: number, integer, percent, currency, date, datetime, bytes,
  duration_ms, bar (a data bar), sparkline (a list of numbers drawn as a
  small line), json, text (default: guessed).
- `sort` by a field (`-field` or `"field desc"` for largest first);
  `totals: true` sums the number columns, or `{"field":
  "sum|avg|min|max|count"}`.
- Colours: `bands` on a number column (good/so-so/bad), or `rules`
  `[{op: > >= < <= = != contains empty, value, color: good|warn|bad|info|#hex,
  row: true to colour the row}]`.

Example: `{"rows": …, "columns": ["region", {"field": "revenue",
"format": "currency", "bands": [1000, 5000]}, {"field": "trend",
"format": "sparkline"}], "sort": "-revenue", "totals": true}`.

## Built-in tool: json_report

Turns any JSON into a report, saved as an HTML page and a Markdown file
(out/reports/<title>-<time>.html and .md, or `path`). It returns the HTML
page, which Workflow Studio shows in the app's colours (`format` markdown
returns the Markdown; both are saved either way).

- It lays the data out by its shape: records with a few fields as a table
  (nested objects become columns like customer.name, lists of values a
  comma list, lists of records a count that opens a small table), records
  with many fields as one card each, plain values as a numbered list, and
  a single object (a config, an API response) as a document: its fields,
  then each nested object as a section and each list of records as a
  table. An object that holds the list (`{"items": [...]}`) gives the
  list's report; its plain fields (total, page) show as facts.
- Nested objects become columns down to `flatten` levels (default 2:
  customer.address.city); deeper ones show their JSON. Fields keep the
  JSON's order; `columns` picks them ("name, customer.email as Email").
- Values are formatted by kind (numbers with separators, dates, yes/no,
  links, an empty value as a dash). `layout` forces table, cards or
  document.

Example: `{"json": "{{orders.buffer_output}}", "title": "Open orders",
"columns": "id, customer.name as Customer, total"}`.

## Built-in tool: dashboard

Puts several results on one HTML page and saves it (out/dashboards/…, or
`path`). `panel_1` … `panel_8` are earlier steps' outputs (e.g.
`{{revenue_chart.buffer_output}}`): charts, formatted tables, JSON rows
(shown as a table), Markdown or text. They are laid out in a grid
(`columns`, default 2; `wide` lists the panels that take a whole row;
wide tables do by themselves) under the title, an `intro` (Markdown) and
when it was made. `titles` names the panels, separated by `|`.

Example: `{"title": "Weekly sales", "panel_1": "{{chart.buffer_output}}",
"panel_2": "{{table.buffer_output}}", "wide": [2]}`.

## Built-in tool: presentation

Makes an HTML slide deck and saves it (out/presentations/…, or `path`):
one self-contained page. Workflow Studio shows every slide on one scrolling
page. Opened in a browser, **Present** (or P) shows one slide at a time:
arrow keys, Space and a click move, Esc leaves. Printing, or saving as
PDF, gives a slide per page. In a flow it is the Presentation step.

- `slides`: a list of slides. A slide's layout follows from what it
  holds, or name it with `layout`:
  - `cover`: the opening slide: `title`, `subtitle`, `by` (a name or a
    date at the foot). The deck's own `title` and `subtitle` make one
    when the first slide is not a cover.
  - `section`: a `title` that opens a part of the deck.
  - `statement`: a `title` alone: one sentence, large.
  - `content`: `title` with `text` (Markdown: paragraphs, lists, a small
    table, code) and/or `bullets`.
  - `cards`: `cards` `[{title, text}]`, up to four in a row (more: rows
    of three).
  - `stats`: `stats` `[{value, label}]`: big numbers with a caption.
  - `quote`: `quote` and `by`.
  - `panel`: `panel` is an earlier step's output (a chart, a formatted
    table, JSON rows, Markdown), as on a dashboard. A chart is redrawn
    in the deck's colours, a table takes them too.
  - `image`: `image` is a picture file of the project (png, jpg, gif,
    webp, svg, at most 5 MB; written into the page) or an https link
    (fetched when the page is opened); `image_alt` says what it shows.
  - `columns`: `columns` is two or three of `{title, text, bullets,
    cards, stats, panel, image}`, side by side.
- Words beside a visual: a slide with `text`, `bullets`, `cards` or
  `stats` and also a `panel` or an `image` puts the words on the left
  and the visual on the right (`image_at: "left"` turns them round).
  `image_at: "full"` puts the picture behind the slide, under a dark
  wash, with the words over it.
- `title`, `subtitle`, `bullets`, cards, captions, `quote` and `source`
  take `**bold**`, `*italic*`, `` `code` `` and `[links](https://…)`;
  bold in a title is the accent colour.
- On any slide: `eyebrow` (a small label above the title), `source` (a
  line at the foot), `notes` (speaker notes, shown under the slide and
  never while presenting) and `tone`: paper, ink (dark) or accent
  (default: ink for cover and section, accent for a statement).
- `markdown` instead of, or after, `slides`: slides separated by a line
  of `---`. A heading is the slide's title (`#` opens the deck or a
  part of it), a slide that is only `> …` is a quote (`— name` under it
  is who said it), one plain line is a statement, a line that is only
  `![what it shows](file.png)` is the slide's picture, lines of `|||`
  divide the body into columns, `Notes:` starts the speaker notes and a
  last line `Source: …` is the footer.
- `style`: `studio` (default: off-white and deep navy with a teal
  accent, Space Grotesk headings over Inter), `midnight` (charcoal with
  an amber accent) or `plain` (the greys and blue of Workflow Studio's tables,
  in the computer's own typeface), or one of your own. `accent` gives
  the style another accent colour (`"#d4002a"`): the text on it and its
  form on dark slides are worked out to stay readable.
- Your own style: a `.json` file in `~/.flowwright/library/
  presentation-styles` (shared by every folder), named after the file:
  `{"base": "studio", "about": "Acme", "colors": {"accent": "#d4002a",
  "paper": "#ffffff"}, "display": "Georgia, serif", "body": "Verdana,
  sans-serif", "chart": ["#d4002a", "#333333"]}`. It takes everything it
  leaves out from `base`. Colours (hex): paper, ink, soft, accent,
  on-accent, line, card, deep, on-deep, on-deep-soft, accent-on-deep,
  stage, on-stage; `chart` and `chart_deep` colour a chart's series on
  light and dark slides. The Presentation step's style picker lists
  them, and says why a file was not read.
- Typefaces: the style's typefaces are written into the page
  (`embed_fonts`, default true), so a deck looks the same on a computer
  with neither the fonts nor a network (about 100 KB a deck, at the end
  of the page; Latin letters only); `web_fonts: true` also links
  them from Google Fonts. A style with typefaces of your own uses the
  computer's.
- `size`: 16:9 (default) or 4:3.
- Slides do not scroll and nothing shrinks. The tool estimates how full
  each slide is: when one holds too much, or a number is too long for
  its tile, the page starts with a comment naming it (`<!--
  presentation: slide 4 (“…”) holds about 140% … -->`) and the scrolling
  page says so under that slide. Split the slide and make the deck
  again. As a guide: about five bullets or four cards a slide.

Example: `{"title": "Q3 review", "subtitle": "People Ops", "slides":
[{"eyebrow": "Q3 in numbers", "title": "Onboarding got **faster**",
"stats": [{"value": "41%", "label": "faster ramp"}, {"value": "6→1",
"label": "onboarding paths"}], "source": "People Ops survey, n=212"},
{"title": "Revenue by region", "bullets": ["**EU** leads", "**US** is
down"], "panel": "{{chart.buffer_output}}"}, {"title": "Before and
after", "columns": [{"title": "Before", "bullets": ["Six paths"]},
{"title": "After", "bullets": ["One path"]}]}, {"title": "The team",
"image": "docs/team.jpg", "image_at": "full"}, {"title": "Next: roll out
to sales in Q4"}]}`.

Example, as Markdown: `{"style": "midnight", "accent": "#ffd166",
"markdown": "# Q3 review\nPeople Ops\n---\n## What changed\n- One path
for every team\n- A buddy from day one\nNotes: start with the
survey\n---\n## Before and after\nSix paths\n|||\nOne path\n---\n> It
finally feels like one company.\n— a new joiner"}`.

## Built-in tool: ask_user

Asks a person multiple-choice questions and waits for the answers. Each
question has `options`, the `recommended` answer and `why`; Workflow Studio
shows them in a dialog with the recommendations chosen, and the person
changes what they want (or writes their own answer, when `allowOther`)
and sends. The answers come back as JSON (`answers[].selected`, `other`,
`followed_recommended`) and are recorded with the run. When nobody
answers within `timeout_seconds` (default 600; an agent waits at most
about 10 minutes, a flow step up to a day) the recommended answers are
taken (`if_no_answer: recommended`) or the call fails (`fail`).

Example: `{"title": "Before I refactor billing", "questions":
[{"question": "Which module first?", "options": ["invoices",
"payments"], "recommended": ["invoices"], "why": "fewest callers"}]}`.

## Built-in tool: http_request

Calls an HTTP API: any method, `headers`, a `query`, a `body` or `json`,
through the corporate proxy. GET and HEAD run at once; other methods
(they change things elsewhere) need a person's approval.

- Authentication: `auth_secret` is the secret's NAME (e.g. JIRA_TOKEN),
  never its value; it is only sent over https. `auth_scheme`: Bearer
  (default), Basic (the secret is user:token), Token, or
  `header:X-Api-Key` for an API key header.
- `format` json returns `{status, ok, url, headers, json or body}`; raw
  returns the body exactly (failing on an error status); text (default)
  the status and the body as text.

Example: `{"url": "https://jira.example.com/rest/api/2/search", "query":
{"jql": "project = OPS AND status = Open"}, "auth_secret": "JIRA_TOKEN",
"format": "json"}`.
