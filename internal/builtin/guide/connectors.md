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
- Switches: **FlowWright guide**, **Your preferences**, **Memory**, **Web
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
- **FlowWright guide**: this documentation, so the AI can answer questions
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

## Examples

- Connect `data/shop.db`, ask "Top 5 customers by revenue this year?":
  the AI lists the tables, writes one SELECT, answers with a table.
- Connect the folder `exports/` (CSV files): "How many orders per
  region?" — each CSV is a table.
- Connect the tool `jira-search`: "What is blocking release 4.2?"
- Connect `https://example.com/pricing`: "Summarise the plans."

## Safety

Databases are opened read-only and only inside the project. Tools that
change things ask before they run (when the AI is doing a task). Secrets
are never shown to the AI.
