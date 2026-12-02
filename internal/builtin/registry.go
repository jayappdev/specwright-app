package builtin

import "codegen/internal/flow"

// registry lists every built-in tool. Descriptions are written for the
// model: what the tool is for, when to prefer it, and what it returns.
var registry = []Tool{
	// --- read -------------------------------------------------------------
	{Name: "read_file", Title: "Read file", Group: "read", ReadOnly: true, run: readFile,
		Desc: "Read one or more text files from the workspace with line numbers (`  12 | code`). Use start_line/end_line for large files; the result says how to continue when it is cut off. Prefer this over shell `cat`.",
		Schema: obj(map[string]any{
			"path":       p("string", "File path relative to the workspace root"),
			"paths":      arr(p("string", "file path"), "Several files to read in one call (whole files)"),
			"start_line": p("integer", "First line to read (1-based, default 1)"),
			"end_line":   p("integer", "Last line to read (inclusive, default end of file; at most 2000 lines per call)"),
		})},
	{Name: "list_directory", Title: "List directory", Group: "read", ReadOnly: true, run: listDirectory,
		Desc: "List a directory of the workspace (directories first, with sizes and entry counts). depth > 1 shows a tree. Skips .git, node_modules, build output and .gitignore'd paths unless include_ignored is true.",
		Schema: obj(map[string]any{
			"path":            p("string", "Directory relative to the workspace root (default: the root)"),
			"depth":           p("integer", "Levels below the directory to show, 1-6 (default 1); folders at the last level are marked \"not expanded\""),
			"include_ignored": p("boolean", "Also show ignored and dependency folders"),
		})},
	// --- search -----------------------------------------------------------
	{Name: "file_search", Title: "Find files", Group: "search", ReadOnly: true, run: fileSearch,
		Desc: "Find files by glob pattern, e.g. `**/*.java`, `src/**/Order*.{ts,tsx}`, `pom.xml`. A pattern without `/` matches file names anywhere. Returns workspace-relative paths.",
		Schema: obj(map[string]any{
			"pattern":         p("string", "Glob: ** any folders, * within a name, ? one character, {a,b} alternatives"),
			"path":            p("string", "Only search under this directory"),
			"max_results":     p("integer", "Default 200"),
			"include_ignored": p("boolean", "Also search ignored and dependency folders"),
		}, "pattern")},
	{Name: "text_search", Title: "Search text", Group: "search", ReadOnly: true, run: textSearch,
		Desc: "Search file contents across the workspace, fast and in parallel (like ripgrep). Literal by default; set is_regex for RE2 regular expressions. Smart case: case-insensitive unless the query has capitals. Results are grouped by file as `line: text`, optionally with context lines.",
		Schema: obj(map[string]any{
			"query":           p("string", "Text or regular expression to find"),
			"is_regex":        p("boolean", "Treat query as an RE2 regular expression"),
			"case_sensitive":  p("boolean", "Force case-sensitive matching"),
			"whole_word":      p("boolean", "Match whole words only"),
			"path":            p("string", "Only search under this directory"),
			"include":         arr(p("string", "glob"), "Only files matching these globs, e.g. [\"**/*.java\"]"),
			"exclude":         arr(p("string", "glob"), "Skip files matching these globs"),
			"context_lines":   p("integer", "Lines of context before and after each match (0-5)"),
			"max_results":     p("integer", "Total matches to return (default 200)"),
			"max_per_file":    p("integer", "Matches per file (default 50)"),
			"include_ignored": p("boolean", "Also search ignored and dependency folders"),
		}, "query")},
	{Name: "find_usages", Title: "Find usages", Group: "search", ReadOnly: true, run: findUsages,
		Desc: "Find where a symbol (class, function, method, variable) is defined and referenced across the workspace. Definitions are listed first. Text-based with language-aware heuristics, so it works for any language without a compiler.",
		Schema: obj(map[string]any{
			"symbol":      p("string", "A single identifier, e.g. PlaceOrderService"),
			"path":        p("string", "Only search under this directory"),
			"include":     arr(p("string", "glob"), "Only files matching these globs"),
			"max_results": p("integer", "Default 300"),
		}, "symbol")},
	{Name: "workspace_changes", Title: "Source control changes", Group: "search", ReadOnly: true, run: workspaceChanges,
		Desc: "Show uncommitted changes in the workspace: git status (branch, staged, unstaged, untracked) and the diff against HEAD. Use it to review what you or the user changed.",
		Schema: obj(map[string]any{
			"path":         p("string", "Only changes under this path"),
			"include_diff": p("boolean", "Include the patch (default true)"),
			"max_bytes":    p("integer", "Truncate the diff after this many bytes (default 40000)"),
		})},
	// --- edit -------------------------------------------------------------
	{Name: "create_file", Title: "Create file", Group: "edit", run: createFile,
		Desc: "Create a file with the given content (parent folders are created). Fails if the file exists unless overwrite is true; to change part of an existing file use edit_file instead.",
		Schema: obj(map[string]any{
			"path":      p("string", "File path relative to the workspace root"),
			"content":   p("string", "Full file content"),
			"overwrite": p("boolean", "Replace the file if it already exists"),
		}, "path", "content")},
	{Name: "create_directory", Title: "Create directory", Group: "edit", run: createDirectory,
		Desc:   "Create a directory (and its parents) in the workspace. Succeeds if it already exists.",
		Schema: obj(map[string]any{"path": p("string", "Directory relative to the workspace root")}, "path")},
	{Name: "edit_file", Title: "Edit file", Group: "edit", run: editFile,
		Desc: "Change part of an existing file by exact text replacement: old_text must match the file exactly (including whitespace) and once, unless replace_all is true. Send several changes at once with `edits` (applied in order, all or nothing). Alternatively replace a line range with start_line/end_line + new_text. Returns a diff of the change; on a mismatch it says where similar text is.",
		Schema: obj(map[string]any{
			"path":        p("string", "File path relative to the workspace root"),
			"old_text":    p("string", "Exact text to replace (copy it from read_file, without the line-number prefix)"),
			"new_text":    p("string", "Replacement text"),
			"replace_all": p("boolean", "Replace every occurrence of old_text"),
			"start_line":  p("integer", "Line range mode: first line to replace"),
			"end_line":    p("integer", "Line range mode: last line to replace (inclusive)"),
			"edits": arr(obj(map[string]any{
				"old_text": p("string", "Exact text to replace"), "new_text": p("string", "Replacement"), "replace_all": p("boolean", "All occurrences"),
				"start_line": p("integer", "Line range mode start"), "end_line": p("integer", "Line range mode end"),
			}), "Several edits to apply in order, atomically"),
			"dry_run": p("boolean", "Show the diff without writing"),
		}, "path")},
	{Name: "move_path", Title: "Move or rename", Group: "edit", run: movePath,
		Desc: "Move or rename a file or directory inside the workspace. If `to` is an existing directory the item is moved into it.",
		Schema: obj(map[string]any{
			"from":      p("string", "Existing path"),
			"to":        p("string", "New path"),
			"overwrite": p("boolean", "Replace an existing destination"),
		}, "from", "to")},
	{Name: "delete_path", Title: "Delete", Group: "edit", run: deletePath,
		Desc: "Delete a file or directory in the workspace. Deleted items are moved to SpecWright's trash, so they can be recovered. Non-empty directories need recursive=true.",
		Schema: obj(map[string]any{
			"path":      p("string", "Path relative to the workspace root"),
			"recursive": p("boolean", "Allow deleting a non-empty directory"),
		}, "path")},
	// --- execute ----------------------------------------------------------
	{Name: "run_command", Title: "Run command", Group: "execute", run: runCommand,
		Desc: "Run a shell command in the workspace (non-interactive, no stdin; CI=1). Returns combined output (last 64 KB) and the exit code. For servers, watchers or long builds set background=true and read progress with get_command_output.",
		Schema: obj(map[string]any{
			"command":         p("string", "Shell command, e.g. `./mvnw -q test` or `npm test -- --watch=false`"),
			"cwd":             p("string", "Directory relative to the workspace root (default: the root)"),
			"timeout_seconds": p("integer", "Stop the command after this long (default 120, background 1800, max 3600)"),
			"background":      p("boolean", "Start it and return immediately with an id"),
		}, "command")},
	{Name: "get_command_output", Title: "Command output", Group: "execute", ReadOnly: true, run: getCommandOutput,
		Desc: "Read the output of a background command started by run_command, optionally waiting for it or stopping it. Without an id, lists background commands.",
		Schema: obj(map[string]any{
			"id":           p("string", "The id run_command returned, e.g. cmd-1"),
			"wait_seconds": p("integer", "Wait up to this long for it to finish (0-120)"),
			"stop":         p("boolean", "Stop the command"),
		})},
	{Name: "get_problems", Title: "Problems", Group: "execute", ReadOnly: true, run: getProblems,
		Desc:   "Build or compile the project with its configured build tool (Maven, Gradle, npm, Go, dotnet, Python) and return the compiler errors and warnings with file and line. Use after edits to check the code still compiles.",
		Schema: obj(map[string]any{})},
	// --- web --------------------------------------------------------------
	{Name: "fetch_webpage", Title: "Fetch web page", Group: "web", ReadOnly: true, run: fetchWebpage,
		Desc: "Fetch an http(s) URL and return its readable text (HTML is converted to text; JSON and plain text as is). Uses the configured corporate proxy. Good for documentation and API references. With format \"json\" the response comes back as a JSON object (url, status, ok, contentType, title, headers, and json — the parsed body — or body — its text); with format \"raw\" it is exactly the response body (e.g. an API's JSON, as is), for later steps to parse.",
		Schema: obj(map[string]any{
			"url":       p("string", "Absolute http(s) URL"),
			"max_chars": p("integer", "Characters to return (default 20000 for text; the whole response, up to 5 MB, for json and raw)"),
			"format":    map[string]any{"type": "string", "enum": []string{"text", "json", "raw"}, "description": "text (default): the URL and status, then the readable text; json: the response as a JSON object (status, headers, parsed body); raw: exactly the response body, nothing added (fails on an error status)"},
		}, "url"),
		OutputBy: map[string]map[string]*flow.Schema{"format": {"json": FetchJSONShape}}},
	// --- git, compare, tests, documents --------------------------------------
	{Name: "git", Title: "Git", Group: "search", ReadOnly: true, run: gitTool,
		Desc: "Read the project's git history and state, never changing it. action: status (branch, ahead/behind, changed files) | diff (base..ref, ref against the working tree, or uncommitted changes; with path for one file) | log (commits: max_count, since a date or a tag/commit, ref, path) | branches | tags | show (one commit, ref) | blame (path, start_line/end_line). format \"json\" returns data for later steps (commits with hash, author, date, subject, body; files with added/removed lines; branches; tags).",
		Schema: obj(map[string]any{
			"action":     map[string]any{"type": "string", "enum": []string{"status", "diff", "log", "branches", "tags", "show", "blame"}, "description": "What to read (default status)"},
			"ref":        p("string", "A branch, tag or commit (diff: compared with base, or with the working tree; log: where to start; show: which commit)"),
			"base":       p("string", "diff: the older side, e.g. main or v1.2.0"),
			"since":      p("string", "log: commits after this date (2026-11-01) or after this tag/commit (v1.2.0)"),
			"path":       p("string", "Only this file or folder"),
			"max_count":  p("integer", "log: how many commits (default 30, at most 500)"),
			"start_line": p("integer", "blame: first line"),
			"end_line":   p("integer", "blame: last line"),
			"format":     map[string]any{"type": "string", "enum": []string{"text", "json"}, "description": "text (default) or json (data for later steps)"},
			"max_bytes":  p("integer", "Cut diffs and blame after this many bytes (default 40000)"),
		})},
	{Name: "file_compare", Title: "Compare files", Group: "search", ReadOnly: true, run: fileCompare,
		Desc: "Compare two files or two folders of the workspace. Text files: a unified diff. JSON files: the values added, removed or changed, by path ($.a.b[2]), ignoring layout. Folders: the files only in one of them and the ones that differ, with their diffs. format \"json\" returns the result as data.",
		Schema: obj(map[string]any{
			"a":         p("string", "The first (older) file or folder"),
			"b":         p("string", "The second (newer) file or folder"),
			"mode":      map[string]any{"type": "string", "enum": []string{"auto", "text", "json"}, "description": "auto (default: JSON for two .json files, else text), text or json"},
			"format":    map[string]any{"type": "string", "enum": []string{"text", "json"}, "description": "text (default) or json (data for later steps)"},
			"max_bytes": p("integer", "Cut diffs after this many bytes (default 40000)"),
		}, "a", "b")},
	{Name: "test_runner", Title: "Run tests", Group: "execute", run: testRunner,
		Desc: "Run the project's tests with its own tool and get what passed and what failed, per test, with the failure messages. The tool is found from the project's files (go.mod, pom.xml, build.gradle, package.json, pyproject.toml, Cargo.toml, a .NET project) or given. Prefer it over run_command for tests: the results are counted and the failures picked out. format \"json\" returns {tool, command, ok, passed, failed, skipped, durationMs, failures: [{name, suite, message}], outputTail}.",
		Schema: obj(map[string]any{
			"path":            p("string", "The project folder (default: the workspace root)"),
			"tool":            map[string]any{"type": "string", "enum": []string{"auto", "go", "maven", "gradle", "npm", "pytest", "cargo", "dotnet"}, "description": "Default auto"},
			"filter":          p("string", "Only tests matching this (go -run, -Dtest, --tests, -k, -t, --filter)"),
			"timeout_seconds": p("integer", "Stop after this long (default 600, at most 3600)"),
			"format":          map[string]any{"type": "string", "enum": []string{"text", "json"}, "description": "text (default) or json (data for later steps)"},
		})},
	{Name: "export_doc", Title: "Export document", Group: "edit", run: exportDoc,
		Desc: "Turn Markdown into a file to share: html (one self-contained page, light and dark), docx (Word, also opens in Pages, LibreOffice, Google Docs) or pdf (A4, standard fonts: Western European text). Headings, paragraphs, bold/italic/code, links, lists, code blocks, quotes, tables and rules carry over; raw HTML is left out and images are named, not embedded. Give the Markdown as text or as a file in the workspace; the file is written to out (default: next to the Markdown file, or exports/<title>.<ext>).",
		Schema: obj(map[string]any{
			"markdown":  p("string", "The Markdown text"),
			"path":      p("string", "Or: a Markdown file in the workspace"),
			"to":        map[string]any{"type": "string", "enum": []string{"html", "docx", "pdf"}, "description": "The format (default html)"},
			"out":       p("string", "Where to write it, relative to the workspace"),
			"title":     p("string", "The document's title (default: its first heading)"),
			"overwrite": p("boolean", "Replace the file if it exists"),
		})},
	// --- other services ------------------------------------------------------
	{Name: "http_request", Title: "HTTP request", Group: "web", run: httpRequest,
		Desc: "Call an HTTP API: any method, headers, a query, a body or JSON, and a secret as the authentication (auth_secret: the secret's NAME, never its value; auth_scheme Bearer (default), Basic (the secret is user:token), Token, or header:X-Api-Key). Uses the corporate proxy. GET and HEAD run at once; other methods (they change things elsewhere) need a person's approval. format \"json\" returns {status, ok, url, headers, json or body}; raw returns the body exactly (failing on an error status).",
		Schema: obj(map[string]any{
			"method":          map[string]any{"type": "string", "enum": []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}, "description": "Default GET"},
			"url":             p("string", "Absolute http(s) URL"),
			"query":           map[string]any{"type": "object", "description": "Query parameters, added to the URL"},
			"headers":         map[string]any{"type": "object", "description": "Request headers (not Authorization: use auth_secret)"},
			"json":            map[string]any{"description": "A JSON body (an object or array, or its text); sets Content-Type"},
			"body":            p("string", "A text body (instead of json)"),
			"auth_secret":     p("string", "The name of the secret to authenticate with, e.g. JIRA_TOKEN (only sent over https)"),
			"auth_scheme":     p("string", "Bearer (default), Basic, Token, or header:<Header-Name>"),
			"timeout_seconds": p("integer", "Default 30, at most 300"),
			"format":          map[string]any{"type": "string", "enum": []string{"text", "json", "raw"}, "description": "text (default), json (status, headers and the parsed body) or raw (the body exactly)"},
			"max_chars":       p("integer", "Characters of the body to return (default 20000 for text)"),
		}, "url"),
		OutputBy: map[string]map[string]*flow.Schema{"format": {"json": HTTPJSONShape}}},
	{Name: "notify", Title: "Notify", Group: "web", run: notifyTool,
		Desc: "Tell a person about a result: a desktop notification on this computer (default), or a message to Slack, Microsoft Teams or any webhook, whose address is a secret (default secret names SLACK_WEBHOOK_URL, TEAMS_WEBHOOK_URL, NOTIFY_WEBHOOK_URL). Use it at the end of a scheduled or triggered flow. Desktop notifications need nothing; messages to a webhook need a person's approval.",
		Schema: obj(map[string]any{
			"title":          p("string", "A short title, e.g. Nightly tests: 2 failed"),
			"message":        p("string", "The message (plain text; Slack also takes *bold* and links)"),
			"link":           p("string", "A link to open, e.g. the report or the pull request"),
			"channel":        map[string]any{"type": "string", "enum": []string{"desktop", "slack", "teams", "webhook"}, "description": "Where (default desktop)"},
			"webhook_secret": p("string", "The name of the secret holding the webhook address (default by channel)"),
		})},
	// --- charts -----------------------------------------------------------
	{Name: "chart", Title: "Chart", Group: "chart", run: chartTool,
		Desc: "Draw a chart from data and save it (out/charts/…, or path): bar, hbar (horizontal bars, for long labels), stacked_bar, line (one line per series: multiline), area, stacked_area, scatter, pie, donut, heatmap, kpi (a tile per label: its value, and its change against a second series such as last month or the target), gauge (a half dial per label), bullet (a bar per label over its bands, the second series as a target mark) or sparklines (a small trend line per series, with its last value and change). " +
			"Give labels and series ([{name, values}]), or rows (a JSON array of objects, e.g. a tool's or a query's result) with x (the label field) and y (the number field or fields; empty: every number field). " +
			"pie and donut draw the first series, a slice per label. scatter needs numbers on x (name the x field). heatmap: rows with x (the columns), y (the rows) and value, or labels (columns) and series (rows). " +
			"kpi, gauge and bullet: bands are the thresholds between bad, so-so and good (e.g. [90, 98]; lower_is_better turns them round), unit is written with the values ($, %, \" ms\"), min and max set the scale. sparklines from long rows: x (the points), y (the field naming each line) and value. " +
			"show_values writes each value on its bar, point, slice or cell. It returns the chart as SVG, which SpecWright shows as a picture (with Export PNG); format png or both also saves a PNG.",
		Schema: obj(map[string]any{
			"type":            map[string]any{"type": "string", "enum": []string{"bar", "hbar", "stacked_bar", "line", "multiline", "area", "stacked_area", "scatter", "pie", "donut", "heatmap", "kpi", "gauge", "bullet", "sparklines"}, "description": "The kind of chart (default bar)"},
			"show_values":     p("boolean", "Write each value on its bar, point, slice or cell"),
			"value":           p("string", "heatmap with rows: the number field (y is then the row field)"),
			"title":           p("string", "The chart's title"),
			"labels":          arr(map[string]any{"type": "string"}, "The x-axis labels (with series)"),
			"series":          arr(obj(map[string]any{"name": p("string", "The series' name (legend)"), "values": arr(map[string]any{"type": "number"}, "One value per label")}, "values"), "The values: one series per bar colour or line"),
			"rows":            map[string]any{"description": "Instead of labels and series: a JSON array of objects (or its JSON text), e.g. [{\"month\": \"Jan\", \"sales\": 12, \"returns\": 3}]"},
			"x":               p("string", "With rows: the field for the labels (default: the first text field)"),
			"y":               map[string]any{"description": "With rows: the number field(s) to draw, a name or a list (default: every number field); a heatmap: the row field"},
			"x_label":         p("string", "The x-axis caption"),
			"y_label":         p("string", "The y-axis caption"),
			"format":          map[string]any{"type": "string", "enum": []string{"svg", "png", "both"}, "description": "What to save: svg (default), png, or both"},
			"path":            p("string", "Where to save, without the extension (default out/charts/<title>-<time>)"),
			"width":           p("integer", "Width in pixels (default 800)"),
			"height":          p("integer", "Height in pixels (default 480; kpi, gauge, bullet and sparklines: sized to fit)"),
			"bands":           map[string]any{"description": "kpi, gauge, bullet: the thresholds between bad, so-so and good, e.g. [90, 98]"},
			"lower_is_better": p("boolean", "kpi, gauge, bullet, sparklines: smaller values are good (latency, cost, errors)"),
			"unit":            p("string", "Written with the values: $ € £ ¥ before them, anything else after (%, \" ms\", k)"),
			"min":             p("number", "kpi, gauge, bullet: the scale's start (default 0)"),
			"max":             p("number", "kpi, gauge, bullet: the scale's end (default from the data; 100 for %)"),
		})},
	{Name: "table", Title: "Formatted table", Group: "chart", run: tableTool,
		Desc: "Make a formatted HTML table from rows (a JSON array of objects, e.g. a query's result) and save it (out/tables/…, or path). " +
			"columns picks and orders them (names, or objects {field, label, format, decimals, unit, align, bands, lower_is_better, rules, total}); formats: number, integer, percent, currency, date, datetime, bytes, duration_ms, bar (a data bar), sparkline (a list of numbers drawn as a small line), json, text (default: guessed). " +
			"sort by a field (-field or \"field desc\" for largest first); totals: true sums the number columns, or {\"field\": \"sum|avg|min|max|count\"}. " +
			"Colours: bands on a number column (good/so-so/bad), or rules [{op: > >= < <= = != contains empty, value, color: good|warn|bad|info|#hex, row: true to colour the row}]. " +
			"It returns the page (SpecWright shows it; opened in a browser, its headers sort); format markdown returns a Markdown table instead.",
		Schema: obj(map[string]any{
			"rows":     map[string]any{"description": "A JSON array of objects (or its JSON text), e.g. {{query.buffer_output}}"},
			"columns":  map[string]any{"description": "The columns: [\"region\", {\"field\": \"revenue\", \"format\": \"currency\", \"bands\": [1000, 5000]}, {\"field\": \"trend\", \"format\": \"sparkline\"}] or \"region, revenue\" (default: every field)"},
			"title":    p("string", "The table's title"),
			"caption":  p("string", "A line under the title"),
			"sort":     p("string", "The field to sort by; -field or \"field desc\" for descending"),
			"totals":   map[string]any{"description": "true: a totals row summing the number columns; or {\"field\": \"sum|avg|min|max|count\"}"},
			"formats":  map[string]any{"description": "A shortcut: {\"field\": \"format\"} for columns you do not otherwise describe"},
			"max_rows": p("integer", "At most this many rows (default 500)"),
			"format":   map[string]any{"type": "string", "enum": []string{"html", "markdown"}, "description": "html (default; saved as a page) or markdown"},
			"path":     p("string", "Where to save the page (default out/tables/<title>-<time>.html)"),
		}, "rows")},
	{Name: "json_report", Title: "JSON report", Group: "chart", run: reportTool,
		Desc: "Turn any JSON array into a well-presented report, saved as both an HTML page and a Markdown file (out/reports/<title>-<time>.html and .md, or path). " +
			"It lays the data out by its shape: records with a few fields as a table (nested objects become columns like customer.name, lists of values a comma list, lists of records a count that opens a small table), records with many fields as one card each, plain values as a numbered list, and a single object (a config, an API response) as a document: its fields, then each nested object as a section with a heading and each list of records as a table. A summary says how many records and fields; the plain fields beside the list in an object that holds it (total, page) show as facts. " +
			"Nested objects become columns down to flatten levels (default 2: customer.address.city); deeper ones show their JSON. In the Markdown, each record's list of records is a small table under the main one. Fields keep the JSON's order. " +
			"Values are formatted by kind (numbers with separators, dates, yes/no, links, an empty value as a dash). An object that holds the list ({\"items\": [...]}) gives the list's report. " +
			"It returns the HTML page, which SpecWright shows in the app's own colours (format markdown returns the Markdown instead; both are saved either way).",
		Schema: obj(map[string]any{
			"json":     map[string]any{"description": "The data: a JSON array (or its JSON text), e.g. {{query.buffer_output}}; any shape: records, nested records, plain values"},
			"title":    p("string", "The report's title"),
			"intro":    p("string", "A line or two under the title: what the data is"),
			"columns":  map[string]any{"description": "Optional: the fields to show, in order, with labels: \"name, customer.email as Email, total\" (default: every field, in the order the JSON has them)"},
			"layout":   map[string]any{"type": "string", "enum": []string{"auto", "table", "cards", "document"}, "description": "auto (default: a table, cards when records have more than 10 fields, a document for a single object), table, cards, or document (each record as a section)"},
			"flatten":  p("integer", "How many levels of nested objects become columns: 0 to 4 (default 2: customer.address.city)"),
			"max_rows": p("integer", "At most this many records (default 500)"),
			"format":   map[string]any{"type": "string", "enum": []string{"html", "markdown"}, "description": "What it returns: html (default) or markdown; both files are saved"},
			"path":     p("string", "Where to save, without an extension (default out/reports/<title>-<time>)"),
		}, "json")},
	{Name: "dashboard", Title: "Dashboard", Group: "chart", run: dashboardTool,
		Desc: "Put several results on one HTML page and save it (out/dashboards/…, or path): panel_1 … panel_8 are earlier steps' outputs (e.g. {{revenue_chart.buffer_output}}): charts, formatted tables, JSON rows (shown as a table), Markdown or text. " +
			"They are laid out in a grid (columns, default 2; wide lists the panels that take a whole row; wide tables do by themselves) under the title, an intro (Markdown) and when it was made. It returns the page, which SpecWright shows.",
		Schema: obj(map[string]any{
			"title":   p("string", "The dashboard's title"),
			"intro":   p("string", "Markdown under the title, e.g. what it shows and for whom"),
			"panel_1": p("string", "The first panel: a step's output, e.g. {{chart.buffer_output}}"),
			"panel_2": p("string", "The second panel"),
			"panel_3": p("string", "The third panel"),
			"panel_4": p("string", "The fourth panel"),
			"panel_5": p("string", "The fifth panel"),
			"panel_6": p("string", "The sixth panel"),
			"panel_7": p("string", "The seventh panel"),
			"panel_8": p("string", "The eighth panel"),
			"titles":  p("string", "Panel titles, in order, separated by | (charts and tables show their own)"),
			"columns": p("integer", "Panels per row, 1 to 4 (default 2)"),
			"wide":    map[string]any{"description": "Panel numbers that take a whole row, e.g. [3]"},
			"path":    p("string", "Where to save the page (default out/dashboards/<title>-<time>.html)"),
		}, "panel_1")},
	// --- plan -------------------------------------------------------------
	{Name: "ask_user", Title: "Ask the user", Group: "plan", ReadOnly: true, run: askUser,
		Desc: "Ask a person multiple-choice questions and wait for their answers: give questions, each with options and the recommended answer (and why). " +
			"SpecWright shows them in a dialog with the recommendations chosen; the person changes what they want (or writes their own answer, when allowOther) and sends. " +
			"The answers come back as JSON (answers[].selected, other, followed_recommended) and are recorded with the run. " +
			"When nobody answers within timeout_seconds the recommended answers are taken (if_no_answer: recommended) or the call fails (fail). " +
			"Use it when a decision is the person's: which option, which scope, whether to go ahead.",
		Schema: obj(map[string]any{
			"questions": arr(obj(map[string]any{
				"id":          p("string", "A short id for the answer (default q1, q2, …)"),
				"question":    p("string", "The question"),
				"options":     arr(map[string]any{"type": "string"}, "The choices (2 to 20)"),
				"recommended": arr(map[string]any{"type": "string"}, "The recommended choice(s), from options"),
				"why":         p("string", "Why that is recommended (shown with it)"),
				"multiple":    p("boolean", "More than one option may be chosen"),
				"allowOther":  p("boolean", "The person may write their own answer"),
			}, "question", "options"), "The questions (1 to 25)"),
			"title":           p("string", "A title for the dialog, e.g. Before I refactor the billing module"),
			"intro":           p("string", "A sentence or two of context shown above the questions"),
			"timeout_seconds": p("integer", "How long to wait for an answer (default 600; an agent waits at most about 10 minutes, a flow step up to a day)"),
			"if_no_answer":    map[string]any{"type": "string", "enum": []string{"recommended", "fail"}, "description": "When nobody answers in time: take the recommended answers (default) or fail"},
		}, "questions")},
	{Name: "todo_list", Title: "Todo list", Group: "plan", ReadOnly: true, run: todoList,
		Desc: "Keep a short todo list for multi-step work: pass items to replace the list (each {title, status: pending|in_progress|done}), or call without items to read it. Mark items done as you finish them.",
		Schema: obj(map[string]any{
			"items": arr(obj(map[string]any{"title": p("string", "What to do"), "status": map[string]any{"type": "string", "enum": []string{"pending", "in_progress", "done"}}}, "title"), "The whole list"),
		})},
}
