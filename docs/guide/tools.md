# Tools

## Tools (extensions)

- **Language priority:** "Runs in: Auto" writes new tools in the first language installed on the machine, in the order Node.js → Go → Java → Bash. Java is only counted when a JDK actually runs, not the macOS `/usr/bin/java` stub. You can also pick a language yourself.
- **Fix with AI:** when "Test with AI" fails, this button sends the failed checks, command and output to the agent. It applies the revised tool and tests again, up to 3 attempts. It can't fix a missing secret; set the value under Secrets first.
- **Output shape and JSON parameters:** a tool that prints JSON can declare the shape of its output (paste example JSON or a JSON Schema, or **Learn it from the last test**), and a parameter of type `json`, `object` or `array` can declare its shape. The Flow designer uses them to show fields and check paths. Declaring them does not change the tool's approval. The agent is only given a JSON parameter's shape (compactly, when it fills it in); the output shape is never sent to the AI.

## Tool dependencies, local package repositories and the corporate proxy

- **Dependencies:** a tool can list packages under Review › Dependencies, e.g. `pg@8.13.1` (Node.js), `psycopg[binary]==3.2.3` (Python), `github.com/jackc/pgx/v5@v5.7.1` (Go) or `org.postgresql:postgresql:42.7.4` (Maven). The AI adds them itself when it needs a driver or SDK.
- **Where a tool runs:** in the Spec workflow's folder (the Spec Kit project, the same folder the agent and the steps work in), while its files stay in `.codegen`, which may be kept in `~/.flowwright/projects` (**keep on this computer**). Paths to its own files (`.codegen/…`) are made absolute before it starts, so it runs the same from any folder; it gets `FLOWWRIGHT_WORK_DIR` (where it works), `FLOWWRIGHT_WORKSPACE` (where its files are) and `FLOWWRIGHT_HOME`. npm `ext:*` scripts run in the workspace, next to their `package.json`.
- **Tool folder:** such a tool gets its own folder, `.codegen/tools/<scope>/<name>/`, containing its entry file and manifest (`package.json`, `requirements.txt` plus `.venv`, `go.mod` plus `bin/`, or `pom.xml` plus `lib/`). The app writes its run command.
- **Installs:** dependencies install when you test or save a tool, and again on first use after a fresh clone. They come through the workspace-local package repositories in `.codegen/cache/{npm,pip,go-mod,m2}`, which are git-ignored.
- **Packages & proxy (wizard section 7):** overrides the HTTP/HTTPS proxy, no-proxy list, corporate CA bundle, npm registry, pip index, GOPROXY/GOPRIVATE/GONOSUMDB/GOSUMDB/GOTOOLCHAIN and the Maven mirror. Empty fields inherit what the machine already uses, shown in grey.
- **Where it's saved:** `.codegen/packages.json`. Proxy passwords stay in memory only and are masked in the UI.
- **Maven:** it reads no proxy variables, so the app writes `.codegen/cache/maven-settings.xml` (private file) with the mirror, proxy and local repository.
- **Check connections:** fetches a small file from each registry through the configured proxy.
- **Agents and builds:** an optional switch also applies the proxy and registries to Spec Kit agent runs and "Compile project" (Maven through `MAVEN_ARGS`).
- **What each language needs:** `npm` for Node.js, `python3` for Python, `go` for Go, and `mvn` plus a JDK for Java.

## Copying results

Every viewer — step and tool results, flow outputs, the Playground's answer, the file preview and Project files — has a copy icon. A click copies the content in its most useful form, and ▾ lists the others: HTML and Markdown as **formatted rich text** (pastes with its formatting into mail, documents and chat; plain text goes along for plain editors), or as source / text only; SVG as a **picture** (PNG) or its code; JSON rows and CSV as a **table** for spreadsheets, or as raw text; images as the image; anything else as text. Where the system clipboard refuses the modern API, text and rich HTML are copied the classic way.

## Finding and tagging tools

The Tools list has a search box (name, description or `#tag`), **Group by Source / Tag**, and tag chips that filter the list. Open a tool to add or remove its tags (built-in, managed, project, global and Copilot extension tools alike); tags are this user's, kept in the app's data folder, and do not change a tool or its approval.

## Archiving runs

The Playground and History lists have a search box, **Active / Archived**, groups (collapsible headings) and **Select** to archive, restore or group several runs at once; the open run has **Archive** / **Restore** and **Group…**. Archived runs are hidden, not deleted. **Appearance › Housekeeping** sets after how many days finished runs are archived automatically — separately for Playground prompts and for History (workflow steps and flow runs); 0 is never. It applies on save, at start and every 6 hours; running runs are never archived. Archived flow runs also leave the Run flows list. **Free up space** in the same card deletes, for good, archived runs (their log, History entry and results folder; the usage and cost figures stay) and the project's archived tools (`.codegen/archive/<date-time>/`, with their installed packages) a set number of days after they were archived (0 is never, the default). It shows what the project's `.codegen` and Flow Studio's data folder take, largest first, and **Clean up now** applies it at once.

## Credentials

The app never stores agent credentials. The CLIs use their own sign-in. A token pasted on the setup screen is held in memory for the session and passed to the child process as an environment variable. Secret values for tools work the same way. Token-shaped strings and known secret values are redacted from events and history.

## Copilot CLI extensions

Tools › **Copilot extensions** lists your own Copilot CLI extensions (`~/.copilot/extensions/<name>`, or `$COPILOT_HOME/extensions`) and the open project's (`.github/extensions/<name>`): what each says it does, the tools it adds (read from `extension.mjs`, nothing is run), its files and npm packages, and whether the project has the same copy. **Load into this project** copies one of yours to `.github/extensions/<name>` (without `node_modules`, `.git` or symlinks; at most 50 MB), and can install its npm packages there through the proxy and registries under Packages & proxy, adding `.github/extensions/*/node_modules/` to the project's `.gitignore`. When your copy changes, **Update the project copy** replaces it (the old one goes to Flow Studio's trash); **Delete from project** archives the project copy (see below) and never touches yours. Commit the folder to share it with the team. Flow Studio's Copilot runs load project extensions automatically (`--experimental` and `GITHUB_COPILOT_PROMPT_MODE_EXTENSIONS=true`, since `-p` mode skips them otherwise).

**Their tools become project tools.** Loading an extension approves it: Flow Studio loads it once with the Copilot SDK stubbed (`internal/extension/copilotshim.mjs`), reads the tools it registers and saves each as a project tool of kind `copilot` in `.codegen/extensions.json`, with its parameters taken from the tool's JSON schema. From then on it works like any other tool: Claude and Copilot can call it through agentbridge, the flow designer lists it (badge **CP**), and Tools › Test with AI tests it. A call runs `node copilot-shim.mjs call <extension.mjs> <tool> '<arguments JSON>'` in the project folder, with no shell; the handler's return value (a string, `{ textResultForLlm, resultType }` or JSON) is the result, and the extension's own logging is shown only when a call fails. Approval covers every file of the extension, so a change, or an extension that came with a clone, shows **needs approval** until you approve it again. Its npm packages are installed in its folder on first use. Copilot hooks and session events only run inside Copilot.

## MCP servers

Tools › **MCP servers** (with **Group by Source**, or **Import an MCP server** on the Tools page) turns the tools of an MCP server program into project tools. Flow Studio starts the server itself for each call and stops it afterwards, so agents use its tools like any other project tool (through Flow Studio's bridge, its Copilot extension or `"$CODEGEN_TOOL" tool <name>`), and no agent CLI ever loads an MCP server. This works where the agent CLIs may not use MCP.

The list shows the servers found in the project's `.mcp.json` and `.vscode/mcp.json`, and in your Copilot CLI (`~/.copilot/mcp-config.json`), Claude Code (`~/.claude.json`) and Claude Desktop settings. **Add an MCP server** takes a name and the command that starts it (`npx -y some-mcp-server@1.2.3 .`). It runs in the project's folder. Only servers that run as a program (standard input and output) can be imported. Servers reached over the network are listed but not supported yet.

**Import its tools** starts the server once to read its tools; they become approved project tools, named as the server names them (with the server's name in front when a name is taken, built-in tools included). Approval covers the command and the server's own program files (a script it runs and the files next to it in the project), so if they change, the tools need **Approve again**. Give package versions in the command, so approval covers a known version. Variable values are never copied from a settings file: each variable the server needs is a secret of its tools, filled in from this session, your keychain or your environment, or asked for. The server gets the proxy and registries from Packages & proxy, and your other secrets are kept out of its environment. **Remove** takes its tools out of the project.

## Deleting tools

**Delete tool** (on a project tool's page in Tools) archives it rather than erasing it: its files and its record from `.codegen/extensions.json` move to `.codegen/archive/<YYYYMMDD-HHMMSS>/` in the project, with an `ARCHIVED.md` saying what was moved from where and how to restore it (`tools/<name>/` holds the script or tool folder and `tool.json`). A Copilot extension tool takes its whole extension with it, since its tools share one folder: `.github/extensions/<name>` moves to `copilot-extensions/<name>` in the archive (without installed packages), next to `<name>.tools.json`; your own copy in `~/.copilot/extensions` is not touched. Agents and flows can no longer use a deleted tool. npm `ext:*` scripts are deleted in `package.json`, and global and managed tools are managed outside the project.

## Approvals belong to this computer

An approval counts only on the computer where you gave it. A tool's approval is signed with a key kept in Flow Studio's data folder (`approval.key`), and Flow Studio checks the tool's script file on disk before each run. So a tool marked approved in a cloned project, or a script that the AI, a `git pull` or another program changed, shows **needs approval** until you approve it here. After the update that brought this in, approve your tools once more.

"Always allow in this project" rules in `.codegen/permissions.json` work the same way. A rule that came with the project, or that another program wrote, is listed in Settings › Approvals as **Not used on this computer**. Choose **Always allow in this project** in a prompt to use it here.

Some things the AI always asks for:

- running the project's own tests, linters, coverage, dependency audit or build (`test_runner`, `affected_tests`, `coverage`, `lint_format`, `dependency_audit`, `get_problems`), because these run the project's scripts;
- sending a request that carries a saved secret (`http_request` or `http_batch` with `auth_secret`), whatever the method;
- changing anything in the project's `.git` folder (it is refused).

Flow triggers work the same way: a flow whose file changed outside Flow Studio doesn't start by itself until you turn its triggers on in the flow's Triggers panel (see Running flows in the flows guide).

Network shares (`\\server\share`) are not opened from a link, a trigger or a knowledge-base source. On Windows, opening one signs in to that server with your Windows login.

## Permission prompts

When Claude Code wants a tool it has no standing permission for (a write outside the project, a web fetch, a tool that is not pre-allowed), the CLI calls agentbridge's `permission_prompt` tool (`--permission-prompt-tool mcp__agentbridge__permission_prompt`), and the app asks you on top of whatever screen you are on: **Allow once**, **Allow for this run** (that tool, until the run ends) or **Deny**, optionally with a note telling the AI what to do instead. The run waits up to 10 minutes. Before this, `-p` mode denied such tools silently, so setups went wrong without anyone being asked. The headless runner asks on the terminal, or takes `-permissions allow|deny` for unattended runs. Copilot CLI has no permission callback; it runs with its own allow rules.

### The record of approvals and admin actions

Settings › Approvals keeps a record of who decided what, and when: each answer to a permission request (with what the tool wanted to do, and the note if you denied it), each "always allow" rule added or removed, each answer to a flow's review, each tool or MCP server approved, deleted or archived, the steps and AI actions you approved in a flow, Spec queues approved in someone's name, secrets saved or removed (their names, never their values), and the admin key's use (created, unlocked or refused, locked, keys trusted, managed tools saved or deleted, package and browser settings). The Spec records' approvals of this project's features (`record.jsonl`) are shown beside them, marked as Spec.

- "Who" is the computer's user name, or the person named on an approval.
- Filter by kind, a word or a date, this project or all of them, and **Export as CSV** or **Export as JSON lines** (everything that matches, oldest first; the export itself is recorded).
- The record is `audit.jsonl` in the app's data folder, shared by the app and the background runner. Entries are only ever added, and each holds a check (SHA-256) of the one before it: if a line is changed or removed outside the app, Settings says which entry no longer follows. It shows that the record was changed; it cannot stop someone with access to the file from rewriting all of it.

In the Playground, an answer that asks you something gets quick replies (*Yes, go ahead*, *No*, *Explain the options first*) and a reply box; every finished answer can be replied to, which continues the conversation.

## Choosing models

A model picker sits wherever AI runs: the Spec workflow (for its steps), the Playground, Files › Ask AI, Tools › Test with AI, Run flows (for AI steps) and each AI step in the flow designer, plus the app-wide model in Appearance › Account. Models are grouped as most capable, balanced, fast (and Auto for Copilot), with search and keyboard navigation; any other name the CLI understands can be typed in. *Default* means: the flow step's run, else the workflow, else the app-wide model, else the CLI's own default. Claude's list is its aliases (latest of each family) and full model names; Copilot's is read from `copilot help config`.

## Workspace files

- `.codegen/profile.json`: wizard profile (language, build tool, libraries, folders, rules, diagrams)
- `.codegen/workflows/speckit.json`: step inputs, instructions, options, status, budget
- `.codegen/extensions.json` and `.codegen/tools/{project,global}/*`: tools
- `package.json` scripts named `ext:*` appear as tools that need approval. Node.js is required to run them. Editing a script withdraws its approval.
