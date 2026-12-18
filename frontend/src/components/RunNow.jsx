// RunNow: the Now tab of a step's run. One or two sentences on what the
// agent is doing at the moment and how far it has got, rewritten as each
// event comes in, for following a long step without reading Activity.
import { toolPhrase, phaseOf } from "../lib/aiPhase.js";
import { Spinner } from "../ui.jsx";

// 36m 15s, 1h 02m, 8s
const dur = (ms) => {
  const t = Math.max(0, Math.round(ms / 1000)),
    h = Math.floor(t / 3600),
    m = Math.floor((t % 3600) / 60),
    s = t % 60;
  return h ? `${h}h ${String(m).padStart(2, "0")}m` : m ? `${m}m ${String(s).padStart(2, "0")}s` : `${s}s`;
};

const firstSentence = (t, n = 220) => {
  const s = String(t || "")
    .replace(/\s+/g, " ")
    .trim();
  const m = s.match(/^.+?[.!?](\s|$)/);
  const out = (m ? m[0] : s).trim();
  return out.length > n ? out.slice(0, n - 1) + "…" : out;
};

const plural = (n, one, many) => `${n} ${n === 1 ? one : many || one + "s"}`;

// what it has done so far, counted from its tool calls and file changes
export function progressOf(evs) {
  const c = { read: 0, search: 0, run: 0 },
    files = new Map();
  for (const e of evs) {
    if (e.type === "tool.call") {
      const p = toolPhrase(e);
      if (p.startsWith("Reading")) c.read++;
      else if (p.startsWith("Searching") || p.startsWith("Finding")) c.search++;
      else if (p.startsWith("Running")) c.run++;
    } else if (
      ["fs.write", "fs.edit", "fs.delete"].includes(e.type) &&
      !/(^|\/)\.codegen\//.test(e.path || "")
    ) {
      const prev = files.get(e.path);
      files.set(e.path, prev === "created" ? "created" : e.type);
    }
  }
  const created = [...files.values()].filter((v) => v === "created" || v === "fs.write").length,
    changed = files.size - created;
  const parts = [];
  if (c.read) parts.push(plural(c.read, "file") + " read");
  if (c.search) parts.push(plural(c.search, "search", "searches"));
  if (c.run) parts.push(plural(c.run, "command") + " run");
  if (created) parts.push(plural(created, "file") + " created");
  if (changed) parts.push(plural(changed, "file") + " changed");
  return parts;
}

// the step's state now, in a sentence, and its latest note
export function nowOf(evs, running) {
  const last = (pred) => {
    for (let i = evs.length - 1; i >= 0; i--) if (pred(evs[i])) return evs[i];
    return null;
  };
  const end = last((e) => e.type === "run.end");
  const gate = !end && !running ? last((e) => e.type === "gate.wait") : null;
  const intent = last((e) => e.type === "tool.call" && /report_intent$/i.test(e.tool || ""))?.args?.intent;
  const said = last((e) => e.type === "model.text");
  const steer = last((e) => e.type === "run.steer");
  const started = evs[0]?.ts ? Date.parse(evs[0].ts) : 0;
  const dt = evs.length ? evs[evs.length - 1].dt || 0 : 0;
  let headline;
  if (running) {
    const lower = (x) => x.charAt(0).toLowerCase() + x.slice(1);
    let doing = phaseOf(evs);
    if (doing === "Writing") doing = "writing its reply";
    else if (doing === "Thinking") {
      // what it just did, so the sentence says more than "thinking"
      const prev = last((e) => e.type === "tool.call" && !/report_intent$/i.test(e.tool || ""));
      doing = prev ? "thinking, after " + lower(toolPhrase(prev)) : "thinking";
    } else doing = lower(doing);
    headline = intent ? `${intent}: ${doing}.` : `It is ${doing}.`;
    headline += ` Running for ${dur(started ? Date.now() - started : dt)}.`;
  } else if (gate?.gate === "loop")
    headline =
      "Stopped: the agent seemed stuck in a loop. Review what it made, then accept, rerun with feedback or reject.";
  else if (gate) headline = "Finished: waiting for your approval.";
  else if (end?.state === "done") headline = `Done (${end.reason || "approved"}), after ${dur(dt)}.`;
  else if (end) headline = `Ended ${end.state || ""}${end.reason ? ": " + end.reason : ""}.`;
  else headline = "Not running: the app closed during this run, or it is starting.";
  const parts = progressOf(evs);
  return {
    headline,
    progress: parts.length
      ? "So far: " + parts.join(", ") + "."
      : running
        ? "It has not read or changed anything yet."
        : "",
    note: said ? firstSentence(said.text || said.summary) : "",
    // an instruction you sent that it has not replied to yet
    steer: steer && !(said && said.seq > steer.seq) ? (steer.instructions || []).join(" · ") : "",
  };
}

export function RunNow({ evs, running }) {
  const n = nowOf(evs, running);
  return (
    <div className="run-now" aria-live="polite">
      <p className="run-now-head">
        {running && <Spinner />} {n.headline}
      </p>
      {n.progress && <p className="run-now-progress">{n.progress}</p>}
      {n.note && (
        <p className="run-now-note">
          <span className="muted">Its latest note:</span> “{n.note}”
        </p>
      )}
      {n.steer && (
        <p className="run-now-note">
          <span className="muted">Working on your instruction:</span> “{n.steer}”
        </p>
      )}
    </div>
  );
}
