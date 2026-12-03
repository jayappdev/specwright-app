# Connectors and sources

A **connector** (a **source**) is something a conversation is connected
to so the AI can use it: your files, a database, a web page, a project
tool that reaches an API. On **Flows › Start**, the **Sources** row shows
them; **+ Connect** adds one. They stay connected for the whole
conversation (every turn carries them), and the AI uses them quietly
when they help; each answer lists the tools it used.

## Kinds

- **Your preferences** and **Memory** (switches): how you like answers,
  and what chats have learned.
- **FlowWright guide**: this documentation, so the AI can answer questions
  about the app itself (`app_guide`).
- **File or folder** from the project: read with `read_file`,
  `list_directory`, `text_search`.
- **Database or data files**: an SQLite file (`.db`, `.sqlite`), or CSV,
  TSV, JSON, JSON-lines files (a folder for several; each file is a
  table). Queried read-only with `query_data`.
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
