# Built-in tools

Agent tools compiled into the app (`internal/builtin`), so no one can modify them. Each is exposed as its own MCP tool by agentbridge, and as `"$CODEGEN_TOOL" tool <name>` where MCP is not available, and is attached to every workflow step and playground prompt. The list below is generated from the registry (`go run ./scripts/gen-builtins`).

<!-- generated: builtin tools -->
71 tools.

- **Read:** `read_file`, `read_outline`, `read_symbol`, `read_document`, `list_directory`, `jsonata`, `query_data`, `find_tools`, `app_guide`, `spec_index`, `spec_report`, `work_record`, `code_map`, `propose_revision`, `spec_propose_obsolete`, `search_knowledge`, `validate_data`, `openapi_inspect`, `redact_pii`, `date_calc`, `data_diff`
- **Search:** `file_search`, `text_search`, `find_usages`, `workspace_changes`, `secret_scan`, `git`, `file_compare`
- **Edit:** `save_knowledge`, `knowledge_gather`, `knowledge_structure`, `knowledge_publish`, `create_file`, `create_directory`, `edit_file`, `apply_edits`, `move_path`, `delete_path`, `git_commit`, `spreadsheet`, `export_doc`, `template_render`
- **Run:** `run_command`, `get_command_output`, `get_problems`, `lint_format`, `coverage`, `dependency_audit`, `test_runner`, `affected_tests`
- **Web:** `use_connector`, `fetch_webpage`, `html_extract`, `browse_page`, `page_screenshot`, `wait_until`, `http_batch`, `http_request`, `notify`
- **Plan:** `ask_user`, `state_store`, `todo_list`
- **Charts:** `chart`, `table`, `json_report`, `dashboard`, `dashboard_snapshot`, `dashboard_data`, `dashboard_design`, `dashboard_edit`, `presentation`
<!-- end generated -->

`fetch_webpage` returns a readable summary by default (`format: text`, for the AI: the URL and status, then the page's text, cut at `max_chars`, 20,000 by default). With `format: raw` it returns exactly the response body — an API's JSON as is, with nothing added before or after — for a later step to parse; it fails on an error status, binary content, or a body longer than `max_chars` (by default the whole response, up to 5 MB) instead of passing on cut data. A `fetch_webpage` step added in the Flow designer starts with `format: raw`, and arguments with fixed choices are dropdowns. With `format: json` (also the whole response by default) it returns the response wrapped in a JSON object, when the status and headers matter too: `url` (after redirects), `status`, `statusText`, `ok` (2xx), `contentType`, `title` (HTML pages), `headers` (lower-case names; cookies are never passed on), `json` (the body parsed, when it is JSON) or `body` (its text, HTML as readable text), `size`, `truncated` (the body was longer than `max_chars`) and `binary`. An error status is data in this mode, not a failure, so a Decision can check `ok` or `status`. The Flow designer knows this shape: a step after it sees the fields in its Data panel and path suggestions, e.g. a Loop with **List from** `json.items`.

Paths are confined to the workspace (symlinks included), deletes go to a trash folder, and output is redacted. IT can turn tools off per machine with `"disabledBuiltinTools"` in the policy file. Tested end to end with Claude Code 2.1.318 and GitHub Copilot CLI 1.0.107. After changing `internal/builtin/registry.go`, run `go run ./scripts/gen-builtins` to refresh the browser preview's copy.
