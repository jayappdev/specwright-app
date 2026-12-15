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
  `html_extract`, `http_request`, `http_batch`, `query_data`, `notify`.
- **Data transformers** turn data into another form: a diagram into text
  or text into a diagram, Markdown into HTML, rows into a table, chart or
  document. Built in: `chart`, `table`, `dashboard`, `presentation`, `json_report`,
  `export_doc`, `template_render`, `validate_data`, `data_diff`, `file_compare`, `jsonata` (a JSONata expression on JSON:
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
  read and search files (`read_file`, `read_outline`, `read_symbol`,
  `read_document` for PDF and Office files, `list_directory`,
  `file_search`, `text_search`, `find_usages`, `git`, `secret_scan`),
  edit (`create_file`, `edit_file`, `apply_edits`, `move_path`,
  `delete_path`, `git_commit`), remember between runs (`state_store`), run (`run_command`,
  `test_runner`, `affected_tests`, `lint_format`, `coverage`, `dependency_audit`), web (`fetch_webpage`, `html_extract`,
  `http_request`, `http_batch`), data
  (`query_data`, `spreadsheet`), charts and reports (`chart`, `table`, `dashboard`,
  `presentation`, `json_report`, `export_doc`, `template_render`), `notify`, `ask_user`, `app_guide`,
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

## Built-in tool: html_extract

Takes fields from a web page by CSS selector and gives them as JSON, the
same way on every run and without an AI step: faster, free and
repeatable. Use it in a flow that checks a page on a schedule (prices,
a status page, new listings), then hand the JSON to the next step.

- `fields` maps names to selectors: `"h1"`, `".price"`,
  `"td:nth-child(2)"`. Add `@attr` for an attribute (`"a.next @href"`;
  links and image sources are made absolute) or `@html` for the inner
  HTML; `". @data-id"` is the item itself.
- `items` is a selector for the repeating part (`"table.orders tr"`,
  `"li.result"`): the result is a list with the fields of each, looked
  for inside it. Without `items`, the result is one object with the
  first match of each field; `all` gives every match as a list.
- The page comes from `url` (fetched like `fetch_webpage`, with the same
  checks), `html` (for example a step's output) or `path` (an HTML file
  in the workspace; `base_url` makes its links absolute).
- A selector that matches nothing fails the step, so a page whose layout
  changed is noticed instead of quietly giving nothing. `allow_empty`
  accepts it (null, or an empty list).
- Selectors: type, `#id`, `.class`, attributes (`[a]`, `[a=v]`, `^=`,
  `$=`, `*=`, `~=`, `|=`, with `i` to ignore case), the combinators
  (space, `>`, `+`, `~`), `,`, and `:first-child`, `:last-child`,
  `:only-child`, `:nth-child()`, `:nth-last-child()`, `:first-of-type`,
  `:last-of-type`, `:nth-of-type()`, `:empty`, `:not()`, `:has()`, and
  `:contains("text")`.
- A page that builds its content with JavaScript has no data in the HTML
  the server sends; use `browse_page` for those.

Example: `{"url": "https://shop.example/orders", "items":
"table.orders tr[data-id]", "fields": {"id": ". @data-id", "customer":
"td:nth-child(2)", "total": ".total", "link": "a @href"}}` gives
`[{"id": "1001", "customer": "Ann Lee", "total": "40.00", "link":
"https://shop.example/o/1001"}, …]`.

## Built-in tool: spreadsheet

Reads and writes Excel workbooks (`.xlsx`) as data, for when the values
and their types matter. `read_document` reads a workbook as plain text
and needs no approval.

- `read` (the default): a sheet (`sheet`, default the first) or a
  `range` (`A1:D20`, whole columns `A:D`, whole rows `2:10`) as rows keyed
  by the first row (`header: false` gives lists). Numbers stay numbers,
  dates come as `2026-12-15` (with the time when there is one), and
  booleans as true or false. A formula gives the value Excel saved;
  `formulas` gives the formula itself. At most `max_rows` (default 200)
  rows; the total is always given.
- `sheets`: each sheet with its used range, size and first row.
- `write`: a new workbook at `out` (`overwrite` to replace one) from
  `rows`, a list of objects (their keys are the columns, in the order of
  the file or text; `columns` sets them) or of lists (`columns` is the
  header), or from `data_path`, a `.json`, `.jsonl` or `.csv` file.
  `sheets` writes several at once, each `{name, rows or data_path,
  columns}`. The header row is bold, frozen and has a filter, and columns
  fit their contents. ISO dates become dates (`dates: false` keeps them as
  text). Text starting with `=` stays text unless you pass `formulas`.
- It writes new workbooks only: it does not change a sheet inside an
  existing workbook, or keep formatting.

## Built-in tool: template_render

Fills a template with data, for a report, letter or summary whose layout
is fixed: the same every run and without an AI step. Use it in a flow
after the step that gathers the data (a query, `html_extract`, a JSONata
transform).

- The template is `template` (text; `format` markdown, html or text) or
  `template_path`: a `.md`, `.html`, `.txt` or Word `.docx` file in the
  workspace.
- The data is `data` (a JSON object) and/or `data_path`: a `.json`,
  `.jsonl` or `.csv` file. A list (a JSON array, JSON Lines or the CSV's
  rows) is given to the template as `rows`; with both, `data`'s keys are
  added over the file's.
- Tags: `{{name}}` or `{{this.order.total}}` for a value; `{{{notes}}}`
  for a value as it is. `{{#each rows}}…{{/each}}` repeats for each item,
  with `{{this_index}}` (1, 2, …), `{{parent.x}}` and `{{root.x}}` for the
  levels above; `{{#if paid}}…{{else}}…{{/if}}` and `{{#unless …}}` show a
  part or not (absent, empty, 0 and false are false); `{{! a note }}` is
  left out. These are the tags flow templates use.
- A block tag alone on its line takes the line with it, so a Markdown
  template keeps its layout.
- HTML templates escape values (`<` becomes `&lt;`); `{{{…}}}` does not.
- Word templates: type the tags in Word. Put `{{#each rows}}` and
  `{{/each}}` in table rows of their own, above and below the row to
  repeat, or in paragraphs of their own around the paragraphs to repeat.
  Values keep the tag's formatting; line breaks in a value become line
  breaks.
- Without `out` the filled text comes back. `to` (html, docx or pdf)
  turns a filled Markdown template into that file, as `export_doc` does;
  a Word template always makes a Word file. Files go to `out` (default
  `exports/<template name>`); `overwrite` replaces one.
- Names the data does not have are left empty and listed; `strict` makes
  that an error.

Example: `{"template_path": "templates/weekly.md", "data_path":
"out/orders.csv", "data": {"week": "12"}, "to": "docx", "out":
"reports/week-12.docx"}`.

## Built-in tool: affected_tests

Runs only the tests your changes can affect, for quick feedback between
edits. Run the full `test_runner` before calling the work done: the
choice is a good guess, not a proof.

- The changes are git's uncommitted ones (new files too). `since` (a
  branch, e.g. `main`) adds the commits made since the branch left it;
  `files` names the changed files instead.
- Go: the packages with changed code and every package that imports
  them, directly or not, from `go list`. A changed test file or
  `testdata` runs its own package's tests only.
- Jest and Vitest (from `package.json`): the runner's own related-tests
  mode on the changed files.
- pytest: changed test files, tests named after a changed module
  (`test_orders.py` for `orders.py`) and tests that import it; a changed
  `conftest.py` runs its folder.
- Maven and Gradle: test classes named after a changed class
  (`OrderStoreTest`, `OrderStoreIT`…) and those that mention it.
- A change to the build files (`go.mod`, `package.json`, `pom.xml`,
  `pyproject.toml`…) runs everything; changes to other files (docs) run
  nothing.
- `dry_run` lists the tests it would run and why. The results are
  `test_runner`'s (`format` json adds `changed` and `selected`).

## Built-in tool: secret_scan

Looks for keys, tokens and passwords before a change goes further, for
example as a gate step before a pull request.

- By default it reads the change: the lines added since the last commit
  and new files. `since` (e.g. `main`) adds the commits made since the
  branch left it. `path` or `paths` scan files or folders whole instead
  (ignored files are skipped, as in `text_search`).
- It finds the tokens the run history already hides (GitHub, Slack,
  Anthropic, AWS key ids, bearer tokens) and more: AWS secret keys,
  Google, Stripe, GitLab, npm and OpenAI keys, Azure storage keys,
  private keys, JSON web tokens, passwords in URLs
  (`postgres://user:pass@host`) and passwords or keys in settings
  (`password = "…"`). Placeholders such as `${DB_PASSWORD}`,
  `<your key>` or `changeme` are left alone.
- Values are shown masked: the first characters and the length.
- A test value or example that only looks like a secret: add
  `secret-scan: ignore` to its line.
- `fail` makes a finding an error, so the step fails and the flow stops.

## Built-in tool: validate_data

Checks JSON against a JSON Schema and lists every problem, with where it
is and what is wrong: `lines/3/price: should be a number, not text
"12,50"`. Put it after an AI step that must answer in a fixed shape, so a
bad answer stops the flow there instead of three steps later.

- `data` is the JSON: a value, or JSON as text, such as an AI step's
  answer (a ```json fence around it is fine; other text around it is
  not). `data_path` reads a `.json` file, or a `.jsonl` file whose lines
  are checked one by one.
- `schema` or `schema_path`: a JSON Schema. The usual keywords are
  checked: type, required, properties, additionalProperties, enum,
  const, items, min/max lengths and values, pattern, format (date,
  date-time, email, uri, uuid…), allOf/anyOf/oneOf/not, if/then/else.
  `$ref` is followed inside the schema; references to other files are
  not.
- `fail` makes problems an error, so the step fails; without it the
  result says Valid or Not valid. `max_errors` (default 50) limits the
  list.

## Built-in tool: data_diff

Compares two datasets row by row, matched by a key: which rows were
added, which were removed, and which changed and in which fields. Use
it for "what changed since yesterday" in a scheduled flow: keep
yesterday's rows with `state_store` or in a file, and compare.

- Each side is inline (`before`, `after`: a list, or JSON as text) or a
  file (`before_path`, `after_path`: `.json`, `.jsonl` or `.csv`).
  `rows_path` (e.g. `data.items`) finds the list inside a side that is
  an object, such as an API's answer.
- `key` is the field, or fields, that identify a row (`id`, or `sku`
  and `shop`). Without a key rows are compared whole, so a changed row
  shows as one removed and one added.
- Values that are the same number (`7`, `7.0`, `"7"`) or the same text
  apart from surrounding spaces count as equal, since CSV exports and
  APIs write them differently; `exact` turns that off. `ignore` leaves
  fields out (`updated_at`); `fields` compares only those named.
- The lists stop at `max_rows` (default 100); the counts are always
  complete. `format` json gives the rows and changes as data.

## Built-in tool: lint_format

Runs the project's own linters and formatters, with their own settings,
and gives the issues with file, line and rule, and the files a
formatter would change. `get_problems` covers compile errors only.

- Found from the project's files: Go (`gofmt`, `go vet`, and
  `staticcheck` when installed); `eslint` and `prettier` when
  `package.json` lists them; Python (`ruff`, or `flake8` and `black`);
  Rust (`cargo fmt`, `clippy`); Java with Spotless or Checkstyle set up
  in the Maven or Gradle build. A tool that is not installed is skipped
  and named.
- `changed` checks only the files changed since the last commit (`since`
  adds commits since a revision); whole-project tools still run, and
  their findings are kept for the changed files only.
- `fix` runs the tools' own fixes first (formatters rewrite only the
  files they list), then reports what is left. It changes files, so it
  needs your approval like other commands.

## Built-in tool: git_commit

Commits the work, starts a branch, pushes it and opens a pull request,
so a run can end with the change ready for review. `git` only reads.

- `action` `commit`: `message` is required. `files` stages those files
  first, `all` stages every change; otherwise what is staged already is
  committed. If the added lines hold something that looks like a secret
  (as `secret_scan` finds), nothing is committed and the lines are named.
- `branch`: creates `branch` (from `from`, default the current commit)
  and switches to it, or switches to it when it exists. Uncommitted
  changes come along.
- `push`: pushes `branch` (default the current one) to `remote` (default
  `origin`) and tracks it. It is never forced: when the remote has commits
  the branch does not, it stops and says so.
- `pull_request`: pushes, then opens a pull request with `title`, `body`,
  `base` (default the remote's default branch) and `draft`, through `gh`,
  GitHub's command line tool, signed in on this computer or with a token
  from `token_secret`. Without `gh`, on GitHub it gives the link to open
  it yourself.
- Approval: an agent asks you before each commit or new branch (as for
  `run_command`), and before each push or pull request (as for messages it
  sends out). In a flow, the step is approved with the flow, and push and
  pull request steps are listed under "Commands and messages this flow
  sends".
- Credentials are git's and `gh`'s own on this computer; Workflow Studio adds
  none, and never asks for a password.

## Built-in tool: coverage

Gives the share of lines the tests run: in total, for the lines you
changed, or for the files you name.

- With no `report`, it runs the tests with coverage: Go (`go test
  -coverprofile`), Jest or Vitest (Vitest needs `@vitest/coverage-v8`),
  pytest (needs `pytest-cov`), Maven (JaCoCo, no set-up needed), Gradle
  (the `jacoco` plugin with XML reports on), .NET (`coverlet.collector`)
  and Rust (`cargo llvm-cov`). The test results come with it.
- `report` reads a report your build already wrote instead: a Go
  profile, `lcov.info`, Cobertura XML (`coverage.xml`) or JaCoCo XML. It
  warns when the report is older than the code.
- `changed` counts only the lines changed since the last commit (`since`
  adds commits since a revision, e.g. `main`); new files count whole.
  `files` counts only the files named: in the Spec workflow's Verify step,
  the files a requirement's tasks changed, which gives the coverage
  figure `spec_report` asks for.
- The files with the lowest coverage come first, with the lines the tests
  did not run. Code files in scope that no test loads are named.

## Built-in tool: dependency_audit

Lists the project's dependencies that have known vulnerabilities, with
the version that fixes each, and those with newer versions, using each
ecosystem's own tools.

- Found from the project's files: `npm audit` and `npm outdated`
  (`package.json`); `govulncheck` and `go list -m -u` (`go.mod`);
  `pip-audit` (`requirements.txt` or `pyproject.toml`); `cargo audit`
  and `cargo outdated` (`Cargo.toml`); `dotnet list package` (a .NET
  project); Maven's versions plugin (`pom.xml`). A tool that is not
  installed is skipped and named, with how to install it; nothing is
  installed for you.
- The tools ask their registries, through the proxy set in Packages &
  proxy. It changes no files, but it runs programs, so it needs your
  approval like other commands.
- `check` is `vulnerable`, `outdated` or `all` (default). Vulnerabilities
  come first, most severe first; govulncheck also says whether your code
  calls the affected functions. Outdated packages whose major version
  changes are marked, since they may break things.

## Built-in tool: http_batch

Sends many HTTP requests in one step, a few at a time: one record per id,
every page of a list, a status check of many services.

- Give `requests` (a list of addresses, or objects with `url` and
  optionally `id`, `method`, `query`, `headers`, `json`) or `url` with
  `{{field}}` in it and `items`, one request per item:
  `{"url": "https://api.example.com/orders/{{id}}", "items": [{"id": 1},
  {"id": 2}]}`.
- `method`, `headers`, `query`, `json`, `auth_secret` and `auth_scheme`
  apply to every request, as in `http_request` (a request's own values
  win). Every address is checked before any is sent.
- `concurrency` (default 4) requests run at once; `rate` limits them to
  so many a second. A network error or a busy server (429, 502, 503,
  504) is tried again up to `retries` times (default 2), waiting longer
  each time or as the server's Retry-After says. POST and PATCH are
  retried only on 429, so nothing is sent twice.
- The result lists each request with its status and answer, in order,
  and how many worked. `fields` keeps only parts of each JSON answer
  (`["id", "data.price"]`), which keeps a large batch small.
- GET and HEAD run without asking; a batch with other methods needs your
  approval like `http_request`.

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

## Built-in tool: read_outline and read_symbol

`read_outline` lists a file's definitions (classes, functions, methods,
types; headings in Markdown) with their line ranges, nested, so the AI
can read only what it needs from a long file. `read_symbol` then reads
one of them by name (`OrderStore.save`, or `save`), with the comment
above it. They work for Go, Java, Kotlin, C#, JavaScript, TypeScript,
C and C++, Rust, Swift, PHP, Scala, Dart, Python, Ruby and Markdown,
from the text: no compiler or language server is needed, and unusual
code can be missed, so `read_file` remains the fallback.

Example: `{"path": "src/orders/store.py"}`, then `{"path":
"src/orders/store.py", "symbol": "OrderStore.save"}`.

## Built-in tool: read_document

Reads PDF, Word (`.docx`), PowerPoint (`.pptx`) and Excel (`.xlsx`)
files as text, so an AI step can work from the documents people send
without converting them first. PDF pages and slides come under
`## Page n` and `## Slide n` headings, Word tables as Markdown tables,
and each Excel sheet as tab-separated rows under its name.

- `pages` picks pages, slides or sheets by number (`"1-3,7"`); `sheet`
  picks a sheet by name.
- `outline` lists the parts with their sizes and first words, without
  the text: a quick look at a long document before reading part of it.
- `max_chars` (default 40,000) stops a long document; the result says
  which pages were not shown, to read next.
- Scanned PDFs (images of text) have no text to read; they need OCR
  first. Encrypted PDFs and the old binary Office formats (`.doc`,
  `.xls`, `.ppt`) are refused with what to do instead.

Knowledge bases read the same formats the same way, so a PDF in a
knowledge base's folder is searchable too.

Example: `{"path": "inbox/supplier-terms.pdf", "pages": "1-2"}`, or
`{"path": "finance/budget.xlsx", "sheet": "Q3"}`.

## Built-in tool: apply_edits

Changes several files in one call, all or nothing. Each entry of
`changes` edits a file (`edits`, as in `edit_file`), creates one
(`content`), replaces one (`content` and `overwrite`) or deletes one
(`delete`, to Workflow Studio's trash). Every change is checked first; if one
does not apply, no file is written, and if a write fails part way the
files already written are put back. `dry_run` shows the diffs only.

## Built-in tool: state_store

A small store of keys and values kept between runs, for a flow that
runs on a schedule and must handle only what is new. `store` names it
(the flow's id is a good name); it is kept in the project's
`.codegen/state/<store>.json`.

- `get`, `set` (`value`: any JSON), `delete`, `list`, `clear`
  (`confirm`: true). A key that was never set reads as `null`.
- `seen` with `items` (ids) answers `{"new": [...], "seen_before": n}`
  and remembers the new ones, so the next run skips them; `check_only`
  looks without remembering.

In a flow, a Tool step `state_store` with store `ticket-triage`, action
`seen` and items `{{steps.tickets}}` (a JSON list, one id per line, or
ids separated by commas) answers which tickets are new; a Loop over its
`new` list handles only those.
