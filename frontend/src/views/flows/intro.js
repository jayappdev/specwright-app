import { checkSchedule } from "../../lib/schedule.js";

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
// them (core.WizIntent): start is what starts the flow (manual | schedule |
// files | flow), trigger its schedule, files or flow
export function intentOf(a = {}) {
  // the chat question's answer: true (a chat), "dashboard", "both" or false
  const i = {
    often: a.often === "once" ? "once" : "many",
    noAI: a.noAI === true,
    chat: a.chat === true || a.chat === "both",
  };
  if (a.chat === "dashboard" || a.chat === "both") i.dashboard = true;
  if (START_KINDS.includes(a.start)) i.start = a.start;
  if (i.start && i.start !== "manual" && a.trigger) i.trigger = { ...a.trigger, kind: i.start };
  return i;
}

export const START_KINDS = ["manual", "schedule", "files", "flow"];

// checkStart: what the chosen start still needs ("" when it is complete);
// the same rules as core WizIntent.checkStart
export function checkStart(start, t) {
  if (!start) return "choose what starts it";
  if (start === "manual") return "";
  if (start === "schedule") return checkSchedule(t?.schedule);
  if (start === "files") return t?.files?.paths?.length ? "" : "say which files to watch, e.g. inbox/*.csv";
  if (start === "flow") return t?.after?.flow ? "" : "choose the flow it starts after";
  return "choose what starts it";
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

// skillFilesNote: where a skill folder is and what else it holds, its
// scripts apart, so the AI reads the docs SKILL.md links to and runs the
// scripts it says to (with the shell tool, which the person approves).
// Keep in step with skillFilesNote in internal/core/skillfiles.go.
const SCRIPT_EXT = /\.(sh|bash|zsh|py|js|mjs|cjs|ts|rb|pl|ps1|bat|cmd)$/i;
export const isSkillScript = (f) => f.startsWith("scripts/") || SCRIPT_EXT.test(f);
export function skillFilesNote(dir, files) {
  if (!dir || !files?.length) return "";
  const scripts = files.filter(isSkillScript),
    docs = files.filter((f) => !isSkillScript(f));
  const list = (l) =>
    l.length > 40 ? l.slice(0, 40).join(", ") + ` and ${l.length - 40} more` : l.join(", ");
  let note = ` Its folder is ${dir}/ (paths in SKILL.md are relative to it).`;
  if (docs.length) note += ` Other files: ${list(docs)} (read the ones SKILL.md points to).`;
  if (scripts.length)
    note +=
      ` Scripts: ${list(scripts)}. When the skill says to run one, read it first, then run it with run_command` +
      ` (or your shell tool) from the workspace root, e.g. ${dir}/${scripts[0]}` +
      " or through its interpreter (python3, node, bash); the person approves each command.";
  return note;
}

// askOf: the person's question in a prompt the app sent, without the
// sections it adds (sources, what ran earlier, no web, the clarify rule).
// Conversations saved before the app kept the question apart had them in.
const ADDED =
  /\n\n---\n(?:SOURCES connected|SIGNED-IN SITES|WHAT RAN EARLIER|Do not fetch web pages|IF IT IS NOT CLEAR)/;
export function askOf(text = "") {
  const i = text.search(ADDED);
  return (i >= 0 ? text.slice(0, i) : text).trim();
}

// signedInBlock: the sites the person signed in to (Settings › Signed-in
// sites). fetch_webpage has no sign-in, so a Confluence or intranet page
// gives its login page: those are read with browse_page. Without MCP
// (Copilot with Flow Studio's extension) it is specwright_tool.
export function signedInBlock(domains = []) {
  if (!domains.length) return "";
  return (
    "\n\n---\nSIGNED-IN SITES: pages on " +
    domains.join(", ") +
    " (and their subdomains) need the person's sign-in. Read them with browse_page (through extension_managed," +
    ' or specwright_tool with name "browse_page" where that is how Flow Studio\'s tools are offered), never with' +
    " fetch_webpage, which gets only their login page. If browse_page says the sign-in has expired, ask the person" +
    " to sign in again in Settings › Signed-in sites."
  );
}

// the signed-in sites now, for signedInBlock ([] when unknown)
export async function signedInDomains(backend) {
  try {
    const st = await backend.BrowserState();
    return st?.domains || [];
  } catch {
    return [];
  }
}

// sourcesBlock: the sources connected to a conversation, for the AI; sent
// with every turn so they stay in context for the whole conversation.
// sources: [{kind: file|folder|url|data|tool|kb|connector|skill, value}]
//   connector: value is its id, label its name, dynamic what the AI decides
//   skill: value is its SKILL.md, dir and files its folder and other files
// guide: the Flow Studio guide is connected (questions about the app)
// web false: no web pages but the connected ones
export function sourcesBlock(sources = [], { guide = false, web = true } = {}) {
  if (guide) sources = [{ kind: "guide", value: "Flow Studio guide" }, ...sources];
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
      kb: `- Knowledge base: ${x.label || x.value} (search_knowledge with kb "${x.value}": search it before links, web pages or other sources for anything it may answer, with the words its documents may use, synonyms too; nothing useful: search again with other words)`,
      connector:
        `- Connector: ${x.label || x.value}${x.desc ? " — " + x.desc : ""} (live data: use_connector with connector "${x.value}"` +
        (x.dynamic?.length
          ? ` and values for only ${x.dynamic.join(", ")}, which you decide (the query, the link…)`
          : "") +
        `; its configuration and credentials are set and cannot change, never ask for them)` +
        (x.notReady
          ? ` — NOT READY NOW (${x.notReady}): do not run it; tell the person what is missing`
          : ""),
      skill:
        `- Skill: ${x.value} (read it with read_file before you answer, and follow it).` +
        skillFilesNote(x.dir, x.files),
      work: `- Spec workflow work: ${x.label || x.value} (its folder ${x.value}/). Its decisions, who made them and why, the personas that led each step and the knowledge they drew on: work_record (work "${x.value}"). The code: code_map first (the baseline's index: each unit's purpose and what is special, its requirements and tests, the glossary, and which changes touched it), then the code itself. Its documents: read_file. When a document is wrong or out of date, propose_revision (a person applies it); never edit the work's documents yourself`,
      dashboard:
        `- Dashboard: ${x.label || x.value} (id "${x.value}"` +
        (x.run ? `, run ${x.run}` : "") +
        `). Read it first with dashboard_design (dashboard "${x.value}"` +
        (x.run ? `, run "${x.run}"` : "") +
        `): its design, its data${x.run ? " as that run left it, and how each of the run's flows went" : " now"}. Read a dataset whole with dashboard_data${x.run ? ` (run "${x.run}")` : ""}. When the person asks to change the dashboard, change it with dashboard_edit (the whole design, changed, and one line on what changed): it is kept as a new version, and the old one can be restored`,
      guide:
        "- Flow Studio guide: this app's own documentation (app_guide); use it for any question about Flow Studio, its concepts and screens",
    })[x.kind] || `- ${x.value}`;
  return (
    "\n\n---\nSOURCES connected to this conversation. Use them quietly whenever they help answer (no need to ask " +
    "first); read and query them, do not change them unless the person asks:\n" +
    sources.map(line).join("\n") +
    kbsTogether(sources) +
    noWeb
  );
}

// workOf: the work a conversation is about ("" when none): its work tools
// are then listed to the agent in full (core PromptOptions.Work)
export const workOf = (sources = []) => sources.find((s) => s.kind === "work")?.value || "";

// hasDashboard: a dashboard is connected: the dashboard tools are listed
// to the agent in full (core PromptOptions.Dashboard)
export const hasDashboard = (sources = []) => sources.some((s) => s.kind === "dashboard");

// kbsTogether: with several knowledge bases connected, one search_knowledge
// call searches them all (their best passages, best first) instead of one
// call each, or every knowledge base of the project
function kbsTogether(sources) {
  const ids = sources.filter((x) => x.kind === "kb").map((x) => x.value);
  return ids.length > 1
    ? `\nTo search the connected knowledge bases, search them together in one call: search_knowledge with kbs ${JSON.stringify(ids)} (one kb only when the question is clearly about it).`
    : "";
}

// knowledgeBrief: the connected knowledge bases searched with the question
// by the app (no AI cost), sent with it (core knowledgebrief.go): what each
// holds and its best passages, so the AI reads them before it picks another
// route. "" without knowledge bases, or when the search fails.
export async function knowledgeBrief(backend, sources = [], q = "") {
  const ids = sources.filter((s) => s.kind === "kb").map((s) => s.value);
  if (!ids.length || !q.trim()) return "";
  try {
    return (await backend.KnowledgeBrief(ids, q)) || "";
  } catch {
    return "";
  }
}

// sourceDirs: the folders the AI reads the sources from (a connected
// folder, a file's folder, a skill's folder), so the run may read them when
// they are outside the project (core/readdirs.go keeps only those).
export function sourceDirs(sources = []) {
  const parent = (p) => p.replace(/[\\/][^\\/]*$/, "");
  const dirs = sources
    .map((s) =>
      s.kind === "folder"
        ? s.value
        : s.kind === "file"
          ? parent(s.value)
          : s.kind === "skill"
            ? s.dir || parent(s.value)
            : "",
    )
    .filter(Boolean);
  return [...new Set(dirs)];
}

// CLARIFY_RULE: on Flows › Start, a request (or what the connected sources
// hold for it) that is not clear enough is clarified with multiple-choice
// questions (ask_user, shown as a dialog) before the AI answers.
export const CLARIFY_RULE =
  "\n\n---\nIF IT IS NOT CLEAR: when the request is ambiguous, or the connected sources do not settle it (a " +
  "knowledge base has nothing on it, or several different matches; a word could mean more than one thing; a " +
  "detail that changes the answer is missing), do not guess. Look in the sources first, then call ask_user " +
  "once with 1 to 4 short multiple-choice questions: 2 to 5 options each, the likeliest recommended with a " +
  "short why, multiple: true where several can apply, allowOther: true, and an intro saying what is unclear. " +
  "Then answer with what the person chose. Ask only what changes the answer; when it is clear enough, answer " +
  "directly without asking.";
