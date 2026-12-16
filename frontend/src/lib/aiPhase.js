// What the AI is doing now, in a few words, from a run's events: the
// phrase AiProgress and RunNow show ("Reading OrderStatus.java", "Running
// mvn", "Waiting for you"). Pure, so it is tested on its own.
import { toolBase } from "./activity.js";

const base = (p) =>
  String(p || "")
    .split(/[\\/]/)
    .filter(Boolean)
    .pop() || "";
const short = (s, n = 26) => (s.length > n ? s.slice(0, n - 1) + "…" : s);

// The phrase for a tool call, from the tool's name and arguments.
export function toolPhrase(e) {
  const t = toolBase(e.tool);
  const a = e.args || {};
  const file = base(
    a.path || a.file_path || a.filePath || a.from || (Array.isArray(a.paths) ? a.paths[0] : ""),
  );
  // run_flow is reached directly or by name through the extension tool
  if (t === "run_flow" || (/extension_managed$/.test(t) && a.name === "run_flow")) return "Running the flow";
  if (/extension_managed$/.test(t)) return "Using " + short(a.name || "a project tool");
  if (/^(read_file|Read|view|NotebookRead)$/i.test(t))
    return file ? "Reading " + short(file) : "Reading files";
  if (/^(edit_file|apply_edits|Edit|MultiEdit|Write|create_file|str_replace|write|NotebookEdit)$/i.test(t))
    return file ? "Editing " + short(file) : "Editing files";
  if (/^(text_search|Grep|grep|find_usages)$/i.test(t))
    return a.query || a.pattern || a.symbol
      ? "Searching “" + short(String(a.query || a.pattern || a.symbol), 18) + "”"
      : "Searching";
  if (/^(file_search|Glob|glob)$/i.test(t)) return "Finding files";
  if (/^(list_directory|LS|ls)$/i.test(t)) return "Looking around";
  if (/^(run_command|Bash|bash|shell)$/i.test(t)) {
    const w = String(a.command || "")
      .trim()
      .split(/\s+/)[0];
    return w ? "Running " + short(base(w), 18) : "Running a command";
  }
  if (/^(get_command_output)$/i.test(t)) return "Watching a command";
  if (/^(get_problems)$/i.test(t)) return "Compiling";
  if (/^(fetch_webpage|WebFetch|web_fetch|WebSearch)$/i.test(t)) return "Browsing the web";
  if (/^(todo_list|TodoWrite)$/i.test(t)) return "Planning";
  if (/^(workspace_changes)$/i.test(t)) return "Reviewing changes";
  if (/^ToolSearch$/i.test(t)) return "Finding tools";
  if (/^(Task|Agent)$/i.test(t)) return "Delegating";
  return "Using " + short(t || "a tool", 20);
}

// What is happening now, from the most recent meaningful event.
// A request you have already answered no longer counts: after "Allow",
// the tool it was for is still running (a flow run can take minutes), and
// the phrase must say so rather than keep "Waiting for you" on screen.
export function phaseOf(evs = []) {
  const answered = new Set();
  for (let i = evs.length - 1; i >= 0; i--) {
    const e = evs[i];
    switch (e.type) {
      case "secret.resolved":
      case "permission.resolved":
        if (e.id) answered.add(e.id);
        break;
      case "tool.call":
        return evs.slice(i + 1).some((x) => x.type === "tool.result") ? "Thinking" : toolPhrase(e);
      case "model.request":
      case "tool.result":
      case "builtin.result":
      case "ext.result":
        return "Thinking";
      case "model.text":
        return "Writing";
      case "fs.write":
      case "fs.edit":
        return "Editing " + short(base(e.path || e.summary));
      case "run.retry":
        return "Retrying";
      case "run.start":
        return "Starting";
      case "ext.install":
      case "ext.install.line":
        return "Installing packages";
      case "secret.request":
      case "permission.request":
        if (!answered.has(e.id)) return "Waiting for you";
        break;
    }
  }
  return "Starting";
}
