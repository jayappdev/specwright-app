# Connectors and sources

A **connector** (a **source**) is something a conversation is connected
to so the AI can use it: your files, a database, a web page, a project
tool that reaches an API. On **Flows › Start**, the **+** button in the
message box opens the context menu:

- **Upload files** from this computer (or paste them into the box): saved
  in the project (`.codegen/attachments`) and connected.
- **Web page…**
- **Project files or folders…**, **Database or data files…**, **Project
  tools** (grouped by category; pick one or more), **Knowledge bases**
  (see Knowledge bases and skills), **Skills**.
- Switches: **Workflow Studio guide**, **Your preferences**, **Memory**, **Web
  access** (off: no web pages but the connected ones), **All project
  tools** (on: the AI may pick any approved tool).

What is connected shows as chips next to the **+** (× removes one); a
switch turned away from its default shows as a chip too ("No memory"),
which turns it back. Everything stays connected for the whole
conversation (every turn carries it), and the AI uses it quietly when it
helps; each answer lists the tools it used.

## Kinds

- **Your preferences** and **Memory** (switches): how you like answers,
  and what chats have learned.
- **Workflow Studio guide**: this documentation, so the AI can answer questions
  about the app itself (`app_guide`).
- **File or folder** from the project: read with `read_file`,
  `list_directory`, `text_search`.
- **Database or data files**: an SQLite file (`.db`, `.sqlite`), or CSV,
  TSV, JSON, JSON-lines files (a folder for several; each file is a
  table). Queried read-only with `query_data`; JSON files and tool
  results can also be queried with `jsonata` (a JSONata expression).
- **Web page**: fetched with `fetch_webpage`.
- **Project tool**: any approved tool, which is how to reach other
  databases (Postgres, MySQL, a data warehouse) and APIs (Jira, GitHub,
  a CRM): make a tool that runs the query or calls the API, then connect
  it.

## Connecting a tool: parameters and credentials

Picking a project tool (on Flows › Start, + › Project tools; or as a
knowledge base's source) opens **Connect**:

- **Parameters**: the tool's arguments (the region, the project key, the
  query). Keep them for **this conversation**, or **save them for the
  project** (`.codegen/connections.json`) so the tool starts from them
  next time. A knowledge base keeps its own.
- **Credentials**: the tool's secrets (an API token, a database
  password), with where each comes from now. Keep a value for **this
  session** (in memory until the app closes) or **save it for the
  project**, encrypted (Settings › Secrets). A tool then finds it behind
  the scenes, without asking: this session's value first, then the
  project's, the environment, the keychain.
- **Fetch its data now**: the tool runs at once and what it gave is saved
  (`.codegen/connections/<tool>/`) and added to the conversation, so the
  next questions are answered from it. The AI is also told the tool's
  arguments, to run it again when a question needs fresher or other
  data.

Credentials are never shown to the AI and are hidden in results and
history.

## Saved connectors: fixed configuration, queries by the AI

A **saved connector** (Knowledge › **Connectors**) is a project tool set
up once as a live data source: a Postgres, Oracle or DuckDB database, a
web page, an API. Each of the tool's parameters is either:

- **configuration**: a fixed value (the host, the schema, the region),
  saved with the connector; or
- **decided by the AI** each call: the query, the SQL, the link, the
  search. Parameters named like these are marked so by default.

Its credentials are the tool's secrets, set in the same dialog for the
session or the project, and **kept for that connector only**: two
connectors of one tool (FB_production and process_tracking, both
Postgres) each keep their own `DATABASE_URL`. A connector without its
own falls back to the tool's. A call sets only the values the AI decides; it
cannot change the configuration or the credentials, and the AI never
sees them. Kept in `.codegen/connectors.json`.

Import one where you talk to the AI:

- **Flows › Start** and **Ask AI**: **+** › **Connectors**.
- **Chats**: the **Connectors** button in a session's header. A
  connector added mid-conversation is announced with your next message.

The AI then runs it with `use_connector` (`connector` and `values`), or
in Chats as a `connector:<id>` call; in Chats its result is saved as
session data, which `data.query` can query further.

In a flow, a tool step with `"connector": "<id>"` runs that connector:
its configuration replaces the step's arguments of the same name, and
its own credentials are used. The AI Designer is told each connector
(id, configuration, what is set per run, what it reaches).

## Examples

- Connect `data/shop.db`, ask "Top 5 customers by revenue this year?":
  the AI lists the tables, writes one SELECT, answers with a table.
- Connect the folder `exports/` (CSV files): "How many orders per
  region?" — each CSV is a table.
- Connect the tool `jira-search`: "What is blocking release 4.2?"
- Connect `https://example.com/pricing`: "Summarise the plans."
- Make a connector "Sales DB" from `postgres-query`, with `sql` decided
  by the AI and `limit` fixed at 500; import it in a chat: "Revenue by
  month this year?" — the AI writes the SELECT, the connection stays as
  saved.

## Safety

Databases are opened read-only and only inside the project. Tools that
change things ask before they run (when the AI is doing a task). Secrets
are never shown to the AI.
