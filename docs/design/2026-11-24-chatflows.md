# Chatflows — design

Status: agreed in conversation on 2026-11-24, not built yet.

A **Chatflow** is a flow with a **Chat step**. It starts a chat session
with its inputs, environment variables and secrets. The steps before the
Chat step run once per session. In the chat, the AI runs only the steps a
question needs. Secrets and settings stay hidden behind the scenes.

## 1. Designing a Chatflow (Flow designer)

- A Chatflow is designed in the **Flow designer**, on the same canvas with
  the same steps and tools. Adding a **Chat** step from the palette makes
  a flow a Chatflow. There is one Chat step per Chatflow.
- **Before the Chat step: setup.** These steps run once when a session
  starts (connect, load context, run base queries). Their results are kept
  in the session.
- **After the Chat step: the chat's tools.** Each **branch** leaving the
  Chat step is one tool, named after its first step. Its steps run in
  order when the AI calls it.

  ```
          ┌→ Query sales → Chart        = tool "Query sales"
  Chat ──┼→ Fetch runbook page          = tool "Fetch runbook page"
          └→ Search tickets → Table     = tool "Search tickets"
  ```
- **The Chat step's settings:**
  - Instructions and persona: what the assistant is for and how it
    answers.
  - Starter questions, shown when a session is empty.
  - Optionally, its own model (otherwise the app's).
  - A session budget (cost/tokens; default: the project's).
- **Step fields in the chat's tools:** fields the author set stay fixed,
  using values or `{{session.<step>}}` / `{{chat.message}}`. The AI fills
  only the empty fields from the question, as "Describe, AI builds the
  arguments" does today.
- **Environment and secrets (on the Chatflow):**
  - Variables: name = value (non-secret, e.g. `REGION=eu`). Each can be
    overridden by the same variable in the app's environment.
  - Secrets: by name only. Values come from the session, the keychain, or
    are asked for once. They are never written to the session, shown in
    the chat, or sent to the AI.
  - Both are resolved once at session start and given to every step the
    session runs.
- Chatflows are **chat only**: Run flows, schedules and triggers skip them.
- New Chatflows start from the Chat step. The Flow step guide gets a
  **Chat** section with an example Chatflow to open in the designer.

## 2. Sessions

- **Starting a session:** fill the Chatflow's inputs once on a short
  form, as Run flow does. The setup steps run, then the chat opens.
- **What a session keeps:**
  - the setup steps' results, which are reused and not fetched again;
  - the results of steps that messages ran ("now group that by region"
    can use the last query's rows);
  - the AI's own conversation: one per session, resumed each message
    (Claude `--resume` / Copilot session id), so the context is not sent
    again. If it cannot be resumed (the agent changed), the history is
    replayed once into a new conversation.
- **Saved and resumable:** sessions are saved with their messages and
  data. They are listed per Chatflow and can be reopened days later, even
  after the app restarts.
- **Storage:** `.codegen/chats/<chatflow>/<session>/` in the project
  (git-ignored). It holds `session.json`, `messages.jsonl`, `data/` (step
  outputs) and `files/` (attachments). It never holds secrets.
- **Titles:** sessions are named from the first question. They can be
  renamed, deleted or archived.
- **Export:** a session can be saved as Markdown (questions, answers,
  tables) to share.

## 3. Per message

- The chat AI gets the Chat step's instructions, the session data (on
  first use; afterwards it is already in the conversation) and the
  available tools. It runs only the tools the question needs.
- **Safety:**
  - read-only steps (queries, fetches, transforms, charts, reading tools)
    run at once;
  - steps that write, send or run commands ask the person first, in the
    chat (Allow once / Allow for this session / Deny).
- **Streaming:** text appears as the AI writes it, step chips appear as
  steps run, and a Stop button stops the message.

## 4. The Chats screen

- A new **Chats** item in the left rail, next to Run flows.

```
┌─ Chats ────────┬─ Sales Q&A · Session 3 ──────────────┬─ Session ─────────┐
│ ▾ Sales Q&A     │ 🧑 Which region grew most?           │ ✔ Setup ready     │
│   ● Session 3   │ 🤖 ▸ ran Query sales (0.8 s)          │   loaded 9:02     │
│   ○ Session 2   │    EU grew 18%, US 6% …               │ Inputs            │
│ ▸ Runbook help  │                                       │   year: 2026      │
│                 │                                       │ Data (3)          │
│ + New session   │ [ Ask about the data…          ] ➤   │ Can run (4 steps) │
└─────────────────┴───────────────────────────────────────┴───────────────────┘
```

- **Left:** Chatflows with their sessions, and **+ New session**.
- **Middle:** the conversation, with the message box at the bottom.
- **Right (collapsible):**
  - setup status and when the data was loaded;
  - the inputs;
  - variable names (not values);
  - the session's data;
  - the steps it can run;
  - budget used.
- **Answers can show:**
  - Markdown;
  - sortable tables from step rows;
  - charts and KPI tiles (inline, with Export PNG);
  - links to files a step saved (open in the app's preview).
- **Step runs show as compact chips** ("▸ ran Query sales · 0.8 s"). Click
  one for its arguments and output. Secrets never appear.
- **The message box:**
  - attach files or images (drop or paste), which become session data;
  - starter questions on an empty session;
  - 2–3 suggested follow-ups after each answer;
  - slash commands: `/refresh` (rerun setup), `/data` (list session
    data), `/steps` (what it can run).
- **Open in its own window:** a Chatflow in a runner-style window for
  people who only chat, with no designer and no settings.

## 5. Build order (proposal)

1. **Model and storage:** the Chat step, Chatflow variables and secrets,
   session files, and the designer palette and inspector for the Chat
   step.
2. **Sessions:** the start form, setup steps run once, saved and resumed
   sessions, and the AI conversation resumed per session.
3. **Per message:** branches as tools, the AI filling fields, read-only
   steps run freely, approval for the others, and streaming with chips.
4. **Chats screen:** three columns, tables, charts and files in answers,
   attachments, follow-ups, starters and slash commands.
5. **Extras:** own window, titles, rename/delete, export to Markdown,
   and the guide section with an example.

Each step lands as its own commit with `make check` passing.

## Data catalog and search (after step 5)

Sending every setup result whole costs tokens on every turn (the model
re-reads the conversation), and data over ~80 KB was simply left out. Each
session now has an index, `index.db` (SQLite, git-ignored with the session):

- **Tables.** Data that reads as a table (CSV/TSV/;/| separated, a JSON
  array of objects or one inside an object, JSON lines, a Markdown table)
  becomes an SQLite table named after the data item (`setup-sales.csv` →
  `setup_sales`), columns typed INTEGER/REAL/TEXT from their values.
- **Documents.** Everything else (pages as their text) is cut into passages
  of ~1,200 characters along paragraphs, each with its Markdown heading
  path, in an FTS5 index (`porter unicode61`: "sales" finds "sale"; BM25
  ranking, a heading match counts double).
- The index follows the session's data (`Index.Sync` on every question):
  setup results, branch results and attachments are added when new or
  changed; the chat's own query/search results are not indexed.

What the AI gets:

- Data up to 20 KB (80 KB in all) still goes whole; a table also says it
  can be queried.
- Larger data goes as a **catalog**: a table's name, row count, typed
  columns and first 5 rows; a document's size, passage count and start.
- The **passages that best match each question** (top 4) are sent with it,
  so most document questions need no extra turn.
- Two built-in tools, run locally and at once (no permission: read-only):
  `data.query` (one SELECT/WITH, `PRAGMA query_only`, 15 s, 200 rows) and
  `data.search` (top 8 passages). At most 8 per question, besides the 4
  branch runs.
- A branch result longer than what is sent back (15 KB) is indexed at once
  and the AI is told which table holds all of it.

Costs: no new dependency (modernc.org/sqlite, already used for history,
includes FTS5); indexing is milliseconds to seconds, once per data item. A
query or search costs one more AI turn (a premium request with Copilot);
small data, sent whole, needs none.

The session panel shows each item's kind (table · rows / text · passages),
a "queried"/"searched" badge on data too large to send, and the built-in
tools under Can run; a query's SQL shows in its step chip.
