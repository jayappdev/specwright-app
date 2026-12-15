# Tool categories, knowledge bases and skills

Status: built 2026-12-04 on branch feature/flow-intro.

## Categories

Every tool is one of:

- **Connector**: reaches a system outside to fetch or post data (web
  pages, APIs, databases: Postgres, Snowflake…). Built in: fetch_webpage,
  http_request, query_data, notify.
- **Data transformer**: turns data into another form (diagrams ⇄ text,
  Markdown → HTML, tables, charts, documents). Built in: chart, table,
  dashboard, json_report, export_doc, file_compare.
- **Knowledge**: finds and reads what the project knows (files, docs,
  knowledge bases, the guide). Built in: read/search tools, git,
  app_guide, search_knowledge.
- **Action**: changes the workspace or runs something (the request's
  three categories leave these out; they are a fourth group).

Built-ins are fixed; a project tool's category is worked out from its
name, description and parameters (internal/core/toolcategory.go) until
chosen on its page. Kept in the app's data folder (tool-categories.json)
like tags: never part of approval. The Tools screen groups by category
by default; the palette and the Start page's + menu group the same way.

## Knowledge bases (internal/core/knowledge.go)

Named sets of sources: project folders and files, web pages, a tool's
output (a connector's export: Confluence, SharePoint, a database query),
indexed into .codegen/knowledge/<id>/index.db (chat.Index: passages for
full-text search, tables for SQL). Limits: 2 MB per file, 5,000 documents,
80 MB. `search_knowledge` (built-in, read-only): query → passages,
sql + kb → rows, nothing → the list. Managed on the Knowledge screen;
connected on Flows › Start (+ › Knowledge bases).

## Skills

The existing skill libraries (.codegen/skills/…/SKILL.md), listed on the
Knowledge screen (Manage skills opens the libraries); + › Skills connects
one: the AI reads it before answering and follows it.

## Not built

- Indexing on a schedule or when files change (Index again by hand).
- Ready-made connectors for Confluence, Snowflake, Postgres: a project
  tool does it today (make one on the Tools screen, then use its output
  as a source).
- Semantic (embedding) search: full-text search with BM25 only.
