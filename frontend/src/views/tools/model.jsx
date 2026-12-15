// Tools: the tool being built or tested (S.tb), and what other screens call
// to open, revise or reload a tool. No view imports: the views import this.
import { genTurns, testText } from "./toolHistory.js";
import { backend } from "../../api/backend.js";
import { confirmDialog, askText } from "../../Dialog.jsx";
import { loadLayout } from "../../listLayout.jsx";
import { S, update, toast, errMsg, refreshExtensions, refreshSecrets, refreshAdmin } from "../../store.js";
import { loadCopilotExts } from "../CopilotExts.jsx";

export const GEN_PHASES = [
  "Reading your request",
  "Choosing a language",
  "Writing the script",
  "Describing the parameters",
  "Checking for secrets",
  "Finishing up",
];
export const TEST_PHASES = [
  "Starting the agent",
  "Reading the tool",
  "Choosing arguments",
  "Running the tool",
  "Checking the result",
];

// the kinds of parameter the Review table offers: type | format
export const PARAM_KINDS = [
  ["string|", "text"],
  ["string|multiline", "long text"],
  ["string|path", "file path"],
  ["string|directory", "folder"],
  ["string|url", "URL"],
  ["string|date", "date"],
  ["string|date-time", "date and time"],
  ["string|email", "email"],
  ["string|password", "password"],
  ["integer|", "whole number"],
  ["number|", "number"],
  ["boolean|", "yes / no"],
  ["json|", "JSON"],
  ["object|", "JSON object"],
  ["array|", "JSON list"],
];

export const STAGES = [
  ["describe", "Describe"],
  ["review", "Review"],
  ["test", "Test"],
  ["save", "Save"],
];
export const CONNECTS = [
  ["none", "Nothing (local files)"],
  ["rest", "REST API"],
  ["db", "Database"],
  ["terminal", "Terminal / CLI"],
  ["other", "Other"],
];
// Auto picks the first installed language in this order.
export const PRIORITY = ["Node.js", "Go", "Java", "Bash"];
export const RUNS_IN = ["Auto", ...PRIORITY, "Python"];
export const MAX_FIX = 3;
export const installed = () => S.info?.runtimes || PRIORITY;
export const EXAMPLES = [
  "Find every TODO and FIXME in a package and list them with file and line",
  "Look up a Jira ticket by key and return its summary, status and acceptance criteria",
  "Run the unit tests for one package and report failures only",
  "Check the project's dependencies for known vulnerabilities",
];
export const clone = (x) => JSON.parse(JSON.stringify(x));
export const tbDefaults = () => ({
  stage: "describe",
  editing: null,
  prompt: "",
  runsIn: "Auto",
  connects: ["none"],
  gen: null,
  draft: null,
  refine: "",
  fixAsk: "",
  testPrompt: "",
  attachments: [],
  test: null,
  scope: "project",
});
// paths of the attachments that finished saving
export const attPaths = (tb) => (tb.attachments || []).filter((a) => a.path && !a.saving).map((a) => a.path);
export const fromPaths = (paths) =>
  (paths || []).map((p) => ({
    path: p,
    name: p
      .split("/")
      .pop()
      .replace(/^\d{8}-\d{6}-(\d+-)?/, ""),
    size: 0,
    kind: /\.(png|jpe?g|gif|webp|bmp|svg|heic)$/i.test(p)
      ? "image"
      : /\.pdf$/i.test(p)
        ? "pdf"
        : /\.(txt|md|json|csv|log|xml|ya?ml)$/i.test(p)
          ? "text"
          : "file",
  }));
export const manualDraft = () => ({
  name: "my-tool",
  desc: "",
  kind: "script",
  lang: "Node.js",
  params: [],
  secrets: [],
  perms: ["read files"],
  command: "node .codegen/tools/my-tool.js",
  script: "// my-tool: describe what it does\n",
  sampleTest: "",
  call: {},
  revision: 1,
});

export function newTool(manual) {
  S.bt = null;
  if (S.cx) S.cx.sel = "";
  S.tb = tbDefaults();
  S.tb.building = true; // the Tools screen hides the list while a new tool is built
  if (manual) {
    S.tb.draft = manualDraft();
    S.tb.stage = "review";
  }
  S.view = "tools";
  update();
}
// A managed (admin) tool opens read-only, unless admin mode is unlocked.
export function openTool(t) {
  S.bt = null;
  if (S.cx) S.cx.sel = "";
  const admin = !!t.managed && !!S.admin?.unlocked;
  S.tb = {
    history: S.toolHist?.[t.name] || [],
    ...tbDefaults(),
    editing: t.name,
    draft: clone(t),
    scope: t.scope,
    stage: "review",
    testPrompt: t.testPrompt || t.sampleTest || "",
    attachments: fromPaths(t.testFiles),
    prompt: t.prompt || "",
    test: t.lastTest || null,
    ro: !!t.managed && !admin,
    admin,
  };
  S.view = "tools";
  update();
  refreshSecrets();
}
// Start a new managed tool (admin mode): built with the same steps, published to all projects.
// Delete a project tool: its files and record move to .codegen/archive/<datetime>/.
// A Copilot extension tool takes its whole extension with it.
export async function archiveTool(d) {
  const cop = d.kind === "copilot",
    ext = cop ? (d.dir || "").split("/").pop() : "";
  const siblings = cop
    ? (S.ws?.extensions || []).filter((t) => t.kind === "copilot" && t.dir === d.dir).map((t) => t.name)
    : [d.name];
  const msg = cop
    ? `This deletes the Copilot extension ${ext} from the project${siblings.length > 1 ? `, with all its tools (${siblings.join(", ")})` : ""}. The folder ${d.dir} moves to .codegen/archive/<date-time>/ in the project, so you can restore it; your own copy in ~/.copilot is not touched.`
    : `Its files and settings move to .codegen/archive/<date-time>/ in the project, so you can restore them. Agents and flows can no longer use it; flow steps that call it will need another tool.`;
  if (
    !(await confirmDialog(msg, {
      title: cop ? `Delete ${ext} from this project?` : `Delete ${d.name}?`,
      ok: "Delete",
      danger: true,
    }))
  )
    return false;
  try {
    const r = await backend.ArchiveTool(d.name);
    toast(`Deleted ${(r.tools || [d.name]).join(", ")}. Archived in ${r.path}.`, "info", {
      label: "Show in folder",
      run: () => backend.RevealPath(r.path),
    });
    S.tb = tbDefaults();
    if (S.cx) S.cx.sel = "";
    await refreshExtensions();
    loadCopilotExts(true);
    return true;
  } catch (e) {
    toast(errMsg(e), "error");
    return false;
  }
}

export function newManagedTool(manual) {
  newTool(manual);
  S.tb.admin = true;
  S.tb.scope = "managed";
  update();
}

// histOf: this tool's history (kept per tool name for the session, so
// reopening the tool keeps it).
export function histOf(tb) {
  tb.history ||= [];
  const name = tb.draft?.name || tb.editing;
  if (name) (S.toolHist ||= {})[name] = tb.history;
  return tb.history;
}

// revise: ask the agent for a new draft (or revision) and record how it
// came about in the history; the request carries the history so far.
export async function revise(req, kind, extra = {}) {
  const tb = S.tb;
  const before = tb.draft?.script || tb.draft?.command || "";
  const tr = await backend.GenerateExtensionTrace({
    ...req,
    model: tb.genModel || "",
    history: req.draft ? genTurns(histOf(tb)) : [],
  });
  const d = tr.tool;
  d.scope = tb.scope;
  tb.draft = d;
  histOf(tb).push({
    kind,
    at: new Date().toISOString(),
    revision: d.revision,
    ask: extra.ask || "",
    prompt: tr.prompt,
    reply: tr.reply,
    why: tr.why || "",
    model: tr.model || "",
    ms: tr.ms || 0,
    before,
    after: d.script || d.command || "",
    attempt: extra.attempt || 0,
  });
  return d;
}

// noteTest: the test after the latest revision goes into the history.
export function noteTest(tb) {
  const t = tb.test;
  if (!t || t.running) return;
  const h = histOf(tb),
    last = h[h.length - 1];
  const entry = { test: t, testText: testText(t), question: tb.testPrompt };
  if (last && last.kind !== "test" && !last.test) Object.assign(last, entry);
  else h.push({ kind: "test", at: new Date().toISOString(), revision: tb.draft?.revision || 0, ...entry });
}

// applyToolRevision: a revision the AI gave in the Prompt Playground
// becomes the draft (of the tool that conversation is about), goes into
// its history and is tested again.
export async function applyToolRevision(tr, name, runId) {
  let tb = S.tb;
  if (!tb?.draft || (tb.draft.name !== name && tb.editing !== name)) {
    const t = (S.ws?.extensions || []).find((x) => x.name === name);
    if (!t) return toast(`Open the tool ${name} in Tools first.`, "error");
    openTool(t);
    tb = S.tb;
  }
  const before = tb.draft.script || tb.draft.command || "";
  const d = tr.tool;
  d.scope = tb.scope;
  tb.draft = d;
  histOf(tb).push({
    kind: "playground",
    at: new Date().toISOString(),
    revision: d.revision,
    ask: "",
    reply: tr.reply,
    why: tr.why || "",
    before,
    after: d.script || d.command || "",
    run: runId,
  });
  tb.fix = null;
  tb.direct = false;
  tb.stage = "test";
  tb.testTab = "ai";
  S.view = "tools";
  update();
  if (tb.testPrompt.trim()) await runTest();
}

// reloadTool: read a saved tool again from its files (after the Playground
// agent edited them), keeping this session's history.
export async function reloadTool(name) {
  await refreshExtensions();
  const t = (S.ws?.extensions || []).find((x) => x.name === name);
  if (!t) return toast(`${name} is not a saved tool of this project.`, "error");
  const before = S.tb?.draft?.name === name ? S.tb.draft.script || S.tb.draft.command || "" : null;
  openTool(t);
  const tb = S.tb;
  if (before !== null && before !== (t.script || t.command || ""))
    histOf(tb).push({
      kind: "playground",
      at: new Date().toISOString(),
      revision: t.revision,
      why: "Reloaded from the tool's files after an Ask AI conversation changed them.",
      before,
      after: t.script || t.command || "",
    });
  tb.stage = "test";
  tb.testTab = "ai";
  update();
  toast(`Reloaded ${name} from its files.`);
}

// renameTool: a new name for a saved project tool; its script, the flows
// that call it, its tags and its heading follow (core/rename.go).
export async function renameTool(old) {
  const name = (
    await askText(`Rename ${old}`, {
      value: old,
      ok: "Rename",
      message:
        "Lowercase letters, digits, - and _. Its script file is renamed and the flows that call it are updated; past runs keep the old name.",
    })
  )?.trim();
  if (!name || name === old) return;
  try {
    const t = await backend.RenameTool(old, name);
    await refreshExtensions();
    await loadLayout(true);
    if (S.toolTags) S.toolTags = null;
    openTool(t);
    toast(`Renamed ${old} to ${t.name}.`);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

export async function generate(refining) {
  const tb = S.tb;
  if (!refining && !tb.prompt.trim()) return toast("Describe what the tool should do.");
  if (refining && !tb.refine.trim()) return toast("Say what to change.");
  tb.gen = { lines: [refining ? "Reading your change request" : "Understanding the request"] };
  update();
  try {
    if (!refining) {
      tb.history = [];
      tb.draft = null;
    }
    const d = await revise(
      refining
        ? {
            draft: tb.draft,
            change: tb.refine,
            // a failed test goes along, so the change can also fix it
            ...(tb.test && !tb.test.pass && !tb.test.running
              ? { failure: tb.test, question: tb.testPrompt, attachments: attPaths(tb) }
              : {}),
          }
        : { prompt: tb.prompt, runsIn: tb.runsIn, connects: tb.connects },
      refining ? "change" : "generate",
      { ask: refining ? tb.refine : tb.prompt },
    );
    tb.refine = "";
    tb.test = null;
    tb.direct = false;
    tb.stage = "review";
    if (!refining) tb.testPrompt = d.sampleTest || d.testPrompt || "";
    refreshSecrets();
  } catch (e) {
    toast(errMsg(e), "error");
  }
  tb.gen = null;
  update();
}

export async function runTest() {
  const tb = S.tb;
  if (!tb.testPrompt.trim()) return toast("Write what you would ask the agent.");
  if ((tb.attachments || []).some((a) => a.saving))
    return toast("Wait for the attachments to finish saving.");
  tb.test = { running: true, steps: [], checks: [] };
  update();
  try {
    tb.test = await backend.TestExtensionWith(tb.draft, tb.testPrompt, attPaths(tb), tb.testModel || "");
  } catch (e) {
    tb.test = {
      pass: false,
      steps: [{ k: "out", v: "error: " + errMsg(e) }],
      checks: [],
      summary: errMsg(e),
    };
  }
  noteTest(tb);
  update();
}

// Ask the agent to fix the draft from the failed test, then test again;
// repeat until it passes or MAX_FIX attempts are used. What the developer
// typed under the test result (tb.fixAsk) goes with every attempt.
export async function autoFix() {
  const tb = S.tb;
  const ask = (tb.fixAsk || "").trim();
  tb.fix = { running: true, log: [], ask };
  tb.fixAsk = "";
  update();
  const say = (l) => {
    tb.fix.log.push(l);
    update();
  };
  for (let a = 1; a <= MAX_FIX; a++) {
    say(
      `Attempt ${a} of ${MAX_FIX}: sending the failed test${ask ? " and your instructions" : ""} to the agent`,
    );
    try {
      await revise(
        {
          draft: tb.draft,
          failure: tb.test,
          question: tb.testPrompt,
          attachments: attPaths(tb),
          change: ask ? ask + "\nAnd fix the tool so the test passes." : "",
        },
        "fix",
        { ask, attempt: a },
      );
    } catch (e) {
      say("The agent could not fix it: " + errMsg(e));
      break;
    }
    say(`Revision ${tb.draft.revision} written. Testing again…`);
    await runTest();
    if (tb.test.pass) {
      say(`Fixed: the test passed on attempt ${a}.`);
      break;
    }
    if (a === MAX_FIX)
      say(
        `Still failing after ${MAX_FIX} attempts. Tell the AI what to change in the box above and try again, or review the script.`,
      );
  }
  tb.fix.running = false;
  update();
}

// The test passed but the developer wants a change: revise the draft with
// their words, then test it again.
export async function refineAndTest() {
  const tb = S.tb;
  const ask = (tb.fixAsk || "").trim();
  if (!ask) return toast("Say what to change.");
  tb.fix = { running: true, log: [], ask };
  tb.fixAsk = "";
  update();
  const say = (l) => {
    tb.fix.log.push(l);
    update();
  };
  say("Sending your change to the agent");
  try {
    await revise({ draft: tb.draft, change: ask }, "change", { ask });
    say(`Revision ${tb.draft.revision} written. Testing again…`);
    await runTest();
    say(tb.test.pass ? "Changed, and the test still passes." : "Changed, but the test fails now.");
  } catch (e) {
    say("The agent could not change it: " + errMsg(e));
  }
  tb.fix.running = false;
  update();
  if (tb.test && !tb.test.pass && tb.autoFix !== false && !tb.ro) autoFix();
}

// Run the test; when it fails and "fix automatically" is on, start autoFix.
export async function testAndMaybeFix() {
  const tb = S.tb;
  tb.fix = null;
  await runTest();
  const missing = (tb.draft?.secrets || []).some(
    (s) => !s.optional && S.secretInfo[s.name]?.via === "missing",
  );
  if (tb.test && !tb.test.pass && tb.autoFix !== false && !missing && !tb.ro) autoFix();
}

// lastTestOf: the tool's latest test, the AI test or its test cases,
// whichever ran last (or what it had); a passing one makes it "tested".
export function lastTestOf(tb, d) {
  const xs = [tb.test, tb.caseTest, d.lastTest].filter((x) => x && !x.running);
  if (!xs.length) return null;
  return xs.reduce((a, b) => (String(b.at || "") > String(a.at || "") ? b : a));
}

export async function saveTool() {
  const tb = S.tb,
    d = tb.draft;
  if (!/^[a-z][a-z0-9_-]{0,39}$/.test(d.name)) {
    toast("Name must start with a letter and use lowercase letters, digits, - and _.");
    tb.stage = "review";
    return update();
  }
  if (tb.admin) {
    try {
      const rec = await backend.SaveManagedTool({
        ...d,
        scope: "managed",
        testPrompt: tb.testPrompt,
        prompt: tb.prompt || d.prompt,
        lastTest: tb.test && !tb.test.running ? tb.test : null,
      });
      toast(
        `${rec.name} v${rec.managed?.version || 1} published to all projects, signed by ${rec.managed?.signer || "you"}.`,
      );
      S.tb = { ...tb, editing: rec.name, draft: clone(rec) };
      await refreshExtensions();
      refreshAdmin();
    } catch (e) {
      toast(errMsg(e), "error");
    }
    return;
  }
  try {
    const rec =
      d.kind === "npm"
        ? await backend.ApproveExtension(d.name)
        : await backend.SaveExtension({
            ...d,
            scope: tb.scope,
            testPrompt: tb.testPrompt,
            testFiles: attPaths(tb),
            prompt: tb.prompt || d.prompt,
            lastTest: lastTestOf(tb, d),
            status: lastTestOf(tb, d)?.pass ? "tested" : "untested",
          });
    toast(
      rec.status === "in review"
        ? `${rec.name} submitted to the corporate catalog for review.`
        : `${rec.name} saved${rec.scriptPath ? " to " + rec.scriptPath : ""} and approved for agents.`,
    );
    S.tb = { ...tb, editing: rec.name, draft: clone(rec) };
    await refreshExtensions();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// TestTabs: test a tool directly with arguments, or have the AI use it.
