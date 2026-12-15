// MCP servers in Tools. Workflow Studio starts an imported server itself
// for each call, so its tools are ordinary project tools: agents reach them
// through Workflow Studio's bridge, its Copilot extension or the tool
// command, and no agent CLI has to load an MCP server (the office laptop's
// cannot). Servers are found in the project's and your agent CLIs' MCP
// settings, or added by their command. Selection shares S.cx (source "mcp"),
// so whatever clears a Copilot extension's selection clears this one too.
import { useEffect } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg, refreshExtensions } from "../store.js";
import { Icon } from "../ui.jsx";
import { confirmDialog } from "../Dialog.jsx";
import { openTool } from "./tools/model.jsx";

export const MCP_NEW = "+new";
const NEW = MCP_NEW;
const mx = () =>
  (S.mcp ||= { list: null, busy: "", loadedFor: "", form: { name: "", command: "", env: "" } });

export async function loadMcpServers(force) {
  const m = mx(),
    root = S.ws?.root || "";
  if (m.list && m.loadedFor === root && !force) return;
  m.loadedFor = root;
  m.list = (await backend.MCPServers?.().catch(() => [])) || [];
  update();
}

export function selectMcp(name) {
  S.cx ||= { list: null, sel: "", source: "", busy: false, install: true, log: [], loadedFor: "" };
  S.cx.sel = name;
  S.cx.source = "mcp";
  S.bt = null;
  S.view = "tools";
  update();
}

export const mcpSelected = () => S.cx?.source === "mcp" && !!S.cx?.sel;

const statusOf = (s) =>
  s.remote
    ? "Remote · not supported"
    : s.changed
      ? "Changed · approve again"
      : s.imported
        ? "Imported"
        : "Not imported";
const toneOf = (s) => (s.remote ? "" : s.changed ? "warn" : s.imported ? "ok" : "");

export function McpServerList() {
  const m = mx();
  useEffect(() => {
    loadMcpServers();
  }, [S.ws?.root]);
  const list = m.list || [];
  const sel = mcpSelected() ? S.cx.sel : "";
  return (
    <div className="cx-list">
      <div className="tree-folder">MCP servers · {list.length}</div>
      {list.map((s) => (
        <button
          key={s.name}
          className={"tree-item bt-item cx-item" + (sel === s.name ? " active" : "")}
          onClick={() => selectMcp(s.name)}
          title={s.command || s.remote}
        >
          <span className="cx-item-name">
            <Icon.link /> <code>{s.name}</code>
          </span>
          <span
            className={"cx-dot cx-" + (toneOf(s) || "none")}
            title={statusOf(s)}
            aria-label={statusOf(s)}
          />
        </button>
      ))}
      <button className={"tree-item bt-item" + (sel === NEW ? " active" : "")} onClick={() => selectMcp(NEW)}>
        <span className="cx-item-name">
          <Icon.plus /> Add an MCP server
        </span>
      </button>
    </div>
  );
}

async function importServer(s) {
  const m = mx();
  m.busy = s.name;
  update();
  try {
    const r = await backend.ImportMCPServer(s);
    toast(
      `${r.tools.length} tool${r.tools.length === 1 ? "" : "s"} from ${r.server}: ${r.tools.join(", ")}`,
      "info",
    );
    await refreshExtensions();
    await loadMcpServers(true);
    selectMcp(r.server);
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    m.busy = "";
    update();
  }
}

async function removeServer(s) {
  if (
    !(await confirmDialog(
      `Its ${s.tools.length} tools leave this project. You can import the server again later.`,
      {
        title: `Remove ${s.name}?`,
        ok: "Remove",
      },
    ))
  )
    return;
  try {
    await backend.RemoveMCPServer(s.name);
    toast(`Removed ${s.name} and its tools.`, "info");
    await refreshExtensions();
    await loadMcpServers(true);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

const HOW =
  "Workflow Studio starts the server itself each time one of its tools is called, with the proxy and registries from Packages & proxy. " +
  "Agents use its tools like any project tool, so no agent has to load an MCP server.";

export function McpServerView() {
  const m = mx();
  if (S.cx.sel === NEW) return <McpAddForm />;
  const s = (m.list || []).find((x) => x.name === S.cx.sel);
  if (!s)
    return (
      <div className="card">
        <p className="muted">That MCP server is no longer there.</p>
      </div>
    );
  const tools = (S.ws?.extensions || []).filter((e) => e.kind === "mcp" && e.entry === s.name);
  const busy = m.busy === s.name;
  return (
    <>
      <header className="view-head">
        <h1>
          <Icon.link /> {s.name}
        </h1>
        <span className="badge">{s.source === "this project" ? "this project" : "found in " + s.source}</span>
        <span className={"badge cx-badge cx-" + (toneOf(s) || "none")}>{statusOf(s)}</span>
      </header>
      <div className="card cx-hero">
        <p className="cx-desc">{HOW}</p>
        <dl className="kv">
          <dt>{s.remote ? "Address" : "Command"}</dt>
          <dd>
            <code className="inline-code">{s.command || s.remote}</code>
          </dd>
          <dt>Variables</dt>
          <dd>
            {s.env.length ? (
              <>
                {s.env.map((e) => (
                  <span key={e.name} className="badge cx-dep" title={e.env ? "Read from " + e.env : ""}>
                    {e.name}
                  </span>
                ))}
                <div className="muted">
                  Values are never copied from a settings file. Each is filled in like a tool's secret: from
                  this session, your keychain or your environment, or you're asked.
                </div>
              </>
            ) : (
              <span className="muted">none</span>
            )}
          </dd>
          {s.imported && (
            <>
              <dt>Tools</dt>
              <dd>
                {tools.length
                  ? tools.map((t) => (
                      <button
                        key={t.name}
                        className="link mcp-tool"
                        onClick={() => openTool(t)}
                        title={t.desc}
                      >
                        {t.name}
                      </button>
                    ))
                  : s.tools.join(", ")}
              </dd>
            </>
          )}
        </dl>
        {s.remote ? (
          <p className="muted">
            Only servers that run as a program on this computer can be imported. Servers reached over the
            network are not supported yet.
          </p>
        ) : (
          <div className="cx-actions">
            <button className="btn primary" disabled={!!m.busy} onClick={() => importServer(s)}>
              {busy
                ? "Starting the server…"
                : s.imported
                  ? s.changed
                    ? "Approve again"
                    : "Import again"
                  : "Import its tools"}
            </button>
            {s.imported && (
              <button className="btn secondary" disabled={!!m.busy} onClick={() => removeServer(s)}>
                <Icon.trash /> Remove
              </button>
            )}
          </div>
        )}
        {!s.imported && !s.remote && (
          <p className="muted">
            Importing starts the server once to read its tools. They become approved tools of this project,
            and approval covers the command and the server's own program files: if they change, you approve it
            again.
          </p>
        )}
      </div>
    </>
  );
}

function McpAddForm() {
  const m = mx(),
    f = m.form;
  const set = (k) => (e) => {
    f[k] = e.target.value;
    update();
  };
  const env = f.env
    .split(/[\s,]+/)
    .map((x) => x.trim())
    .filter(Boolean)
    .map((name) => ({ name, desc: "" }));
  const ok = /^[a-z][a-z0-9_-]{0,39}$/.test(f.name) && f.command.trim();
  return (
    <>
      <header className="view-head">
        <h1>Add an MCP server</h1>
      </header>
      <div className="card cx-hero">
        <p className="cx-desc">{HOW}</p>
        <label className="field">
          <span>Name</span>
          <input value={f.name} onChange={set("name")} placeholder="files" spellCheck={false} />
          <small className="muted">Lowercase letters, digits, - and _.</small>
        </label>
        <label className="field">
          <span>Command</span>
          <input
            value={f.command}
            onChange={set("command")}
            placeholder="npx -y some-mcp-server@1.2.3 ."
            spellCheck={false}
          />
          <small className="muted">
            The program and its arguments. It runs in the project's folder. Give package versions, so approval
            covers a known version.
          </small>
        </label>
        <label className="field">
          <span>Variables it needs (optional)</span>
          <input value={f.env} onChange={set("env")} placeholder="GITHUB_TOKEN, API_URL" spellCheck={false} />
          <small className="muted">Names only. Values are filled in like a tool's secrets.</small>
        </label>
        <div className="cx-actions">
          <button
            className="btn primary"
            disabled={!ok || !!m.busy}
            onClick={() =>
              importServer({
                name: f.name,
                command: f.command.trim(),
                env,
                source: "added by you",
                tools: [],
              })
            }
          >
            {m.busy ? "Starting the server…" : "Import its tools"}
          </button>
        </div>
      </div>
    </>
  );
}

// An MCP server's tool, opened in Tools: what it is and where it comes
// from. It is changed by importing its server again, not edited here.
export function McpToolReview({ d, onNext }) {
  const needs = d.status === "needs approval" || !d.approved;
  return (
    <div className="card cx-hero">
      <div className="card-head">
        <Icon.link />
        <h3>MCP server tool</h3>
        <span className={"badge cx-badge cx-" + (needs ? "warn" : "ok")}>
          {needs ? "needs approval" : d.status === "tested" ? "tested" : "approved"}
        </span>
      </div>
      <dl className="kv">
        <dt>Name</dt>
        <dd>
          <code className="inline-code">{d.name}</code>
          {d.tool && d.tool !== d.name && (
            <span className="muted">
              {" "}
              · <code className="inline-code">{d.tool}</code> on the server
            </span>
          )}
        </dd>
        <dt>Description</dt>
        <dd>{d.desc || <span className="muted">none</span>}</dd>
        <dt>Server</dt>
        <dd>
          <button className="link" onClick={() => loadMcpServers(true).then(() => selectMcp(d.entry))}>
            {d.entry}
          </button>{" "}
          · <code className="inline-code">{d.command}</code>
        </dd>
        <dt>Parameters</dt>
        <dd>
          {d.params?.length ? d.params.map((p) => p.name).join(", ") : <span className="muted">none</span>}
        </dd>
      </dl>
      <p className="muted u-mt10">
        Works like any project tool: agents can call it and flows can use it as a step. {HOW.split(". ")[0]}.
        {needs
          ? " The server's program files changed since it was approved: open the server and approve it again."
          : ""}
      </p>
      <div className="row-actions">
        <button className="btn primary" onClick={onNext}>
          Next: test
        </button>
      </div>
    </div>
  );
}
