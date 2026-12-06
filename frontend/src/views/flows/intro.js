// The Flow designer's start page (FlowIntro.jsx): which way a request goes.
//   answer     a question or a one-time ask: answered at once, in a chat
//   build      work that repeats or runs on its own: a few questions, then the flow wizard
//   ask        unsure: the first question (once or many times?) decides

const REPEAT =
  /\b(every|each (day|week|month|morning|time|night)|daily|weekly|monthly|hourly|nightly|whenever|on a schedule|schedule[ds]?|automate[ds]?|automatic(ally)?|automation|workflow|pipeline|recurring|regularly|repeatedly|monitor|keep an eye|watch for|notify me|alert me|remind me|each new|new (tickets?|issues?|files?|emails?|rows?|orders?))\b/i;
const QUESTION =
  /^(what|what's|why|how|who|whom|whose|when|where|which|can|could|is|are|was|were|does|do|did|should|would|will|explain|tell me|define|describe|compare|summari[sz]e|translate|give me|list|show me)\b/i;

// routeOf: where a request goes (answer | build | ask); "" when empty
export function routeOf(text = "") {
  const t = String(text).trim();
  if (!t) return "";
  if (REPEAT.test(t)) return "build";
  if (/\?\s*$/.test(t) || QUESTION.test(t)) return "answer";
  return "ask";
}

// intentOf: the answers to the start page's questions, as the wizard takes
// them (core.WizIntent)
export function intentOf(a = {}) {
  return { often: a.often === "once" ? "once" : "many", noAI: a.noAI === true, chat: a.chat === true };
}

// answerOf: a run's answer so far (its model text)
export const answerOf = (evs = []) =>
  evs
    .filter((e) => e.type === "model.text")
    .map((e) => e.text)
    .join("\n\n");

// ended: a run's end state, or "" while it runs
export const endOf = (evs = []) => [...evs].reverse().find((e) => e.type === "run.end")?.state || "";

// DATA_FILES: what query_data reads (a database, or data files)
export const DATA_FILES = /\.(db|sqlite|sqlite3|db3|csv|tsv|json|jsonl)$/i;

// sourcesBlock: the sources connected to a conversation, for the AI; sent
// with every turn so they stay in context for the whole conversation.
// sources: [{kind: file|folder|url|data|tool|kb|connector|skill, value}]
//   connector: value is its id, label its name, dynamic what the AI decides
// guide: the FlowWright guide is connected (questions about the app)
// web false: no web pages but the connected ones
export function sourcesBlock(sources = [], { guide = false, web = true } = {}) {
  if (guide) sources = [{ kind: "guide", value: "FlowWright guide" }, ...sources];
  const noWeb = web
    ? ""
    : "\nDo not fetch web pages or search the web" +
      (sources.some((s) => s.kind === "url") ? ", except the web pages above." : ".");
  if (!sources.length) return noWeb ? "\n\n---" + noWeb : "";
  const line = (x) =>
    ({
      file: `- File: ${x.value} (read it with read_file)`,
      folder: `- Folder: ${x.value}/ (list_directory, file_search, text_search, read_file)`,
      url: `- Web page: ${x.value} (fetch_webpage)`,
      data: `- Database: ${x.value} (query_data: first with only source to see the tables, then with sql)`,
      tool:
        `- Project tool: ${x.value} (call it through extension_managed` +
        (x.args && Object.keys(x.args).length
          ? `, with these arguments unless the question needs others: ${JSON.stringify(x.args)}; its credentials are set, never ask for them`
          : "") +
        ")",
      kb: `- Knowledge base: ${x.label || x.value} (search_knowledge with kb "${x.value}": search it first for questions it may answer)`,
      connector:
        `- Connector: ${x.label || x.value}${x.desc ? " — " + x.desc : ""} (live data: use_connector with connector "${x.value}"` +
        (x.dynamic?.length
          ? ` and values for only ${x.dynamic.join(", ")}, which you decide (the query, the link…)`
          : "") +
        `; its configuration and credentials are set and cannot change, never ask for them)` +
        (x.notReady
          ? ` — NOT READY NOW (${x.notReady}): do not run it; tell the person what is missing`
          : ""),
      skill: `- Skill: ${x.value} (read it with read_file before you answer, and follow it)`,
      guide:
        "- FlowWright guide: this app's own documentation (app_guide); use it for any question about FlowWright, its concepts and screens",
    })[x.kind] || `- ${x.value}`;
  return (
    "\n\n---\nSOURCES connected to this conversation. Use them quietly whenever they help answer (no need to ask " +
    "first); read and query them, do not change them unless the person asks:\n" +
    sources.map(line).join("\n") +
    noWeb
  );
}
