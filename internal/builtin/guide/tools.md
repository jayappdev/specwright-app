# Tools

A **tool** is something the AI and flows can run: a script, a command, an
API call. Tools have parameters, an output (often JSON with a declared
shape) and are tested before use.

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
  `json_report`, `export_doc`), `notify`, `ask_user`, `app_guide`.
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
