# Dashboards

Status: design, 2026-12-15. Nothing built. Mockups:
[the dashboard and its designer](2026-12-15-dashboards-mockup.html);
[overlays, filters and inputs, drill down, alerts, chat, snapshots, notes,
pins and versions](2026-12-15-dashboards-mockup-2.html);
[five real kinds of picture, and every filter control](2026-12-15-dashboards-mockup-3.html).

A dashboard is a page of pages that shows what flows found: numbers,
tables, charts, text, HTML, pictures with data laid over them. Flows make
the data; a dashboard only shows it. A dashboard never does work of its
own. When it needs fresh data it starts the flows behind it, in the
background, and shows the last good data until they finish.

## What it is for

- A person who runs the same flows every week wants one place to see the
  answers, without opening runs one by one.
- A lead wants a page they can glance at: open tickets, build health,
  this week's costs, a floor plan with each room's status.
- A team wants to keep that page looking like its own (colours, logo,
  fonts) and send a copy of it.

Not for: live data streamed every second; editing data from the page
(a dashboard reads, flows write); a general BI tool over any database
(point a flow at the database, and the dashboard at the flow).

## The ideas, in one place

| Idea | What it is |
|---|---|
| **Dashboard** | A saved design: pages, each a grid of tiles, a style, its data sources, when it refreshes. `.codegen/dashboards/<id>.json`, or in the library to use in every folder. |
| **Page** | One screen of a dashboard. Pages are tabs across the top (‹ 1 2 3 ›, and the keyboard's PgUp/PgDn). A tile belongs to one page. |
| **Tile** | One box on the grid: a stat, a table, a chart, text, HTML, a picture, a card, a status list. |
| **Dataset** | A named result of a flow step that dashboards may read: `Weekly tickets › open`. The flow says which steps publish a dataset (below). |
| **Binding** | Which dataset a tile reads, which run of it, and the part it uses (a JSON path, columns). |
| **Refresh** | Read again (free: the newest runs' results) or run again (starts the flows: may cost). |

## Datasets: how a step's result reaches a dashboard

Today a step's output is text in a run (`{{steps.<id>}}`), and an output
step can save a file. A dashboard needs a name that survives a step being
renamed or the flow being redesigned, and a shape it can count on.

**Publish as dataset** is a new option on a step's inspector (any step
that gives text, JSON or CSV; an Aggregate or Filter step is the usual
one):

```json
"publish": {
  "name": "open-tickets",
  "label": "Open tickets",
  "format": "rows",            // rows (JSON array or CSV) | value | text | html | file
  "schema": "…",               // optional: the columns and their types (flow/schema.go)
  "keep": 30                   // runs of history to keep for trends (0: the newest only)
}
```

- `rows` is parsed with the same code as Filter and Aggregate
  (`flow.ParseRows`), so JSON arrays and CSV both work.
- With a schema, a run whose result does not match still finishes, but
  the dataset is marked "did not match" and dashboards keep the last one
  that did (with a soft message, below).
- The flow's **Data** list (a new tab in the designer) shows its
  datasets, their last value and which dashboards read them, so a person
  removing a step is told "the Ops dashboard reads this".
- Datasets are kept apart from run results: `.codegen/datasets/<flow>/<name>/<run>.json`
  with an index in the store's database, so housekeeping can prune runs
  without breaking a dashboard, and `keep` decides how much history stays.

Every run of a flow with `keep > 0` adds a point in time, so **every
dataset is also a history**. A tile can show "open tickets, last 30 runs"
without the flow doing anything extra.

## Tiles

Each tile has: a binding, a look, a size on a 12-column grid, and what to
do when its data is missing.

| Tile | Shows | Notes |
|---|---|---|
| **Stat** | One number with a label, the change since the previous run, a sparkline of the history | The default for a `value` dataset. Optional thresholds turn it good / warning / serious / critical, always with an icon and a word, never colour alone. |
| **Table** | Rows, paged | Sorting, a search box, column picker, number formats, a link column (opens a file, a URL, a run). Paged on the backend (below). |
| **Chart** | Bar, line, area, stacked bar, scatter, heatmap, sparkline | Built with the same rules as `Charts.jsx`: one axis, a legend for two series or more, a tooltip on every mark, and a **table view** of every chart. No pie, no second y-axis. |
| **Text** | Markdown with `{{…}}` values in it | "{{open-tickets.count}} open, {{open-tickets.oldest.age}} days for the oldest". |
| **HTML** | An HTML template filled from the data | Drawn like `HtmlFrame` today: a sandboxed frame, no scripts. Values are escaped. |
| **Picture** | An image or SVG with layers over it (below) | |
| **Card** | One record, as a card: a title, fields, a status | The row a table click picked, or the first row. |
| **Status** | Which flows and steps have run, how long ago, which failed | Gives a dashboard its own health line. |
| **Run button** | Starts a flow, with inputs filled from the page's filters | For a dashboard that is also a small app. |

### Pagination, two kinds

1. **Pages** of the dashboard: tabs, each its own grid. A page can be
   marked "shown in a slideshow" to cycle every N seconds on a wall
   screen.
2. **Rows** in a table: 25 / 50 / 100 a page, with "1–25 of 1,240" and ‹ ›.
   The UI asks the backend for one page at a time:

   ```
   DashboardRows(dash, tile, {page, size, sort, search, filters}) → {rows, total}
   ```

   The backend reads the dataset once into SQLite (the way `flowsql`
   already queries step results) and pages with SQL, so a dataset of
   100,000 rows never goes to the page whole.

### Pictures with data over them

A Picture tile has a picture (PNG, JPG, SVG; copied into the dashboard's
`assets/` folder) and **layers**:

- **Label**: a value placed at a point, given in % of the picture
  (so it stays put when the tile resizes): "Server room 24 °C".
- **Badge / pin**: a coloured dot with a status icon, and a tooltip.
- **Card**: a small card (a Card tile's content) anchored at a point.
- **HTML**: an HTML snippet in a box at a point.
- **SVG fill** (SVG only): colour the SVG's own shapes by data. Each row
  names an element by its `id` (`room-204`, `region-EU`, `service-api`),
  and a rule colours it ("status = down → critical"). A floor plan, a map
  or an architecture diagram becomes a live status picture.

**Two kinds of picture.** An **SVG** can be reached inside: its own
shapes, lines and texts are bound by `id`. A **photo** (PNG, JPG) cannot,
so data goes on top of it. Examples in the third mockup: a region map
(choropleth and store bubbles), a server rack, a service map, a water
plant drawing, a factory floor photo with a heat layer.

| Layer | On | What the data changes |
|---|---|---|
| Fill | SVG shape | colour, by status rules or an amount ramp (one hue) |
| Outline / line | SVG shape or line | stroke colour and thickness (traffic, errors) |
| Level | SVG shape | filled part-way from the bottom (tanks, batteries, bars) |
| Rotate | SVG element | turned between two angles (needles, dials, wind) |
| Text | SVG text | its words (`{{row.name}} · {{row.temp}} °C`) |
| Show / hide | SVG element | shown only when a condition holds |
| Motion | SVG line | a moving dash while a value is on, always with a word too ("Pump on" / "Stopped") |
| Pin | any picture | a marker with a status icon |
| Label | any picture | a small value box |
| Card | any picture | the row as a card, on hover or always |
| Bubble | any picture | a circle sized by a value |
| Heat | any picture | soft spots at x, y, strong by a value (one hue, with its scale) |
| HTML | any picture | a box of HTML, no scripts |

Diagrams exported from draw.io, Visio, Figma or the app's own diagrams
keep their ids, so they can be bound without editing them by hand. When an
SVG has no ids, the designer lets the person click a shape and name it
(the id is added to the dashboard's copy, not the original).

**Where a layer goes**, one of three ways:

| Placed | How | For |
|---|---|---|
| At a fixed point | x, y in % of the picture; dragged in the designer | A banner, a legend, one room's card |
| From the data | one layer per row, at the row's x / y columns (in %) | A map or a rack where the data knows the position |
| On an SVG shape | one per row, on the shape whose `id` is in a column; SVG fill colours the shape itself | Floor plans, maps by region, architecture diagrams |

**What every layer has**: what it shows (a template, `{{row.temp}} °C`;
HTML layers may use tags, never scripts, and values are escaped), a
**show only when** condition (`status != 'good'`), and an **on click**
(the same choices as drill down, below). SVG fill has **colour rules**,
first match wins (`temp > limit → critical`), and only uses the status
colours, each with its word in the shape's tooltip.

**In the designer**: a Layers list on the left, the picture in the
middle, the layer's settings on the right. Clicking the picture in Edit
adds a pin where you clicked. Rows that found no shape are listed under the
picture ("room-206 has no shape"), so a renamed room does not vanish
quietly. SVGs are cleaned when added (no scripts, no `on…` attributes,
no links to outside files).

```json
{ "type": "picture", "asset": "assets/floor-2.svg",
  "data": { "flow": "room-sensors", "dataset": "rooms" },
  "layers": [
    { "id": "fill", "kind": "svgFill", "place": { "shape": "{{row.room}}" },
      "rules": [ { "when": "temp > limit", "status": "critical" },
                 { "when": "temp >= limit - 1", "status": "warning" },
                 { "status": "good" } ] },
    { "id": "temps", "kind": "label", "place": { "x": "{{row.x}}", "y": "{{row.y}}" },
      "text": "{{status.icon}} {{row.temp}} °C", "click": { "do": "card" } },
    { "id": "banner", "kind": "html", "place": { "x": 64, "y": 47 },
      "html": "<b>Cooling down</b> since {{row.since}}", "showWhen": "status = 'critical'" } ] }
```

## When some steps are not done: soft messages

A tile never shows an error box or a blank. It shows what it has and says,
in one line, why it is not newer. In order of what the tile checks:

| What happened | The tile shows | One action |
|---|---|---|
| The flow has never run | A grey outline of the tile and "No data yet: *Weekly tickets* has not run." | **Run it** |
| It is running now | The last data, a thin progress line at the top, "Updating: started 2 min ago" | **Open the run** |
| The step was skipped (a Decision took another branch) | The last data, "This week's run did not reach *Summarise* (it took the *No changes* branch)." | — |
| The run is paused for a review | The last data, "Waiting for your review in *Weekly tickets*." | **Review** |
| The step failed | The last good data, "From Mon 9:00. Today's run failed at *Fetch tickets*." | **Open the run** |
| The result did not match the dataset's schema | The last good data, "Today's result was not in the expected shape." | **Open the run** |
| Older than the tile's "fresh for" (say 24 h) | The data, a small clock and "3 days old" | **Refresh** |
| No rows | "No open tickets." (the tile's own empty text) | — |

Each tile chooses what to do without data: **keep the last good data**
(the default), **show the message only**, or **hide the tile** (the grid
closes the gap). The dashboard's header sums it up: "2 tiles are from
yesterday's run".

## Refresh

Two different things, and the button says which:

- **Read again** reads the newest datasets: free, instant. The dashboard
  does it by itself when a run that publishes one of its datasets ends
  (the `run.end` event on the bus), so an open dashboard updates as flows
  finish, without polling.
- **Run again** starts the flows behind the tiles (all, one page's, or
  one tile's) in the background. If any has an AI step, the button first
  shows what it will cost, with the same estimate the workflow steps
  show ("about 3 premium requests"), and asks.

When a dashboard refreshes by itself:

- **On open**, if a tile's data is older than its "fresh for": read
  again always; run again only if the person turned on "Run when stale".
- **On a schedule** of the dashboard's own ("weekdays at 8:00"): starts
  its flows. This is a trigger like a flow's (`flow.Trigger`, kind
  `schedule`, `watch`, `files` or `flow`), owned by the dashboard, so the
  same Triggers screen and the same catch-up, "if busy" and retry rules
  apply.
- **When a flow's run ends**: read again (above).
- **While open**, "check every N minutes" for a wall screen.

## Running a flow in the background

Today a run opens its run page, and a run started by a trigger already
goes on without anyone watching. **Run in background** brings that to
any run a person starts:

- **Run in background** next to **Run** (Flows, the Run panel, a
  dashboard's Run button, a dashboard's refresh). The run starts, the
  page stays where it is, and the run shows in the header's activity
  indicator and in Flows › Runs.
- **Reviews in a background run**: the run uses the review choice
  "none" unless the flow insists (a step marked Review). When a run must
  pause, it says so as a notification ("*Weekly tickets* is waiting for
  your review"), and the run waits in Runs. A dashboard tile reading it
  shows "Waiting for your review".
- **How many at once**: background runs share the existing queue and
  its limit (the same as triggered runs), and a flow's "if busy" choice.
- **When it ends**: a quiet notification ("*Weekly tickets* finished: 12
  open tickets"), and a failed run a louder one with **Open the run**.
- **Closing the app**: background runs stop with the app, as triggered
  ones do; a run stopped this way shows "stopped when the app closed",
  and a dashboard keeps its last good data.

## Look: styles, your own CSS, fonts

- A dashboard follows the app's light and dark theme by default.
- **Styles** work like presentation styles (`presentation-styles` in the
  library): a style is colours, fonts and spacing as tokens, kept in
  `~/.flowwright/library/dashboard-styles/`, so every folder has them.
  One idea worth doing: **one style for both**, so a team's deck and
  its dashboard look alike.
- **Your own CSS**: import a `.css` file into a style. It is applied
  only inside the dashboard (every rule is scoped to it), and cleaned
  when imported:
  - no `@import` and no `url()` to the internet (the app works offline
    and a page must not reach out); pictures and fonts it needs are
    imported with it into the style's folder;
  - no CSS that hides the app around the dashboard (`position: fixed`
    on the whole page and the like is scoped away);
  - the importer lists what it removed.
- Tiles have class names to style (`.dash-tile`, `.dash-stat-value`,
  `.dash-table th`, `[data-tile="open-tickets"]`), listed in the style
  editor with a live preview.
- Fonts: imported font files, as the presentation tool does now, so an
  exported dashboard looks the same elsewhere.

## Making a dashboard

**Dashboards** is a new screen next to Flows, with **View** and **Edit**.

- **Edit** shows the grid with handles; a palette of tiles on the left;
  an inspector on the right with three tabs: **Data** (pick a flow, a
  dataset, a run: newest / newest that worked / a fixed one; the fields,
  with the newest values beside them), **Look**, and **When missing**.
- **Describe it**: like the flow wizard's start page, a person can type
  "A page with this week's tickets by team, the oldest five, and the
  build status" and the AI drafts the dashboard from the datasets that
  exist. If a dataset is missing it says which flow step would give it,
  and offers to open the flow.
- **From a run**: on any run, a step's result has **Add to a dashboard**,
  which publishes the step as a dataset (asking for a name) and adds a
  tile for it.
- **Sample data**: a flow's saved Tests give datasets sample values, so a
  dashboard can be designed before the flow has really run.

## Sharing a copy

- **Export as one file** with its style and pictures inside, like a flow's
  portable export; importing it asks which flows give its datasets.
- **Snapshot**: a static HTML file (and PDF) of the dashboard as it is
  now, with its data in it, to attach to an email or a ticket. A flow's
  output can make one, so "every Monday, send the Ops dashboard" is a
  flow: a Dashboard snapshot step, then an email or Slack tool.

## The CLI path

The office laptop has no MCP, so everything above has a CLI form too:

```
headless dashboard list
headless dashboard refresh <id> [--run]      # read again, or run its flows
headless dashboard snapshot <id> --out ops.html [--pdf]
headless flow run <id> --background          # returns the run id at once
```

## Safety

- HTML tiles, HTML layers and custom CSS never run scripts; every value
  put into HTML is escaped.
- Nothing in a dashboard fetches from the internet. Pictures, fonts and
  CSS are copied in.
- Run again asks before spending (AI estimate), and a dashboard's own
  schedule shows its cost per run where it is set up.
- A dataset's text goes through the same secret redaction as run
  results before it is stored.

## The saved form

```json
{
  "version": 1,
  "id": "ops",
  "name": "Ops this week",
  "style": "team-blue",
  "refresh": { "onOpen": "read", "runWhenStale": false, "every": 0 },
  "triggers": [ { "id": "mon8", "kind": "schedule", "enabled": true,
                  "schedule": { "mode": "weekly", "time": "08:00", "days": ["mon"] } } ],
  "filters": [ { "id": "team", "label": "Team", "input": "team", "values": "open-tickets.team" } ],
  "pages": [
    { "id": "p1", "title": "Overview", "tiles": [
      { "id": "open", "type": "stat", "x": 0, "y": 0, "w": 3, "h": 2,
        "data": { "flow": "weekly-tickets", "dataset": "open-tickets",
                  "run": "latest-ok", "value": "count" },
        "freshFor": "24h", "missing": "last-good",
        "thresholds": [ { "above": 50, "status": "warning" } ] },
      { "id": "by-team", "type": "chart", "chart": "bar", "x": 3, "y": 0, "w": 9, "h": 4,
        "data": { "flow": "weekly-tickets", "dataset": "open-tickets",
                  "x": "team", "y": "count()" } },
      { "id": "plan", "type": "picture", "asset": "assets/floor-2.svg",
        "data": { "flow": "room-sensors", "dataset": "rooms" },
        "layers": [ { "kind": "svgFill", "element": "{{row.room}}",
                      "rules": [ { "when": "status = 'down'", "status": "critical" } ] } ] }
    ] }
  ]
}
```

## Filters and flow inputs

A filter sits in a bar above the tiles, the same on every page. Kinds:
one choice, several choices, text, date range, number range, yes / no.
Choices come from a column's values, a typed list, or the flow input's own
choices. The default is a value or "the last one I picked".

**Controls** (each working in the third mockup):

| Control | For |
|---|---|
| Drop-down | one of many (over ~6) values |
| Radio buttons / segmented | one of 2–5, all worth seeing |
| Check boxes / chips | several of a few (chips where space is short) |
| Depends on | choices narrowed by another filter (Region → Country) |
| Slider | a threshold ("older than 20 days") |
| Range slider | between two numbers, ends typed too |
| Date range with presets | 7 days, 30 days, 90 days, this year, any, or dates |
| Stepper | a small count ("last N days") |
| Text box / search with suggestions | contains; suggestions from the column's values |
| Switch / single check box | on or off ("Only mine", "Hide archived") |
| Rating | at least N of 5 |

The designer suggests a control from the column's type and how many
values it has; the person can pick another. Filters sit on the left or as
a bar across the top. The active ones show as chips above the tiles, each
with ×, and **Clear all**. "Apply as I change" is on by default; turned
off, an **Apply** button collects the changes (for flows that are slow to
query). Each control carries a tag: *narrows* or *→ input name*.

A filter does one or both of:

- **Narrow**: tiles whose rows have the column show only matching rows.
  Free and instant, done by the backend's paged query.
- **Pass to a flow input**: **Run again** runs that flow with the value.
  The filter settings have a table, flow by flow and tile by tile: which
  column it narrows by, which input it fills. "All" passes nothing, so the
  input's own default is used.

**Variants.** A dataset is kept per set of input values that made it
(`team = Payments, since = this week`), up to 10 a flow, the oldest
dropped. Switching the filter to a value that has a variant is instant.
For a value with none, the tile does not show another team's numbers: it
says "No data for Team = Search yet: *Weekly tickets* has not run for it",
with **Run it for Search**.

**Run again with inputs.** The run dialog lists the flows, the inputs the
filters fill (locked), and asks for any input no filter gives, with the
flow's defaults. A dashboard schedule can run a flow for several values
("every Monday, for each team").

Filters are saved per person (the last values picked), not in the design.

## Drill down

Each chart mark, table row, picture layer and card can do one thing when
clicked:

- **Select it**: the page has a selection (`{{selected.team}}`), and tiles
  that choose to follow it narrow to it (a Card tile shows the record, a
  table filters). Click again, or the × on its chip, to clear.
- **Set a filter** for the whole dashboard (Team = the bar's team).
- **Open a page with it**: a page (often one hidden from the tabs, such
  as "Ticket") opens with values (`ticket = {{row.id}}`). A breadcrumb
  ("Overview (Team Mobile) › Ticket OPS-421") goes back.
- **Run a flow with it**: inputs from the row; asks first; runs in the
  background.
- **Open a link**: a URL, a file, a run.

## Alerts

A rule on a tile's data: **is above / is below / changes by more than /
any row matches / is older than**, with a severity (note, warning,
critical) and **for** (the first time, or two runs in a row).

- Checked when a run that feeds the tile ends; "is older than" is checked
  every hour. No polling of the flows.
- It fires once, then stays quiet until the value is back to normal.
  Snooze (1 hour, 1 day) and Acknowledge are on the alert.
- **Then**: notify in the app (the existing notifications; never over
  the app the person is using), and/or start a flow with
  `{{alert.text}}`, `{{alert.value}}`, `{{alert.tile}}` (post to Slack,
  open a ticket). This is a new trigger kind, `alert`, so the Triggers
  screen shows it.
- Quiet hours hold notifications (not the flows).
- The tile shows the alert's state as an icon and words. The dashboard
  has an Alerts list with each rule's state and history.

## Ask about it

A chat panel beside the dashboard. It answers from the dashboard's
datasets as tables (as `flowsql.ChatTables` gives step results to chats
now), with the filters in force, and shows which datasets it read. It
reads only; it runs a flow only when asked, and asks first.

- An answer's chart or table has **Add as a tile**; an answer can be
  added as a note on a tile.
- It needs AI. The panel says so, with the cost, before the first
  question; the rest of the dashboard does not.
- Under it is a Chatflow made from the dashboard, so it can be opened in
  Ask AI and given tools later.

## Snapshots and sending

A snapshot is the dashboard as it is now, as one file:

- **HTML**: data, pictures, fonts and style inside; charts keep their
  tooltips and table views (a small script, the only one a dashboard
  file has, and no network); opens anywhere.
- **PDF**: through the same fonts the presentation tool bundles.
- **PNG**: one page, for a chat message.

Choices: which pages, the filters (as they are now, or given), notes in or
out, and a footer with how old each tile's data is.

**Send it every Monday…** drafts a flow: a schedule → **Run again**
(waits for the dashboard's flows) → a **Dashboard snapshot** step (a new
step kind, also a built-in tool `dashboard_snapshot`) → email or Slack.
The draft opens in Flows for review; nothing is sent until its schedule
is turned on. On the command line: `headless dashboard snapshot`.

## Notes, Home pins, versions

- **Notes** go on a tile, or on one point of a chart (a dashed line and
  a word on the chart, the note under it). A note has who wrote it (git's
  `user.name`) and when, and can end on a date. Notes are kept with the
  dashboard but not in its versions, and appear in snapshots unless left
  out.
- **Home pins**: pin a tile or a whole page. Home shows pinned tiles live,
  with the same soft messages and alert badges; a pinned page shows as a
  small card that opens it.
- **Versions**: every save keeps one, with a line saying what changed
  ("Chart: bar → stacked bar", "New page Building"). Restore makes a new
  version, so nothing is lost. The last 20 are kept.

## Also

- **Trends for free.** Every dataset with `keep` is a history: "compared
  with the last run" on stats, and line charts over runs, with no work in
  the flow.
- **Accessible by default.** Every chart has its table view; tiles are
  reached by keyboard in reading order; status is never colour alone;
  dark mode picks its own colour steps.

## Order to build

1. **Datasets and read-only dashboards.** Publish as dataset; Stat,
   Table (paged), Chart, Text and Status tiles; pages; soft messages;
   read again on `run.end`; the CLI list and snapshot.
   *Built 2026-12-15 on branch `feature/dashboards` (not merged yet). The
   snapshot is static HTML only; the editor sets tile width and height
   from lists (no dragging yet).*
2. **Running in the background.** Run in background everywhere; Run again
   with the cost check; the dashboard's own triggers.
   *Built 2026-12-16: Run in background (Flows › Runs), Run again with the
   AI-step estimate, run when stale, read every N minutes, a dashboard
   schedule (kept with the triggers' state; not listed on the flows'
   Triggers screen), `headless -refresh [-run]`. Dashboard runs start at
   once, one per flow; they do not wait in the trigger queue.*
3. **Look.** Styles shared with presentations, custom CSS import, fonts.
   *Built 2026-12-16: one style for both (a presentation style's paper tone
   in the light theme, its deep tone in the dark), CSS of the dashboard's
   own (cleaned on save, scoped when shown), CSS and font import with the
   files a CSS names; snapshots wear the same look. Styles stay in
   `presentation-styles`; there is no separate `dashboard-styles` folder.*
4. **Pictures and overlays**, HTML and Card tiles.
   *Built 2026-12-16: a Picture tile (an SVG or a photo from the
   dashboard's files) with layers: on an SVG's shapes by id (fill,
   outline, level, rotate, text, show, motion), or placed by % (pin, label,
   card, bubble, heat spot, HTML box); status rules with a small condition
   language (`temp > limit + 3`, `and`, `or`, `not`, `contains`); a legend
   of statuses; click the picture in Edit to add a pin. HTML tiles (a
   template, values escaped, shown in a sandboxed frame) and Card tiles
   (one row). Stat tiles take status rules too. Edit previews unsaved
   changes. Click actions on layers are kept in the saved form but act
   from stage 5.*
5. **Filters and flow inputs** (with variants), **drill down**, trends.
   *Built 2026-12-16: a filter bar (top or left) with every control in
   the table above, suggested from the kind and the number of choices;
   choices from the column, a typed list or the flow input's options, and
   "depends on"; active chips with × and Clear all; Apply as I change (or
   an Apply button). A filter narrows rows (tables page through the
   narrowed rows) and fills flow inputs: tiles show the results kept for
   that value (the last 30 runs, by `Record.Inputs`), or say "No data for
   Team = Search yet" with Run it. Run again asks for the inputs, the
   filters' ones fixed. A schedule can run once for each of a filter's
   typed choices. Clicks: select (tiles that follow the selection), set a
   filter, open a page (hidden pages, with a way back), run a flow (only
   flows the dashboard's clicks name), open a link (https, a run, a
   project file), show a picture row as a card. A stat's change can be
   against the run before, a week before, or the oldest result kept.
   Filter values are kept per dashboard in the app (for you), not in the
   design.*
6. **Alerts** (and the `alert` trigger), **snapshots** (HTML, PDF, PNG,
   the snapshot step and "Send it every Monday").
   *Built 2026-12-16: alert rules per tile (above, below, changes by %,
   rows match a condition, older than N hours) with a severity and "two
   runs in a row"; checked when a run that feeds the tile saves its data,
   and every hour for "older than". An alert fires once, notifies (the
   notification opens the dashboard) and/or starts a flow with
   `{{alert.text}}` and friends in its inputs; Snooze (1 hour, 1 day) and
   "I have seen it"; quiet hours hold notifications, not flows. The state
   and history are kept in `dashboards/alerts/<id>.json`. Tiles show a
   badge with the severity in words; the Alerts list has each rule's
   state and history; a flow's Triggers screen lists the alerts that start
   it (the `alert` trigger is not a kind of trigger the flow saves).
   Snapshots: HTML, PDF or PNG (the browser renders the same page, with
   every network request blocked), chosen pages, the filters on now;
   `dashboard_snapshot` is a built-in tool rather than a new step kind.
   "Send it every week" drafts a flow (a weekly schedule, off; the
   snapshot; notify to Slack, Teams, a webhook or this computer). There
   is no email channel, and the drafted flow does not run the
   dashboard's flows first. `headless -snapshot … -out x.pdf` makes a
   PDF or PNG from the extension. Notes in or out and the age footer are
   left for stage 7, with notes.*
7. **Notes, Home pins, versions, Ask about it, Describe it.**
   *Built 2026-12-16: notes on a tile, or on one point of a chart (a
   dashed line on a column or line chart, a dashed outline on a bar
   list's row), with git's `user.name` and an optional last day; kept in
   `dashboards/notes/<id>.json`, apart from versions, and in snapshots
   unless left out. Pins: a tile (its ⋯ menu) or a page (the dashboard's
   ⋯ menu) on Home, live, with a way back and Unpin; a pin whose tile is
   gone says so. Versions: every save keeps the design with a line of
   what changed (the last 20, in `dashboards/versions/<id>/`); Restore
   saves it again as a new version. Ask about it opens a Chatflow, "Ask
   about <name>", in Chats rather than a panel beside the dashboard: its
   setup reads each dataset through the new read-only built-in tool
   `dashboard_data`, with the filters on now, and the chat only reads. It
   is made again from the dashboard each time, keeping your changes to its
   chat step. "Add as a tile" from an answer is not built. Describe it
   (the ⋯ menu, and the empty screen) asks the AI for a dashboard from the
   datasets that exist, saves it as a new dashboard, and says what it left
   out and why.*

   *Also built 2026-12-16, after stage 7: the AI flow designer is taught
   `publish` (a step's result kept as a dataset, at most 4, never
   secrets) and uses it when the request asks for a dashboard, numbers to
   watch, trends or a status board; its option cards say what they
   publish, and using one offers "Make a dashboard". **Make a dashboard
   from this flow** (under a step's publish settings, and that offer)
   builds one with no AI: stats first (a value, or a count of rows), how
   the runs went, then for each table a bar chart by its first grouping
   column (2–12 distinct words, once there is data) and the table, and
   text tiles.*

   *Also built 2026-12-16: dashboard runs and Ask AI. Every Run again,
   schedule, old-data run and click that starts flows is a dashboard run
   (`dashboards/runs/<id>/dr-<time>-<hex>.json`, the last 50) with its flow
   runs; ⋯ › Runs… lists them with how each went. Ask AI takes a dashboard
   as a source (as it is now, or as a run left it: a dataset's result from
   one of the run's flow runs, else the newest from before it started).
   The AI reads it with `dashboard_design` (the design JSON, each dataset's
   shape and first rows, the run, recent runs, how to change it) and
   `dashboard_data` (with `run`), and changes it with `dashboard_edit`:
   the whole design, checked like any save, kept as a version "Changed by
   the AI in Ask AI: …", announced as `dashboard.saved` so an open
   dashboard follows. Flows › Start's quick wizard asks "chat about the
   results, or see them on a dashboard?": WizIntent.Dashboard tells the
   drafts to publish and makes the dashboard on Apply.*

## Questions to settle

- One style for decks and dashboards, or two kinds that look alike?
- Should "Run again" on a dashboard with several flows run them one after
  another (in the order their datasets depend on each other) or all at
  once within the queue's limit?
- How much dataset history to keep by default (`keep`): 30 runs, or by
  age (90 days)?
- Dashboards in the project only, in the library only, or both (as flows)?
- Variants: is 10 per flow enough, and should a schedule "for each team"
  be in the first version of filters?
- Snapshot HTML keeps tooltips with a small script: acceptable, or
  should snapshots be script-free (table views shown instead)?
- Alerts: notify only in the app, or also as a macOS notification when
  the app is in the background?
