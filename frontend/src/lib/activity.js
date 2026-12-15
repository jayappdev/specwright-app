// What the AI did in an answer, said the way a person would (Activity.jsx):
// each tool call becomes a step with a kind and a title, and the steps a
// one-line summary: "Read 2 files, loaded 1 skill, used 3 tools".

// toolBase is a tool call's name without the way the agent reached it:
// mcp__agentbridge__read_file (Claude Code), agentbridge-read_file (Copilot
// with MCP) and specwright_read_file (Copilot through the app's own
// extension, whose specwright_tool is extension_managed) are all read_file.
// The "specwright" in those names is internal; people see the tool's name.
export const toolBase = (tool = "") =>
  String(tool || "")
    .replace(/^mcp__agentbridge__|^agentbridge-/, "")
    .replace(/^specwright_tool$/, "extension_managed")
    .replace(/^specwright_/, "");

const base = (tool = "") =>
  toolBase(tool)
    .replace(/^mcp__[a-z0-9]+__/i, "")
    .replace(/^builtin:/, "");

// humanize: bdc_systems_list_calls → "Bdc systems list calls"
export function humanize(name = "") {
  const s = String(name)
    .replace(/[_-]+/g, " ")
    .replace(/([a-z])([A-Z])/g, "$1 $2")
    .trim()
    .toLowerCase();
  return s ? s[0].toUpperCase() + s.slice(1) : "";
}

const KINDS = {
  read: /^(read_file|read_outline|read_symbol|read_document|list_directory|read|view|ls|workspace_changes|secret_scan|git)$/i,
  search: /^(text_search|file_search|find_usages|search_knowledge|app_guide|grep|glob|search)$/i,
  command:
    /^(run_command|get_command_output|bash|shell|test_runner|affected_tests|lint_format|coverage|dependency_audit|git_commit|get_problems)$/i,
  edit: /^(save_knowledge|create_file|create_directory|edit_file|apply_edits|move_path|delete_path|write|edit|multiedit|str_replace_editor)$/i,
  web: /^(fetch_webpage|http_request|http_batch|webfetch|websearch|fetch)$/i,
  data: /^(query_data|jsonata|use_connector|spreadsheet)$/i,
  chart: /^(chart|table|dashboard|presentation|json_report|export_doc)$/i,
};

const pathOf = (a = {}) => a.path || a.file_path || a.file || a.paths?.[0] || "";
const short = (s, n = 60) => {
  s = String(s || "")
    .replace(/\s+/g, " ")
    .trim();
  return s.length > n ? s.slice(0, n - 1) + "…" : s;
};
const fileName = (p) => String(p).split("/").pop();

// stepOf: a tool call as a step: its kind and title
export function stepOf(tool, args = {}) {
  const t = base(tool);
  if (/extension_managed$/.test(t)) return { kind: "tool", title: humanize(args.name || "project tool") };
  const p = pathOf(args);
  if (/(^|\/)SKILL\.md$/i.test(p) && KINDS.read.test(t)) {
    const name = p.split("/").slice(-2, -1)[0] || "a";
    return { kind: "skill", title: `Loading the ${humanize(name).toLowerCase()} skill` };
  }
  for (const [kind, re] of Object.entries(KINDS)) {
    if (!re.test(t)) continue;
    switch (kind) {
      case "read":
        return { kind, title: p ? `Read ${fileName(p)}` : humanize(t) };
      case "search": {
        const q = args.query || args.pattern || args.q || args.symbol || "";
        if (/app_guide/i.test(t))
          return {
            kind,
            title: q ? `Looked up “${short(q, 40)}” in the guide` : "Opened the Flow Studio guide",
          };
        if (/search_knowledge/i.test(t))
          return {
            kind,
            title: q ? `Searched the knowledge base for “${short(q, 40)}”` : "Listed the knowledge bases",
          };
        return { kind, title: q ? `Searched for “${short(q, 40)}”` : humanize(t) };
      }
      case "command": {
        const c = args.command || args.cmd || "";
        return { kind, title: c ? `Ran ${short(c, 48)}` : humanize(t) };
      }
      case "edit":
        if (/save_knowledge/i.test(t))
          return { kind, title: `Saved to the knowledge base “${short(args.kb || "", 40)}”` };
        return {
          kind,
          title: p
            ? `${/create/i.test(t) || /^write$/i.test(t) ? "Created" : /delete/i.test(t) ? "Deleted" : /move/i.test(t) ? "Moved" : "Edited"} ${fileName(p)}`
            : humanize(t),
        };
      case "web": {
        const u = args.url || "";
        let host = "";
        try {
          host = new URL(u).host;
        } catch {
          host = u;
        }
        return { kind, title: host ? `Fetched ${short(host, 40)}` : humanize(t) };
      }
      case "data":
        if (/use_connector/i.test(t))
          return {
            kind,
            title: args.connector ? `Queried ${short(String(args.connector), 40)}` : "Listed the connectors",
          };
        if (/jsonata/i.test(t))
          return {
            kind,
            title: args.path
              ? `Queried ${fileName(args.path)} with JSONata`
              : "Queried the JSON with JSONata",
          };
        return {
          kind,
          title: args.sql
            ? `Queried ${fileName(args.source || "the data")}`
            : `Looked at ${fileName(args.source || "the data")}`,
        };
      case "chart":
        return { kind, title: humanize(t === "chart" ? "Drew a chart" : t === "table" ? "Made a table" : t) };
    }
  }
  return { kind: "tool", title: humanize(t) };
}

const PHRASE = {
  skill: ["loaded 1 skill", (n) => `loaded ${n} skills`],
  read: ["read 1 file", (n) => `read ${n} files`],
  search: ["searched once", (n) => `searched ${n} times`],
  command: ["ran 1 command", (n) => `ran ${n} commands`],
  edit: ["changed 1 file", (n) => `changed ${n} files`],
  web: ["fetched 1 page", (n) => `fetched ${n} pages`],
  data: ["ran 1 query", (n) => `ran ${n} queries`],
  chart: ["made 1 chart or table", (n) => `made ${n} charts or tables`],
  tool: ["used 1 tool", (n) => `used ${n} tools`],
};

// summarize: the steps in one line, in the order things usually happen
export function summarize(steps = []) {
  const n = {};
  for (const s of steps) n[s.kind] = (n[s.kind] || 0) + 1;
  const parts = Object.keys(PHRASE)
    .filter((k) => n[k])
    .map((k) => (n[k] === 1 ? PHRASE[k][0] : PHRASE[k][1](n[k])));
  if (!parts.length) return "";
  const s = parts.length > 1 ? parts.slice(0, -1).join(", ") + " and " + parts[parts.length - 1] : parts[0];
  return s[0].toUpperCase() + s.slice(1);
}

// savedFiles: the files an answer's chart, table, dashboard, deck, report and
// document tools saved (from what they printed), in order, once each
const VIZ = /^(chart|table|dashboard|presentation|json_report|export_doc)$/i;
const SAVED =
  /(?:^|[\s,"'(:])((?:[\w.-]+\/)*[\w.-]+\.(?:svg|png|html?|md|csv|json|pdf|docx|xlsx))(?=$|[\s,"'):<.;])/gi;
// A tool run through the shell, where the agent has no MCP: the command is
// "$CODEGEN_TOOL" tool chart '{…}' (internal/extension/toolcli.go).
const SHELL_VIZ = /\btool\s+["']?(chart|table|dashboard|presentation|json_report|export_doc)\b/i;
const vizCall = (c) => {
  if (VIZ.test(base(c.call?.tool))) return true;
  const a = c.call?.args || {};
  return SHELL_VIZ.test(String(a.command ?? a.cmd ?? a.script ?? ""));
};
export function savedFiles(calls = []) {
  const out = [];
  for (const c of calls) {
    if (!vizCall(c) || !c.res || c.res.ok === false) continue;
    const text = String(c.ext?.output ?? c.res?.output ?? "");
    const said = (text.match(/Saved (?:as|to) ([^<\n]+)/i) || [])[1] || "";
    for (const m of (said || text.slice(0, 2000)).matchAll(SAVED)) {
      const p = m[1].replace(/^\.\//, "");
      if (!out.includes(p)) out.push(p);
    }
    const asked = c.call?.args?.path;
    if (typeof asked === "string" && /\.\w+$/.test(asked) && !out.includes(asked)) out.push(asked);
  }
  return out;
}

// answerFiles: the workspace files an answer shows or links as pictures or
// pages (![chart](out/charts/sales.svg), [report](out/report.html), or a
// bare out/… path), so they are drawn under it even when the tool call that
// made them is not recognized
const LOCAL = /^(?![a-z][\w+.-]*:|\/\/|#)/i;
const PICTURE = /\.(svg|html?|png|jpe?g|gif|webp)$/i;
export function answerFiles(text = "") {
  const out = [];
  const add = (p) => {
    p = String(p || "")
      .replace(/^<|>$/g, "")
      .replace(/^\.\//, "")
      .replace(/#.*$/, "");
    if (p && LOCAL.test(p) && PICTURE.test(p) && !out.includes(p)) out.push(p);
  };
  const t = String(text);
  for (const m of t.matchAll(/!?\[[^\]]*\]\(\s*<?([^)\s>]+)>?/g)) add(m[1]);
  for (const m of t.matchAll(
    /(?:^|[\s(`"'])((?:\.\/)?out\/[\w./-]+\.(?:svg|html?|png))(?=$|[\s)`"',.;:])/gim,
  ))
    add(m[1]);
  return out;
}

// shownFiles: what to draw under an answer: the files its tools saved, then
// the ones it names
export const shownFiles = (answer, calls) => [...new Set([...savedFiles(calls), ...answerFiles(answer)])];

// linkSaved: an answer that names a saved file without its extension
// (`out/charts/sales`) names it whole, so it links to the file
export function linkSaved(text = "", files = []) {
  let t = String(text);
  for (const f of files) {
    const stem = f.replace(/\.\w+$/, "");
    const re = new RegExp(stem.replace(/[.*+?^${}()|[\]\\/]/g, "\\$&") + "(?![\\w-]|\\.\\w)", "g");
    t = t.replace(re, f);
  }
  return t;
}
