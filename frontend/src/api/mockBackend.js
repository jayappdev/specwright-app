// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// A stand-in for core.Hub so the UI runs in a plain browser (npm run dev).
// It mirrors the Go API method-for-method and emits events with the same
// flattened shape as bus.Event, driven by a scripted agent.

import { KB_ENTRY_TYPES } from "./kbtypes.generated.js";
import { packRows, PACKED_COLS } from "../views/metricsSlice.js";
import { resolveDate, dateDefault } from "../lib/dates.js";
import { inferParams, checkArgs } from "../lib/toolParams.js";
import { checkSchedule, upcoming, describeSchedule, describeTrigger } from "../lib/schedule.js";
import { applyStepIDs } from "../lib/flowNames.js";
import { shapes as flowShapes, parseSchema, checkPaths } from "../lib/schema.js";
import {
  COND_OPS,
  AGG_FNS,
  condCheck,
  filterRows,
  aggregateRows,
  aggregateCheck,
  decide,
  branchLabel,
  liveParents,
} from "../lib/flowRows.js";
import { BUILTINS, DECK_STYLES } from "../builtins.generated.js";
import { parseGitHub, GITHUB_HINT } from "../lib/github.js";
import { builtinCategory, guessCategory } from "../lib/toolCategories.js";
import { KEY, wait, clone, now } from "./mock/util.js";
import { overTime, SOURCES, sourceOf, cap, mockHoursHow } from "./mock/metrics.js";
import { FILES, WRITES, SCRIPT } from "./mock/fixtures/files.js";
import {
  MOCK_TRACKS,
  trackWf,
  specKit,
  HOURS,
  TRACK_LEADS,
  mockTrackLeads,
  DEMO_QUESTIONS,
} from "./mock/fixtures/tracks.js";
import { seed } from "./mock/fixtures/seed.js";
import { demoUsage } from "./mock/fixtures/usage.js";
import { zipStore } from "./mock/zip.js";
import { dashboardMethods } from "./mock/dashboards.js";
import { kbSectionMethods, sampleKnowledge } from "./mock/kbsections.js";
import { MOCK_BASE, mockCodeMap } from "./mock/fixtures/codemap.js";
import { GH_SAMPLE } from "./mock/fixtures/github.js";
import { RUNTIMES, pickRuntime, makeDraft } from "./mock/tools.js";
import { mockQueue, mockQueueCounts, mockSpecReport } from "./mock/specs.js";
import { SK_STEPS, SK_CORE, SK_SCOPE } from "./mock/fixtures/speckit.js";
import {
  HN_RULES,
  HN_ROLES,
  HN_RENAMED,
  HN_PREFIX,
  HN_SEV,
  HN_FINDINGS,
  HN_BUILTIN,
  HN_CONTRADICTIONS,
} from "./mock/fixtures/harness.js";
import { FLOW_OPS } from "./mock/fixtures/flowOps.js";
import { sampleFlows } from "./mock/fixtures/flows.js";

// built-in tools as flow tools ("builtin:<name>"), shaped like project tools (mirrors core.FlowBuiltinTools)
const NOT_IN_FLOWS = new Set(["todo_list", "get_command_output"]);
// a Context step in the browser preview: the steps before it and its
// sources, named; the budgeting is the Go backend's (flow/context.go)
function mockContext(f, n, parents, d, R) {
  const sources = [
    ...parents.map((p) => ({
      label: f.nodes.find((x) => x.id === p)?.title || p,
      kind: "step",
      text: d.steps?.[p] ?? "",
    })),
    ...(n.sources || []).map((s) => ({
      label: s.label || s.kind,
      kind: s.kind,
      text: s.kind === "text" ? R(s.text || "") : `(${s.kind}: read by the app when the flow runs)`,
    })),
  ];
  const report = { budget: n.budget || 8000, used: 0, sources: [] };
  let pack = `# Context: ${n.title || n.id}\n`;
  sources.forEach((p, i) => {
    const tokens = Math.ceil(p.text.length / 4);
    report.sources.push({
      id: "S" + (i + 1),
      label: p.label,
      kind: p.kind,
      tokens,
      kept: tokens,
      chunks: 1,
      keptChunks: 1,
      note: "",
    });
    report.used += tokens;
    pack += `\n## [S${i + 1}] ${p.label}\n${p.text}\n`;
  });
  return { pack, report };
}

function flowBuiltins() {
  return BUILTINS.filter((t) => !NOT_IN_FLOWS.has(t.name))
    .map((t) => {
      const props = t.inputSchema?.properties || {},
        req = new Set(t.inputSchema?.required || []);
      const names = Object.keys(props).sort((a, b) => req.has(b) - req.has(a) || a.localeCompare(b));
      return {
        name: "builtin:" + t.name,
        desc: t.title + ": " + t.description,
        kind: "builtin",
        scope: "builtin",
        status: "tested",
        approved: true,
        lang: t.group,
        params: names.map((n) => ({
          name: n,
          type: props[n].type || "string",
          required: req.has(n),
          ...(props[n].enum ? { enum: props[n].enum } : {}),
          desc:
            (props[n].description || "") +
            (props[n].type === "array"
              ? " (one per line, or a JSON array)"
              : props[n].type === "object"
                ? " (JSON)"
                : ""),
        })),
        secrets: [],
        perms: t.readOnly ? [] : ["writes"],
        ...(t.outputBy ? { outputBy: t.outputBy } : {}),
      };
    })
    .concat([RUN_FLOW_STEP, HUMAN_TASK_STEP]);
}

// "Human task" as a step (internal/core/humantask.go)
const HUMAN_TASK_STEP = {
  name: "builtin:human_task",
  desc: "Human task: Waits for a named person to fill in a form, approve or reject, or both, with a time limit and a default.",
  kind: "builtin",
  scope: "builtin",
  status: "tested",
  approved: true,
  lang: "flows",
  params: [
    { name: "title", type: "string", required: true, desc: "What the person is asked to do" },
    { name: "assignee", type: "string", desc: "Who it is for (a person from the project's people)" },
    {
      name: "instructions",
      type: "string",
      desc: "What they need to know; may use {{input}} and other steps' results",
    },
    { name: "approval", type: "boolean", desc: "Ask them to approve or reject" },
    {
      name: "fields",
      type: "string",
      desc: "The form's fields, as JSON: [{name, label, options, default, optional}]",
    },
    { name: "timeout_minutes", type: "integer", desc: "How long to wait (default 60, at most 7 days)" },
    {
      name: "if_no_answer",
      type: "string",
      enum: ["defaults", "approve", "reject", "fail"],
      desc: "When nobody answers in time: take the defaults (and reject), approve, reject, or fail the step",
    },
    {
      name: "on_reject",
      type: "string",
      enum: ["stop", "continue"],
      desc: "A rejection stops the flow (default) or the flow goes on with it",
    },
  ],
  secrets: [],
  perms: ["waits for a person"],
};

// "Run a flow" as a step (internal/core/subflow.go)
const RUN_FLOW_STEP = {
  name: "builtin:run_flow",
  desc: "Run a flow: Runs another of this project's flows as this step, with inputs, and pass its outputs on (one output as it is; several as a JSON object by title).",
  kind: "builtin",
  scope: "builtin",
  status: "tested",
  approved: true,
  lang: "flows",
  params: [
    { name: "flow_id", type: "string", required: true, desc: "The flow to run" },
    {
      name: "inputs",
      type: "object",
      required: false,
      desc: "Its inputs by name, as JSON (or one field per input)",
    },
  ],
  secrets: [],
  perms: ["runs a flow"],
};

// the mock's secrets key (Settings › Secrets)
const S_KEY = { store: "file", locked: false, pass: "" };

export function createMockBackend(methods) {
  let db;
  // the hours per spec workflow step: the team's where it set them (core.stepHours)
  const stepHrs = () => ({ ...HOURS, ...(db.stepHours?.hours || {}) });
  try {
    db = JSON.parse(localStorage.getItem(KEY) || "null");
  } catch {
    db = null;
  }
  if (!db || !db.wf) db = seed();
  if (db.wf.name === "Spec Kit") db.wf.name = "Spec workflow";
  // the sample Change report's code, for demo data saved before it existed
  for (const p of ["checkout/pay.go", "wallet/credit.go", "orders/payment.go", "orders/refund.go"])
    if (db.files && !(p in db.files)) db.files[p] = FILES[p];
  // Analyze (between Tasks and Implement) for workflows saved before it existed
  if (db.wf.id === "speckit" && !db.wf.steps.some((x) => x.id === "analyze")) {
    const k = db.wf.steps.findIndex((x) => x.id === "implement");
    if (k > 0)
      db.wf.steps.splice(k, 0, {
        ...specKit().steps.find((x) => x.id === "analyze"),
        options: { ...db.wf.steps[0].options },
        status: db.wf.steps[k].status === "done" ? "done" : "pending",
      });
  }
  // Verify (after Implement) for workflows saved before it existed
  if (db.wf.id === "speckit" && !db.wf.steps.some((x) => x.id === "verify")) {
    const impl = db.wf.steps.find((x) => x.id === "implement");
    if (impl && db.wf.steps[db.wf.steps.length - 1] === impl)
      db.wf.steps.push({
        ...specKit().steps.find((x) => x.id === "verify"),
        options: { ...db.wf.steps[0].options },
        status: impl.status === "done" ? "done" : "pending",
      });
  }
  // Document (optional, after Verify) for workflows saved before it existed
  if (db.wf.id?.startsWith("speckit") && !db.wf.steps.some((x) => x.id === "document")) {
    const v = db.wf.steps.find((x) => x.id === "verify");
    if (v && db.wf.steps[db.wf.steps.length - 1] === v)
      db.wf.steps.push({
        ...specKit().steps.find((x) => x.id === "document"),
        options: { ...db.wf.steps[0].options },
      });
  }
  const persist = () => {
    try {
      localStorage.setItem(KEY, JSON.stringify(db));
    } catch {
      /* ignore */
    }
  };
  const listeners = new Set();
  // Settings › Signed-in sites
  const mockBrowser = {
    domains: ["wiki.example.com"],
    chrome: "/Applications/Google Chrome.app",
    signInOpen: false,
    session: false,
    signIns: [],
    checking: "",
  };

  const mockTestRead = async (url) => {
    await new Promise((r) => setTimeout(r, 700));
    const t = { ok: false, url, ms: 700 };
    let u;
    try {
      u = new URL(url);
    } catch {
      return { ...t, problem: "other", error: "url must be an absolute http(s) address" };
    }
    const on = (h, list) => list.some((d) => h === d || h.endsWith("." + d));
    const h = u.hostname;
    if (!mockBrowser.domains.length)
      return {
        ...t,
        problem: "other",
        error: "no site is allowed yet: the person adds the domains in Settings › Signed-in sites",
      };
    if (!on(h, mockBrowser.domains))
      return {
        ...t,
        problem: "notallowed",
        error: `${h} is not on the allowlist (Settings › Signed-in sites allows ${mockBrowser.domains.join(", ")})`,
      };
    const idp = "login.microsoftonline.com";
    if (!mockBrowser.session) {
      if (!on(idp, mockBrowser.signInHosts || []))
        return {
          ...t,
          problem: "provider",
          host: idp,
          error: `${h} sent the browser to ${idp}, which is not on the allowlist: most likely its sign-in page (sign in from Settings › Signed-in sites, and add the sign-in provider there), or a site it needs that can be added there`,
        };
      return {
        ...t,
        problem: "signin",
        error: `the sign-in has expired: ${h} needs a sign-in at ${idp}. The person signs in again from Settings › Signed-in sites`,
      };
    }
    // an app that never shows text to a read (/empty): the old view broke on it
    if (u.pathname.startsWith("/empty")) return { ...t, ok: true, url: u.href, title: "App", ms: 8200 };
    const text = `Team wiki\n\nWelcome back. Recent pages:\n- Release checklist (updated today)\n- On-call rota\n- Architecture overview\n\nRevenue dashboard: Q4 on track.`;
    return {
      ...t,
      ok: true,
      url: u.origin + (u.pathname || "/"),
      title: "Home · " + h,
      chars: text.length,
      preview: text,
      ms: 1840,
    };
  };
  // what a read found about its site's sign-in (browser.noteRead)
  const mockNoteRead = (url, r) => {
    let h;
    try {
      h = new URL(url).hostname;
    } catch {
      return;
    }
    const site = mockBrowser.domains
      .filter((d) => h === d || h.endsWith("." + d))
      .sort((a, b) => b.length - a.length)[0];
    if (!site) return;
    if (!r.ok && r.problem !== "signin" && r.problem !== "provider" && mockBrowser.checking !== site) return;
    const rec = { domain: site, at: new Date().toISOString(), ok: !!r.ok };
    if (!r.ok) Object.assign(rec, { problem: r.problem, error: r.error });
    mockBrowser.signIns = [...mockBrowser.signIns.filter((x) => x.domain !== site), rec].sort((a, b) =>
      a.domain.localeCompare(b.domain),
    );
  };
  const secrets = {};
  // environment variables the preview pretends are exported in ~/.zshrc
  const ENV = { SONAR_TOKEN: "sonar-preview-token", PGHOST: "localhost", PGUSER: "orders_ro" };
  const pendingAsks = new Map();
  const pendingPerms = new Map();
  // approvals (core/approvals.go): the project's rules, each conversation's
  // "allowed in this conversation" tools, which conversation a run is in,
  // and the live prompt run's policy
  // one rule that came with the project: listed, not used (core/approvals.go)
  const permRules = [
    { tool: "Bash", match: "npm test", kind: "prefix", added: "2026-12-01T09:00:00Z", off: true },
  ];
  // the record of approvals and admin actions (core/audit.go): newest last
  const auditLog = [
    {
      at: new Date(Date.now() - 86400000).toISOString(),
      workspace: "",
      actor: "you",
      action: "admin.lock",
      subject: "the admin key",
      decision: "locked",
    },
    {
      at: new Date(Date.now() - 7200000).toISOString(),
      workspace: "/demo",
      actor: "you",
      action: "tool.approved",
      subject: "corp-sonar-gate",
      decision: "approved",
      detail: "script tool, fingerprint 3f2a8c1e7b3d",
    },
    {
      at: new Date(Date.now() - 3600000).toISOString(),
      workspace: "/demo",
      actor: "you",
      action: "permission.answered",
      subject: "WebFetch",
      decision: "allowed once",
      detail: "https://example.com/api",
      run: "20261110-142233-3f2a8c1e",
    },
  ];
  const auditAdd = (action, subject, decision = "", detail = "", run = "") =>
    auditLog.push({
      at: new Date().toISOString(),
      workspace: "/demo",
      actor: "you",
      action,
      subject,
      decision,
      detail,
      run,
    });
  const auditPick = (q = {}) => {
    const since = q.since ? new Date(q.since + "T00:00") : null,
      text = (q.text || "").toLowerCase().trim();
    return auditLog
      .filter(
        (e) =>
          (!since || new Date(e.at) >= since) &&
          (!q.kind || e.action === q.kind || e.action.startsWith(q.kind + ".")) &&
          (!text ||
            [e.actor, e.action, e.subject, e.decision, e.detail, e.run]
              .join(" ")
              .toLowerCase()
              .includes(text)),
      )
      .slice()
      .reverse();
  };
  const convAllowed = {};
  const runConv = {};
  let curPolicy = null;
  const hostOf = (u) => {
    try {
      return new URL(u).hostname;
    } catch {
      return "";
    }
  };
  const ruleAllows = (tool, target) =>
    permRules.some(
      (r) =>
        r.tool === tool &&
        (!r.match ||
          (r.kind === "host"
            ? hostOf(target) === r.match || hostOf(target).endsWith("." + r.match)
            : target.startsWith(r.match))),
    );
  const cxProject = {}; // Copilot extensions loaded into the preview project
  const infoOf0 = (s) => {
    const src = s.source || "auto",
      env = s.env || s.name,
      envSet = env in ENV,
      inSession = s.name in secrets;
    const via =
      src === "env"
        ? envSet
          ? "env"
          : "missing"
        : src === "session"
          ? inSession
            ? "session"
            : "missing"
          : src === "ask"
            ? inSession
              ? "session"
              : "ask"
            : inSession
              ? "session"
              : envSet
                ? "env"
                : "ask";
    return { name: s.name, source: src, env, envSet, via };
  };
  // a project secret of the same name is used after this session's value (secrets.go)
  const infoOf = (s) => {
    const st = infoOf0(s);
    const src = s.source || "auto";
    if (!(s.name in secrets) && (db.projectSecrets || {})[s.name] && ["auto", "ask", "session"].includes(src))
      return { ...st, via: "project" };
    return st;
  };
  // like Hub.ResolveSecrets: session → env → ask the user through the UI
  const resolveSecrets = async (tool, list) => {
    const vals = {},
      ask = [];
    for (const s of list || []) {
      const st = infoOf(s);
      if (st.via === "session") vals[s.name] = secrets[s.name];
      else if (st.via === "project") vals[s.name] = db.projectSecrets[s.name].value;
      else if (st.via === "env") vals[s.name] = ENV[st.env];
      else if (st.via === "ask") ask.push(s);
      else
        throw new Error(
          st.source === "env"
            ? `environment variable ${st.env} is not set (needed for ${s.name})`
            : `${s.name} has no value for this session`,
        );
    }
    if (ask.length) {
      const id = Math.random().toString(16).slice(2);
      const answer = await new Promise((res) => {
        pendingAsks.set(id, res);
        emit({
          type: "secret.request",
          id,
          tool: tool.name,
          secrets: ask,
          reason: tool.desc,
          summary: `${tool.name} needs ${ask.map((x) => x.name).join(", ")}`,
        });
      });
      pendingAsks.delete(id);
      emit({ type: "secret.resolved", id, ok: !answer.cancel });
      if (answer.cancel) throw new Error("you declined to provide " + ask.map((x) => x.name).join(", "));
      if (answer.remember) Object.assign(secrets, answer.values);
      Object.assign(vals, answer.values);
    }
    return vals;
  };
  let agent = "claude",
    live = null;
  const emit = (e) => {
    e.ts ||= now();
    listeners.forEach((f) => f(e));
  };

  const libraries = () => {
    const out = [];
    for (const p of Object.keys(db.files)) {
      let m;
      if ((m = p.match(/^\.codegen\/skills\/(global|project)\/([^/]+)\/SKILL\.md$/))) {
        const dir = `.codegen/skills/${m[1]}/${m[2]}`;
        const files = Object.keys(db.files)
          .filter(
            (f) =>
              f.startsWith(dir + "/") &&
              f !== p &&
              !f
                .slice(dir.length + 1)
                .split("/")
                .some((x) => x.startsWith(".")),
          )
          .map((f) => f.slice(dir.length + 1))
          .sort();
        out.push({
          id: `${m[1]}:skill:${m[2]}`,
          name: m[2],
          kind: "skill",
          scope: m[1],
          path: p,
          dir,
          files,
          note:
            (db.files[p].match(/description: (.*)/) || [])[1] ||
            (db.files[p].split("\n").find((x) => x.trim() && x.trim() !== "---") || "").replace(/^#+\s*/, ""),
        });
      } else if ((m = p.match(/^\.codegen\/skills\/(global|project)\/([^/]+)\.md$/)))
        out.push({
          id: `${m[1]}:skill:${m[2]}`,
          name: m[2],
          kind: "skill",
          scope: m[1],
          path: p,
          note: db.files[p].replace(/^#\s*/, "").split("\n")[0],
        });
      else if ((m = p.match(/^\.codegen\/scripts\/([^/]+)$/)))
        out.push({
          id: `project:script:${m[1]}`,
          name: m[1],
          kind: "script",
          scope: "project",
          path: p,
          note: (db.files[p].split("\n")[1] || "").replace(/^#\s*/, ""),
        });
    }
    // project skills: their saved versions, and the one the folder holds
    for (const l of out) {
      const m = l.kind === "skill" && l.scope === "project" && db.skillMeta?.[l.name];
      if (!m) continue;
      l.versions = [...m.versions].reverse().map((v) => v.version);
      l.version = m.current && m.hash === snapHash(skillSnap(l)) ? m.current : "";
    }
    return out;
  };
  // --- admin (browser preview: no real crypto; the desktop app signs with Ed25519) ---
  const AKEY = "codegen.mock.admin.v1";
  let adm;
  try {
    adm = JSON.parse(localStorage.getItem(AKEY) || "null");
  } catch {
    adm = null;
  }
  adm ||= {
    key: null,
    managed: [
      {
        name: "corp-sonar-gate",
        desc: "Run the corporate Sonar quality gate on this project.",
        kind: "script",
        lang: "Bash",
        params: [],
        secrets: [{ name: "SONAR_TOKEN", desc: "Sonar token", source: "" }],
        perms: ["read files", "network: sonar.acme.internal"],
        command: "bash .codegen/tools/corp-sonar-gate.sh",
        script:
          "#!/usr/bin/env bash\nset -euo pipefail\n./mvnw -q sonar:sonar -Dsonar.token=\"$SONAR_TOKEN\" -Dsonar.qualitygate.wait=true && echo 'Quality gate: PASSED'\n",
        sampleTest: "Does this pass the quality gate?",
        call: {},
        sampleOutput: "Quality gate: PASSED (0 blocking issues)",
        managed: {
          version: 3,
          signedBy: "sw1-4f2a9c1e7b3d5a60",
          signer: "Platform team",
          signedAt: "2026-11-02T09:00:00Z",
          status: "verified",
        },
      },
    ],
  };
  let unlocked = false;
  adm.libs ||= [];
  // corporate libraries: copy the catalog into the project, drop retired ones
  const syncLibs = () => {
    db.mlibs ||= [];
    const clear = (n) => {
      for (const f of Object.keys(db.files))
        if (f.startsWith(`.codegen/skills/global/${n}/`)) delete db.files[f];
    };
    for (const l of adm.libs) {
      if (db.mlibs.includes(l.name)) clear(l.name);
      db.files[`.codegen/skills/global/${l.name}/SKILL.md`] = l.content;
      for (const [f, c] of Object.entries(l.files || {}))
        db.files[`.codegen/skills/global/${l.name}/${f}`] = c;
    }
    for (const n of db.mlibs) if (!adm.libs.some((l) => l.name === n)) clear(n);
    db.mlibs = adm.libs.map((l) => l.name);
    persist();
  };
  const annotated = () => {
    syncLibs();
    return libraries().map((l) => {
      const m = l.scope === "global" && adm.libs.find((x) => x.name === l.name);
      return m
        ? {
            ...l,
            note: m.desc || l.note,
            managed: {
              version: m.version,
              signer: m.signer,
              signedAt: m.signedAt,
              status: "verified",
              source: "app",
            },
          }
        : l;
    });
  };
  // versions of project skills (core/skillversions.go): copies of the
  // skill's files under .codegen/skill-versions/<name>/<version>/
  const vmeta = (n) => ((db.skillMeta ||= {})[n] ||= { current: "", hash: "", versions: [] });
  const projSkill = (n) => {
    const l = libraries().find((x) => x.kind === "skill" && x.scope === "project" && x.name === n);
    if (!l) throw new Error(`no project skill called "${n}"`);
    return l;
  };
  function skillSnap(l) {
    const s = { "SKILL.md": db.files[l.path] };
    for (const f of l.files || []) s[f] = db.files[l.dir + "/" + f];
    return s;
  }
  // a function declaration: libraries() above uses it
  function snapHash(s) {
    return JSON.stringify(Object.entries(s).sort());
  }
  const vList = (l) => {
    const m = vmeta(l.name),
      hash = snapHash(skillSnap(l)),
      current = m.current && m.hash === hash ? m.current : "";
    return {
      name: l.name,
      current,
      changed: !m.versions.some((v) => v.hash === hash),
      versions: [...m.versions].reverse().map((v) => {
        const dir = `.codegen/skill-versions/${l.name}/${v.version}`;
        return { ...v, dir, path: dir + "/SKILL.md", current: v.version === current };
      }),
    };
  };
  const saveVer = (l, version, source, note, auto) => {
    if (version && !/^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$/.test(version))
      throw new Error("a version name uses letters, digits, '.', '-' and '_', e.g. 1.2.0 or v3 (up to 40)");
    const m = vmeta(l.name),
      snap = skillSnap(l),
      hash = snapHash(snap);
    const same = m.versions.find((v) => v.hash === hash);
    if (same) {
      if (!auto) throw new Error(`this content is already saved as version ${same.version}`);
      Object.assign(m, { current: same.version, hash });
      return;
    }
    const taken = (v) => m.versions.some((x) => x.version.toLowerCase() === v.toLowerCase());
    if (!version) for (let n = m.versions.length + 1; taken((version = "v" + n)); n++);
    else if (taken(version)) {
      if (!auto) throw new Error(`${l.name} already has a version ${version}`);
      const base = version;
      for (let n = 2; taken(version); n++) version = `${base}-${n}`;
    }
    for (const [f, c] of Object.entries(snap))
      db.files[`.codegen/skill-versions/${l.name}/${version}/${f}`] = c;
    m.versions.push({ version, saved: new Date().toISOString(), source, note, hash });
    Object.assign(m, { current: version, hash });
  };
  const recordVer = (n, version, source) => {
    try {
      saveVer(projSkill(n), version, source, "", true);
    } catch {
      /* the skill itself is saved */
    }
  };
  const savAdm = () => {
    try {
      localStorage.setItem(AKEY, JSON.stringify(adm));
    } catch {
      /* ignore */
    }
  };
  const managedView = () =>
    adm.managed.map((t) => ({ ...clone(t), scope: "managed", status: "managed", approved: true }));
  const isManaged = (n) => adm.managed.some((t) => t.name === n);
  const refuse = (n) => {
    throw new Error(`${n} is a managed tool published by an admin; it cannot be changed here`);
  };
  const status = () => ({
    hasKey: !!adm.key,
    keyId: adm.key?.id,
    name: adm.key?.name,
    publicKey: adm.key?.pub,
    unlocked,
    keyTrusted: !!adm.key,
    trusted: [
      { id: "sw1-4f2a9c1e7b3d5a60", name: "Platform team", source: "policy", publicKey: "" },
      ...(adm.key ? [{ id: adm.key.id, name: adm.key.name, source: "local", publicKey: adm.key.pub }] : []),
    ],
    policyPath: "/Library/Application Support/SpecWright/policy.json",
    policyFound: true,
    allowLocal: true,
    managedFile: "~/Library/Application Support/codegen/managed-tools.json",
    machineCatalog: "/Library/Application Support/SpecWright/managed-tools.json",
  });
  const hash = (x) => [...x].reduce((a, c) => (a * 31 + c.charCodeAt(0)) >>> 0, 7).toString(16);

  const flowSkillsOf = (id) => {
    const name = "flow-" + id;
    return {
      name,
      paths: db.flowSkills?.[id]
        ? [".claude/skills/" + name + "/SKILL.md", ".github/skills/" + name + "/SKILL.md"]
        : [],
    };
  };
  const extensions = () => {
    const list = clone(db.exts);
    const pkg = (() => {
      try {
        return JSON.parse(db.files["package.json"] || "{}");
      } catch {
        return {};
      }
    })();
    for (const [k, v] of Object.entries(pkg.scripts || {})) {
      if (!k.startsWith("ext:")) continue;
      const name = k.slice(4),
        saved = list.find((e) => e.name === name);
      if (saved) {
        if (saved.script !== v) {
          saved.status = "needs approval";
          saved.approved = false;
        }
        continue;
      }
      list.push({
        name,
        desc: `npm script ${k}: ${v}`,
        kind: "npm",
        scope: "project",
        status: "needs approval",
        lang: "Node.js",
        command: "npm run --silent " + k,
        script: v,
        params: [],
        secrets: [],
        perms: ["runs Node.js"],
        revision: 1,
        approved: false,
      });
    }
    for (const n of Object.keys(cxProject)) {
      if (n !== "html-formatter" || list.some((e) => e.name === "format_html")) continue;
      list.push({
        name: "format_html",
        desc: "Format an existing HTML file in the current workspace with Prettier. Modifies the file in place; accepts a workspace-relative or absolute path.",
        kind: "copilot",
        scope: "project",
        status: "untested",
        lang: "Node.js",
        command: "copilot-extension .github/extensions/html-formatter/extension.mjs format_html",
        tool: "format_html",
        entry: "extension.mjs",
        dir: ".github/extensions/html-formatter",
        deps: ["prettier@3.6.2"],
        params: [
          {
            name: "path",
            type: "string",
            required: true,
            desc: "Path to an existing .html or .htm file inside the current workspace.",
          },
        ],
        secrets: [],
        perms: ["runs Node.js", "Copilot extension html-formatter"],
        revision: 1,
        approved: true,
        call: { path: "docs/report.html" },
        sampleOutput: "Formatted: docs/report.html",
        sampleTest: "Format docs/report.html",
      });
    }
    return [...managedView(), ...list.filter((e) => !isManaged(e.name))];
  };
  const wsState = () => ({
    root: db.root,
    name: db.root.split("/").pop(),
    profile: db.profile,
    libraries: annotated(),
    workflow: clone(db.wf),
    extensions: extensions(),
    fileCount: Object.keys(db.files).length,
    specKit: !!skInfo().initialized,
    speckit: skInfo(),
    projects: mockProjects(),
    storage: "local", // always on this computer (internal/storage, DataOutOfProjects)
    dataDir: "~/.flowwright/projects/" + db.root.split("/").pop() + "-3f9a1c0b2e",
  });
  // several Spec Kit projects per workspace, each with its own workflow (mirrors core/projects.go)
  const wfKey = (p) => (p ? "speckit@" + p : "speckit");
  function mockProjects() {
    const cur = db.profile.specProject || "",
      names = new Set();
    for (const f of Object.keys(db.files)) {
      const m = f.match(/^(?:([A-Za-z0-9][A-Za-z0-9._-]*)\/)?\.specify\//);
      if (m) names.add(m[1] || "");
    }
    if (cur) names.add(cur);
    return [...names]
      .sort((a, b) => ((a === "") !== (b === "") ? (a === "" ? -1 : 1) : a.localeCompare(b)))
      .map((n) => {
        const w = n === cur ? db.wf : (db.wfs || {})[wfKey(n)],
          done = w ? w.steps.filter((x) => x.status === "done").length : 0;
        return {
          name: n,
          label: n || db.root.split("/").pop() + " (top folder)",
          current: n === cur,
          done,
          steps: w ? w.steps.length : 0,
          next: w ? w.steps.find((x) => x.status !== "done")?.title || "" : "",
        };
      });
  }
  function selectProject(name) {
    if (live) throw new Error("finish or cancel the running step before switching project");
    const cur = db.profile.specProject || "";
    if (cur === name && db.wf.id === wfKey(name)) return;
    db.wfs ||= {};
    db.wfs[wfKey(cur)] = db.wf;
    let w = db.wfs[wfKey(name)];
    if (!w) {
      // a new project: the same choices, every step pending
      w = specKit();
      w.id = wfKey(name);
      w.model = db.wf.model;
      w.budget = clone(db.wf.budget);
      w.context = clone(db.wf.context || {});
      for (const st of w.steps) {
        const o = db.wf.steps.find((x) => x.id === st.id);
        if (o) Object.assign(st, { options: clone(o.options), gate: o.gate, retries: o.retries });
      }
    }
    db.wf = w;
    db.profile.specProject = name;
    persist();
  }
  const skDir = (i) => (i === "copilot" ? ".github/skills" : ".claude/skills");
  const pd = () => (db.profile.specProject ? db.profile.specProject + "/" : ""); // the Spec Kit project folder
  const up = (p) => (pd() && p && !p.startsWith(pd()) ? "../" + p : p && pd() ? p.slice(pd().length) : p);
  // the Spec Kit download (the app fetches it through the proxy; the preview pretends)
  const skDl = { running: false, progress: "", error: "" };
  const skDownload = () => {
    if (skDl.running) return skDl.promise;
    Object.assign(skDl, { running: true, error: "", progress: "Looking up the latest Spec Kit release…" });
    skDl.promise = (async () => {
      for (const l of [
        "Downloading Spec Kit 1.4.0 with uv from https://github.com/github/spec-kit/archive/refs/tags/v1.4.0.zip…",
        "Running specify init for claude…",
        "Running specify init for copilot…",
      ]) {
        skDl.progress = l;
        await wait(900);
      }
      db.speckitAvailable = "1.4.0";
      persist();
      Object.assign(skDl, { running: false, progress: "" });
    })();
    return skDl.promise;
  };
  const dlInfo = () => ({
    available: db.speckitAvailable || "",
    downloading: skDl.running,
    progress: skDl.progress,
    error: skDl.error,
  });
  function skInfo() {
    return { ...skInfoProject(), ...dlInfo() };
  }
  function skInfoProject() {
    const ij = db.files[pd() + ".specify/integration.json"],
      project = db.profile.specProject || "";
    if (!ij && !Object.keys(db.files).some((f) => f.startsWith(pd() + ".specify/")))
      return { initialized: false, project };
    const j = ij
      ? JSON.parse(ij)
      : { installed_integrations: ["claude"], integration: "claude", version: "0.x" };
    const c = db.files[pd() + ".specify/memory/constitution.md"] || "";
    return {
      project,
      initialized: true,
      version: j.version,
      integration: j.integration,
      integrations: j.installed_integrations,
      constitution: !!c && !c.includes("[PROJECT_NAME]"),
    };
  }
  const CTX_BEGIN =
      "<!-- SPECWRIGHT:BEGIN — managed by Flow Studio (Choose input); edits inside this block are replaced -->",
    CTX_END = "<!-- SPECWRIGHT:END -->";
  function writeAgentContext() {
    const info = skInfo();
    if (!info.initialized) return [];
    const p = db.profile,
      c = db.wf.context || {},
      has = (l, v) => !l || l.includes(v),
      libs = libraries();
    const lines = [
      "## Project context (from Flow Studio)",
      "",
      "This project follows spec-driven development with GitHub Spec Kit (`.specify/`). Run one `speckit-*` step at a time and keep to its scope; the constitution is `.specify/memory/constitution.md` and feature specs live in `specs/`.",
      "",
      `Language: ${p.lang} · build: ${p.build}`,
    ];
    const rules = p.rules.filter((r) => has(c.rules, r.id));
    if (rules.length) lines.push("", "### Rules", ...rules.map((r) => `- ${r.id}: ${r.text}`));
    const g = libs.filter((l) => p.global.includes(l.id)),
      pr = libs.filter((l) => p.project.includes(l.id));
    if (g.length)
      lines.push(
        "",
        "### Corporate skills (read before you start)",
        ...g.map((l) => `- ${l.name} (${l.kind}): \`${up(l.path)}\``),
      );
    if (pr.length)
      lines.push(
        "",
        "### Project skills and scripts",
        ...pr.map((l) => `- ${l.name} (${l.kind}): \`${up(l.path)}\``),
      );
    const ts = db.exts.filter((t) => t.approved && has(c.tools, t.name));
    if (ts.length) lines.push("", "### Project tools", ...ts.map((t) => `- ${t.name}: ${t.desc}`));
    const bs = c.tools ? flowBuiltins().filter((t) => c.tools.includes(t.name)) : [];
    if (bs.length) lines.push("", "### Built-in tools to use", ...bs.map((t) => `- ${t.name.slice(8)}`));
    if (pd())
      lines.push(
        "",
        `Flow Studio's skills, rules and inputs live in the workspace one level up (\`../.codegen/\`); this project folder is \`${pd()}\`.`,
      );
    const block = CTX_BEGIN + "\n" + lines.join("\n") + "\n" + CTX_END + "\n",
      out = [];
    for (const i of info.integrations || [info.integration]) {
      const f = pd() + (i === "copilot" ? ".github/copilot-instructions.md" : "CLAUDE.md"),
        cur = db.files[f] || "";
      const a = cur.indexOf(CTX_BEGIN),
        b = cur.indexOf(CTX_END);
      const next =
        a >= 0 && b > a
          ? cur.slice(0, a) + block + cur.slice(b + CTX_END.length).replace(/^\n/, "")
          : (cur ? cur.replace(/\n*$/, "\n\n") : "") + block;
      if (next !== cur) {
        db.files[f] = next;
        out.push(f);
      }
    }
    return out;
  }

  function writeFile(path, content, run) {
    const old = db.files[path];
    db.files[path] = content;
    const n = content.split("\n").length,
      o = old ? old.split("\n") : [];
    const added = old ? content.split("\n").filter((l) => !o.includes(l)).length : n;
    const removed = old ? o.filter((l) => !content.split("\n").includes(l)).length : 0;
    run.pub(old == null ? "fs.write" : "fs.edit", `${old == null ? "Created" : "Modified"} ${path}`, {
      path,
      added,
      removed,
      op: old == null ? "created" : "modified",
    });
    emit({
      type: "workspace.files",
      summary: "1 file(s) changed",
      changes: [{ path, op: old == null ? "created" : "modified" }],
    });
  }

  function setStatus(st, status, runId) {
    st.status = status;
    st.lastRun = runId;
    persist();
    const r = db.runs.find((x) => x.id === runId);
    if (r) r.state = status;
    emit({ type: "workflow.changed", run_id: runId, step: st.id, summary: status });
  }

  async function execute(run, st, prompt) {
    const R = (
      (s) => () =>
        (s = (s * 9301 + 49297) % 233280) / 233280
    )(prompt.length + st.id.length);
    const model = agent === "copilot" ? "copilot/default" : "claude-sonnet-5-5";
    let ctx = 2400 + Math.round(prompt.length / 3.6);
    run.pub("prompt.compose", `Prompt composed (${prompt.length} chars)`, { prompt });
    // spec steps run in the Spec Kit project folder: their files go there
    const inProj = !st.script && pd() && (st.cmd || "").startsWith("/speckit");
    const steps = (st.script || SCRIPT[st.id] || [["say", "Done."]]).map(([k, a]) => [
      k,
      inProj &&
      ["Read", "Write", "Edit"].includes(k) &&
      !a.startsWith(".codegen/") &&
      !a.startsWith("inputs/")
        ? pd() + a
        : a,
    ]);
    for (const [kind, arg] of steps) {
      await wait(280 + R() * 420);
      if (run.cancelled) return "cancelled";
      run.pub("model.request", "Request → " + model, {
        input_tokens: ctx,
        cached_tokens: Math.round(ctx * 0.8),
        model,
      });
      await wait(300 + R() * 500);
      if (run.cancelled) return "cancelled";
      if (kind === "say") {
        const out = 120 + Math.round(R() * 260);
        ctx += out;
        run.pub("model.response", "Response · end_turn", { output_tokens: out, stop_reason: "end_turn" });
        run.pub("model.text", arg, { text: arg });
        continue;
      }
      const out = 80 + Math.round(R() * (kind === "Write" ? 900 : 120));
      run.pub("model.response", "Response · tool_use", { output_tokens: out, stop_reason: "tool_use" });
      const id = "t" + run.seq;
      if (kind === "WebFetch") {
        // a tool with no standing permission: ask, as Claude does through agentbridge
        const pid = "p" + Math.random().toString(16).slice(2, 10);
        run.pub("tool.call", "WebFetch " + arg, { tool: "WebFetch", args: { url: arg }, id });
        // the conversation's mode, Web access and earlier answers, the
        // project's rules: settled without asking (core/approvals.go)
        const pol = curPolicy;
        let d = null;
        if (pol && !pol.web) d = { decision: "deny", note: "", web: true };
        else if (pol && (pol.mode !== "ask" || convAllowed[pol.conv]?.WebFetch)) d = { decision: "auto" };
        else if (ruleAllows("WebFetch", arg)) d = { decision: "auto" };
        if (!d) {
          d = await new Promise((res) => {
            pendingPerms.set(pid, res);
            run.pub("permission.request", "Allow WebFetch? " + arg, {
              id: pid,
              tool: "WebFetch",
              input: { url: arg, prompt: "Read the install instructions" },
              target: arg,
              conversation: !!pol,
              scope: { match: hostOf(arg), kind: "host", label: "only " + hostOf(arg) },
            });
          });
          pendingPerms.delete(pid);
          run.pub("permission.resolved", "WebFetch: " + d.decision, {
            id: pid,
            tool: "WebFetch",
            decision: d.decision,
          });
          if (d.decision === "conversation" && pol) (convAllowed[pol.conv] ||= {}).WebFetch = true;
          if (d.decision === "project" || d.decision === "project-scope")
            permRules.push({
              tool: "WebFetch",
              ...(d.decision === "project-scope" ? { match: hostOf(arg), kind: "host" } : {}),
              added: new Date().toISOString(),
            });
        }
        const ok = d.decision !== "deny";
        run.pub("tool.result", `WebFetch ${ok ? "ok" : "denied"} · 420ms`, {
          tool: "WebFetch",
          id,
          ok,
          duration_ms: 420,
          output: ok
            ? "Install with: npm i -g example-cli"
            : d.web
              ? "Web access is off for this conversation: WebFetch was not run."
              : "The user denied permission to use WebFetch." + (d.note ? " They said: " + d.note : ""),
        });
        continue;
      }
      if (kind === "chart") {
        // the chart tool (builtin/chart.go): a drawn SVG, saved in the project
        const [slug, title, labels, values] = arg;
        const path = `out/charts/${slug}.svg`;
        const max = Math.max(...values),
          w = 520,
          h = 260,
          bw = 400 / values.length;
        const bars = values
          .map((v, i) => {
            const bh = Math.round((v / max) * 170);
            const x = 70 + i * bw + 8;
            return `<rect x="${x}" y="${210 - bh}" width="${bw - 16}" height="${bh}" fill="${["#6366f1", "#22d3ee", "#a78bfa", "#f472b6"][i % 4]}"/><text x="${x + (bw - 16) / 2}" y="228" font-size="12" text-anchor="middle" fill="#555">${labels[i]}</text><text x="${x + (bw - 16) / 2}" y="${204 - bh}" font-size="11" text-anchor="middle" fill="#333">${v}</text>`;
          })
          .join("");
        const svg = `<svg xmlns="http://www.w3.org/2000/svg" data-specwright-chart="1" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" font-family="-apple-system, Helvetica, Arial, sans-serif"><title>${title}</title><desc>Saved as ${path}</desc><rect width="${w}" height="${h}" fill="#fff"/><text x="20" y="28" font-size="15" font-weight="600" fill="#222">${title}</text><line x1="70" y1="210" x2="480" y2="210" stroke="#ccc"/>${bars}</svg>`;
        run.pub("tool.call", "chart " + title, {
          tool: "mcp__agentbridge__chart",
          args: { title, type: "bar" },
          id,
        });
        await wait(300);
        db.files[path] = svg;
        persist();
        run.pub("tool.result", "chart ok · 310ms", {
          tool: "mcp__agentbridge__chart",
          id,
          ok: true,
          duration_ms: 310,
          output: svg,
        });
        continue;
      }
      if (kind === "ext") {
        const e = db.exts.find((x) => x.name === arg);
        run.pub("tool.call", "extension_managed " + arg, {
          tool: "mcp__agentbridge__extension_managed",
          args: { name: arg, arguments: e?.call || {} },
          id,
        });
        await wait(500);
        run.pub("ext.result", `${arg} → exit 0`, {
          name: arg,
          ok: true,
          exit_code: 0,
          duration_ms: 640,
          output: e?.sampleOutput || "ok",
        });
        run.pub("tool.result", "extension_managed ok · 640ms", {
          tool: "mcp__agentbridge__extension_managed",
          id,
          ok: true,
          duration_ms: 640,
        });
      } else {
        run.pub("tool.call", `${kind} ${arg}`, { tool: kind, args: { file_path: arg }, id });
        await wait(200 + R() * 300);
        if (kind === "Write") writeFile(arg, (WRITES[arg] || (() => "// generated\n"))(st.input.trim()), run);
        if (kind === "Edit")
          writeFile(
            arg,
            (db.files[arg] || "") +
              `\n\n## Clarifications\n- ${st.input.trim() || "Partial shipments are allowed; currency is always EUR."}`,
            run,
          );
        const d = 40 + Math.round(R() * 400);
        run.pub("tool.result", `${kind} ok · ${d}ms`, {
          tool: kind,
          id,
          ok: true,
          duration_ms: d,
          bytes: 300 + Math.round(R() * 4200),
        });
      }
      ctx += 400 + out;
    }
    const u = run.usage();
    const cost = agent === "copilot" ? 0 : ((u.in - u.cached) * 3 + u.cached * 0.3 + u.out * 15) / 1e6;
    run.pub(
      "model.usage",
      agent === "copilot" ? "Copilot: 1 premium request(s)" : `Claude: $${cost.toFixed(4)}`,
      agent === "copilot" ? { premium_requests: 1 } : { cost_usd: cost },
    );
    return "ok";
  }

  // --- run ids, results folders and conversation context (like core/results.go) ---
  const pad2 = (n) => String(n).padStart(2, "0");
  const newRunId = () => {
    const d = new Date();
    return (
      `${d.getFullYear()}${pad2(d.getMonth() + 1)}${pad2(d.getDate())}-${pad2(d.getHours())}${pad2(d.getMinutes())}${pad2(d.getSeconds())}-` +
      (crypto.randomUUID
        ? crypto.randomUUID()
        : "00000000-0000-4000-8000-" + Math.random().toString(16).slice(2, 14).padEnd(12, "0"))
    );
  };
  const resultsDir = (id) => `.codegen/runs/${id.slice(0, 4)}-${id.slice(4, 6)}-${id.slice(6, 8)}/${id}`;
  const kindOf = (r) =>
    r.kind || (r.step === "flow" ? "flow" : r.workflow === "playground" ? "playground" : "workflow");
  const digest = (id) => {
    const r = db.runs.find((x) => x.id === id);
    if (!r) return null;
    const evs = db.events[id] || [],
      kind = kindOf(r);
    const st = [...evs].reverse().find((e) => e.type === "flow.state")?.state;
    const answer =
      kind === "flow" && st?.outputs?.length
        ? st.outputs.map((o) => `### ${o.title} (${o.format})\n${o.content}`).join("\n\n")
        : evs
            .filter((e) => e.type === "model.text")
            .map((e) => e.text)
            .join("\n\n");
    const files = [...new Set(evs.filter((e) => e.type.startsWith("fs.")).map((e) => e.path))];
    return {
      id,
      kind,
      title: r.title || (r.ask || r.step).split("\n")[0].slice(0, 100),
      ask: r.ask || "",
      answer,
      state: r.state,
      started: r.started,
      ended: r.ended,
      agent: r.agent,
      model: r.model,
      usage: r.usage || {},
      parents: r.parents || [],
      results: r.results || "",
      files,
      outputs: st?.outputs || [],
      workflow: r.workflow,
    };
  };
  const thread = (id, seen = new Set(), out = []) => {
    if (seen.has(id) || out.length >= 12) return out;
    seen.add(id);
    const d = digest(id);
    if (!d) return out;
    for (const p of d.parents) thread(p, seen, out);
    out.push(d);
    return out;
  };
  const contextFor = (parents) => {
    for (const p of parents)
      if (!db.runs.some((x) => x.id === p)) throw new Error(`the earlier run ${p} is no longer recorded`);
    const all = [...new Map(parents.flatMap((p) => thread(p)).map((d) => [d.id, d])).values()];
    return (
      "This continues earlier work in this project. The earlier runs, oldest first:\n" +
      all.map((d) => `- ${d.title} (${d.state})${d.results ? ": " + d.results + "/" : ""}`).join("\n") +
      "\n\n---\n\nNow, continuing from the above:\n"
    );
  };
  // a run's results folder: its prompt, answer, events and a summary (the Go
  // backend also keeps each tool call's input and output, and a flow's steps)
  const writeResults = (id) => {
    const r = db.runs.find((x) => x.id === id),
      d = digest(id);
    if (!r || !d) return;
    const dir = resultsDir(id),
      evs = db.events[id] || [],
      put = (n, c) => (db.files[`${dir}/${n}`] = c);
    put("prompt.md", ([...evs].reverse().find((e) => e.type === "prompt.compose")?.prompt || d.ask) + "\n");
    if (d.answer) put("answer.md", d.answer + "\n");
    put("events.jsonl", evs.map((e) => JSON.stringify(e)).join("\n") + "\n");
    r.results = dir;
    put("run.json", JSON.stringify(r, null, 2));
    put(
      "summary.md",
      `# ${d.title}\n\n- **Run id:** \`${id}\`\n- **Started:** ${d.started}\n- **State:** ${r.state}\n` +
        (d.answer ? "\n## Answer\n\n" + d.answer.slice(0, 1500) + "\n" : ""),
    );
    persist();
    emit({ type: "results.saved", run_id: id, dir, summary: dir });
  };

  function makeRun(st) {
    const id = newRunId();
    const t0 = Date.now();
    const evs = (db.events[id] = []);
    const run = {
      id,
      seq: 0,
      cancelled: false,
      decision: null,
      waiter: null,
      pub(type, summary, data = {}) {
        const e = {
          seq: ++run.seq,
          ts: now(),
          run_id: id,
          step: st.id,
          type,
          summary,
          dt: Date.now() - t0,
          ...data,
        };
        evs.push(e);
        emit(e);
        return e;
      },
      usage() {
        const u = { in: 0, out: 0, cached: 0, tools: 0, files: new Set() };
        for (const e of evs) {
          if (e.type === "model.request") {
            u.in += e.input_tokens;
            u.cached += e.cached_tokens;
          }
          if (e.type === "model.response") u.out += e.output_tokens;
          if (e.type === "tool.call") u.tools++;
          if (e.type.startsWith("fs.")) u.files.add(e.path);
        }
        return u;
      },
      decide() {
        return new Promise((r) => {
          run.waiter = r;
        });
      },
    };
    db.runs.unshift({
      id,
      workspace: db.root,
      workflow: st.id === "playground" ? "playground" : "speckit",
      step: st.id,
      agent,
      model: agent === "copilot" ? "copilot/default" : "claude-sonnet-5-5",
      state: "running",
      started: now(),
      usage: {},
      kind: st.id === "playground" ? "playground" : "workflow",
      title:
        st.runTitle ||
        (st.id === "playground" ? (st.ask || st.input || "").split("\n")[0].slice(0, 100) : st.title),
      ask: st.ask || st.input || "",
      parents: st.parents || [],
      ...(st.job ? { job: st.job } : {}),
    });
    return run;
  }

  function hn() {
    if (db.hn?.v !== 2) {
      const at = (h) => new Date(Date.now() - h * 3600e3).toISOString();
      db.hn = {
        v: 2,
        me: "Jordan Lee",
        people: [
          { name: "Jordan Lee", roles: ["product-owner"] },
          { name: "Priya Shah", roles: ["architect"] },
          { name: "Sam Ortiz", roles: ["developer"] },
        ],
        assign: {},
        docs: {},
        compliance: [
          {
            standard: "EA-API-01 REST APIs are versioned",
            status: "complies",
            reason: "/v1 in every path",
            design: "DES-002",
            hash: "a",
          },
          {
            standard: "EA-OBS-02 Structured logs and traces",
            status: "complies",
            reason: "OpenTelemetry on every service",
            design: "DES-003",
            hash: "b",
          },
          {
            standard: "EA-DB-03 Approved databases",
            status: "departs",
            reason: "Price history needs a time-series store (TimescaleDB on PostgreSQL)",
            design: "DES-004",
            hash: "c",
          },
        ],
        status: {},
        record: [],
        proposals: [
          {
            id: "P-1",
            item: "FR-005",
            supersededBy: "FR-004",
            reason: "CLR-002: 500 ms at the 95th percentile replaces “respond fast”",
            source: "clarify",
            by: "AI (Clarify)",
            at: at(2),
            state: "open",
          },
        ],
      };
      db.hn.record.push({
        at: at(2),
        step: "clarify",
        persona: "product-owner",
        person: "AI (Clarify)",
        item: "FR-005",
        action: "proposed",
        description:
          "Proposed superseded by FR-004: CLR-002: 500 ms at the 95th percentile replaces “respond fast” (P-1)",
      });
    }
    hnRenamed(db.hn);
    return db.hn;
  }
  function hnRenamed(h) {
    if (h.renamedV === 1) return;
    h.renamedV = 1;
    for (const [o, n] of Object.entries(HN_RENAMED)) {
      if (h.personas?.[o] != null && h.personas[n] == null) h.personas[n] = h.personas[o];
      if (h.personas) delete h.personas[o];
      if (h.personaVersions?.[o]) {
        h.personaVersions[n] = [...(h.personaVersions[n] || []), ...h.personaVersions[o]];
        delete h.personaVersions[o];
      }
      for (const pp of h.people || []) pp.roles = (pp.roles || []).map((r) => (r === o ? n : r));
      for (const e of [...(h.record || []), ...(h.reviews || [])])
        if (e.persona === o) {
          e.persona = n;
          if (e.personaVersion) e.personaVersion = e.personaVersion.replace(o + "@", n + "@");
        }
    }
    persist();
  }
  const hnTitle = (step) => db.wf?.steps?.find((x) => x.id === step)?.title || step;
  function hnAddPerson(name, role) {
    const h = hn();
    let p = h.people.find((x) => x.name.toLowerCase() === name.toLowerCase());
    if (!p) h.people.push((p = { name, roles: [] }));
    if (role && !p.roles.includes(role)) p.roles.push(role);
    h.people.sort((a, b) => a.name.localeCompare(b.name));
  }
  function hnRecord(e) {
    hn().record.push({ at: new Date().toISOString(), ...e });
  }
  function hnStartReviews(step, run, again) {
    const h = hn();
    h.reviews ||= [];
    const rule = HN_RULES.find((r) => r.step === step);
    if (!rule?.support?.length) throw new Error("the step has no reviewers");
    if (!again && hnLatestReviews(step).some((r) => r.state === "running"))
      throw new Error(`a review of ${hnTitle(step)} is still running`);
    const at = new Date().toISOString();
    for (const id of rule.support) {
      const p = hnPersonas().find((x) => x.id === id);
      const r = {
        id: `${step}-${id}-${Date.now().toString(36)}`,
        step,
        persona: id,
        personaName: p?.name || id,
        personaVersion: `${id}@${p?.version || 1}`,
        run,
        at,
        state: "running",
        findings: [],
      };
      h.reviews.push(r);
      setTimeout(
        () => {
          const fs = (
            HN_FINDINGS[`${step}/${id}`] ?? [
              [
                "MEDIUM",
                "the step's document",
                "One acceptance criterion has no number to test against",
                "It cannot be verified",
                "Give the threshold",
                "Product Owner",
              ],
            ]
          )
            .map(([severity, where, finding, why, fix, owner]) => ({
              severity,
              where,
              finding,
              why,
              fix,
              owner,
            }))
            .sort((a, b) => HN_SEV.indexOf(a.severity) - HN_SEV.indexOf(b.severity))
            .map((f, i) => ({ ...f, id: `${HN_PREFIX[id] || "R"}-${String(i + 1).padStart(3, "0")}` }));
          Object.assign(r, {
            state: "done",
            ended: new Date().toISOString(),
            findings: fs,
            summary: fs.length
              ? `${fs.length} finding${fs.length === 1 ? "" : "s"} for the approver.`
              : "Nothing to fix.",
          });
          hnRecord({
            step,
            persona: id,
            personaVersion: r.personaVersion,
            person: "AI",
            run,
            item: r.id,
            action: "reviewed",
            description: `${hnTitle(step)} review by the ${r.personaName} persona, v${p?.version || 1} (${p?.source || "built-in"}): ${hnCountText(r)}`,
          });
          persist();
          emit({ type: "harness.changed", step });
        },
        1800 + 700 * rule.support.indexOf(id),
      );
    }
    persist();
    emit({ type: "harness.changed", step });
  }
  function hnCountText(r) {
    const n = {};
    for (const f of r.findings) if (!f.dismissed) n[f.severity] = (n[f.severity] || 0) + 1;
    const parts = HN_SEV.filter((x) => n[x]).map((x) => `${n[x]} ${x}`);
    return parts.length ? parts.join(", ") : "no open findings";
  }
  function hnLatestReviews(step) {
    const rs = (hn().reviews || []).filter((r) => r.step === step);
    return rs.filter((r) => rs.findLast((x) => x.persona === r.persona) === r);
  }
  function hnBlocking(latest) {
    const out = [];
    for (const r of latest) {
      if (r.state === "running") {
        out.push(`the ${r.personaName} review is still running`);
        continue;
      }
      for (const f of r.findings)
        if (f.severity === "CRITICAL" && !f.dismissed)
          out.push(`${f.id} (${r.personaName}) is CRITICAL: ask for changes, or dismiss it with a reason`);
    }
    return out;
  }
  function hnDecide(step, kind, comment, by, run) {
    const h = hn();
    by = (by || "").trim() || h.me;
    const a = h.assign[step];
    if (kind !== "changes" && a?.approver && a.approver.toLowerCase() !== by.toLowerCase())
      throw new Error(
        `${a.approver} approves ${hnTitle(step)} (named for this step): approve as ${a.approver}, or change the approver`,
      );
    if (a?.approver) by = a.approver;
    if (kind === "approve") {
      const bl = hnBlocking(hnLatestReviews(step));
      if (bl.length) throw new Error(`${hnTitle(step)} cannot be approved yet: ${bl.join("; ")}`);
    }
    const rule = HN_RULES.find((r) => r.step === step) || { step };
    const d = rule.doc ? (h.docs[rule.doc] ||= { doc: rule.doc, version: "", approvedVersion: "" }) : null;
    if (d && run && (!d.version || d.approvedVersion === d.version)) {
      // the run's draft
      const [M, m] = (d.version || "0.0").split(".").map(Number);
      d.version = `${M}.${m + 1}`;
      const lead = hnPersonas().find((x) => x.id === rule.lead);
      if (lead) {
        hnKeepPersona(lead);
        hnRecord({
          step,
          persona: lead.id,
          personaVersion: `${lead.id}@${lead.version}`,
          person: "AI",
          action: "consulted",
          run,
          description: `Ran as the ${lead.name} persona, v${lead.version} (${lead.source})`,
        });
      }
      hnRecord({
        step,
        persona: rule.lead,
        person: "AI",
        doc: rule.doc,
        action: d.version === "0.1" ? "created" : "changed",
        version: d.version,
        run,
        description: `${rule.doc} ${d.version === "0.1" ? "written" : "changed"}`,
      });
    }
    const action = kind === "approve" ? "approved" : kind === "reject" ? "rejected" : "changes-requested";
    let version = d?.version || "";
    if (d && kind === "approve") {
      version = d.approvedVersion ? d.version : "1.0";
      Object.assign(d, {
        version,
        approvedVersion: version,
        approvedBy: by,
        approvedAt: new Date().toISOString(),
        stale: false,
      });
    }
    hnRecord({
      step,
      persona: rule.lead,
      person: by,
      run,
      doc: rule.doc,
      version,
      action,
      responsible: a?.responsible,
      approver: a?.approver,
      description: (comment || "").trim() || (kind === "approve" ? hnTitle(step) + " approved" : ""),
    });
    persist();
  }
  function hnPersonas() {
    const own = hn().personas || {};
    return Object.keys({ ...HN_BUILTIN, ...own })
      .map((id) => {
        const text = own[id] ?? HN_BUILTIN[id];
        const fm = /^---\n([\s\S]*?)\n---/.exec(text)?.[1] || "";
        const get = (k) => (new RegExp("^" + k + ":\\s*([^#\\n]*)", "m").exec(fm)?.[1] || "").trim();
        const arr = (k) =>
          get(k)
            .replace(/^\[|\]$/g, "")
            .split(",")
            .map((x) => x.trim())
            .filter(Boolean);
        return {
          id,
          name: get("name"),
          version: Number(get("version")) || 1,
          knowledge: arr("knowledge"),
          standards: arr("standards"),
          text,
          body: text.replace(/^---[\s\S]*?\n---\n/, ""),
          source: own[id] != null ? "project" : "built-in",
          builtin: id in HN_BUILTIN,
          leads: HN_RULES.filter((r) => r.lead === id).map((r) => r.step),
          supports: HN_RULES.filter((r) => r.support?.includes(id)).map((r) => r.step),
          trackLeads: mockTrackLeads(id),
        };
      })
      .map((p) => ({ ...p, warnings: hnPersonaWarnings(p) }));
  }
  function hnPersonaWarnings(p) {
    const out = [];
    if (p.source === "project") {
      const lines = p.text.split("\n");
      let inNever = false;
      lines.forEach((ln, i) => {
        if (ln.startsWith("## ")) return void (inNever = /\b(never|avoid|do not|don't)\b/i.test(ln));
        if (inNever || /\b(never|do not|don't|must not|no one|nobody)\b/i.test(ln)) return;
        const c = HN_CONTRADICTIONS.find(([re]) => re.test(ln));
        if (c) {
          const t = ln.trim();
          out.push(
            `Line ${i + 1} ("${t.length > 70 ? t.slice(0, 70) + "…" : t}") may contradict the workflow: ${c[1]}. The workflow's rules win, so the line has no effect`,
          );
        }
      });
      const heads = (t) => [...t.matchAll(/^##\s+(.+?)\s*$/gm)].map((m) => m[1]);
      const has = new Set(heads(p.text).map((h) => h.toLowerCase()));
      const gone = new Set(); // reported as dropped: not reported again below
      if (HN_BUILTIN[p.id])
        for (const h of heads(HN_BUILTIN[p.id].replace(/^---[\s\S]*?\n---\n/, "")))
          if (/check|never/i.test(h) && !has.has(h.toLowerCase()) && gone.add(h.toLowerCase()))
            out.push(`The built-in's "${h}" section is gone: put it back, or the steps lose that check`);
      for (const step of p.supports)
        if (![...has, ...gone].some((h) => h.startsWith("when you review") && h.includes(step)))
          out.push(
            `It reviews ${hnTitle(step)} but has no "When you review ${hnTitle(step)}, check" section: its reviews of that step have no checklist`,
          );
      if (p.leads.length && !has.has("before you finish, check") && !gone.has("before you finish, check"))
        out.push(
          'It leads a step but has no "Before you finish, check" section: the step\'s work is not checked against a list',
        );
    }
    for (const key of ["knowledge", "standards"])
      for (const id of p[key]) {
        const kb = (db.kbs || []).find((k) => k.id === id);
        if (!kb)
          out.push(`Its ${key} list names "${id}", which is not a knowledge base: remove it or create it`);
        else if (!kb.indexed)
          out.push(
            `${kb.name} is not indexed yet: searching it finds nothing (index it in Library › Knowledge)`,
          );
      }
    return out;
  }
  // a persona's kept versions (harness.KeepVersion): {version, source, text}
  function hnKeepPersona(p) {
    const vs = ((hn().personaVersions ||= {})[p.id] ||= []);
    if (!vs.some((v) => v.text === p.text)) vs.push({ version: p.version, source: p.source, text: p.text });
  }
  // a line diff (harness.Diff)
  function hnDiff(a, b) {
    const x = a.split("\n"),
      y = b.split("\n");
    const L = Array.from({ length: x.length + 1 }, () => new Array(y.length + 1).fill(0));
    for (let i = x.length - 1; i >= 0; i--)
      for (let j = y.length - 1; j >= 0; j--)
        L[i][j] = x[i] === y[j] ? L[i + 1][j + 1] + 1 : Math.max(L[i + 1][j], L[i][j + 1]);
    const out = [];
    let i = 0,
      j = 0;
    while (i < x.length && j < y.length) {
      if (x[i] === y[j]) out.push({ op: " ", text: x[i++] }), j++;
      else if (L[i + 1][j] >= L[i][j + 1]) out.push({ op: "-", text: x[i++] });
      else out.push({ op: "+", text: y[j++] });
    }
    while (i < x.length) out.push({ op: "-", text: x[i++] });
    while (j < y.length) out.push({ op: "+", text: y[j++] });
    return out;
  }
  // a persona change in the record (core recordPersona)
  function hnPersonaChanged(old, id, what) {
    const now = hnPersonas().find((x) => x.id === id);
    const parts = what ? [what] : [];
    for (const k of ["standards", "knowledge"]) {
      const was = old?.[k] || [];
      const d = [
        ...now[k].filter((x) => !was.includes(x)).map((x) => "+" + x),
        ...was.filter((x) => !now[k].includes(x)).map((x) => "-" + x),
      ];
      if (d.length) parts.push(k + " " + d.join(" "));
    }
    if (old && old.body !== now.body) parts.push("instructions changed");
    const from = old ? `v${old.version} (${old.source})` : "new";
    hn().record.push({
      at: new Date().toISOString(),
      persona: id,
      personaVersion: `${id}@${now.version}`,
      person: hn().me,
      action: "persona-changed",
      description: `${now.name} ${from} → v${now.version} (${now.source}): ${parts.join("; ") || "settings changed"}`,
    });
  }
  // a persona's knowledge bases, as the step card shows them (core kbUses)
  function hnKBUses(p) {
    const out = [];
    for (const key of ["standards", "knowledge"])
      for (const id of p[key] || []) {
        const kb = (db.kbs || []).find((k) => k.id === id);
        out.push(
          kb
            ? { id, name: kb.name, key, documents: kb.stats?.documents || 0, indexed: !!kb.indexed }
            : { id, name: id, key, documents: 0, indexed: false, missing: true },
        );
      }
    return out;
  }
  function hnView() {
    const h = hn();
    const steps = (db.wf?.steps || []).map((s) => {
      const rule = HN_RULES.find((r) => r.step === s.id) || { step: s.id, responsible: [] };
      const d = rule.doc && h.docs[rule.doc]?.version ? h.docs[rule.doc] : null;
      const persona = hnPersonas().find((p) => p.id === rule.lead);
      const st = {
        rule,
        title: s.title,
        assignment: h.assign[s.id] || { step: s.id, responsible: [], approver: "" },
        doc: d && clone(d),
        persona,
        knowledge: persona ? hnKBUses(persona) : undefined,
        reviews: hnLatestReviews(s.id),
      };
      st.blocking = hnBlocking(st.reviews);
      if (s.id === "plan" && persona?.standards?.length)
        Object.assign(st, { enforced: true, complianceFound: true, compliance: clone(h.compliance) });
      return st;
    });
    const f = { name: "001-portfolio-valuation", dir: "specs/001-portfolio-valuation", current: true };
    return clone({
      feature: f,
      roles: HN_ROLES,
      people: h.people,
      steps,
      record: h.record,
      proposals: h.proposals,
      me: h.me,
    });
  }
  function hnApplyStatus(r) {
    const st = hn().status;
    for (const it of r.items) if (st[it.id]) Object.assign(it, st[it.id]);
    if (r.matrix?.rows)
      for (const row of r.matrix.rows)
        if (st[row.id])
          Object.assign(row, { status: st[row.id].status, supersededBy: st[row.id].supersededBy });
    return r;
  }

  async function startRun(st) {
    const run = makeRun(st);
    live = run;
    setStatus(st, "running", run.id);
    run.pub("run.start", `Started ${st.id} with ${agent}`, {
      agent,
      model: agent === "copilot" ? "copilot/default" : "claude-sonnet-5-5",
      cwd: db.root,
    });
    (async () => {
      let feedback = "",
        final = "done",
        reason = "approved";
      for (;;) {
        const res = await execute(run, st, st.rawPrompt ?? compose(st, feedback));
        if (res === "cancelled") {
          final = "cancelled";
          reason = "cancelled by you";
          break;
        }
        const u = run.usage();
        run.pub("run.usage", `Usage: ${u.in} in · ${u.out} out · ${u.tools} tools · ${u.files.size} files`, {
          input_tokens: u.in,
          output_tokens: u.out,
          cached_tokens: u.cached,
          tool_calls: u.tools,
          files_changed: u.files.size,
        });
        if (!st.gate) {
          reason = "completed";
          break;
        }
        setStatus(st, "paused", run.id);
        if (db.wf?.id?.startsWith("speckit") && HN_RULES.find((r) => r.step === st.id)?.support?.length)
          hnStartReviews(st.id, run.id, true);
        run.pub("gate.wait", "Paused for human approval", { gate: "approval" });
        const d = await run.decide();
        if (d.kind === "cancel") {
          final = "cancelled";
          reason = "cancelled at the gate";
          break;
        }
        if (d.kind === "approve") {
          run.pub("gate.approved", "Approved by you");
          break;
        }
        if (d.kind === "reject") {
          run.pub("gate.rejected", "Rejected by you");
          final = "failed";
          reason = "rejected";
          break;
        }
        run.pub("gate.changes", "Changes requested", { feedback: d.feedback });
        feedback = d.feedback;
        setStatus(st, "running", run.id);
      }
      run.pub("run.end", "Run " + final, { state: final, reason });
      const u = run.usage(),
        r = db.runs.find((x) => x.id === run.id);
      const evs = db.events[run.id],
        cost = evs.filter((e) => e.type === "model.usage").reduce((a, e) => a + (e.cost_usd || 0), 0),
        prem = evs.filter((e) => e.type === "model.usage").reduce((a, e) => a + (e.premium_requests || 0), 0);
      const created = evs.filter((e) => e.type === "fs.write").length;
      Object.assign(r, {
        state: final,
        reason,
        ended: now(),
        events: run.seq,
        usage: {
          input_tokens: u.in,
          output_tokens: u.out,
          cached_tokens: u.cached,
          tool_calls: u.tools,
          files_created: created,
          files_modified: u.files.size - created,
          cost_usd: cost,
          premium_requests: prem,
          model_calls: evs.filter((e) => e.type === "model.request").length,
        },
      });
      setTimeout(() => writeResults(run.id), 150);
      db.ledger.push({
        at: now(),
        run_id: run.id,
        workspace: db.root,
        workflow: st.id === "playground" ? "playground" : "speckit",
        step: st.id,
        state: final,
        files_created: created,
        input_tokens: u.in,
        output_tokens: u.out,
        cost_usd: cost,
        premium_requests: prem,
        model_calls: r.usage.model_calls,
      });
      live = null;
      st.rejected = final === "failed" && reason === "rejected"; // as the app: hub.go onStepStatus
      setStatus(st, final, run.id);
    })();
    return run.id;
  }

  function compose(st, feedback) {
    const p = db.profile,
      o = st.options,
      libs = libraries(),
      c = db.wf.context || {},
      has = (list, v) => !list || list.includes(v);
    const rules = p.rules.filter((r) => has(c.rules, r.id));
    const exts = db.exts.filter((t) => t.approved && t.status !== "in review" && has(c.tools, t.name)),
      bts = c.tools ? flowBuiltins().filter((t) => c.tools.includes(t.name)) : [];
    const pick = (ids) =>
      libs
        .filter((l) => ids.includes(l.id))
        .map(
          (l) =>
            `- ${l.name} (${l.kind}): ${l.path}` +
            (l.files?.length
              ? `\n  Its folder ${l.dir}/ also has these files (paths in SKILL.md are relative to that folder):\n` +
                l.files.map((f) => `  - ${f}`).join("\n")
              : ""),
        )
        .join("\n");
    const info = skInfo(),
      skill = [skDir(info.integration), skDir(info.integration === "copilot" ? "claude" : "copilot")]
        .map((d) => `${d}/speckit-${st.id}/SKILL.md`)
        .find((f) => pd() + f in db.files);
    const cmd = st.cmd.startsWith("/speckit") ? (skill ? "/speckit-" + st.id : st.cmd) : st.cmd;
    const guide =
      st.cmd.startsWith("/speckit") &&
      [
        skill &&
          `This is the Spec Kit command \`${cmd}\`: read \`${skill}\` and follow it exactly, with the text after the command above as its input ($ARGUMENTS).`,
        SK_SCOPE[st.id],
        pd() &&
          `Your working directory is the project folder \`${pd()}\` (where \`.specify/\` is): keep every spec, plan and source file inside it. Flow Studio's skills and inputs are one level up, in \`../.codegen/\`.`,
        "You run without a person at the keyboard: where the command would ask and wait, use the input above or make a reasonable assumption and say so.",
      ]
        .filter(Boolean)
        .join("\n");
    return [
      `${cmd} ${st.input.trim()}`,
      guide && `\n## How to run this step\n${guide}`,
      st.instructions.trim() && `\n## Instructions\n${st.instructions.trim()}`,
      o.rules && rules.length && `\n## Rules\n${rules.map((r) => `- ${r.id}: ${r.text}`).join("\n")}`,
      o.global && p.global.length && `\n## Corporate skills (read before you start)\n${pick(p.global)}`,
      o.project && p.project.length && `\n## Project skills and scripts\n${pick(p.project)}`,
      o.diagrams &&
        Object.keys(p.diagrams || {}).length &&
        `\n## Input diagrams\n${Object.entries(p.diagrams)
          .map(([k, v]) => `- ${k} diagram: ${v}`)
          .join("\n")}`,
      o.tools &&
        bts.length &&
        `\n## Built-in tools to use\nThey are tools of the MCP server agentbridge, called by these names.\n${bts.map((t) => `- ${t.name.slice(8)}: ${t.desc.replace(/^[^:]*:\s*/, "")}`).join("\n")}`,
      o.tools &&
        exts.length &&
        `\n## Tools available\nCall them with the extension_managed tool (MCP server agentbridge).\n${exts.map((t) => `- ${t.name}: ${t.desc}${t.secrets.length ? ` (env: ${t.secrets.map((s) => s.name + "=[REDACTED]").join(", ")})` : ""}`).join("\n")}`,
      `\n## Project\nLanguage: ${p.lang} · build: ${p.build}`,
      feedback &&
        `\n## Change request from the reviewer\n${feedback}\nRevise your previous output for this step accordingly.`,
    ]
      .filter(Boolean)
      .join("\n");
  }

  // --- flows (browser preview: a JS subset of the Go designer helpers) ---
  // flowRev stands for the revision of a flow's file (Go: a hash of its bytes)
  // mockFlowTests: the preview's stand-in for flow.RunTests (no dry run here)
  const mockFlowTests = (f) => {
    const ids = new Set((f.nodes || []).map((n) => n.id));
    return (f.tests || []).map((t) => {
      const checks = [{ label: "Every step on the path runs", ok: true }];
      for (const e of t.test?.expect || [])
        if (!ids.has(e.step))
          checks.push({
            label: `${e.step} gives the expected result`,
            ok: false,
            note: "it is not a step of this flow",
          });
      return { id: t.id, name: t.name, result: { ok: checks.every((c) => c.ok), checks, steps: [] } };
    });
  };
  const flowRev = (f) => {
    const { rev: _rev, ...rest } = f;
    let h = 0;
    for (const ch of JSON.stringify(rest)) h = (Math.imul(31, h) + ch.charCodeAt(0)) | 0;
    return (h >>> 0).toString(16);
  };
  // The three windows that pause work and ask you something only appear part
  // way through a run, so the preview can open each on its own to check it
  // (window.__mockAsk("question" | "permission" | "secret")): the same event
  // a run sends.
  if (typeof window !== "undefined")
    window.__mockAsk = (kind = "question") => {
      const id = `mock-ask-${kind}-${Date.now()}`;
      const ev = {
        question: {
          type: "question.request",
          id,
          title: "A question from the AI",
          for: "Specify step · Search filters",
          questions: [
            {
              id: "share",
              question: "Should saved filters be shared with the team?",
              options: ["Only me", "Whole team"],
              recommended: ["Only me"],
            },
          ],
          deadline: new Date(Date.now() + 10 * 60e3).toISOString(),
        },
        permission: {
          type: "permission.request",
          id,
          tool: "Bash",
          input: { command: "npm test -- search" },
          target: "npm test -- search",
          scope: { kind: "command", value: "npm test" },
        },
        secret: {
          type: "secret.request",
          id,
          tool: "github",
          secrets: [{ name: "GITHUB_TOKEN", desc: "GitHub token" }],
          reason: "Fetch merged PRs needs it to read the repository.",
        },
      }[kind];
      if (!ev) return false;
      emit({ ts: now(), summary: ev.type, ...ev });
      return true;
    };
  // the browser preview's stand-in for an agent editing a flow file
  // (window.__mockEditFlow("todo-report", { name: "…" })), with the event
  // the file watcher sends
  if (typeof window !== "undefined")
    window.__mockEditFlow = (id, patch) => {
      if (!db.flows[id]) return false;
      Object.assign(db.flows[id], patch, { updated: new Date().toISOString() });
      // changed outside Flow Studio: its triggers are off here until turned on (core/triggerallow.go)
      (db.notHere ||= {})[id] = true;
      persist();
      setTimeout(
        () =>
          emit({
            type: "workspace.files",
            changes: [{ path: `.codegen/flows/${id}.json`, op: "modified" }],
            unattributed: 1,
          }),
        50,
      );
      return true;
    };
  // improvePartner: the tool step an Improve step runs with (flow/improve.go)
  const improvePartner = (f, n) => {
    const node = (id) => f.nodes.find((x) => x.id === id);
    if (n.pair !== "after") {
      const ps = f.edges.filter((e) => e.to === n.id).map((e) => e.from);
      if (ps.length !== 1 || ps[0] === "start")
        return { error: "connect exactly one tool step into it: the tool it runs again" };
      const t = node(ps[0]);
      if (t?.type !== "tool")
        return { error: `the step connected into it (${t?.title || ps[0]}) must be a tool step` };
      if (f.edges.filter((e) => e.from === t.id).length !== 1)
        return {
          error: `${t.title || t.id} is also connected to other steps, which would get its first result. Connect them after ${n.title || n.id} instead`,
        };
      return { id: t.id };
    }
    const cs = f.edges.filter((e) => e.from === n.id).map((e) => e.to);
    if (!cs.length) return { error: "connect it to the tool step that checks its result" };
    if (cs.length > 1)
      return {
        error:
          "connect it to one step only: the tool that checks its result (connect the rest after that tool)",
      };
    const t = node(cs[0]);
    if (t?.type !== "tool")
      return {
        error: `the step it is connected to (${t?.title || cs[0]}) must be a tool step that checks its result`,
      };
    if (f.edges.filter((e) => e.to === t.id).length !== 1)
      return {
        error: `${t.title || t.id} gets data from other steps too; only ${n.title || n.id} may be connected into it`,
      };
    return { id: t.id };
  };
  db.flows ||= sampleFlows();
  // --- trial runs: a canned report, every step on the path "ran" with sample
  // output (the Go backend's flow.DryRunFlow really runs the non-AI steps) ---
  const dryRunFlow = (f, test = {}) => {
    const inputs = Object.fromEntries(
      (f.inputs || []).map((i) => [
        i.name,
        test.inputs?.[i.name] ||
          i.default ||
          (i.type === "date" || i.type === "datetime"
            ? dateDefault(i.type, "today")
            : "sample " + (i.label || i.name)),
      ]),
    );
    const steps = flowOrder(f).map((id) => {
      const n = f.nodes.find((x) => x.id === id),
        mocked = n.type === "tool" || n.type === "ai" || n.type === "improve",
        m = test.mocks?.[id];
      return {
        id,
        title: n.title || id,
        type: n.type,
        status: "done",
        runs: 1,
        mocked,
        output:
          m !== undefined
            ? typeof m === "string"
              ? m
              : JSON.stringify(m, null, 2)
            : `(sample output of ${n.title || id})`,
      };
    });
    const checks = [{ label: "Every step on the path runs", ok: true }];
    if (!f.nodes.some((n) => n.type === "output"))
      checks.push({ label: "An output is produced", ok: false, note: "the flow has no output step" });
    for (const e of test.expect || [])
      for (const c of e.contains || [])
        checks.push({ label: `${e.step} contains "${c}"`, ok: true, note: "checked when the app runs it" });
    return { ok: checks.every((c) => c.ok), steps, checks, inputs };
  };

  // --- running part of a flow again (Go: flowrerun.go) ---
  const trialReuseM = (f, base, changed) => {
    const li = loopStacks(f),
      order = flowOrder(f);
    const rerun = new Set();
    for (const c of changed)
      for (const l of li.stack[c] || []) {
        rerun.add(l);
        rerun.add(li.gather[l]);
      }
    const reuse = {};
    for (const id of order) {
      const n = f.nodes.find((x) => x.id === id),
        ps = base.steps.find((x) => x.id === id);
      if (
        !n ||
        changed.has(id) ||
        id === "start" ||
        n.type === "output" ||
        rerun.has(id) ||
        (li.stack[id] || []).length ||
        [...changed].some((c) => flowAnc(f, id).has(c)) ||
        ps?.status !== "done"
      )
        continue;
      reuse[id] = { output: ps.output || "", branches: ps.branches };
    }
    for (const [l, g] of Object.entries(li.gather))
      if (!!reuse[l] !== !!reuse[g]) {
        delete reuse[l];
        delete reuse[g];
      }
    return reuse;
  };
  const parentsOf = (f, id) => (f.edges || []).filter((e) => e.to === id).map((e) => e.from);
  const familyOf = (id) => {
    let x = db.flows[id];
    for (let n = 0; n < 50 && x?.parent && db.flows[x.parent]; n++) x = db.flows[x.parent];
    return x?.parent || x?.id || id;
  };
  // --- fixing one step (scripted): FixFlowStep ---
  const runFlowCopy = (st) => {
    const f = clone(db.flows[st.flowId]);
    if (!f) return null;
    for (const t of st.trial?.steps || []) {
      const i = f.nodes.findIndex((x) => x.id === t.id);
      if (i >= 0) f.nodes[i] = { ...t.node, id: t.id, x: f.nodes[i].x, y: f.nodes[i].y };
    }
    return f;
  };
  const fixFlowStep = async (r) => {
    const st = await api.FlowRun(r.runId),
      f = runFlowCopy(st),
      n = f?.nodes.find((x) => x.id === r.stepId);
    if (!n || n.type === "start") throw new Error(`no step "${r.stepId}" to fix`);
    const s = st.steps.find((x) => x.id === n.id) || {},
      failed = s.status === "failed",
      nn = clone(n);
    const avail = new Set([...extensions().map((e) => e.name), ...flowBuiltins().map((b) => b.name)]);
    let why;
    if (n.type === "tool" && !avail.has(n.tool)) {
      nn.tool = "builtin:text_search";
      nn.args = {
        query: /todo|fixme/i.test(n.tool) ? "TODO|FIXME" : "{{inputs.path}}",
        is_regex: "true",
        path: n.args?.path || "{{inputs.path}}",
      };
      why = `${n.tool} is not in this project; the built-in text search finds the same lines.`;
    } else if (n.type === "transform" && failed) {
      nn.op = "template";
      nn.template = "{{input}}";
      delete nn.expr;
      why = "The step before gives text, not JSON, so it passes the text on instead of reading a JSON path.";
    } else if (n.type === "ai") {
      nn.prompt =
        (n.prompt || "").trim() + (r.prompt ? "\n\n" + r.prompt : "\n\nBe brief: at most 5 bullet points.");
      why = r.prompt ? "Adds your instruction to the prompt." : "Asks for a shorter, structured answer.";
    } else if (n.type === "output") {
      nn.template = n.template || "# " + (n.title || "Report") + "\n\n{{input}}";
      why = "Adds a heading to the report.";
    } else {
      nn.title = n.title || n.id;
      nn.note = (r.prompt || "Reviewed by AI").slice(0, 200);
      why = "Keeps the step and records the request as a note.";
    }
    const cp = clone(f),
      i = cp.nodes.findIndex((x) => x.id === n.id);
    cp.nodes[i] = nn;
    const issues = validateFlow(cp).filter((x) => x.node === n.id || !x.node);
    const keys = [...new Set([...Object.keys(n), ...Object.keys(nn)])]
      .filter((k) => !["x", "y", "id"].includes(k))
      .sort();
    const changes = keys
      .filter((k) => JSON.stringify(n[k]) !== JSON.stringify(nn[k]))
      .map((k) => (n[k] === undefined ? "Adds " : nn[k] === undefined ? "Removes " : "Changes ") + k);
    return {
      runId: r.runId,
      flowId: f.id,
      stepId: n.id,
      before: n,
      node: nn,
      why,
      changes: changes.length ? changes : ["No changes"],
      issues,
      usage: { input_tokens: 2100, output_tokens: 300 },
    };
  };

  // --- the AI designer, scripted for the preview ---
  const designFlows = (r) => {
    const base = r.flowId ? db.flows[r.flowId] : null,
      q = String(r.prompt || "").toLowerCase();
    const exts = extensions().filter((e) => e.approved),
      has = (n) => exts.some((e) => e.name === n);
    const pick =
      /quality|sonar|gate|blocker|issue/.test(q) && has("sonar-scan")
        ? "sonar-scan"
        : /api|spec|openapi|lint/.test(q) && has("openapi-lint")
          ? "openapi-lint"
          : /dto|generat/.test(q) && has("gen-dto")
            ? "gen-dto"
            : "";
    const t = pick ? exts.find((e) => e.name === pick) : null,
      toolOut = t?.output,
      rows = toolOut && Object.values(toolOut.properties || {}).find((p) => p.type === "array");
    const out = (id, title, format = "md") => ({
      id,
      type: "output",
      title,
      format,
      actions: [{ type: "show" }],
    });
    const E = (...ids) => ids.slice(1).map((to, i) => ({ from: ids[i], to }));
    const opts = [];
    if (base) {
      const avail = new Set([...extensions().map((e) => e.name), ...flowBuiltins().map((b) => b.name)]); // missing, not merely unapproved
      const missing = base.nodes.filter((n) => n.type === "tool" && !avail.has(n.tool));
      if (missing.length) {
        const fx = clone(base.nodes);
        for (const n of fx)
          if (n.type === "tool" && !avail.has(n.tool)) {
            const was = n.tool;
            n.tool = "builtin:text_search";
            n.args = {
              query: /todo|fixme/i.test(was) ? "TODO|FIXME" : "{{inputs.path}}",
              is_regex: "true",
              path: n.args?.path || "{{inputs.path}}",
            };
            n.title ||= was;
          }
        opts.push({
          title: "Replace the missing tool",
          summary: `${missing.map((n) => n.tool).join(", ")} is not in this project: the built-in text search does the same job.`,
          why: "Fixes the flow's problem with a built-in tool; the other steps stay as they are.",
          flow: { name: base.name, inputs: base.inputs, nodes: fx, edges: clone(base.edges) },
        });
      }
      const nodes = clone(base.nodes),
        edges = clone(base.edges),
        first = nodes.find((n) => n.type === "tool") || nodes.find((n) => n.type !== "start");
      const v1n = clone(nodes),
        v1e = clone(edges);
      if (first) {
        v1n.push({
          id: "nothing",
          type: "decision",
          title: "Anything to report?",
          mode: "first",
          branches: [
            {
              id: "some",
              label: "Something found",
              when: { match: "all", rules: [{ field: "", op: "not_empty" }] },
            },
          ],
        });
        v1n.push(out("none", "Nothing to report", "txt"));
        for (const e of v1e) if (e.from === first.id) (e.from = "nothing"), (e.branch = "some");
        v1e.push({ from: first.id, to: "nothing" }, { from: "nothing", to: "none", branch: "else" });
      }
      opts.push({
        title: "Stop early when there is nothing to report",
        summary:
          "Adds a Decision after " +
          (first?.title || first?.id || "the first step") +
          " so the rest only runs when it found something.",
        why: "Deterministic: no extra AI calls, and runs that find nothing finish at once.",
        flow: { name: base.name, inputs: base.inputs, nodes: v1n, edges: v1e },
      });
      const v2n = clone(nodes),
        v2e = clone(edges),
        ai = v2n.filter((n) => n.type === "ai");
      for (const n of ai)
        n.outputSchema ||= {
          type: "object",
          properties: { summary: { type: "string" }, actions: { type: "array", items: { type: "string" } } },
        };
      opts.push({
        title: ai.length ? "Structured AI answers" : "Also save the data as JSON",
        summary: ai.length
          ? `Gives ${ai.map((n) => n.title || n.id).join(", ")} an expected reply, so later steps can rely on its fields.`
          : "Adds a JSON output next to the report.",
        why: "Keeps the flow, makes the AI part predictable.",
        flow: {
          name: base.name,
          inputs: base.inputs,
          nodes: ai.length ? v2n : [...v2n, out("json", "Data (json)", "json")],
          edges: ai.length ? v2e : [...v2e, ...(first ? [{ from: first.id, to: "json" }] : [])],
        },
      });
    } else {
      if (t) {
        const n = [
          { id: "start", type: "start" },
          {
            id: "run",
            type: "tool",
            tool: t.name,
            title: t.name,
            args: Object.fromEntries((t.params || []).map((p) => [p.name, ""])),
          },
        ];
        if (rows) {
          const f1 = Object.keys(rows.items?.properties || {}),
            sev = f1.find((k) => /sever|level|status|priority/.test(k)),
            grp = f1.find((k) => /file|path|module|component/.test(k)) || f1[0];
          n.push(
            {
              id: "important",
              type: "filter",
              title: "Important rows",
              mode: "keep",
              cond: {
                match: "all",
                rules: [
                  sev
                    ? {
                        field: sev,
                        op: "in",
                        value: (rows.items.properties[sev].enum || ["BLOCKER", "CRITICAL"])
                          .slice(0, 2)
                          .join(", "),
                      }
                    : { field: grp, op: "not_empty" },
                ],
              },
            },
            {
              id: "grouped",
              type: "aggregate",
              title: "Grouped",
              mode: "group",
              groupBy: [grp],
              orderBy: ["-count"],
              measures: [
                { fn: "count", as: "count" },
                { fn: "list", field: f1.find((k) => /message|title|name/.test(k)) || grp, as: "items" },
              ],
            },
            out("report", "Report", "json"),
          );
          const sample = (() => {
              try {
                return JSON.parse(t.sampleOutput);
              } catch {
                return undefined;
              }
            })(),
            firstRow =
              sample &&
              Object.values(sample)
                .find(Array.isArray)
                ?.find(
                  (r) =>
                    !sev || (rows.items.properties[sev].enum || ["BLOCKER"]).slice(0, 2).includes(r[sev]),
                );
          opts.push({
            title: "Tool, filter and group (no AI)",
            summary: `Runs ${t.name}, keeps the important rows and groups them by ${grp}.`,
            why: `Uses ${t.name}'s output fields directly, so every run gives the same, checkable result.`,
            flow: {
              name: "Report from " + t.name,
              nodes: n,
              edges: E("start", "run", "important", "grouped", "report"),
            },
            test: {
              mocks: sample ? { run: sample } : {},
              expect: [
                {
                  step: "report",
                  notEmpty: true,
                  ...(firstRow?.[grp] ? { contains: [String(firstRow[grp]).split("/").pop()] } : {}),
                },
              ],
            },
          });
        } else {
          n.push(out("report", "Result", "md"));
          opts.push({
            title: `Run ${t.name}`,
            summary: `Runs ${t.name} and shows what it prints.`,
            why: "The tool already does the job; nothing else is needed.",
            flow: { name: "Run " + t.name, nodes: n, edges: E("start", "run", "report") },
          });
        }
        opts.push({
          title: `${t.name} with an AI summary`,
          summary: `Runs ${t.name}, then the AI writes a short summary for the team.`,
          why: "The tool gathers the facts; AI only writes the prose.",
          test: {
            mocks: {
              ...(t.sampleOutput ? { run: t.sampleOutput } : {}),
              summary:
                "- 2 blocking issues: Order.java (null pointer), OrderController.java\n- Fix the null pointer first",
            },
            expect: [{ step: "md", contains: ["blocking"] }],
          },
          flow: {
            name: t.name + " summary",
            nodes: [
              { id: "start", type: "start" },
              { id: "run", type: "tool", tool: t.name, title: t.name, args: {} },
              {
                id: "summary",
                type: "ai",
                title: "Summarise",
                prompt: `Summarise the result of ${t.name} for the team in a few bullet points:

{{run.buffer_output}}`,
              },
              out("md", "Summary"),
            ],
            edges: E("start", "run", "summary", "md"),
          },
        });
      } else {
        opts.push({
          title: "Search the project, then list",
          summary: "Searches the files with the built-in text search and shows the matches.",
          why: "No project tool fits, but a built-in search does it without AI.",
          flow: {
            name: "Search",
            inputs: [{ name: "query", label: "What to look for", type: "text", required: true }],
            nodes: [
              { id: "start", type: "start" },
              {
                id: "find",
                type: "tool",
                tool: "builtin:text_search",
                title: "Search",
                args: { query: "{{inputs.query}}" },
              },
              out("md", "Matches"),
            ],
            edges: E("start", "find", "md"),
          },
        });
      }
      opts.push({
        title: "Ask the AI",
        summary: "One AI step does the whole job from your description.",
        why: "Quickest to set up, but each run costs tokens and can vary.",
        test: {
          inputs: { request: "for the orders team" },
          mocks: { do: "Here is what I found…" },
          expect: [{ step: "md", notEmpty: true }],
        },
        flow: {
          name: (r.prompt || "AI flow").slice(0, 40),
          inputs: [{ name: "request", label: "Details", type: "multiline" }],
          nodes: [
            { id: "start", type: "start" },
            {
              id: "do",
              type: "ai",
              title: "Do it",
              prompt: (r.prompt || "Do the task") + "\n\n{{inputs.request}}",
            },
            out("md", "Answer"),
          ],
          edges: E("start", "do", "md"),
        },
      });
    }
    const checked = opts.map((o) => {
      const f = {
        ...o.flow,
        inputs: o.flow.inputs || [],
        context: base?.context || { text: "", files: [] },
        skills: base?.skills || [],
      };
      for (const n of f.nodes) if (n.type === "start") n.title ||= "Inputs";
      // asked for a dashboard (or something to watch over time): the last
      // step before the output publishes its result, as the app's designer
      // is told to
      if (/dashboard|track|trend|watch|status board/.test(q) && !f.nodes.some((n) => n.publish)) {
        const out = f.nodes.find((n) => n.type === "output"),
          last = out && f.nodes.find((n) => f.edges.some((e) => e.from === n.id && e.to === out.id));
        if (last && !["start", "output", "chat"].includes(last.type))
          last.publish = {
            name:
              String(last.title || last.id)
                .toLowerCase()
                .replace(/[^a-z0-9]+/g, "-")
                .replace(/^-+|-+$/g, "")
                .slice(0, 60) || "data",
            format: last.type === "ai" ? "text" : "rows",
          };
      }
      const depth = { start: 0 };
      for (let k = 0; k < f.nodes.length; k++)
        for (const e of f.edges) depth[e.to] = Math.max(depth[e.to] ?? 0, (depth[e.from] ?? 0) + 1);
      const rowsAt = {};
      for (const n of f.nodes) {
        const d = depth[n.id] ?? 0,
          rr = (rowsAt[d] = (rowsAt[d] ?? -1) + 1);
        n.x = 40 + d * 260;
        n.y = 80 + rr * 140;
      }
      const issues = validateFlow(f),
        aiSteps = f.nodes.filter((n) => n.type === "ai" || (n.type === "transform" && n.op === "ai")).length;
      let changes;
      if (base) {
        const old = Object.fromEntries(base.nodes.map((n) => [n.id, n]));
        changes = [];
        for (const n of f.nodes) {
          if (!old[n.id]) changes.push(`Adds ${n.title || n.id} (${n.type})`);
          else {
            const a = { ...old[n.id], x: 0, y: 0 },
              b = { ...n, x: 0, y: 0 };
            if (JSON.stringify(a) !== JSON.stringify(b)) changes.push("Changes " + (n.title || n.id));
            delete old[n.id];
          }
        }
        for (const n of Object.values(old)) changes.push("Removes " + (n.title || n.id));
        if (!changes.length) changes = ["No changes to the steps"];
      }
      let errors = issues.filter((i) => i.level === "error").length,
        trial;
      if (!errors) {
        trial = dryRunFlow(f, o.test || {});
        if (!trial.ok) {
          errors++;
          issues.push({
            level: "error",
            message:
              "Trial run with sample data failed: " +
              trial.checks
                .filter((c) => !c.ok)
                .map((c) => c.label + (c.note ? ": " + c.note : ""))
                .join("; "),
          });
        }
      }
      let kept = 0,
        rewrite = false,
        fixes = 0;
      if (base) {
        const steps = base.nodes.filter((n) => n.type !== "start");
        kept = steps.filter((n) => f.nodes.some((x) => x.id === n.id)).length;
        rewrite = steps.length > 0 && kept * 2 < steps.length;
        if (rewrite)
          issues.push({
            level: "warning",
            message: `This replaces most of the current flow (it keeps ${kept} of its ${steps.length} steps).`,
          });
        fixes = Math.max(0, validateFlow(base).filter((i) => i.level === "error").length - errors);
      }
      return {
        ...o,
        flow: f,
        issues,
        errors,
        trial,
        test: o.test || {},
        aiSteps,
        deterministic: !aiSteps,
        tools: [...new Set(f.nodes.filter((n) => n.type === "tool").map((n) => n.tool))],
        changes,
        kept,
        rewrite,
        fixes,
      };
    });
    checked.sort(
      (a, b) =>
        !!a.errors - !!b.errors ||
        a.rewrite - b.rewrite ||
        b.fixes - a.fixes ||
        a.aiSteps - b.aiSteps ||
        b.tools.length - a.tools.length,
    );
    checked.forEach((o, i) => {
      o.recommended = i === 0 && !o.errors && !o.rewrite;
    });
    return {
      options: checked,
      usage: { input_tokens: 5400, output_tokens: 1300, premium_requests: 0, cost_usd: 0 },
    };
  };

  // --- the flow wizard (browser preview: scripted, with the same phases and log) ---
  const wizards = () => (db.wizard ||= {});
  const wizGet = (id) => {
    const s = wizards()[id];
    if (!s) throw new Error(`no wizard session "${id}"`);
    return s;
  };
  const wizSave = (s) => {
    s.updated = now();
    wizards()[s.id] = s;
    persist();
    return clone(s);
  };
  const wizLog = (s, phase, summary, prompt, answer, ms) =>
    s.log.push({
      at: now(),
      phase,
      summary,
      prompt: prompt || "",
      answer: answer || "",
      durationMs: ms || 0,
      usage: prompt
        ? {
            input_tokens: 3200,
            output_tokens: 700,
            premium_requests: agent === "copilot" ? 1 : 0,
            cost_usd: agent === "copilot" ? 0 : 0.021,
          }
        : {},
    });
  const wizUsage = (s) => {
    const u = { input_tokens: 0, output_tokens: 0, premium_requests: 0, cost_usd: 0 };
    for (const e of s.log) for (const k of Object.keys(u)) u[k] += e.usage?.[k] || 0;
    s.usage = u;
  };
  const wizProgress = (s, phase, msg) => emit({ type: "design.progress", summary: msg, wizard: s.id, phase });
  const wizEdit = (s, e = {}) => {
    if (e.request != null) s.request = String(e.request).trim();
    if (e.title) s.title = e.title;
    if (e.requirements) s.requirements = e.requirements;
    if (e.spec) s.spec = e.spec;
    if (e.plan != null) s.plan = e.plan;
    if (e.model != null) s.model = e.model;
    for (const q of s.questions)
      if (e.answers && q.id in e.answers) q.answer = String(e.answers[q.id] || "").trim();
  };
  const wizUnderstand = async (s) => {
    const first = !s.requirements.length;
    wizProgress(
      s,
      first ? "requirements" : "clarify",
      first ? "Deriving the requirements from your request" : "Understanding the answers",
    );
    await wait(1100);
    const q = s.request.toLowerCase(),
      answers = Object.fromEntries(s.questions.filter((x) => x.answer).map((x) => [x.id, x.answer]));
    const round = Math.max(1, ...s.questions.map((x) => (x.round || 0) + 1));
    if (first) {
      const parts = s.request
        .split(/[,.;]| and | then /i)
        .map((x) => x.trim())
        .filter((x) => x.length > 3);
      s.requirements = (parts.length ? parts : [s.request]).slice(0, 5).map((t, i) => ({
        id: "R" + (i + 1),
        text: t[0].toUpperCase() + t.slice(1),
        status: "clear",
      }));
      s.requirements.push({
        id: "R" + (s.requirements.length + 1),
        text: "Deliver the result",
        status: "not-clear",
        unclear: "where the result goes and in which format",
      });
      const last = s.requirements[s.requirements.length - 1].id;
      // only what the request leaves open, each with why and a suggestion
      s.questions = [
        {
          id: "Q1",
          req: last,
          topic: "output",
          text: "Where should the result go?",
          kind: "choice",
          options: ["Show it in the app", "Save it as a file", "Copy it to the clipboard"],
          why: "It decides the flow's last step.",
          suggested: /send|team|mail/.test(q) ? "Save it as a file" : "Show it in the app",
          round,
        },
        {
          id: "Q2",
          req: last,
          topic: "output",
          text: "Which format do you want?",
          kind: "choice",
          options: ["Markdown", "HTML", "JSON", "CSV"],
          why: "Readers and other tools need different formats.",
          suggested: "Markdown",
          round,
        },
        {
          id: "Q3",
          topic: "secret",
          text: "Does any tool need a password, token or API key?",
          kind: "yesno",
          options: ["Yes", "No"],
          why: "A secret is asked for safely when the flow runs, never saved in it.",
          suggested: "No",
          round,
        },
      ];
      if (/every|daily|morning|week/.test(q) && !/\d/.test(q))
        s.questions.push({
          id: "Q4",
          topic: "constraint",
          text: "What time should it run?",
          kind: "text",
          why: "The request says how often, not when.",
          suggested: "08:00 on weekdays",
          round,
        });
      s.spec = {
        inputs: /ticket|jira/.test(q)
          ? [{ name: "ticket", type: "text", description: "The ticket key", required: true }]
          : [],
        outputs: [{ name: "report", type: "md", description: "The result" }],
        constraints: [],
        secrets: [],
      };
      s.title = s.request.split(/[,.]/)[0].slice(0, 60);
      wizLog(
        s,
        "requirements",
        "Deriving the requirements from your request",
        `(browser preview) Derive the requirements from: ${s.request}`,
        JSON.stringify({ requirements: s.requirements, questions: s.questions }, null, 2),
        1100,
      );
    } else {
      const fmt = { Markdown: "md", HTML: "html", JSON: "json", CSV: "csv" }[answers.Q2] || "md";
      s.requirements = s.requirements.map((r) =>
        r.status === "not-clear"
          ? {
              id: r.id,
              status: "clear",
              text: `Deliver the result as ${answers.Q2 || "Markdown"}: ${(answers.Q1 || "show it in the app").replace(/^./, (c) => c.toLowerCase())}`,
            }
          : r,
      );
      if (answers.Q4) s.spec.constraints = [answers.Q4];
      s.spec.outputs = [
        {
          name: "report",
          type: fmt,
          destination: /file/i.test(answers.Q1 || "") ? "save to out/report." + fmt : "show",
        },
      ];
      if (answers.Q3 === "Yes") {
        s.spec.inputs = [
          ...s.spec.inputs.filter((i) => i.name !== "api_token"),
          { name: "api_token", type: "secret", required: true, description: "Token for the tool" },
        ];
        s.spec.secrets = [
          {
            name: "api_token",
            usedBy: "sonar-scan",
            source: s.spec.secrets[0]?.source || "",
            why: "the tool needs it",
          },
        ];
      }
      wizLog(
        s,
        "clarify",
        `Understanding the answers (round ${round})`,
        `(browser preview) Update the requirements with the answers: ${JSON.stringify(answers)}`,
        JSON.stringify({ requirements: s.requirements }, null, 2),
        1100,
      );
    }
    s.phase = "clarify";
  };
  const wizPlan = async (s, fb) => {
    wizProgress(s, "plan", fb ? "Revising the plan" : "Writing the plan");
    await wait(1300);
    const tl = extensions()
      .filter((e) => e.approved)
      .slice(0, 2);
    s.planInfo = {
      tools: tl.map((t) => ({ name: t.name, why: t.desc })),
      steps: ["Run the tool", "Keep what matters", "Write the report"],
      risks: ["The tool finds nothing: the report says so"],
    };
    // reusable components; a missing tool planned as a general one (browser preview: scripted)
    const jira = /jira/i.test(s.request);
    s.planInfo.components = [
      jira
        ? {
            name: "Fetch issues",
            kind: "new tool",
            tool: "pull-jira-issues",
            inputs: ["project", "status", "component"],
            why: "One general fetch, driven by inputs: not this request's values.",
          }
        : {
            name: "Collect",
            kind: "tool",
            tool: tl[0]?.name || "",
            inputs: s.spec.inputs.map((x) => x.name),
            why: "The tool does the work; its arguments come from the flow's inputs.",
          },
      { name: "Shape the result", kind: "step", inputs: [], why: "Plain data steps: filter and group." },
      { name: "Deliver", kind: "step", inputs: ["format"], why: "Output in the format asked for." },
    ];
    s.planInfo.newTools = jira
      ? [
          {
            name: "pull-jira-issues",
            desc: "Lists Jira issues of a project, filtered by status and component",
            params: [
              { name: "project", type: "string", required: true, desc: "Project key", default: "ABC" },
              {
                name: "status",
                type: "string",
                desc: "Status to keep (empty: all)",
                default: "Done",
                enum: ["To Do", "In Progress", "Done"],
              },
              { name: "component", type: "string", desc: "Component to keep (empty: all)", default: "abc" },
              { name: "max", type: "integer", desc: "At most this many issues", default: "50" },
            ],
            output: "JSON array of {key, summary, status, component}",
          },
        ]
      : [];
    s.spec.secrets = s.spec.secrets.map((x) => ({ ...x, source: x.source || "keychain" }));
    const md = [
      "## Goal",
      s.request,
      "## Requirements",
      ...s.requirements.map((r) => `- **${r.id}** ${r.text}`),
      "## Tools in context",
      ...(tl.length ? tl.map((t) => `- \`${t.name}\`: ${t.desc}`) : ["- None: plain steps only"]),
      "## Inputs",
      ...(s.spec.inputs.length
        ? s.spec.inputs.map((i) => `- \`${i.name}\` (${i.type}${i.required ? ", required" : ""})`)
        : ["- None"]),
      "## Outputs",
      ...s.spec.outputs.map((o) => `- ${o.name}: ${o.type}${o.destination ? " → " + o.destination : ""}`),
      "## Secrets",
      ...(s.spec.secrets.length
        ? s.spec.secrets.map(
            (x) =>
              `- \`${x.name}\` for ${x.usedBy}: from the ${x.source === "env" ? "environment" : "Keychain"}; never sent to AI steps`,
          )
        : ["None"]),
      "## Steps",
      ...s.planInfo.steps.map((x, i) => `${i + 1}. ${x}`),
      "## Risks and checks",
      ...s.planInfo.risks.map((x) => `- ${x}`),
      ...(fb ? ["", `_Revised: ${fb}_`] : []),
    ].join("\n");
    s.plan = md;
    wizLog(
      s,
      "plan",
      fb ? "Revising the plan: " + fb : "Writing the plan",
      "(browser preview) Write the plan from the clarified requirements and the tools' contracts.",
      md,
      1300,
    );
    s.phase = "plan";
  };
  const wizAddDraft = (s, o, parent, feedback) => {
    const n = Math.max(0, ...s.drafts.map((d) => +d.id.slice(1) || 0)) + 1,
      p = s.drafts.find((d) => d.id === parent);
    const d = {
      id: "d" + n,
      title: p ? p.title : o.title,
      summary: o.summary,
      why: o.why,
      version: p ? p.version + 1 : 1,
      parent: parent || "",
      feedback: feedback || "",
      flow: clone(o.flow),
      issues: o.issues,
      errors: o.errors,
      aiSteps: o.aiSteps,
      tools: o.tools,
      test: o.test || {},
      trial: o.trial,
      runs: [],
      changes: p ? [`Changed as asked: ${feedback || "fixed and improved"}`] : [],
      recommended: o.recommended,
    };
    for (const i of d.flow.inputs || [])
      if (i.type === "secret") {
        const x = s.spec.secrets.find((y) => y.name.toLowerCase() === i.name.toLowerCase());
        if (x?.source) i.source = x.source;
      }
    s.drafts.push(d);
    return d;
  };
  const flowSummary = (f) => ({
    id: f.id,
    name: f.name,
    chat: f.nodes.some((n) => n.type === "chat") || undefined, // a Chatflow (flow/chatflow.go)
    description: f.description,
    steps: f.nodes.filter((n) => !["start", "output"].includes(n.type)).length,
    outputs: f.nodes.filter((n) => n.type === "output").length,
    updated: f.updated,
    parent: f.parent,
    revision: f.revision,
    group: f.group || "",
    tags: f.tags || [],
    // the steps' names and tools, for searching (flow/tags.go)
    keywords: [
      ...new Set(
        f.nodes
          .filter((n) => n.type !== "start")
          .flatMap((n) => [n.title, (n.tool || "").replace(/^builtin:/, "")])
          .filter(Boolean),
      ),
    ],
  });
  const slug = (n) =>
    (n || "flow")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "")
      .slice(0, 50) || "flow";
  const flowCmds = (f) =>
    f.nodes
      .filter((n) => n.type === "transform" && n.op === "command" && (n.expr || "").trim())
      .map((n) => ({
        step: n.id,
        title: n.title || n.id,
        command: n.expr,
        approved: ((db.cmdOK || {})[db.root] || []).includes(n.expr.trim()),
      }));
  const uniqueFlowId = (id) => {
    let c = id,
      k = 2;
    while (db.flows[c]) c = `${id}-${k++}`;
    return c;
  };
  const flowAnc = (f, id) => {
    const seen = new Set(),
      walk = (n) =>
        f.edges
          .filter((e) => e.to === n)
          .forEach((e) => {
            if (!seen.has(e.from)) {
              seen.add(e.from);
              walk(e.from);
            }
          });
    walk(id);
    return seen;
  };
  // the designer's checks, the common ones only: the Go backend
  // (flow.Validate) is the one that counts when the flow is saved in the app
  const validateFlow = (f) => {
    const out = [],
      add = (node, level, message) => out.push({ node, level, message });
    const tools = new Set([...extensions(), ...adm.managed, ...flowBuiltins()].map((t) => t.name)),
      inputs = new Set(f.inputs.map((i) => i.name)),
      ids = new Set(f.nodes.map((n) => n.id));
    if (!f.name?.trim()) add("", "error", "Give the flow a name.");
    if (!f.nodes.some((n) => n.type === "output" || n.type === "chat"))
      add("", "warning", "Add an output so the flow produces something.");
    for (const i of f.inputs)
      if (i.type === "secret" && i.default)
        add(
          "start",
          "error",
          `Input "${i.name}" is a secret: remove its default value, which would be saved in the flow file.`,
        );
    for (const n of f.nodes) {
      const label = n.title || n.id,
        tpl = [n.prompt, n.template, n.source, n.goal, ...Object.values(n.args || {})].join(" ");
      for (const m of tpl.matchAll(/\{\{\s*(inputs|steps)\.([\w-]+)/g))
        if (!(m[1] === "inputs" ? inputs : ids).has(m[2]))
          add(
            n.id,
            "error",
            `${label} uses {{${m[1]}.${m[2]}}}, but there is no ${m[1] === "inputs" ? "input" : "step"} "${m[2]}".`,
          );
      if (n.type !== "start" && !f.edges.some((e) => e.to === n.id))
        add(n.id, "warning", `${label} is not connected to anything before it.`);
      if (n.type === "tool" && !n.tool) add(n.id, "error", `Choose a tool for ${label}.`);
      else if (n.type === "tool" && !tools.has(n.tool))
        add(n.id, "error", `The tool "${n.tool}" is not available in this project.`);
      if (n.type === "ai" && !(n.prompt || "").trim()) add(n.id, "error", `${label} needs a prompt.`);
      if (n.type === "transform" && !FLOW_OPS[n.op]) add(n.id, "error", `${label}: choose a transformation.`);
      if (n.type === "improve" && improvePartner(f, n).error)
        add(n.id, "error", `${label}: ${improvePartner(f, n).error}.`);
      if (n.type === "filter" || n.type === "decision") {
        const e = n.cond && condCheck(n.cond);
        if (e) add(n.id, "error", `${label}: ${e}`);
      }
      if (n.type === "aggregate") {
        const e = aggregateCheck(n);
        if (e) add(n.id, "error", `${label}: ${e}`);
      }
      for (const a of n.actions || [])
        if (a.type === "save" && (!a.path || a.path.startsWith("/") || a.path.includes("..")))
          add(n.id, "error", `${label}: save inside the project (a relative path without ..).`);
    }
    try {
      out.push(...checkPaths(f, shapesOf(f), loopStacks(f).stack));
    } catch {
      /* a flow with a cycle */
    }
    return out;
  };
  // what every step gets and gives (flow.Shapes): declared tool shapes, derived steps, samples
  const shapesOf = (f, samples) => {
    let order;
    try {
      order = flowOrder(f);
    } catch {
      return {};
    }
    const all = [...extensions(), ...adm.managed, ...flowBuiltins()],
      tools = Object.fromEntries(all.filter((e) => e.output).map((e) => [e.name, e.output])),
      toolsBy = Object.fromEntries(all.filter((e) => e.outputBy).map((e) => [e.name, e.outputBy]));
    return flowShapes(f, order, { tools, toolsBy, samples: samples || {} });
  };
  // {{…}} placeholders filled from the run's data: inputs, steps, the step's
  // input and loop items. JSON paths, #each and table cells are the Go
  // backend's (flow.Render); the preview shows the value as it is.
  const render = (tpl, d = {}) =>
    String(tpl || "").replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (_, v) => {
      const [h, k] = v.split(".");
      if (h === "inputs") return d.inputs?.[k] ?? "";
      if (h === "steps") return d.steps?.[k] ?? "";
      if (k && d.steps && h in d.steps) return d.steps[h];
      if (k && d.loops?.[h]) return d.loops[h].item ?? "";
      return d[h] == null ? "" : String(d[h]);
    });
  // a transform step: the plain text operations; the rest (JSON, CSV,
  // tables, JSONata, SQL) is the Go backend's, so the preview passes the
  // data through unchanged
  const transform = (n, input, d) => {
    switch (n.op) {
      case "template":
        return render(n.template, { ...d, input });
      case "trim":
        return input.trim();
      case "uppercase":
        return input.toUpperCase();
      case "lowercase":
        return input.toLowerCase();
      case "truncate":
        return input.slice(0, +n.expr || 0);
      case "filter-lines":
        return input
          .split("\n")
          .filter((l) => new RegExp(n.expr).test(l))
          .join("\n");
      case "ai":
        throw new Error("AI transformations run with the agent when the flow runs");
    }
    if (!FLOW_OPS[n.op]) throw new Error(`unknown transformation "${n.op}"`);
    return input;
  };
  // an output's format: JSON is pretty-printed, everything else is kept as it is
  const convert = (c, fmt) => {
    if (fmt !== "json") return c;
    try {
      return JSON.stringify(JSON.parse(String(c).trim()), null, 2);
    } catch {
      return JSON.stringify({ content: c }, null, 2);
    }
  };

  // a condensed knowledge base to try its section cards on
  // (window.__mockKnowledge()): Knowledge › Refund policy › View
  if (typeof window !== "undefined") window.__mockKnowledge = () => sampleKnowledge(db, persist);

  const pendingQs = {}; // ask_user questions waiting (browser preview)
  // the browser preview's stand-in for a flow reaching a human task
  // (window.__mockHumanTask()): the dialog as the assignee sees it
  if (typeof window !== "undefined")
    window.__mockHumanTask = () => {
      const id = "task-" + Date.now();
      pendingQs[id] = {
        id,
        title: "Sign off the release notes",
        intro: "Check the notes for 2.4 before they go to customers.",
        for: "Dana",
        questions: [
          { id: "decision", question: "Do you approve?", options: ["Approve", "Reject"] },
          { id: "risk", question: "Risk", options: ["low", "medium", "high"], recommended: ["low"] },
          { id: "ticket", question: "Change ticket", options: [], allowOther: true, default: "CHG-" },
          { id: "comment", question: "Comment (optional)", options: [], allowOther: true, optional: true },
        ],
        deadline: new Date(Date.now() + 3600000).toISOString(),
      };
      emit({ type: "question.request", ...pendingQs[id] });
    };

  // --- flow runs (browser preview: simulated executor with the same events and decisions) ---
  const kcStore = {};
  const kcOther = {}; // other services' items, by "kind service/account"
  const kcNorm = (ref = {}, account = "") => ({
    service: (ref?.service || "").trim() || "SpecWright",
    account: (ref?.account || "").trim() || account,
    kind: ref?.kind === "internet" ? "internet" : "",
  });
  const kcWhere = (r) =>
    (r.kind === "internet" ? "Keychain internet password · " : "Keychain · ") + r.service + " / " + r.account;
  const kcGetRef = (r) =>
    r.service === "SpecWright" && !r.kind
      ? kcStore[r.account]
      : kcOther[`${r.kind} ${r.service}/${r.account}`];
  const kcSetRef = (r, v) => {
    if (r.service === "SpecWright" && !r.kind) kcStore[r.account] = v;
    else kcOther[`${r.kind} ${r.service}/${r.account}`] = v;
  };
  const flowLive = new Map();
  // loops (mirrors internal/flow/loop.go)
  // a Loop's items: a JSON array, else one per line (the Go backend also
  // reads CSV, regex matches and the list inside a JSON object)
  const splitItems = (src, n) => {
    src = String(src || "").trim();
    let raw = null;
    try {
      const v = JSON.parse(src);
      if (Array.isArray(v)) raw = v.map((x) => (typeof x === "string" ? x : JSON.stringify(x)));
    } catch {
      /* lines */
    }
    raw ||= src
      .split("\n")
      .map((l) => l.trim())
      .filter(Boolean);
    const keep = n.filter ? new RegExp(n.filter) : null;
    return raw.filter((r) => !keep || keep.test(r)).slice(0, n.max || 1000);
  };
  // a Gather's per-item results: sections, a JSON array, or one after the other
  const gatherItems = (n, rs) => {
    const out = (r) => (r.error ? "ERROR: " + r.error : String(r.output).trim());
    if (n.mode === "sections")
      return rs.map((r) => `## ${String(r.item).slice(0, 120)}\n\n${out(r)}`).join("\n\n");
    if (n.mode === "json-array" || n.mode === "json-object")
      return JSON.stringify(
        rs.map((r) => ({ item: r.item, output: out(r) })),
        null,
        2,
      );
    return rs.map(out).join("\n\n");
  };
  const loopStacks = (f) => {
    // id → loops it runs inside; loop → its gather
    const memo = {},
      par = (id) => f.edges.filter((e) => e.to === id).map((e) => e.from),
      node = (id) => f.nodes.find((x) => x.id === id);
    const into = (p) => (node(p)?.type === "loop" ? [...stk(p), p] : stk(p));
    const stk = (id) => {
      if (id in memo) return memo[id];
      memo[id] = [];
      const ps = par(id);
      let s = ps.length ? into(ps[0]) : [];
      if (node(id)?.type === "gather" && s.length) s = s.slice(0, -1);
      return (memo[id] = s);
    };
    const stack = Object.fromEntries(f.nodes.map((n) => [n.id, stk(n.id)])),
      gather = {};
    for (const n of f.nodes)
      if (n.type === "gather") {
        const ps = par(n.id),
          s = ps.length ? into(ps[0]) : [];
        if (s.length) gather[s[s.length - 1]] = n.id;
      }
    return { stack, gather };
  };
  const flowOrder = (f) => {
    const indeg = Object.fromEntries(f.nodes.map((n) => [n.id, 0]));
    f.edges.forEach((e) => indeg[e.to]++);
    const ready = f.nodes
        .filter((n) => !indeg[n.id])
        .sort((a, b) => a.x - b.x || a.y - b.y)
        .map((n) => n.id),
      out = [];
    while (ready.length) {
      const n = ready.shift();
      out.push(n);
      f.edges
        .filter((e) => e.from === n)
        .forEach((e) => {
          if (!--indeg[e.to]) ready.push(e.to);
        });
      ready.sort((a, b) => {
        const A = f.nodes.find((x) => x.id === a),
          B = f.nodes.find((x) => x.id === b);
        return A.x - B.x || A.y - B.y;
      });
    }
    return out;
  };
  const flowMinutes = (f) =>
    f.minutesSaved ||
    f.nodes.reduce((m, n) => m + ({ tool: 10, ai: 20, merge: 5, transform: 5, output: 5 }[n.type] || 0), 0);
  // The seeded past runs (fixtures/seed.js) have a run record but no recorded
  // events, so the preview could list them and then fail with "no flow run" when
  // you opened one. Build the finished state such a run would have left: every
  // step done, or, for a failed run, the last step failed and nothing after it.
  const pastFlowState = (id) => {
    const r = db.runs.find((x) => x.id === id && x.kind === "flow" && x.state !== "running");
    const f = r && (db.flows || {})[r.workflow];
    if (!f) return null;
    const failed = r.state === "failed";
    const order = flowOrder(f);
    const steps = order.map((nid, i) => {
      const n = f.nodes.find((x) => x.id === nid) || { id: nid };
      const last = i === order.length - 1;
      return {
        id: n.id,
        title: n.title || n.id,
        type: n.type,
        tool: n.tool,
        status: failed && last ? "failed" : "done",
        error: failed && last ? "The step stopped with an error in this sample run." : "",
        attempts: 1,
        durationMs: 400 + 300 * i,
        notes: [],
        usage: {},
      };
    });
    const ended = new Date(Date.parse(r.started) + steps.reduce((a, s) => a + s.durationMs, 0)).toISOString();
    return {
      id,
      flowId: f.id,
      flowName: f.name,
      status: failed ? "failed" : "done",
      error: failed ? steps[steps.length - 1]?.error || "" : "",
      started: r.started,
      ended,
      options: {},
      outputs: [],
      usage: {
        input_tokens: 0,
        output_tokens: 0,
        cost_usd: 0,
        premium_requests: 0,
        model_calls: 0,
        tool_calls: 0,
      },
      agent: r.agent,
      model: r.model,
      pass: 1,
      passes: 1,
      item: 1,
      items: 1,
      changes: [],
      minutesSaved: failed ? 0 : flowMinutes(f),
      steps,
    };
  };
  const startFlowRun = (f, o) => {
    const id = newRunId(),
      t0 = Date.now();
    const st = {
      id,
      flowId: f.id,
      flowName: f.name,
      status: "running",
      started: now(),
      options: o,
      outputs: [],
      usage: {
        input_tokens: 0,
        output_tokens: 0,
        cost_usd: 0,
        premium_requests: 0,
        model_calls: 0,
        tool_calls: 0,
        tool_errors: 0,
      },
      agent,
      model: agent === "copilot" ? "copilot/default" : "claude-sonnet-5-5",
      pass: 1,
      passes: Math.max(1, +o.repeat || 1),
      item: 1,
      items: 1,
      changes: [],
      minutesSaved: flowMinutes(f),
      steps: [],
      ...(o.trial ? { trial: o.trial } : {}),
    };
    const lr = { st, f, seq: 0, decide: null, stop: false, noReview: false };
    flowLive.set(id, lr);
    const evs = (db.events[id] = []);
    const pub = (type, summary, data = {}) => {
      const e = { seq: ++lr.seq, ts: now(), run_id: id, type, summary, dt: Date.now() - t0, ...data };
      evs.push(e);
      emit(e);
      return e;
    };
    const secretVals = Object.values(runSecrets.get(o) || {}).filter((v) => v.length >= 4);
    lr.redact = (x) => {
      if (!secretVals.length) return clone(x);
      let s = JSON.stringify(x);
      for (const v of secretVals) s = s.split(JSON.stringify(v).slice(1, -1)).join("[REDACTED]");
      return JSON.parse(s);
    };
    const state = () => pub("flow.state", st.status, { state: lr.redact(st), flow: f.id });
    const stepsFresh = () =>
      flowOrder(f).map((nid) => {
        const n = f.nodes.find((x) => x.id === nid);
        return {
          id: n.id,
          title: n.title || n.id,
          type: n.type,
          tool: n.tool,
          status: "pending",
          attempts: 0,
          durationMs: 0,
          notes: [],
          usage: {},
        };
      });
    db.runs.unshift({
      id,
      workspace: db.root,
      workflow: f.id,
      step: "flow",
      agent,
      model: st.model,
      state: "running",
      started: st.started,
      usage: {},
      kind: o.trial ? "flow-trial" : "flow",
      title: f.name + (o.trial ? " (trial)" : ""),
      ...(o.trigger
        ? {
            trigger:
              {
                schedule: "scheduled",
                flow: "after flow",
                files: "file change",
                watch: "watch",
                knowledge: "knowledge",
              }[o.trigger.kind] || o.trigger.kind,
            triggerName: o.trigger.name,
          }
        : {}),
      ask: Object.entries(o.inputs || {})
        .filter(([, v]) => v)
        .map(([k, v]) => `${k}: ${String(v).slice(0, 300)}`)
        .join("\n"),
    });
    const R = (tpl, d) => render(tpl, d);
    const aiAnswer = (prompt) => {
      const m = prompt.match(/Revise it: (.*)/);
      if (m) return `Revised answer (${m[1].split("\n")[0]})`;
      const dm = prompt.match(/Data:\n```\n([\s\S]*?)\n```/);
      if (dm) return dm[1].toUpperCase();
      return "Summary: " + prompt.split("\n")[0].slice(0, 160);
    };
    const ai = async (step, prompt) => {
      const ctx = 2000 + Math.round(Math.random() * 3000);
      pub("model.request", "Request → " + st.model, {
        step,
        input_tokens: ctx,
        cached_tokens: Math.round(ctx * 0.7),
        model: st.model,
      });
      await wait(500);
      const out = 120 + Math.round(Math.random() * 240),
        text = aiAnswer(prompt);
      pub("model.response", "Response · end_turn", { step, output_tokens: out });
      pub("model.text", text, { step, text });
      const cost = agent === "copilot" ? 0 : (ctx * 0.3 * 3 + ctx * 0.7 * 0.3 + out * 15) / 1e6;
      pub(
        "model.usage",
        agent === "copilot" ? "Copilot: 1 premium request" : "Claude: 1 turn · $" + cost.toFixed(4),
        { step, cost_usd: cost, premium_requests: agent === "copilot" ? 1 : 0 },
      );
      Object.assign(st.usage, {
        input_tokens: st.usage.input_tokens + ctx,
        output_tokens: st.usage.output_tokens + out,
        model_calls: st.usage.model_calls + 1,
        cost_usd: st.usage.cost_usd + cost,
        premium_requests: st.usage.premium_requests + (agent === "copilot" ? 1 : 0),
      });
      return text;
    };
    // the built-in tools answer with sample text, except reading and writing
    // the mock's files (the app runs them over the real project)
    const mockBuiltin = (name, a) => {
      if (name === "read_file") return db.files[a.path] ?? `${a.path}: no such file`;
      if (name === "list_directory")
        return Object.keys(db.files)
          .filter((f) => !a.path || f.startsWith(String(a.path).replace(/\/$/, "") + "/"))
          .sort()
          .join("\n");
      if (name === "create_file") {
        db.files[a.path] = a.content || "";
        return `Created ${a.path}`;
      }
      if (name === "text_search" || name === "find_usages") {
        const q = String(a.query || a.symbol || "").toLowerCase(),
          out = [];
        for (const [f, t] of Object.entries(db.files))
          t.split("\n").forEach(
            (l, i) => q && l.toLowerCase().includes(q) && out.push(`${f}:${i + 1}: ${l.trim()}`),
          );
        return out.slice(0, 200).join("\n") || `No matches for "${q}".`;
      }
      if (name === "run_command") return `$ ${a.command}\nok\n(exit code 0)`;
      return `${name}: ok (sample output in the browser preview)`;
    };
    const tool = async (step, name, args) => {
      const e = db.exts.find((x) => x.name === name) || adm.managed.find((x) => x.name === name);
      const cid = step + "-" + lr.seq;
      pub(
        "tool.call",
        `${name} ${Object.entries(args)
          .map(([k, v]) => k + "=" + v)
          .join(" ")}`,
        { step, tool: name, args, id: cid },
      );
      if (e?.secrets?.length) {
        for (const x of e.secrets)
          if (x.name in kcStore && !(x.name in secrets)) secrets[x.name] = kcStore[x.name]; // found in the keychain
        await resolveSecrets(e, e.secrets);
      }
      await wait(450);
      const out = name.startsWith("builtin:")
        ? mockBuiltin(name.slice(8), args)
        : e?.sampleOutput ||
          (name === "find-todos"
            ? "src/main/java/com/acme/orders/domain/OrderStatus.java:4: TODO add CANCELLED\nsrc/main/java/com/acme/orders/ports/StockPort.java:9: FIXME timeout handling\nsrc/main/java/com/acme/orders/ports/OrderRepository.java:12: TODO(urgent) paging"
            : name + ": ok");
      const sdir = resultsDir(id) + "/steps/" + step,
        isOut = f.nodes.find((x) => x.id === step)?.type === "output",
        pre = isOut ? name + "-" : "";
      const ext = /^\s*</.test(out)
        ? "html"
        : /^[[{]/.test(out.trim())
          ? "json"
          : out.includes(",") && out.split("\n").length > 1
            ? "csv"
            : "txt";
      const inputText = lr.curInput || "";
      if (inputText) db.files[`${sdir}/${isOut ? "action-input" : "input"}.txt`] = inputText;
      db.files[`${sdir}/${pre}args.json`] = JSON.stringify(args, null, 2);
      db.files[`${sdir}/${pre}output.${ext}`] = out;
      const sst = st.steps.find((x) => x.id === step);
      if (sst && !isOut) {
        sst.outputFile = `${sdir}/output.${ext}`;
        if (inputText) sst.inputFile = `${sdir}/input.txt`;
      }
      pub("tool.result", `${name} ok · 450ms`, {
        step,
        tool: name,
        id: cid,
        ok: true,
        output: out,
        duration_ms: 450,
        output_file: `${sdir}/${pre}output.${ext}`,
        args_file: `${sdir}/${pre}args.json`,
        ...(inputText ? { input_file: `${sdir}/${isOut ? "action-input" : "input"}.txt` } : {}),
      });
      st.usage.tool_calls++;
      // a tool that calls AI itself (counted by the aishim launchers in the app)
      if (/lint|uml|diagram|summar/i.test(name)) {
        pub(
          "model.usage",
          `${name} used AI: 1 AI call via Copilot · 1 premium request · 1840 in / 310 out tokens`,
          {
            step,
            tool: name,
            source: "tool",
            calls: 1,
            premium_requests: 1,
            input_tokens: 1840,
            output_tokens: 310,
            model: "gpt-5",
          },
        );
        st.usage.premium_requests = (st.usage.premium_requests || 0) + 1;
        st.usage.input_tokens = (st.usage.input_tokens || 0) + 1840;
        st.usage.output_tokens = (st.usage.output_tokens || 0) + 310;
      }
      return out;
    };
    const exec = async (n, d) => {
      const parents = d.live || f.edges.filter((e) => e.to === n.id).map((e) => e.from),
        input = parents.map((p) => d.steps[p] ?? "").join("\n\n");
      d.input = input;
      lr.curInput = input;
      switch (n.type) {
        case "start":
          return JSON.stringify(maskSecrets(f, d.inputs), null, 2);
        case "tool": {
          let args = Object.fromEntries(
            Object.entries(n.args || {})
              .map(([k, v]) => [k, R(v, d)])
              .filter(([, v]) => v.trim() || !(n.instruction || "").trim()),
          );
          let why = "";
          const req = R(n.instruction || "", d).trim();
          if (req) {
            const t = db.exts.find((x) => x.name === n.tool) || adm.managed.find((x) => x.name === n.tool);
            pub("flow.args", "Working out the arguments for " + n.tool, {
              step: n.id,
              tool: n.tool,
              request: req,
            });
            pub("tool.call", "Read db/migrations/V1__orders.sql", {
              step: n.id,
              tool: "read_file",
              args: { path: "db/migrations/V1__orders.sql" },
            });
            await wait(300);
            pub("tool.result", "read_file ok · 40ms", {
              step: n.id,
              tool: "read_file",
              ok: true,
              duration_ms: 40,
            });
            await ai(n.id, "Build the arguments for " + n.tool + ": " + req);
            for (const p of t?.params || [])
              if (!(p.name in args))
                args[p.name] = /sql|query/i.test(p.name + p.desc)
                  ? `-- ${req}\nSELECT c.email, count(o.id) AS orders\nFROM customers c JOIN orders o ON o.customer_id = c.id\nWHERE o.placed_at >= date_trunc('month', now()) - interval '1 month'\nGROUP BY c.email ORDER BY orders DESC LIMIT 10;`
                  : "AI: " + req;
            why =
              "Read the orders and customers tables in db/migrations, then built the query from the request.";
            pub("flow.args", "Arguments for " + n.tool + ": " + Object.keys(args).join(", "), {
              step: n.id,
              tool: n.tool,
              args,
              why,
            });
          }
          Object.assign(stepOf(n.id), { args, why });
          return tool(n.id, n.tool, args);
        }
        case "ai":
          return ai(n.id, R(n.prompt, d) + (f.context?.text ? "\n\n## Context\n" + f.context.text : ""));
        case "improve":
          return improveStep(n, d);
        case "context": {
          const { pack, report } = mockContext(f, n, parents, d, (t) => R(t, d));
          Object.assign(stepOf(n.id), { context: report });
          pub(
            "flow.context",
            `${n.title || n.id}: ${report.used} of ${report.budget} tokens from ${report.sources.length} sources`,
            { step: n.id },
          );
          return pack;
        }
        case "gather":
          return gatherItems(n, gathered[n.id] || []);
        case "merge": {
          const r = await api.PreviewFlowStep(
            { ...f, edges: f.edges.filter((e) => e.to !== n.id || parents.includes(e.from)) },
            n.id,
            { inputs: d.inputs, steps: d.steps },
          );
          if (r.error) throw new Error(r.error);
          return r.output;
        }
        case "decision":
        case "filter":
        case "aggregate": {
          const src = n.source ? R(n.source, d) : input,
            rnd = (m) => R(m, d);
          if (n.type === "filter") return filterRows(n, src, rnd);
          if (n.type === "aggregate") return aggregateRows(n, src, rnd);
          let bs = n.decide === "ai" ? null : decide(n, src, rnd);
          if (n.decide === "ai") {
            // the AI decides (core/flowrun_decide.go, simplified): the path whose name
            // the data mentions, else the first; "unsure" in the data: 40% sure
            await wait(400);
            const low = String(src).toLowerCase(),
              hit =
                (n.branches || []).find((b) => b.label && low.includes(b.label.toLowerCase())) ||
                (n.branches || [])[0];
            const pick = hit?.id || "else",
              conf = low.includes("unsure") ? 40 : 90,
              why = `The data points to ${hit?.label || "none of the paths"}.`;
            Object.assign(stepOf(n.id), { why, confidence: conf });
            bs = [pick];
            if (
              conf < (n.confidence || 70) &&
              (n.unsure || "ask") === "ask" &&
              o.review !== "none" &&
              !lr.noReview
            ) {
              const s = stepOf(n.id);
              st.status = "review";
              st.review = {
                step: n.id,
                title: s.title,
                type: n.type,
                output: String(src).slice(0, 24000),
                verdict: `The AI suggests "${branchLabel(n, pick)}", ${conf}% sure (below ${n.confidence || 70}%)`,
                reason: why,
                suggested: pick,
                choices: [
                  ...(n.branches || []).map((b) => ({ id: b.id, label: b.label || b.id, hint: b.hint })),
                  { id: "else", label: "Otherwise" },
                ],
              };
              s.status = "review";
              state();
              pub("flow.review", "Waiting for you: choose the path at " + s.title, {
                step: n.id,
                node: n.id,
              });
              const dec = await new Promise((res) => {
                lr.decide = res;
              });
              lr.decide = null;
              st.status = "running";
              st.review = null;
              s.status = "running";
              if (dec.action === "stop") throw Object.assign(new Error("stopped by you"), { stopped: true });
              if (dec.action === "choose" && dec.branch) bs = [dec.branch];
            } else if (conf < (n.confidence || 70) && n.unsure === "else") bs = ["else"];
          }
          const path = bs.map((b) => branchLabel(n, b)).join(", ");
          Object.assign(stepOf(n.id), { branches: bs, path });
          pub("flow.decision", `${n.title || n.id} → ${path}`, { step: n.id, branches: bs });
          return src;
        }
        case "transform": {
          const src = n.source ? R(n.source, d) : input;
          if (n.op === "ai")
            return ai(n.id, R(n.template, { ...d, input: src }) + "\n\nData:\n```\n" + src + "\n```");
          if (n.op === "command") {
            pub("tool.call", "$ " + n.expr, { step: n.id, tool: "command", args: { command: n.expr } });
            await wait(200);
            const out = /tr a-z A-Z|upper/.test(n.expr)
              ? src.toUpperCase()
              : /sort/.test(n.expr)
                ? src.split("\n").sort().join("\n")
                : src;
            pub("tool.result", "command ok · 200ms", {
              step: n.id,
              tool: "command",
              ok: true,
              output: out,
              duration_ms: 200,
            });
            return out;
          }
          return transform(n, src, d);
        }
        case "output": {
          const content = n.template ? R(n.template, d) : input,
            conv = convert(content, n.format);
          const o = {
            node: n.id,
            title: n.title || n.id,
            format: n.format,
            content: conv,
            item: st.itemLabel || "",
            saved: [],
            tools: [],
            errors: [],
          };
          for (const a of n.actions || []) {
            if (a.type === "save") {
              const p = R(a.path, { ...d, output: conv }).replace(/^\/+/, "");
              if (p.includes("..")) o.errors.push(p + " is not inside the project");
              else {
                db.files[p] = conv;
                o.saved.push(p);
                pub("fs.write", "Saved " + p, {
                  step: n.id,
                  path: p,
                  added: conv.split("\n").length,
                  removed: 0,
                });
              }
            }
            if (a.type === "tool") {
              await tool(
                n.id,
                a.tool,
                Object.fromEntries(
                  Object.entries(a.args || {}).map(([k, v]) => [k, R(v, { ...d, output: conv })]),
                ),
              );
              o.tools.push(a.tool);
            }
            if (a.type === "clipboard") {
              navigator.clipboard?.writeText(conv).then(
                () => {},
                () => {},
              );
              o.copied = true;
            }
            if (a.type === "show") o.show = true;
          }
          st.outputs.push(o);
          pub("flow.output", `${o.title} (${n.format.toUpperCase()})`, {
            step: n.id,
            node: n.id,
            format: n.format,
            saved: o.saved,
          });
          return conv;
        }
      }
      return "";
    };
    const stepOf = (nid) => st.steps.find((s) => s.id === nid);
    const gathered = {}; // a Gather's per-item results
    const paired = {}; // an Improve step's checking tool's last result (pair after)
    // Improve (browser preview): one round that meets the goal, then the
    // approval the step asks for; the Go backend runs the real rounds
    const improveStep = async (n, d) => {
      const pid = improvePartner(f, n).id;
      if (!pid) throw new Error("it is not paired with a tool step");
      const t = f.nodes.find((x) => x.id === pid),
        s = stepOf(n.id),
        ts = stepOf(pid),
        goal = R(n.goal || "", d);
      let result = d.steps[pid] || "";
      if (n.pair === "after") {
        result = await ai(n.id, R(n.prompt, d));
        const args = Object.fromEntries(Object.entries(t.args || {}).map(([k, v]) => [k, R(v, d)]));
        Object.assign(ts, { status: "running", attempts: (ts.attempts || 0) + 1, args });
        state();
        paired[pid] = await tool(pid, t.tool, args);
        Object.assign(ts, { status: "done", output: String(paired[pid]).slice(0, 24000) });
      }
      await ai(n.id, "You are improving the result, round 1. Done when: " + goal);
      const reason = "It meets the goal: " + goal.slice(0, 120);
      Object.assign(s, {
        iteration: 1,
        iterations: 1,
        rounds: [{ round: 1, by: "ai", done: true, reason, changes: "" }],
      });
      pub("flow.improve", `${s.title} · round 1 of 1: done — ${reason}`, {
        step: n.id,
        round: 1,
        rounds: 1,
        done: true,
      });
      state();
      if (lr.noReview || o.review === "none" || n.approve === "none") return result;
      st.status = "review";
      st.review = {
        step: n.id,
        title: s.title,
        type: "improve",
        output: String(result).slice(0, 24000),
        round: 1,
        rounds: 1,
        verdict: "done",
        reason,
        history: [...s.rounds],
      };
      s.status = "review";
      state();
      pub("flow.review", `Waiting for you: ${s.title}, round 1`, { step: n.id, node: n.id });
      const dec = await new Promise((res) => {
        lr.decide = res;
      });
      lr.decide = null;
      st.status = "running";
      st.review = null;
      s.status = "running";
      if (dec.action === "stop") throw Object.assign(new Error("stopped by you"), { stopped: true });
      if (dec.action === "edit") return dec.output;
      if (dec.action === "no-more-reviews") lr.noReview = true;
      s.notes = ["Approved by you after round 1"];
      return result;
    };
    const runStep = async (n, d) => {
      const s = stepOf(n.id),
        t = Date.now();
      Object.assign(s, { status: "running", error: "", attempts: s.attempts + 1, started: now() });
      state();
      pub("flow.step", "Running " + s.title, { step: n.id, node: n.id, kind: n.type, status: "running" });
      try {
        await wait(250);
        const out = await exec(n, d);
        Object.assign(s, {
          status: "done",
          output: String(out).slice(0, 24000),
          durationMs: Date.now() - t,
          ended: now(),
        });
        pub("flow.step", s.title + " done", {
          step: n.id,
          node: n.id,
          status: "done",
          duration_ms: Date.now() - t,
        });
        state();
        return out;
      } catch (e) {
        Object.assign(s, { status: "failed", error: e.message, durationMs: Date.now() - t });
        pub("flow.step", s.title + " failed: " + e.message, {
          step: n.id,
          node: n.id,
          status: "failed",
          duration_ms: Date.now() - t,
        });
        state();
        throw e;
      }
    };
    const wants = (n) =>
      !lr.noReview &&
      n.type !== "start" &&
      n.type !== "improve" && // it asks for approval itself
      (o.review === "each" ||
        (o.review === "marked"
          ? n.review
          : o.review !== "none" &&
            (n.review || n.type === "ai" || (n.type === "transform" && n.op === "ai"))));
    const review = async (n, d, out) => {
      for (;;) {
        const s = stepOf(n.id);
        st.status = "review";
        st.review = { step: n.id, title: s.title, type: n.type, output: String(out).slice(0, 24000) };
        s.status = "review";
        s.output = st.review.output;
        state();
        pub("flow.review", "Waiting for your review of " + s.title, { step: n.id, node: n.id });
        const dec = await new Promise((res) => {
          lr.decide = res;
        });
        lr.decide = null;
        st.status = "running";
        st.review = null;
        if (dec.action === "continue" || dec.action === "no-more-reviews") {
          if (dec.action === "no-more-reviews") lr.noReview = true;
          s.status = "done";
          pub(
            "gate.approved",
            dec.action === "continue" ? "Accepted " + s.title : "Accepted; no more reviews in this run",
            { step: n.id },
          );
          state();
          return out;
        }
        if (dec.action === "stop") {
          s.status = "done";
          pub("gate.rejected", "Stopped at " + s.title, { step: n.id });
          throw Object.assign(new Error("stopped by you"), { stopped: true });
        }
        let note = "";
        if (dec.action === "edit") {
          out = dec.output;
          note = "Edited by hand";
        }
        if (dec.action === "refine") {
          pub("gate.changes", "Refining with AI: " + dec.prompt, { step: n.id });
          out = await ai(
            n.id,
            n.type === "ai"
              ? R(n.prompt, d) + "\n\nYour previous answer:\n" + out + "\n\nRevise it: " + dec.prompt
              : dec.prompt + "\n\nData:\n```\n" + out + "\n```",
          );
          note = "Refined with AI: " + dec.prompt;
          if (!dec.save) {
            // kept as a lesson for later runs of this step (core/lessons.go)
            (db.lessons ||= []).unshift({
              id: Date.now(),
              workspace: db.root,
              flow: f.id,
              step: n.id,
              text: dec.prompt,
              source: "refine",
              runId: id,
              created: now(),
              used: 0,
            });
            pub("flow.lesson", "Kept for later runs of this step: " + dec.prompt, {
              step: n.id,
              text: dec.prompt,
            });
            persist();
          }
          if (dec.save) {
            const fl = db.flows[f.id],
              cur = fl.nodes.find((x) => x.id === n.id);
            if (cur.type === "ai") {
              cur.prompt += "\n\nAlso: " + dec.prompt;
              st.changes.push(`${s.title}: added to the prompt: "${dec.prompt}"`);
            } else {
              st.changes.push(`added an AI step after ${s.title}`);
            }
            persist();
            pub("flow.saved", "Saved to the flow: " + st.changes[st.changes.length - 1], { step: n.id });
          }
        }
        if (dec.action === "command") {
          pub("tool.call", "$ " + dec.command, {
            step: n.id,
            tool: "command",
            args: { command: dec.command },
          });
          await wait(200);
          out = /tr a-z A-Z|upper/.test(dec.command)
            ? String(out).toUpperCase()
            : /sort/.test(dec.command)
              ? String(out).split("\n").sort().join("\n")
              : out;
          pub("tool.result", "command ok · 200ms", {
            step: n.id,
            tool: "command",
            ok: true,
            output: out,
            duration_ms: 200,
          });
          note = "Ran: " + dec.command;
          if (dec.save) {
            st.changes.push(`added the command step after ${s.title}`);
            pub("flow.saved", "Saved to the flow: " + st.changes[st.changes.length - 1], { step: n.id });
          }
        }
        if (dec.action === "retry") {
          const nn = { ...n, ...(dec.node || {}), id: n.id, type: n.type };
          try {
            out = await runStep(nn, d);
            note = "Ran again with changed settings";
            if (dec.save) {
              const fl = db.flows[f.id],
                i = fl.nodes.findIndex((x) => x.id === n.id);
              fl.nodes[i] = {
                ...fl.nodes[i],
                ...dec.node,
                id: n.id,
                type: n.type,
                x: fl.nodes[i].x,
                y: fl.nodes[i].y,
              };
              persist();
              st.changes.push(`saved the new settings of ${s.title}`);
            }
          } catch {
            /* the step shows the error */
          }
        }
        if (note) {
          s.notes = [...(s.notes || []), note];
          s.output = String(out).slice(0, 24000);
        }
      }
    };
    (async () => {
      let final = "done",
        reason = "";
      try {
        if (o.startAt && Date.parse(o.startAt) > Date.now()) {
          st.status = "scheduled";
          state();
          pub("flow.scheduled", "Starts at " + new Date(o.startAt).toLocaleString());
          while (Date.parse(o.startAt) > Date.now() && !lr.stop) await wait(500);
          if (lr.stop) throw Object.assign(new Error("stopped before it started"), { stopped: true });
          st.status = "running";
        }
        let items = [null];
        if (o.forEach?.input) {
          const src = o.inputs[o.forEach.input] || "";
          let raw =
            o.forEach.split === "json"
              ? JSON.parse(src || "[]").map((v) => (typeof v === "string" ? v : JSON.stringify(v)))
              : src.split("\n").filter((l) => l.trim());
          if (o.forEach.filter) raw = raw.filter((x) => new RegExp(o.forEach.filter).test(x));
          items = raw.slice(0, +o.forEach.max || 100);
          if (!items.length)
            throw new Error(`no items in ${o.forEach.input}${o.forEach.filter ? " match the filter" : ""}`);
        }
        st.items = items.length;
        let failed = false;
        for (let pass = 1; pass <= st.passes; pass++)
          for (let i = 0; i < items.length; i++) {
            const inputs = { ...o.inputs, ...(runSecrets.get(o) || {}) };
            if (items[i] != null) inputs[o.forEach.input] = items[i];
            Object.assign(st, {
              pass,
              item: i + 1,
              itemLabel: items[i] != null ? String(items[i]).slice(0, 60) : "",
              status: "running",
              steps: stepsFresh(),
            });
            if (st.passes > 1 || items.length > 1)
              pub(
                "flow.pass",
                [
                  st.passes > 1 ? `Run ${pass} of ${st.passes}` : "",
                  items.length > 1 ? `item ${i + 1} of ${items.length}` : "",
                ]
                  .filter(Boolean)
                  .join(" · ") + (st.itemLabel ? ": " + st.itemLabel : ""),
              );
            state();
            const d = {
                inputs,
                steps: {},
                files: {},
                context: f.context?.text || "",
                off: new Set(),
                branches: {},
              },
              bad = new Set();
            const li = loopStacks(f),
              order = flowOrder(f);
            // run steps ids with data d; a Loop runs the steps inside it once per item
            const runNodes = async (ids, d, bad) => {
              const handled = new Set();
              for (const nid of ids) {
                if (handled.has(nid)) continue;
                const ln = f.nodes.find((x) => x.id === nid);
                // after a Decision: only the steps on the path it took run
                {
                  const ps = f.edges.filter((e) => e.to === nid).map((e) => e.from);
                  d.live = null;
                  if (ps.length) {
                    const live = liveParents(f, nid, (p) => d.off.has(p), d.branches);
                    if (!live.length && !ps.some((p) => bad.has(p))) {
                      const os = stepOf(nid);
                      if (os)
                        Object.assign(os, { status: "skipped", error: "not on the path the flow took" });
                      d.off.add(nid);
                      state();
                      continue;
                    }
                    d.live = live;
                  }
                }
                // an earlier run's result: not run again (trying a changed step)
                if (o.reuse?.[nid] && !d.itemCount) {
                  const r = o.reuse[nid],
                    ids2 = [nid];
                  if (ln.type === "loop") {
                    const g = li.gather[nid];
                    for (const b of [...order.filter((x) => (li.stack[x] || []).includes(nid)), g]) {
                      handled.add(b);
                      if (o.reuse[b]) {
                        d.steps[b] = o.reuse[b].output;
                        ids2.push(b);
                      } else {
                        const bs = stepOf(b);
                        if (bs) bs.status = "done";
                      }
                    }
                  }
                  d.steps[nid] = r.output;
                  if (ln.type === "decision") d.branches = { ...d.branches, [nid]: r.branches || [] };
                  for (const x of ids2) {
                    const xs = stepOf(x);
                    if (xs)
                      Object.assign(xs, {
                        status: "done",
                        output: String(d.steps[x]).slice(0, 24000),
                        notes: ["reused from the earlier run"],
                        ...(x === nid && ln.type === "decision"
                          ? {
                              branches: r.branches,
                              path: (r.branches || []).map((b) => branchLabel(ln, b)).join(", "),
                            }
                          : {}),
                      });
                  }
                  state();
                  continue;
                }
                if (ln?.type === "loop" && !f.edges.some((e) => e.to === nid && bad.has(e.from))) {
                  const body = ids.filter((x) => x !== nid && (li.stack[x] || []).includes(nid)),
                    g = li.gather[nid],
                    ls = stepOf(nid),
                    t = Date.now();
                  body.forEach((x) => handled.add(x));
                  handled.add(g);
                  Object.assign(ls, {
                    status: "running",
                    started: now(),
                    attempts: ls.attempts + 1,
                    iteration: 0,
                    failedItems: 0,
                  });
                  state();
                  const src = (ln.source || "").trim()
                    ? R(ln.source, d)
                    : f.edges
                        .filter((e) => e.to === nid)
                        .map((e) => d.steps[e.from] ?? "")
                        .join("\n");
                  let items;
                  try {
                    items = splitItems(src, ln);
                  } catch (e) {
                    Object.assign(ls, { status: "failed", error: e.message });
                    bad.add(nid);
                    body.forEach((x) => bad.add(x));
                    bad.add(g);
                    failed = true;
                    reason = `${ls.title} failed: ${e.message}`;
                    state();
                    continue;
                  }
                  Object.assign(ls, { iterations: items.length, output: JSON.stringify(items, null, 2) });
                  pub("flow.loop", `${ls.title}: ${items.length} items`, { step: nid, items: items.length });
                  state();
                  const results = [],
                    gp = f.edges.filter((e) => e.to === g).map((e) => e.from);
                  let stopErr = "";
                  for (let k = 0; k < items.length; k++) {
                    ls.iteration = k + 1;
                    state();
                    pub(
                      "flow.loop",
                      `${ls.title} · item ${k + 1} of ${items.length}: ${String(items[k]).slice(0, 60)}`,
                      { step: nid, item: k + 1, items: items.length },
                    );
                    const di = {
                        ...d,
                        steps: { ...d.steps, [nid]: items[k] },
                        files: { ...d.files },
                        item: items[k],
                        itemIndex: k + 1,
                        itemCount: items.length,
                        loops: {
                          ...(d.loops || {}),
                          [nid]: { item: items[k], index: k + 1, count: items.length },
                        },
                        off: new Set(d.off),
                        branches: { ...d.branches },
                      },
                      bi = new Set(bad);
                    const errs = await runNodes(body, di, bi);
                    const r = {
                      item: items[k],
                      output: gp
                        .filter((p) => !bi.has(p))
                        .map((p) => di.steps[p] ?? "")
                        .join("\n\n"),
                    };
                    if (errs) {
                      r.error = errs;
                      ls.failedItems++;
                      if (!ln.continueOnError) {
                        stopErr = `item ${k + 1} of ${items.length}: ${errs}`;
                        break;
                      }
                    }
                    results.push(r);
                  }
                  if (stopErr) {
                    Object.assign(ls, { status: "failed", error: stopErr });
                    bad.add(nid);
                    bad.add(g);
                    const gs = stepOf(g);
                    if (gs)
                      Object.assign(gs, { status: "skipped", error: "the loop " + ls.title + " failed" });
                    failed = true;
                    reason = `${ls.title} failed: ${stopErr}`;
                    state();
                    continue;
                  }
                  Object.assign(ls, {
                    status: "done",
                    durationMs: Date.now() - t,
                    ended: now(),
                    notes: ls.failedItems
                      ? [`${ls.failedItems} of ${items.length} items failed; the loop went on`]
                      : [],
                  });
                  state();
                  d.steps[nid] = JSON.stringify(items, null, 2);
                  gathered[g] = results;
                  const gn = f.nodes.find((x) => x.id === g);
                  try {
                    d.steps[g] = await runStep(gn, d);
                  } catch (e) {
                    if (e.stopped) throw e;
                    bad.add(g);
                    failed = true;
                    reason = `${stepOf(g).title} failed: ${e.message}`;
                  }
                  continue;
                }
                if (lr.stop) throw Object.assign(new Error("stopped by you"), { stopped: true });
                const n = ln,
                  s = stepOf(nid);
                if (nid in paired) {
                  // the checking tool of an Improve step: it ran inside that step
                  d.steps[nid] = paired[nid];
                  delete paired[nid];
                  continue;
                }
                const blocked = f.edges.some((e) => e.to === nid && bad.has(e.from));
                if ((o.skip || []).includes(nid) || blocked) {
                  s.status = "skipped";
                  s.error = blocked ? "a step before it failed" : "skipped by you";
                  if (blocked) bad.add(nid);
                  d.steps[nid] = "";
                  state();
                  continue;
                }
                if (d.itemCount) Object.assign(s, { iteration: d.itemIndex, iterations: d.itemCount });
                let out;
                try {
                  out = await runStep(n, d);
                } catch (e) {
                  if (e.stopped) throw e;
                  bad.add(nid);
                  if (!d.itemCount) {
                    failed = true;
                    reason = `${s.title} failed: ${e.message}`;
                  }
                  if (d.itemCount) return e.message;
                  continue;
                }
                if (wants(n) && (!d.itemCount || n.review)) out = await review(n, d, out);
                if (n.type === "decision") d.branches[nid] = stepOf(nid).branches || [];
                d.steps[nid] = out;
                {
                  const ext = /^\s*</.test(out) ? "html" : /^[[{]/.test(String(out).trim()) ? "json" : "txt",
                    rel =
                      resultsDir(id) +
                      "/steps/" +
                      nid +
                      (d.itemCount ? "/items/" + String(d.itemIndex).padStart(3, "0") : "/output") +
                      "." +
                      ext;
                  db.files[rel] = out;
                  d.files[nid] = db.root + "/" + rel;
                  const ss = st.steps.find((x) => x.id === nid);
                  if (ss && !d.itemCount) ss.outputFile = rel;
                }
                if (o.stopAfter === nid) {
                  st.steps
                    .filter((x) => x.status === "pending")
                    .forEach((x) => {
                      x.status = "skipped";
                      x.error = "the run stops after " + s.title;
                    });
                  state();
                  break;
                }
              }
              return "";
            };
            await runNodes(order, d, bad);
          }
        if (failed) final = "failed";
      } catch (e) {
        final = e.stopped ? "stopped" : "failed";
        reason = e.message;
      }
      Object.assign(st, { status: final, error: final === "done" ? "" : reason, ended: now(), review: null });
      st.usage.duration_ms = Date.now() - t0;
      pub(
        "run.usage",
        `Usage: ${st.usage.input_tokens} in · ${st.usage.output_tokens} out · ${st.usage.tool_calls} tools · ${st.usage.model_calls} AI calls`,
        { ...st.usage },
      );
      state();
      pub("run.end", "Flow " + final, { state: final, reason });
      const run = db.runs.find((x) => x.id === id);
      Object.assign(run, { state: final, ended: st.ended, usage: st.usage });
      db.ledger.push({
        at: now(),
        workspace: db.root,
        workflow: "flow:" + f.id,
        step: "flow",
        state: final,
        run_id: id,
        minutes_saved: final === "done" ? st.minutesSaved * st.passes * st.items : 0,
        minutes_each: st.minutesSaved,
        units: st.passes * st.items,
        minutes_from: f.minutesSaved > 0 ? "owner" : "estimate",
        review_minutes:
          final === "done" ? Math.min(st.minutesSaved, f.reviewMinutes || 0) * st.passes * st.items : 0,
        ...st.usage,
      });
      flowLive.delete(id);
      persist();
      setTimeout(() => writeResults(id), 150);
      if (!o.trial) setTimeout(() => afterFlow(f, st, o), 200);
    })();
    return clone(st);
  };
  // triggers (core/triggers.go): start a run for a trigger, with what started it
  const fireTrigger = (f, t, why, vars, chain) => {
    const st = ((db.trig ||= {})[f.id + "/" + t.id] ||= { runs: 0, missed: 0, since: now() });
    const all = { name: t.name || t.id, kind: t.kind, ...vars };
    const inputs = Object.fromEntries(
      Object.entries(t.inputs || {}).map(([k, v]) => [
        k,
        String(v).replace(/\{\{\s*trigger\.([a-z]+)\s*\}\}/g, (_, x) => all[x] ?? ""),
      ]),
    );
    const run = startFlowRun(f, {
      inputs,
      review: "none",
      trigger: { kind: t.kind, id: t.id, name: t.name || t.id, chain, ...(vars.kb ? { kb: vars.kb } : {}) },
    });
    Object.assign(st, {
      runs: (st.runs || 0) + 1,
      lastRun: now(),
      lastRunId: run.id,
      lastStatus: "running",
      lastError: "",
    });
    persist();
    setTimeout(
      () =>
        emit({
          type: "trigger.fired",
          summary: `${f.name}: ${t.name || t.id} (${why})`,
          flow: f.id,
          trigger: t.id,
          run: run.id,
        }),
      50,
    );
    return run;
  };
  // a flow's run ended: the flows that start after it (loops and long chains refused)
  const afterFlow = (f, run, o) => {
    const chain = [...(o.trigger?.chain || []), f.id];
    const status = run.status === "interrupted" ? "stopped" : run.status;
    const output = (run.outputs || []).find((x) => String(x.content || "").trim())?.content || "";
    for (const g of Object.values(db.flows))
      for (const t of g.triggers || []) {
        if (t.kind !== "flow" || !t.enabled || t.after?.flow !== f.id || db.notHere?.[g.id]) continue;
        if (!(t.after.on?.length ? t.after.on : ["done"]).includes(status)) continue;
        const st = ((db.trig ||= {})[g.id + "/" + t.id] ||= { runs: 0, missed: 0, since: now() });
        if (chain.includes(g.id) || chain.length >= 5) {
          st.lastError = chain.includes(g.id)
            ? `skipped: it would loop (${chain.join(" → ")} → ${g.id})`
            : `skipped: a chain runs at most 5 flows (${chain.join(" → ")})`;
          persist();
          continue;
        }
        fireTrigger(
          g,
          t,
          `after ${f.name}: ${status}`,
          { flow: f.id, run: run.id, status, output, error: run.error || "" },
          chain,
        );
      }
  };
  // a knowledge base was indexed or published (core/kbtrigger.go): the flows
  // whose knowledge triggers watch it; a run one started that is still going
  // does not start it again
  const onKnowledge = (kb, event, extra) => {
    const name = (db.kbs || []).find((k) => k.id === kb)?.name || kb;
    for (const g of Object.values(db.flows || {}))
      for (const t of g.triggers || []) {
        if (t.kind !== "knowledge" || !t.enabled || t.knowledge?.kb !== kb || db.notHere?.[g.id]) continue;
        if (!(t.knowledge.on?.length ? t.knowledge.on : ["published"]).includes(event)) continue;
        const st = ((db.trig ||= {})[g.id + "/" + t.id] ||= { runs: 0, missed: 0, since: now() });
        const live = [...flowLive.values()].some(
          ({ st: r }) =>
            r.flowId === g.id &&
            r.status === "running" &&
            r.options?.trigger?.kind === "knowledge" &&
            r.options?.trigger?.kb === kb,
        );
        if (live) {
          st.lastError = "skipped: a run it started is still going, and starting again would loop";
          persist();
          continue;
        }
        fireTrigger(g, t, `${name} ${event}`, { kb, kbname: name, event, ...extra }, []);
      }
  };
  const blobs = new Map(); // attachments, kept in memory for previews
  const runSecrets = new WeakMap(); // run options → secret input values (like FlowRunOptions.Secrets: never in the state)
  const SECRET_MASK = "••••••••";
  const maskSecrets = (f, inputs) =>
    Object.fromEntries(
      Object.entries(inputs || {}).map(([k, v]) => [
        k,
        v && f.inputs.some((i) => i.name === k && i.type === "secret") ? SECRET_MASK : v,
      ]),
    );
  // mirrors core.flowInputValue
  const inputValue = (i, text, files) => {
    const label = i.label || i.name;
    files = [...new Set(files.map((p) => p.trim()).filter(Boolean))];
    for (const p of files)
      if (!(p in db.files) && !p.startsWith(".codegen/attachments/"))
        throw new Error(`${label}: the file ${p} was not found`);
    if (i.type === "secret") {
      if (/[\r\n]/.test(text)) throw new Error(`${label} must be on one line`);
      return text;
    }
    if (!text.trim() && !files.length) {
      text = i.default || "";
      files = i.files || [];
    }
    const t = text.trim();
    if (i.type === "number") {
      if (t && isNaN(Number(t))) throw new Error(`${label} must be a number, not "${t}"`);
      return t;
    }
    if (i.type === "date" || i.type === "datetime") {
      try {
        return resolveDate(i.type, t);
      } catch (e) {
        throw new Error(`${label}: ${e.message}`);
      }
    }
    if (i.type === "boolean") return /^(true|yes|y|1|on)$/i.test(t) ? "true" : "false";
    if (i.type === "multichoice") {
      const ls = text
        .split("\n")
        .map((x) => x.trim())
        .filter(Boolean);
      for (const l of ls)
        if ((i.options || []).length && !i.options.includes(l))
          throw new Error(`${label}: "${l}" is not one of: ${i.options.join(", ")}`);
      return (i.options || []).filter((o) => ls.includes(o)).join("\n");
    }
    if (i.type === "choice") {
      if (t && (i.options || []).length && !i.options.includes(t))
        throw new Error(`${label} must be one of: ${i.options.join(", ")}`);
      return t;
    }
    if (i.type === "file" || i.type === "files") {
      const ps = files.length
        ? files
        : t
            .split("\n")
            .map((x) => x.trim())
            .filter(Boolean);
      if (i.type === "file" && ps.length > 1)
        throw new Error(`${label} takes one file; ${ps.length} were given`);
      return ps.join("\n");
    }
    if (!files.length) return text;
    return t ? text.replace(/\n+$/, "") + "\n\nAttached files:\n- " + files.join("\n- ") : files.join("\n");
  };
  // a knowledge base's documents in the browser preview
  const kbDocs = (kb) =>
    (kb.sources || []).flatMap((x) => {
      const files =
        x.kind === "folder"
          ? Object.keys(db.files).filter(
              (p) => p.startsWith(x.value.replace(/\/$/, "") + "/") && /\.(md|txt|csv)$/.test(p),
            )
          : db.files[x.value] != null
            ? [x.value]
            : [];
      const docs = files.length
        ? files.map((p) => ({ name: p, text: db.files[p] }))
        : [
            {
              name: x.value.replace(/^https?:\/\//, "") + (x.kind === "folder" ? "/README.md" : ""),
              text: `# ${x.value}\n\n(Browser preview: the desktop app shows what was read from ${x.value}.)`,
            },
          ];
      return docs.map((d) => {
        const table = /\.csv$/.test(d.name);
        const lines = d.text.trim().split("\n");
        return {
          ...d,
          title: x.args?.chat
            ? "Conversation: " + x.args.chat
            : x.args?.diagram
              ? "Diagram: " + x.args.diagram
              : d.name,
          kind: table ? "table" : "text",
          bytes: d.text.length,
          ...(table
            ? { table: d.name.split("/").pop().replace(/\W+/g, "_"), rows: lines.length - 1 }
            : { passages: kbPassages(d.name, d.name, d.text).length }),
        };
      });
    });
  // the Knowledge Builder's Gather in the preview (internal/kbbuild)
  const kbBuildFixed = (st) => {
    const budget = Math.min(Math.max(Number(st.budget) || 24000, 1000), 400000);
    const batches = Math.min(Number(st.batches) > 0 ? Number(st.batches) : 4, 50);
    const priority = Object.fromEntries(
      Object.entries(st.priority || {}).filter(([, v]) => v === "high" || v === "low"),
    );
    return { goal: String(st.goal || "").trim(), budget, batches, priority };
  };
  // texts (when given) is filled with each item's words: key → { it, original }
  const kbGather = (ws, sources, kb, texts) => {
    const set = ws.settings;
    const edits = ws.edits || {};
    const textOf = (key, t) => edits[key]?.text || t;
    const tok = (t) => Math.ceil(t.length / 4);
    const stop = new Set(
      "the and for with that this what from are was will should about into which when where how why who all any not but can has have its our your their them they then than there these those does did".split(
        " ",
      ),
    );
    const words = [...new Set(set.goal.toLowerCase().split(/[^a-z0-9_]+/))].filter(
      (w) => w.length > 2 && !stop.has(w),
    );
    const score = (t) => words.reduce((n, w) => n + (t.toLowerCase().includes(w) ? 1 : 0), 0);
    const norm = (t) => t.toLowerCase().split(/\s+/).join(" ");
    const srcOf = (name) =>
      (kb.sources || [])
        .map((x) => ({ key: x.kind + ":" + x.value, p: x.value.replace(/\/$/, "") }))
        .filter((m) => name === m.p || name.startsWith(m.p + "/"))
        .sort((a, b) => b.p.length - a.p.length)[0]?.key || "";
    const seen = new Map();
    const items = [];
    for (const d of kbDocs(kb)) {
      const parts =
        d.kind === "table"
          ? [{ heading: d.title, text: d.text.trim().split("\n").slice(0, 21).join("\n"), kind: "table" }]
          : kbPassages(d.name, d.title, d.text);
      const docItems = parts.map((p0, i) => {
        const key = d.name + "#" + (i + 1);
        const p = { ...p0, text: textOf(key, p0.text) };
        const it = {
          key,
          doc: d.name,
          title: d.title,
          heading: p.heading || "",
          source: srcOf(d.name),
          kind: p.kind,
          type: p.type || "",
          preview: p.text.replace(/\s+/g, " ").slice(0, 320),
          tokens: tok(p.text),
          kept: false,
          reason: "",
          pin: ws.pins[key] || "",
          ...(edits[key]?.text ? { edited: edits[key].by } : {}),
          score: score((p.heading || "") + " " + p.text) + (i === 0 ? 0.5 : 0),
          idx: i,
        };
        if (texts) texts[key] = { it, original: p0.text };
        if (it.pin === "drop") it.reason = "left out by you";
        else if (seen.has(norm(p.text)) && it.pin !== "keep")
          (it.reason = "repeat"), (it.repeatOf = seen.get(norm(p.text)));
        else seen.set(norm(p.text), key);
        return it;
      });
      // with a goal, the parts about nothing in it are left out (the start stays)
      const live = docItems.filter((it) => !it.reason && it.pin !== "keep");
      if (words.length && live.some((it) => (it.idx > 0 && it.score > 0) || it.score > 0.5))
        for (const it of live) if (it.idx > 0 && it.score === 0) it.reason = "not about the goal";
      items.push(...docItems);
    }
    const cap = set.budget * set.batches;
    let used = 0;
    for (const it of items.filter((x) => x.pin === "keep" && x.reason !== "left out by you"))
      (it.kept = true), (it.reason = "kept by you"), (used += it.tokens);
    const w = (it) => ({ high: 3, low: 1 })[set.priority[it.source]] || 2;
    for (const it of items.filter((x) => !x.reason).sort((a, b) => b.score * w(b) - a.score * w(a)))
      if (used + it.tokens <= cap) (it.kept = true), (it.reason = "kept"), (used += it.tokens);
      else it.reason = "did not fit the budget";
    // the person's order: the items it names first, each other one after
    // the item it came after in its source
    if (ws.order?.length) {
      const pos = new Map(ws.order.map((k, i) => [k, i]));
      let last = -1;
      let sub = 0;
      const rank = new Map();
      items.forEach((it) => {
        if (pos.has(it.key)) (last = pos.get(it.key)), (sub = 0), rank.set(it.key, [last, 0]);
        else rank.set(it.key, [last, ++sub]);
      });
      items.sort(
        (a, b) => rank.get(a.key)[0] - rank.get(b.key)[0] || rank.get(a.key)[1] - rank.get(b.key)[1],
      );
    }
    let batch = 1;
    let room = set.budget;
    let planned = 0;
    for (const it of items) {
      delete it.score, delete it.idx;
      if (!it.kept) continue;
      if (it.tokens > room && room < set.budget) (batch += 1), (room = set.budget);
      (it.batch = batch), (room -= it.tokens), (planned = batch);
    }
    const sums = [
      ...sources,
      ...(items.some((x) => !x.source) ? [{ key: "", label: "Other documents", kind: "other" }] : []),
    ].map((src) => {
      const mine = items.filter((x) => x.source === src.key);
      return {
        ...src,
        priority: set.priority[src.key] || "normal",
        items: mine.length,
        kept: mine.filter((x) => x.kept).length,
        tokens: mine.reduce((n, x) => n + x.tokens, 0),
        keptTokens: mine.filter((x) => x.kept).reduce((n, x) => n + x.tokens, 0),
      };
    });
    const count = (r) => items.filter((x) => x.reason === r).length;
    const present = new Set(items.map((x) => x.key));
    const conflicts = (ws.conflicts || [])
      .map((c) => ({ ...c, sides: c.sides.filter((sd) => present.has(sd.key)) }))
      .filter((c) => c.sides.length >= 2);
    for (const c of conflicts)
      if (!c.choice)
        for (const sd of c.sides) {
          const it = items.find((x) => x.key === sd.key);
          it.conflict ||= c.id;
        }
    const lost = Object.entries(edits)
      .filter(([k, e]) => e.text && !present.has(k))
      .map(([k, e]) => ({ key: k, doc: e.doc, title: e.title, heading: e.heading || "", text: e.text }));
    return {
      settings: set,
      focus: words,
      total: items.reduce((n, x) => n + x.tokens, 0),
      used,
      cap,
      planned,
      items,
      sources: sums,
      counts: {
        kept: count("kept"),
        keptByYou: count("kept by you"),
        repeat: count("repeat"),
        offTopic: count("not about the goal"),
        overBudget: count("did not fit the budget"),
        leftByYou: count("left out by you"),
        edited: items.filter((x) => x.edited).length,
        conflicts: conflicts.filter((c) => !c.choice).length,
      },
      conflicts,
      ...(lost.length ? { lost } : {}),
    };
  };
  // Structure in the preview (internal/kbbuild structure.go): the same
  // plan, a few rules for the AI's types, entries written from the
  // templates' headings, and the preview's rough checks
  const KB_TYPE = Object.fromEntries(KB_ENTRY_TYPES.map((t) => [t.name, t]));
  const KB_GUESS = {
    capability: "concept",
    "sub-capability": "concept",
    entity: "concept",
    rule: "business-rule",
    role: "concept",
    metric: "concept",
    glossary: "term",
    component: "system",
    api: "interface",
    "data-model": "data-dictionary",
    integration: "system",
    config: "reference",
    troubleshooting: "runbook",
    convention: "policy",
  };
  const kbGuess = (it) =>
    KB_TYPE[it.type]
      ? { type: it.type, sure: 50, by: "guess" }
      : KB_GUESS[it.type]
        ? { type: KB_GUESS[it.type], sure: 40, by: "guess" }
        : it.kind === "table"
          ? { type: "reference", sure: 40, by: "guess" }
          : { type: it.kind === "technical" ? "system" : "concept", sure: 15, by: "guess" };
  const kbClassOf = (ws, it) => (ws.classes?.[it.key]?.type ? ws.classes[it.key] : kbGuess(it));
  const kbWords = (t) => (String(t).match(/\S+/g) || []).length;
  const kbHash = (t) => {
    let h = 5381;
    for (let i = 0; i < t.length; i++) h = ((h << 5) + h + t.charCodeAt(i)) >>> 0;
    return h.toString(16).padStart(8, "0");
  };
  const kbPieces = (text, parts) => {
    if (parts <= 1) return [text];
    const words = text.split(/\s+/).filter(Boolean);
    const each = Math.ceil(words.length / parts);
    return Array.from({ length: parts }, (_, i) => words.slice(i * each, (i + 1) * each).join(" ")).filter(
      Boolean,
    );
  };
  const kbPlanText = (p, text) =>
    p.items.map((k) => (p.parts > 1 ? kbPieces(text(k), p.parts)[p.part - 1] || "" : text(k))).join("\n\n");
  const kbNamed = (ps) => {
    const ids = {};
    const titles = {};
    for (const p of ps) {
      let id = "e" + kbHash(p.type + "\n" + p.items.join("\n") + "\n" + (p.part || 0));
      if (ids[id]) id += "-" + (ids[id] + 1);
      ids[id] = (ids[id] || 0) + 1;
      p.id = id;
      p.title = String(p.title || "").trim() || "Untitled";
      const k = p.title.toLowerCase();
      if (titles[k]) p.title += ` (${titles[k] + 1})`;
      titles[k] = (titles[k] || 0) + 1;
    }
    return ps;
  };
  const kbTitleOf = (it) => (it.heading || "").split("›").pop().trim() || it.title;
  const kbPlanEntries = (ws, kept, text) => {
    const across = ws.group === "type";
    if (across) {
      // each type's passages together, types in the order first seen
      const first = {};
      kept.forEach((it, i) => (first[kbClassOf(ws, it).type] ??= i));
      kept = [...kept].sort((a, b) => first[kbClassOf(ws, a).type] - first[kbClassOf(ws, b).type]);
    }
    const out = [];
    let cur = null;
    let n = 0;
    for (const it of kept) {
      const c = kbClassOf(ws, it);
      const w = kbWords(text(it.key));
      if (w > 600) {
        if (cur) out.push(cur), (cur = null);
        const parts = Math.ceil(w / 400);
        for (let p = 1; p <= parts; p++)
          out.push({
            title: `${kbTitleOf(it)} (${p} of ${parts})`,
            type: c.type,
            items: [it.key],
            part: p,
            parts,
          });
        continue;
      }
      if (cur && cur.type === c.type && (across || cur.doc === it.doc) && n + w <= 400) {
        cur.items.push(it.key);
        n += w;
        continue;
      }
      if (cur) out.push(cur);
      cur = { title: kbTitleOf(it), type: c.type, items: [it.key], doc: it.doc };
      n = w;
    }
    if (cur) out.push(cur);
    return kbNamed(out.map(({ doc: _d, ...p }) => p));
  };
  const kbCarry = (plan, before) => {
    const old = Object.fromEntries((before || []).map((p) => [p.id, p]));
    let next = Math.max(0, ...(before || []).map((p) => p.num || 0));
    const used = new Set();
    for (const p of plan) {
      const o = old[p.id];
      if (o?.num && !used.has(o.num)) (p.num = o.num), used.add(o.num);
      else p.num = 0;
      if (o?.markdown) {
        Object.assign(p, { markdown: o.markdown, stamp: o.stamp, by: o.by, written: o.written });
        if (o.versions?.length) p.versions = o.versions;
        if (o.title !== p.title) p.markdown = p.markdown.replace(/^title:.*$/m, "title: " + p.title);
      } else for (const k of ["markdown", "stamp", "by", "written"]) delete p[k];
    }
    for (const p of plan) if (!p.num) p.num = ++next;
    return plan;
  };
  // kbDiagramWrite: a diagram's document beside its picture, read as a
  // source of the knowledge base (core kbDiagramWrite)
  const DIAGRAM_KIND = {
    sequence: "Sequence diagram",
    activity: "Activity diagram or flowchart",
    process: "Business process",
    architecture: "Architecture or components",
    data: "Data model",
    state: "State diagram",
    org: "Organisation or roles",
    screen: "Screen or form",
    other: "Another picture",
  };
  const kbDiagramWrite = async (id, d) => {
    const done = (d.questions || []).filter((q) => q.a);
    const open = (d.questions || []).filter((q) => !q.a);
    db.files[d.file] =
      `# ${d.title}\n\n![${d.title}](${d.image.split("/").pop()})\n\n` +
      (DIAGRAM_KIND[d.kind] ? `Kind: ${DIAGRAM_KIND[d.kind]}\n\n` : "") +
      d.text.replace(/^(#{1,5})(\s)/gm, "#$1$2") +
      "\n" +
      (done.length ? "\n## Clarified\n\n" + done.map((q) => `- **${q.q}** ${q.a}\n`).join("") : "") +
      (open.length ? "\n## Open questions\n\n" + open.map((q) => `- ${q.q}\n`).join("") : "");
    const kb = (db.kbs || []).find((k) => k.id === id);
    const sources = (kb.sources || []).filter((x) => x.value !== d.file);
    sources.push({ kind: "file", value: d.file, args: { diagram: d.title } });
    await api.SaveKnowledgeBase({ ...kb, sources });
    persist();
    await api.IndexKnowledgeBase(id);
    return api.KnowledgeBuild(id);
  };
  // the words an entry had become a version (core kbbuild.Plan.Rewrite)
  const kbRewrite = (p, markdown, stamp, by) => {
    if (p.markdown && p.markdown.trim() !== markdown.trim())
      p.versions = [...(p.versions || []), { text: p.markdown, by: p.by, at: p.written }].slice(-10);
    Object.assign(p, { markdown, stamp, by, written: now() });
  };
  const kbStructure = (ws, g, text) => {
    const at = Object.fromEntries(g.items.map((it) => [it.key, it]));
    const inEntry = {};
    for (const p of ws.entries || []) for (const k of p.items) inEntry[k] ||= p.id;
    const items = [];
    const packs = {};
    let unsure = 0;
    for (const it of g.items.filter((x) => x.kept)) {
      const c = kbClassOf(ws, it);
      const pack = KB_TYPE[c.type]?.pack || "";
      items.push({
        key: it.key,
        type: c.type,
        pack,
        sure: c.sure,
        by: c.by,
        ...(inEntry[it.key] ? { entry: inEntry[it.key] } : {}),
      });
      packs[pack] = (packs[pack] || 0) + 1;
      if (c.by !== "you" && c.sure < 60) unsure++;
    }
    let written = 0;
    let blocked = 0;
    const entries = (ws.entries || []).map((p) => {
      const live = p.items.every((k) => at[k]?.kept);
      const v = {
        ...p,
        pack: KB_TYPE[p.type]?.pack || "",
        kind: KB_TYPE[p.type]?.pack === "technical" || p.type === "runbook" ? "technical" : "business",
        words: kbWords(kbPlanText(p, text)),
        stale: !live,
        problems: [],
        block: false,
        sources: [...new Set(p.items.map((k) => at[k]?.title).filter(Boolean))],
      };
      if (p.markdown) {
        written++;
        v.stale = !live || kbStamp(kbPlanText(p, text)) !== p.stamp;
        v.problems = mockEntryChecks(p.markdown).problems;
        v.block = v.problems.some((x) => x.block);
        v.words = kbWords(p.markdown.replace(/^---[\s\S]*?---/, ""));
        if (v.block) blocked++;
      }
      return v;
    });
    return {
      types: KB_ENTRY_TYPES,
      items,
      entries,
      packs,
      unsure,
      unplaced: items.filter((x) => !x.entry).map((x) => x.key),
      written,
      blocked,
    };
  };
  // an entry written from its template's headings and its passages
  const kbWriteEntry = (p, passages, sources) => {
    const t = KB_TYPE[p.type];
    const sentences = passages.match(/[^.!?]+[.!?]+/g) || [passages];
    const body = t.headings
      .filter((h) => !h.endsWith("(optional)"))
      .map((h, i) =>
        h === "Summary"
          ? `## Summary\n${sentences[0].trim()}`
          : h === "Sources"
            ? `## Sources\n${sources.join("; ") || "The knowledge base"}`
            : i === 1
              ? `## ${h}\n${passages.trim()}`
              : `## ${h}\nNot stated in source.`,
      )
      .join("\n\n");
    const tags = [...new Set((p.title.toLowerCase().match(/[a-z]{4,}/g) || ["knowledge"]).slice(0, 3))];
    return `---\nid: new-${p.num}\ntitle: ${p.title}\ntype: ${p.type}\nstatus: draft\nowner: unassigned\ntags: [${tags.join(", ")}]\nupdated: ${new Date().toISOString().slice(0, 10)}\nsource: ${sources[0] || "The knowledge base"}\n---\n\n${body}\n`;
  };
  // a passage's words as they are, named so a change made from them is
  // refused once they changed (core: a hash; here, the words' length and ends)
  const kbStamp = (t) => `${t.length}:${t.slice(0, 12)}:${t.slice(-12)}`;
  async function kbShape$(id) {
    const st = await api.KnowledgeBuild(id);
    if (!st.gathered) throw new Error("index this knowledge base first");
    const texts = {};
    const ws = db.kbBuild[id];
    const kb = db.kbs.find((k) => k.id === id);
    const g = kbGather(ws, st.sources, kb, texts);
    const text = (k) => ws.edits?.[k]?.text || texts[k].original;
    return { ws, g, texts, text };
  }
  function kbSetEdit(ws, x, text, by, note) {
    ws.edits ||= {};
    const e = (ws.edits[x.it.key] ||= { text: "", by: "", versions: [] });
    const cur = e.text || x.original;
    if (cur.trim() === text.trim()) return;
    e.versions = [...(e.versions || []), { text: cur, by: e.text ? e.by : "source", at: now() }].slice(-10);
    Object.assign(e, {
      doc: x.it.doc,
      title: x.it.title,
      heading: x.it.heading,
      at: now(),
      by,
      note: note || "",
    });
    e.text = text.trim() === x.original.trim() ? "" : text;
    if (!e.text) (e.by = ""), (e.note = "");
  }
  // condenseParts: the documents Condense does one by one, a document with
  // three or more "##" headings in sections (core kbcondense.go splitSections)
  const condenseParts = (docs) => {
    const out = [];
    for (const d of docs) {
      const secs = String(d.text || "").split(/\n(?=## )/);
      if (secs.filter((x) => x.startsWith("## ")).length < 3) {
        out.push(d);
        continue;
      }
      let part = 0;
      for (const sec of secs) {
        const head = sec.startsWith("## ") ? sec.split("\n")[0].slice(3).trim() : "start";
        part++;
        out.push({
          name:
            d.name +
            "#" +
            head
              .toLowerCase()
              .replace(/[^a-z0-9]+/g, "-")
              .replace(/^-|-$/g, ""),
          title: d.title + " › " + head,
          text: sec,
          doc: d.name,
          part,
        });
      }
    }
    return out;
  };
  // a sample page tree for Prepare for Confluence
  const mockConfluencePages = () => [
    {
      id: "refunds",
      title: "Refunds",
      kind: "business",
      type: "capability",
      domain: "Payments",
      purpose: "Give customers their money back for orders they return.",
      keywords: ["refund", "money back", "return"],
    },
    {
      id: "refund-request",
      title: "Refund request",
      parent: "refunds",
      kind: "business",
      type: "entity",
      domain: "Payments",
      purpose: "A customer's ask for money back, and its rules.",
      keywords: ["claim", "refund request"],
      missing: ["FIN-7"],
    },
    {
      id: "refund-approval",
      title: "Refund approval",
      parent: "refunds",
      kind: "business",
      type: "sub-capability",
      domain: "Payments",
      purpose: "Who approves which refunds.",
      keywords: ["approval", "finance"],
    },
    {
      id: "billing-platform",
      title: "Billing platform",
      kind: "technical",
      type: "system",
      domain: "Billing platform",
      purpose: "Bills customers and pays refunds.",
      keywords: ["billing"],
      implements: ["refunds"],
    },
    {
      id: "refund-service",
      title: "Refund service",
      parent: "billing-platform",
      kind: "technical",
      type: "component",
      domain: "Billing platform",
      purpose: "Creates and pays refunds.",
      keywords: ["refund api"],
      implements: ["refunds"],
    },
  ];
  const kindWord = { business: "Business", technical: "Technical" };
  const mdLink = (p) => `[${p.title}](${p.id}.md)`;
  const mockMasterIndex = (t) => {
    const top = (k) => t.pages.filter((p) => !p.parent && p.kind === k);
    const kids = (id) => t.pages.filter((p) => p.parent === id);
    const by = (id) => t.pages.filter((p) => (p.implements || []).includes(id));
    let md = `# ${t.name}: knowledge index\n\nStart here. Each business capability and each technical system has a page; the pages under it hold its sub-capabilities, business entities or components, and their rules and details are sections of those pages.\n\n`;
    if (top("business").length)
      md +=
        "## Business capabilities\n\n| Capability | Domain | Purpose | Key terms | Sub-capabilities and entities | Implemented by |\n|---|---|---|---|---|---|\n" +
        top("business")
          .map(
            (p) =>
              `| ${mdLink(p)} | ${p.domain} | ${p.purpose} | ${p.keywords.join(", ")} | ${kids(p.id).map(mdLink).join(", ")} | ${by(p.id).map(mdLink).join(", ")} |`,
          )
          .join("\n") +
        "\n\n";
    if (top("technical").length)
      md +=
        "## Technical systems\n\n| System | Purpose | Key terms | Components | Implements |\n|---|---|---|---|---|\n" +
        top("technical")
          .map(
            (p) =>
              `| ${mdLink(p)} | ${p.purpose} | ${p.keywords.join(", ")} | ${kids(p.id).map(mdLink).join(", ")} | ${(
                p.implements || []
              )
                .map((i) => t.pages.find((q) => q.id === i))
                .filter(Boolean)
                .map(mdLink)
                .join(", ")} |`,
          )
          .join("\n") +
        "\n";
    return md;
  };
  const mockPageMarkdown = (t, p) => {
    if (!p) return "";
    const parent = t.pages.find((q) => q.id === p.parent);
    const secs =
      p.kind === "business"
        ? [
            ["Definition", "entity", "What it is."],
            ["Refund within 30 days", "rule", "The 30-day limit."],
          ]
        : [
            ["Purpose", "component", "What it does."],
            ["Interfaces", "api", "Its endpoints."],
          ];
    return (
      `# ${p.title}\n\n<!-- kb-index -->\n| Page property | Value |\n|---|---|\n| Kind | ${kindWord[p.kind]} |\n| Type | ${p.type} |\n` +
      (parent ? `| Part of | ${mdLink(parent)} |\n` : "") +
      `| Purpose | ${p.purpose} |\n| Key terms | ${p.keywords.join(", ")} |\n\n**On this page**\n\n| Section | Kind | Type | Summary | Keywords |\n|---|---|---|---|---|\n` +
      secs
        .map(
          ([h, ty, sum]) =>
            `| [${h}](#${h.toLowerCase().replace(/ /g, "-")}) | ${kindWord[p.kind]} | ${ty} | ${sum} | |`,
        )
        .join("\n") +
      `\n<!-- /kb-index -->\n\n` +
      (p.kind === "business"
        ? `## Definition\n<!-- kb: business entity -->\n${p.purpose}\n\n## Refund within 30 days\n<!-- kb: business rule -->\n**Rule:** A customer must ask within 30 days of delivery.\n**Applies when:** the order was delivered.\n**Exceptions:** Gift cards are never refunded.\n`
        : "## Purpose\n<!-- kb: technical component -->\n" +
          p.purpose +
          "\n\n## Interfaces\n<!-- kb: technical api -->\n| Method | Path | What it does |\n|---|---|---|\n| POST | `/v1/refunds` | Creates a refund |\n")
    );
  };
  const mockStorage = (md) =>
    md
      .replace(/<!--[\s\S]*?-->/g, "")
      .replace(/^# .*\n/, "")
      .replace(
        /^## (.*)$/gm,
        (m, h) =>
          `<h2><ac:structured-macro ac:name="anchor"><ac:parameter ac:name="">${h.toLowerCase().replace(/ /g, "-")}</ac:parameter></ac:structured-macro>${h}</h2>`,
      )
      .trim();
  // mockKind: a passage's kind and type (core kbskill classifies by a
  // marker, else by its words; the preview guesses roughly)
  const mockKind = (t) => {
    const m = t.match(/<!--\s*kb:\s*(business|technical)\s+([a-z-]+)/);
    if (m) return { kind: m[1], type: m[2] };
    if (/```|`[^`]+`|\b(api|endpoint|table|column|config|deploy|service|server|json|sql)\b/i.test(t))
      return {
        kind: "technical",
        type: /\b(GET|POST|PUT|DELETE)\s+\/|endpoint/i.test(t) ? "api" : "reference",
      };
    return {
      kind: "business",
      type: /\b(must|never|always|within \d+|only if)\b/i.test(t) ? "rule" : "concept",
    };
  };
  const kbPassages = (name, title, text) => {
    const out = [],
      heads = [];
    let cur = [];
    const flush = () => {
      const t = cur.join("\n").trim();
      if (t) out.push({ name, title, heading: heads.map((h) => h[1]).join(" › "), text: t, ...mockKind(t) });
      cur = [];
    };
    let fence = false;
    for (const l of text.split("\n")) {
      if (/^```/.test(l)) fence = !fence;
      const m = !fence && l.match(/^(#{1,6})\s+(.*)$/);
      if (m) {
        flush();
        while (heads.length && heads[heads.length - 1][0] >= m[1].length) heads.pop();
        heads.push([m[1].length, m[2].trim()]);
      } else cur.push(l);
    }
    flush();
    return out;
  };
  const api = {
    ...dashboardMethods(db, persist), // mock/dashboards.js
    ...kbSectionMethods(db, persist, wait), // mock/kbsections.js
    kind: "mock",
    on(cb) {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    // the browser preview has every feature; ?features=chats,askai (or
    // "none") previews a build with only those (internal/features)
    async Features() {
      const all = [
        { id: "dashboards", label: "Dashboards" },
        { id: "knowledge", label: "Knowledge base creation" },
        { id: "chats", label: "Chats" },
        { id: "askai", label: "Ask AI" },
        { id: "automate", label: "Automate this as a flow" },
        { id: "aidesigner", label: "AI Flow Designer" },
      ];
      const want =
        typeof location === "undefined" ? null : new URLSearchParams(location.search).get("features");
      const on =
        want == null
          ? all.map((f) => f.id)
          : all.map((f) => f.id).filter((id) => want.split(",").includes(id));
      const name =
        want == null
          ? "Development"
          : on.length === all.length
            ? "Owner edition"
            : on.length
              ? "Custom"
              : "Core";
      return { name, on, all, signed: false, problem: "", commit: "" };
    },
    async Info() {
      return {
        version: "0.1.0-mock",
        workspace: db.root,
        agent,
        model: "",
        hasToken: false,
        storeDir: "~/Library/Application Support/codegen",
        node: "/usr/local/bin/node",
        agents: [
          {
            name: "claude",
            label: "Claude Code",
            available: true,
            path: "/usr/local/bin/claude",
            version: "2.1.0 (Claude Code)",
            billing: "usd",
          },
          {
            name: "copilot",
            label: "GitHub Copilot CLI",
            available: true,
            path: "/usr/local/bin/copilot",
            version: "0.0.354",
            billing: "premium",
          },
          {
            name: "mock",
            label: "Mock agent (no CLI)",
            available: true,
            version: "scripted",
            billing: "usd",
          },
        ],
        languages: {
          Java: ["Maven", "Gradle"],
          Kotlin: ["Gradle"],
          TypeScript: ["npm", "pnpm"],
          Python: ["uv", "pip"],
          "C#": ["dotnet"],
          Go: ["go"],
        },
        langOrder: ["Java", "Kotlin", "TypeScript", "Python", "C#", "Go"],
        runtimes: RUNTIMES,
      };
    },
    async DetectCredentials() {
      await wait(700);
      return [
        {
          id: "env-copilot",
          provider: "copilot",
          label: "COPILOT_GITHUB_TOKEN",
          where: "environment variable",
          found: false,
        },
        {
          id: "env-gh",
          provider: "copilot",
          label: "GH_TOKEN / GITHUB_TOKEN",
          where: "environment variable",
          found: false,
        },
        {
          id: "copilot-cli",
          provider: "copilot",
          label: "Copilot CLI login",
          where: "~/.copilot/config.json · keychain",
          found: true,
          who: "signed in with `copilot`",
        },
        {
          id: "gh-cli",
          provider: "copilot",
          label: "GitHub CLI",
          where: "gh auth token · github.com",
          found: true,
          who: "signed in as octo-dev",
          warn: "OAuth token: works for Copilot only if your org allows the GitHub CLI app",
        },
        {
          id: "env-anthropic",
          provider: "claude",
          label: "ANTHROPIC_API_KEY / CLAUDE_CODE_OAUTH_TOKEN",
          where: "environment variable",
          found: false,
        },
        {
          id: "claude-cli",
          provider: "claude",
          label: "Claude Code login",
          where: "~/.claude · keychain",
          found: true,
          who: "signed in with `claude` (keychain)",
        },
      ];
    },
    async SetCopilotWeb(w) {
      if (w?.mode === "sites" && !(w.sites || []).length)
        throw new Error("name at least one site, or choose no web access");
      db.copilotWeb = w;
      persist();
    },
    async SetAgent(name, token) {
      if (!["claude", "copilot", "mock"].includes(name)) throw new Error(`unknown agent "${name}"`);
      if (name === "copilot" && token?.startsWith("ghp_"))
        throw new Error(
          "the Copilot CLI rejects classic tokens (ghp_…); create a fine-grained token (github_pat_…) with the “Copilot Requests” permission",
        );
      agent = name;
    },
    async ClearToken() {},
    async OpenWorkspace(path) {
      if (!path?.trim()) throw new Error("enter a folder");
      if (/(^|\/)\.flowwright(\/|$)/.test(path.trim()))
        throw new Error(
          `${path.trim()} is inside Flow Studio's own folder (~/.flowwright). Open your project's folder instead.`,
        );
      if (path !== db.root) db.root = path.trim();
      db.storage ||= {};
      const fresh = !db.storage[db.root]; // the demo folder counts as one with files
      if (fresh && db.root !== "~/src/orders-service") db.storage[db.root] = "local"; // always
      persist();
      return { ...wsState(), fresh: fresh && db.root !== "~/src/orders-service" };
    },
    // the preview's new window is a new tab on that folder (windows.js)
    async OpenNewWindow(folder) {
      const q = folder ? "?folder=" + encodeURIComponent(folder) : "?newwindow=1";
      window.open(location.pathname + q, "_blank");
      return { focused: false, name: folder ? folder.split("/").pop() : "" };
    },
    async ChooseFolder() {
      return "";
    },
    async SetStorage(mode) {
      if (mode !== "local")
        throw new Error("Flow Studio keeps its working files in ~/.flowwright, never in your project");
      (db.storage ||= {})[db.root] = mode;
      persist();
      return wsState();
    },
    async PickFolder() {
      return wsState();
    },
    async Workspace() {
      return wsState();
    },
    async SpecKitInfo() {
      return skInfo();
    },
    async SpecProjects() {
      return mockProjects();
    },
    async SwitchSpecProject(name) {
      name = (name || "").trim();
      if (!Object.keys(db.files).some((f) => f.startsWith((name ? name + "/" : "") + ".specify/")))
        throw new Error(
          `${name || "the top folder"} has no Spec Kit project yet: set it up on Spec workflow › Input`,
        );
      selectProject(name);
      return wsState();
    },
    async SpecFolders() {
      const tops = new Set(
        Object.keys(db.files)
          .filter((f) => f.includes("/") && !f.startsWith("."))
          .map((f) => f.split("/")[0]),
      );
      const has = (d) => Object.keys(db.files).some((f) => f.startsWith((d ? d + "/" : "") + ".specify/"));
      const out = has("") ? [] : [{ name: ".", label: "this workspace's own folder", entries: tops.size }];
      for (const d of [...tops].sort())
        if (/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(d) && !has(d))
          out.push({
            name: d,
            label: d + "/",
            entries: Object.keys(db.files).filter((f) => f.startsWith(d + "/")).length,
          });
      return out;
    },
    async DownloadSpecKit(force) {
      if (force || !db.speckitAvailable) skDownload();
      return skInfo();
    },
    async InitSpecKit(project, integration) {
      if (!db.speckitAvailable) await skDownload();
      await wait(400);
      integration ||= "claude";
      project = (project || "").trim().replace(/^\/+|\/+$/g, "");
      project = project === "." ? "" : project || db.profile.specProject || "";
      if (project && !/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(project))
        throw new Error(
          `"${project}" is not a good project folder name: use letters, digits, - . _ (e.g. orders-service)`,
        );
      selectProject(project);
      const P = pd();
      const res = { version: "1.4.0", integration, created: [], updated: [], kept: [] };
      for (const f0 of [...SK_CORE, ...SK_STEPS.map((s) => `${skDir(integration)}/speckit-${s}/SKILL.md`)]) {
        const f = P + f0;
        if (f in db.files) {
          res.kept.push(f);
          continue;
        }
        db.files[f] = f.endsWith("constitution.md")
          ? "# [PROJECT_NAME] Constitution\n\n(Browser preview: the real file comes from the Spec Kit downloaded on your computer.)\n"
          : f.endsWith(".sh")
            ? "#!/usr/bin/env bash\n# Spec Kit script (preview)\n"
            : `# ${f.split("/").slice(-2).join("/")} (Spec Kit 1.4.0, preview)\n`;
        res.created.push(f);
      }
      const prev = db.files[P + ".specify/integration.json"]
        ? JSON.parse(db.files[P + ".specify/integration.json"])
        : { installed_integrations: [] };
      const inst = [...new Set([...(prev.installed_integrations || []), integration])];
      db.files[P + ".specify/integration.json"] = JSON.stringify(
        {
          version: "1.4.0",
          integration_state_schema: 1,
          installed_integrations: inst,
          integration,
          default_integration: integration,
        },
        null,
        2,
      );
      db.files[P + ".specify/init-options.json"] = JSON.stringify(
        { ai: integration, integration, script: "sh", speckit_version: "1.4.0" },
        null,
        2,
      );
      const context = writeAgentContext();
      persist();
      return { ...res, context, info: skInfo() };
    },
    async ExportProjectZip(withContext) {
      await wait(300);
      const P = pd(),
        skip = /(^|\/)(node_modules|target|build|dist|\.git)\//;
      let names = Object.keys(db.files).filter(
        (f) => (P ? f.startsWith(P) : !f.startsWith(".codegen/runs/")) && !skip.test(f),
      );
      if (P && withContext) {
        const sel = new Set([...db.profile.global, ...db.profile.project]);
        for (const l of libraries().filter((x) => sel.has(x.id)))
          names.push(
            ...Object.keys(db.files).filter((f) => f === l.path || (l.dir && f.startsWith(l.dir + "/"))),
          );
        names.push(
          ...Object.keys(db.files).filter((f) => f.startsWith(".codegen/rules/")),
          ...Object.values(db.profile.diagrams || {}).filter((f) => f in db.files),
        );
      }
      names = [...new Set(names)].sort();
      const enc = new TextEncoder(),
        entries = names.map((n) => ({ name: n, data: enc.encode(String(db.files[n])) }));
      const blob = new Blob([zipStore(entries)], { type: "application/zip" }),
        name =
          (db.profile.specProject || db.root.split("/").pop()) +
          "-" +
          new Date()
            .toISOString()
            .slice(0, 16)
            .replace(/[-:T]/g, "")
            .replace(/^(\d{8})/, "$1-") +
          ".zip";
      const a = document.createElement("a");
      a.href = URL.createObjectURL(blob);
      a.download = name;
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 2000);
      return {
        path: name + " (browser download)",
        name,
        files: entries.length,
        bytes: entries.reduce((n, e) => n + e.data.length, 0),
        skipped: [],
      };
    },
    async SaveProfile(p) {
      db.profile = clone(p);
      persist();
    },
    async BuildRules(section, mode) {
      await wait(300);
      return mode === "bulk"
        ? "Bulk load: rewrote 2 file(s) in .codegen/rules."
        : "Incremental: 1 file(s) updated, 1 unchanged.";
    },
    async SaveRulesDoc(format, content) {
      const name = { md: "rules.md", html: "rules.html" }[format];
      if (!name) throw new Error(`unknown rules format "${format}" (want md or html)`);
      const rel = ".codegen/rules/" + name;
      db.files[rel] = content;
      persist();
      emit({
        type: "workspace.files",
        summary: "1 file(s) changed",
        changes: [{ path: rel, op: "modified" }],
      });
      return rel;
    },
    async RenderPlantUML() {
      // the desktop app runs PlantUML on this computer; the browser preview cannot
      throw new Error(
        "the browser preview cannot run PlantUML; the desktop app draws it with PlantUML on your computer",
      );
    },
    async ListFiles() {
      return Object.keys(db.files).sort();
    },
    async ReadFile(rel) {
      if (!(rel in db.files)) throw new Error(`open ${rel}: no such file or directory`);
      return db.files[rel];
    },
    async SetDiagram(kind, rel) {
      db.profile.diagrams ||= {};
      if (rel) db.profile.diagrams[kind] = rel;
      else delete db.profile.diagrams[kind];
      persist();
    },
    async PickDiagram() {
      return "";
    },
    async SaveTextFile() {
      return "";
    },
    // the preview picks files with the page's own input (store.js openText)
    async OpenTextFile() {
      return null;
    },
    async Compile() {
      const javaFiles = Object.keys(db.files).filter(
        (p) => p.endsWith(".java") && p.includes("/main/"),
      ).length;
      const lines = [
        "[INFO] Scanning for projects...",
        "[INFO] Building orders-service 0.1.0",
        "[INFO] --- compiler:3.13.0:compile (default-compile) ---",
        `[INFO] Compiling ${javaFiles} source files with javac [release 21]`,
        "[INFO] BUILD SUCCESS",
      ];
      emit({ type: "build.start", summary: "./mvnw -q -B compile" });
      for (const l of lines) {
        await wait(300);
        emit({ type: "build.line", summary: l });
      }
      emit({ type: "build.end", summary: "ok", ok: true });
      return { ok: true, command: "./mvnw -q -B compile", output: lines.join("\n") };
    },
    async Metrics() {
      return api.MetricsIn({});
    },
    // Metrics' return on investment: the rates (core.ValueSettings)
    async MetricsValue() {
      return { hourlyRate: 0, currency: "USD", premiumPrice: 0.04, usdRate: 1, ...(db.metricsValue || {}) };
    },
    async SaveMetricsValue(v) {
      const c = String(v.currency || "").toUpperCase();
      if (!/^[A-Z]{3}$/.test(c))
        throw new Error("give the currency as a three-letter code, such as USD, EUR or INR");
      if (v.hourlyRate < 0) throw new Error("the hourly rate must be between 0 and 100,000");
      db.metricsValue = { ...v, currency: c, usdRate: c === "USD" ? 1 : v.usdRate || 1 };
      return api.MetricsValue();
    },
    // what one run added to hours saved, and how (History)
    async RunHoursSaved(id) {
      const rows = await api.MetricsRows({});
      const r = [...rows].reverse().find((x) => x.runId === id);
      return r
        ? {
            found: true,
            ask: r.source === "ask",
            hours: r.hours,
            review: r.reviewHours,
            how: r.hoursHow,
            from: r.hoursFrom,
          }
        : { found: false };
    },
    // the window day by day (week by week past 62 days), as the Go side does
    // Activity › Metrics' rows: the ledger, plus (browser preview only) a
    // month of made-up use so the explorer has something to show
    async MetricsRowsPacked(r = {}) {
      return packRows(await this.MetricsRows(r), PACKED_COLS);
    },
    async MetricsRows(r = {}) {
      const from = r.from ? Date.parse(r.from) : -Infinity,
        to = r.to ? Date.parse(r.to) : Infinity;
      const done = {};
      const rows = [...db.ledger, ...demoUsage()]
        .sort((a, b) => a.at.localeCompare(b.at))
        .map((e) => {
          const source = sourceOf(e);
          let hours = 0,
            reviewHours = 0,
            hoursHow = "0 h: only flows, approved spec workflow steps and reported Ask AI answers count",
            hoursFrom = "";
          if (source === "ask") {
            const m = db.selfReports?.[e.run_id];
            hoursHow = m
              ? `${m} min = ${+(m / 60).toFixed(2)} h, as the person who asked reported it`
              : "0 h: not reported as saving time";
            if (m) [hours, hoursFrom] = [m / 60, "self"];
          } else if (source === "flows") {
            hours = (e.minutes_saved || 0) / 60;
            reviewHours = (e.review_minutes || 0) / 60;
            hoursHow = mockHoursHow(e);
            hoursFrom = e.minutes_from || "";
          } else if (source === "workflow") {
            const k = e.workspace + "|" + (e.workflow || "") + "|" + e.step;
            hoursHow =
              e.state === "done"
                ? cap(e.step) + " approved again: counted once, at its first approval"
                : "not approved: 0 h";
            if (e.state === "done" && !done[k]) {
              hours = done[k] = stepHrs()[e.step] || 0;
              hoursHow = `${cap(e.step)} approved for the first time: ${hours} h, from the spec workflow's table`;
              hoursFrom = "step";
            }
          }
          return {
            at: e.at,
            runId: e.run_id || "",
            reviewHours,
            hoursHow,
            hoursFrom,
            source,
            name: String(e.workflow || "default").replace(/^(flow|chat):/, ""),
            step: e.step,
            project: String(e.workspace || "")
              .split("/")
              .pop(),
            workspace: e.workspace,
            agent: e.agent || "claude",
            model: e.model || "",
            state: e.state,
            in: e.input_tokens || 0,
            out: e.output_tokens || 0,
            cached: e.cached_tokens || 0,
            cost: e.cost_usd || 0,
            premium: e.premium_requests || 0,
            calls: e.model_calls || 0,
            tools: e.tool_calls || 0,
            files: e.files_created || 0,
            hours,
            ms: e.duration_ms || 0,
          };
        });
      return rows.filter((x) => {
        const t = Date.parse(x.at);
        return t >= from && t < to;
      });
    },
    async MetricsIn(r = {}) {
      const from = r.from ? Date.parse(r.from) : -Infinity,
        to = r.to ? Date.parse(r.to) : Infinity;
      if (Number.isNaN(from) || Number.isNaN(to)) throw new Error("metrics: not a valid time");
      if (from >= to) throw new Error("metrics: the start time must be before the end time");
      const ledger = db.ledger.filter((e) => {
        const t = Date.parse(e.at);
        return t >= from && t < to;
      });
      const all = !r.from && !r.to;
      const flowMetrics = () => {
        // the ledger's flow runs, plus the preview's made-up month (as the rows)
        const inRange = (e) => Date.parse(e.at) >= from && Date.parse(e.at) < to;
        const fl = [...ledger, ...demoUsage().filter(inRange)].filter((e) =>
            String(e.workflow).startsWith("flow:"),
          ),
          top = {};
        const m = {
          executed: fl.length,
          completed: 0,
          failed: 0,
          stopped: 0,
          toolExecutions: 0,
          aiCalls: 0,
          hoursSaved: 0,
          hoursOwnerSet: 0,
          hoursEstimated: 0,
          hoursReview: 0,
          projectRuns: 0,
          projectHours: 0,
          usage: { input_tokens: 0, output_tokens: 0, cost_usd: 0, premium_requests: 0 },
          top: [],
        };
        for (const e of fl) {
          m[e.state === "done" ? "completed" : e.state === "stopped" ? "stopped" : "failed"]++;
          m.toolExecutions += e.tool_calls || 0;
          m.aiCalls += e.model_calls || 0;
          const h = (e.minutes_saved || 0) / 60;
          m.hoursSaved += h;
          if (e.minutes_from === "owner") m.hoursOwnerSet += h;
          m.hoursReview += (e.review_minutes || 0) / 60;
          if (e.minutes_from === "estimate") m.hoursEstimated += h;
          if (e.workspace === db.root) {
            m.projectRuns++;
            m.projectHours += h;
          }
          for (const k of ["input_tokens", "output_tokens", "cost_usd", "premium_requests"])
            m.usage[k] += e[k] || 0;
          const id = e.workflow.slice(5),
            t = (top[id] ||= {
              flow: id,
              runs: 0,
              completed: 0,
              tools: 0,
              hoursSaved: 0,
              costUsd: 0,
              premium: 0,
              last: e.at,
            });
          t.runs++;
          if (e.state === "done") t.completed++;
          t.tools += e.tool_calls || 0;
          t.hoursSaved += h;
          t.costUsd += e.cost_usd || 0;
          t.premium += e.premium_requests || 0;
          if (e.at >= t.last) {
            t.last = e.at;
            if (e.minutes_from)
              Object.assign(t, { minutesFrom: e.minutes_from, minutesEach: e.minutes_each });
          }
        }
        m.top = Object.values(top)
          .sort((a, b) => b.runs - a.runs)
          .slice(0, 8);
        return m;
      };
      const groups = {};
      for (const e of ledger) {
        if (sourceOf(e) !== "workflow") continue; // usage only, not workflow progress
        const g = (groups[e.workspace] ||= {
          name: e.workspace.split("/").pop(),
          at: e.at,
          approved: 0,
          steps: 6,
          files: 0,
          hours: 0,
          status: e.state,
          seen: {},
        });
        if (e.at >= g.at) {
          g.at = e.at;
          g.status = e.state;
        }
        g.files += e.files_created || 0;
        if (e.steps) {
          g.approved = e.state === "done" ? e.steps : e.steps;
          g.hours = e.state === "done" ? 32.5 : 7.5;
        } else if (e.state === "done" && !g.seen[e.step]) {
          g.seen[e.step] = 1;
          g.approved++;
          g.hours += stepHrs()[e.step];
        }
      }
      const recent = Object.values(groups)
        .map(({ seen, ...g }) => ({
          ...g,
          status: g.approved >= g.steps ? "done" : g.status === "done" ? "paused" : g.status,
        }))
        .sort((a, b) => b.at.localeCompare(a.at));
      const sum = (k) => ledger.reduce((a, e) => a + (e[k] || 0), 0);
      const mine = groups[db.root];
      const KEYS = ["input_tokens", "output_tokens", "cost_usd", "premium_requests", "model_calls"];
      const bySource = SOURCES.map(([source, label]) => {
        const es = ledger.filter((e) => sourceOf(e) === source);
        const tot = (list) =>
          Object.fromEntries(KEYS.map((k) => [k, list.reduce((a, e) => a + (e[k] || 0), 0)]));
        return {
          source,
          label,
          uses: es.length,
          failed: es.filter((e) => e.state && e.state !== "done").length,
          usage: tot(es),
          project: tot(es.filter((e) => e.workspace === db.root)),
        };
      });
      return {
        project: {
          filesCreated: mine?.files || 0,
          files: Object.keys(db.files).length,
          rules: db.profile.rules.length,
          hoursSaved: mine?.hours || 0,
          usage: {},
        },
        allTime: {
          timesUsed: (all ? 14 : 0) + recent.filter((r) => r.status === "done").length,
          hoursSaved: (all ? 63.5 : 0) + recent.reduce((a, r) => a + r.hours, 0),
          usage: {
            input_tokens: sum("input_tokens"),
            output_tokens: sum("output_tokens"),
            cost_usd: sum("cost_usd"),
            premium_requests: sum("premium_requests"),
            model_calls: sum("model_calls"),
          },
        },
        perStep: Object.entries(stepHrs()).map(([step, hours]) => ({ step, hours })),
        recent,
        flows: flowMetrics(),
        range: { from: r.from || "", to: r.to || "" },
        entries: ledger.length,
        bySource,
        ...overTime(ledger, r),
      };
    },
    async Workflow() {
      return clone(db.wf);
    },
    async SaveWorkflow(w) {
      for (const s of w.steps) {
        const d = db.wf.steps.find((x) => x.id === s.id);
        if (d)
          Object.assign(d, {
            input: s.input,
            instructions: s.instructions,
            options: s.options,
            feedback: s.feedback,
            gate: s.gate,
            retries: s.retries,
          });
      }
      db.wf.budget = w.budget;
      db.wf.model = (w.model || "").trim();
      db.wf.autoModels = !!w.autoModels;
      db.wf.context = w.context || {};
      persist();
    },
    async SwitchTrack(track) {
      if (live) throw new Error("finish or cancel the running step before switching");
      const now = MOCK_TRACKS[db.wf.id] ? db.wf.id : "feature";
      if (track !== "feature" && !MOCK_TRACKS[track]) throw new Error(`no track "${track}"`);
      if (track !== now) {
        (db.tracks ||= {})[now] = db.wf;
        db.wf = db.tracks[track] || (track === "feature" ? specKit() : trackWf(track));
        persist();
      }
      return clone(db.wf);
    },
    // core/suggesttrack.go, in short
    async SuggestTrack(text) {
      const low = " " + (text.toLowerCase().match(/[a-z0-9.+#-]+/g) || []).join(" ") + " ";
      const words = {
        bugfix: [
          "bug",
          "error",
          "fail",
          "fails",
          "failing",
          "crash",
          "crashes",
          "exception",
          "broken",
          "wrong",
          "500",
          "timeout",
          "not working",
          "times out",
        ],
        migrate: [
          "migrate",
          "migration",
          "move to",
          "port to",
          "switch to",
          "oracle",
          "postgres",
          "postgresql",
          "mysql",
          "aws",
          "azure",
          "kafka",
          "cloud",
          "monolith",
        ],
        modernize: [
          "upgrade",
          "modernize",
          "deprecated",
          "eol",
          "java 21",
          "java 17",
          "spring boot",
          ".net",
          "angular",
          "dependencies",
          "cve",
        ],
        refactor: [
          "refactor",
          "clean up",
          "restructure",
          "extract",
          "split",
          "simplify",
          "tech debt",
          "duplicate code",
        ],
        feature: ["new project", "from scratch", "new app", "greenfield"],
      };
      let best = "change",
        hits = [];
      for (const [t, ws] of Object.entries(words)) {
        const h = ws.filter((w) => low.includes(" " + w + " "));
        if (h.length > hits.length) (best = t), (hits = h);
      }
      const step = best === "feature" ? "specify" : trackWf(best).steps.find((x) => !x.input).id;
      return {
        track: best,
        name: best === "feature" ? "New feature" : MOCK_TRACKS[best][0],
        why: hits.length
          ? "it mentions " +
            hits
              .slice(0, 3)
              .map((w) => `“${w}”`)
              .join(", ")
          : "nothing points to a bug, an upgrade, a migration or a refactoring",
        step,
      };
    },
    async KBAddons() {
      // the demo's migration found a step its guide did not have
      return [
        {
          kb: "oracle-guide",
          name: "Oracle to PostgreSQL guide",
          path: "lessons/addons/oracle-guide.md",
          added: !!db.addonAdded,
        },
      ];
    },
    async AddKBAddon() {
      db.addonAdded = true;
      persist();
    },
    async SavePlaybook(folder, name) {
      const slug = name
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, "-")
        .replace(/^-|-$/g, "");
      if ((db.libs || []).some((l) => l.name === slug))
        throw new Error(`there is already a skill called ${slug}: give the playbook another name`);
      (db.libs ||= []).push({
        name: slug,
        kind: "skill",
        source: "project",
        path: `.codegen/skills/project/${slug}/SKILL.md`,
        desc: "Playbook",
      });
      persist();
      return slug;
    },
    async SetAutopilot(on) {
      db.wf.autopilot = !!on;
      persist();
      emit({ type: "workflow.changed" });
      return clone(db.wf);
    },
    // a sample record (core/changereport.go): the work under way, or a bug
    async TrackRequirements(folder) {
      // the demo's baseline, with what its newest piece of work does to it
      const w = await api.TrackWork(folder);
      const req = (id, module, text, units, tests, kind) => ({
        id,
        module,
        text,
        units,
        tests,
        kind,
        inBaseline: true,
      });
      return {
        track: w.track,
        work: w.name,
        folder: w.folder,
        all: w.all,
        source: "src/orders-service/baseline/requirements.md",
        baseline: w.baseline,
        reqs: [
          req(
            "EX-001",
            "Orders",
            "When an order is placed, the system shall price it with the customer's discounts.",
            ["orders.OrderPricing"],
            ["PricingTest.pricesAnOrder"],
            "KEEP",
          ),
          req(
            "EX-002",
            "Orders",
            "When an order is paid, the system shall send a receipt.",
            ["orders.Receipts"],
            [],
            "KEEP",
          ),
          req(
            "EX-003",
            "Checkout",
            "When a customer pays, the system shall charge the payment method on file.",
            ["checkout.Pay"],
            ["PayTest.chargesCard"],
            "CHANGE",
          ),
          req(
            "EX-004",
            "Checkout",
            "When a gift card is used, the system shall reject it.",
            ["checkout.Pay"],
            ["PayTest.giftCard"],
            "REMOVE",
          ),
          req(
            "EX-005",
            "Billing",
            "The system shall keep invoices for seven years.",
            ["billing.Archive"],
            [],
            "",
          ),
          req(
            "EX-006",
            "Billing",
            "When an invoice is due, the system shall email it to the customer.",
            ["billing.Mailer"],
            ["MailerTest.sendsDueInvoice"],
            "",
          ),
          {
            id: "EX-007",
            text: "When a customer has store credit, the system shall use it before the payment method.",
            units: ["wallet.Credit"],
            tests: ["PayTest.usesCreditFirst"],
            kind: "ADD",
            inBaseline: false,
          },
        ],
      };
    },
    async TrackWork(folder) {
      if (!MOCK_TRACKS[db.wf.id])
        throw new Error("the Spec workflow has no work folders: pick a kind of work for an existing project");
      const bug = db.wf.id === "bugfix";
      const kind = bug ? "bugs" : "changes";
      const all = bug
        ? ["002-free-order-total", "001-login-timeout"]
        : ["004-store-credit", "003-csv-export", "002-audit-log", "001-rename-tiers"];
      const name = (folder || all[0]).replace(/^\d+-/, "");
      const num = (folder || all[0]).slice(0, 3);
      const f = `${kind}/${folder || all[0]}`;
      const doc = (n, title, markdown) => ({ name: n, title, path: `${f}/${n}`, markdown });
      const done = db.wf.steps.filter((x) => x.status === "done").map((x) => x.id);
      const docs = bug
        ? [
            doc(
              "report.md",
              "Bug report",
              "# Report\n\nA 100% discount code gives a total of -0.01.\n\n**Expected:** When a 100% discount applies, the system shall charge 0.00.",
            ),
            doc(
              "repro.md",
              "Reproduction",
              "# Reproduction\n\n`OrderTotalTest::discountOf100PercentGivesAFreeOrder` fails: expected `0.00`, got `-0.01`.",
            ),
            doc(
              "cause.md",
              "Root cause",
              "# Root cause\n\n`pricing/total.go:88` rounds each line before subtracting the discount.",
            ),
          ]
        : [
            doc(
              "change.md",
              "The change",
              "# Pay with store credit\n\n## Requirements\n\n- **ADD CH-001** When a customer has store credit, the system shall offer it at checkout.\n- **CHANGE EX-014** When an order is paid, the system shall record each payment method and amount.\n- **KEEP EX-012** The system shall never charge more than the order total.",
            ),
            doc(
              "plan.md",
              "Plan",
              "# Plan\n\n| File | Why |\n|---|---|\n| `checkout/pay.go` | split the payment |\n| `wallet/credit.go` | reserve and release credit |\n\nRollback: feature flag `store_credit`.",
            ),
            doc(
              "tasks.md",
              "Tasks",
              "# Tasks\n\n- [x] T1 Pin EX-012 with a test\n- [ ] T2 Reserve credit (CH-001)\n- [ ] T3 Record split payments (EX-014)",
            ),
          ];
      const verdict = done.includes("verify") || done.includes("check") ? (bug ? "FIXED" : "VERIFIED") : "";
      if (verdict) docs.push(doc("verify.md", "Verdict", `# Verify\n\nAll 412 tests pass.\n\n${verdict}`));
      const impact = bug
        ? null
        : {
            requirements: [
              {
                id: "CH-001",
                kind: "ADD",
                text: "When a customer has store credit, the system shall offer it at checkout.",
                files: ["checkout/pay.go", "wallet/credit.go"],
                tests: [],
              },
              {
                id: "EX-014",
                kind: "CHANGE",
                text: "When an order is paid, the system shall record each payment method and amount.",
                files: ["checkout/pay.go", "orders/payment.go"],
                tests: ["orders/payment_test.go::TestRecordPayment"],
              },
              {
                id: "EX-031",
                kind: "REMOVE",
                text: "The system shall reject gift cards at checkout.",
                files: ["checkout/giftcard.go"],
                tests: ["checkout/giftcard_test.go::TestRejectGiftCard"],
              },
              {
                id: "EX-012",
                kind: "KEEP",
                text: "The system shall never charge more than the order total.",
                files: ["checkout/pay.go"],
                tests: ["checkout/pay_test.go::TestNeverOvercharge"],
              },
              {
                id: "EX-019",
                kind: "KEEP",
                text: "When a payment fails, the system shall release every reservation.",
                files: ["wallet/credit.go"],
                tests: [],
              },
              {
                id: "EX-022",
                kind: "KEEP",
                text: "When an order is refunded, the system shall refund each payment method its share.",
                files: ["orders/refund.go"],
                tests: [],
              },
            ],
            files: [
              { path: "checkout/pay.go", why: "split one payment into credit and card", risk: "high" },
              { path: "wallet/credit.go", why: "reserve and release credit", risk: "medium" },
              { path: "orders/payment.go", why: "store several payments per order", risk: "medium" },
              { path: "checkout/giftcard.go", why: "the gift card rule goes", risk: "low" },
            ],
          };
      const slices =
        db.wf.id === "modernize" || db.wf.id === "migrate"
          ? [
              {
                n: 1,
                name: "Build",
                detail: "Gradle 8 and the Java 21 toolchain",
                done: true,
                check: "verify-S1.md",
                verdict: "VERIFIED",
                passed: true,
                capability: "C1 Runs on Java 21",
                commit: "a41c9e0",
              },
              {
                n: 2,
                name: "Persistence",
                detail: "javax.persistence to jakarta.persistence",
                done: true,
                check: "verify-S2.md",
                verdict: "VERIFIED",
                passed: true,
                capability: "C2 Jakarta persistence",
                commit: "7d02b5f",
              },
              {
                n: 3,
                name: "Security",
                detail: "Spring Security 6 configuration",
                done: true,
                check: "verify-S3.md",
                verdict: "NOT VERIFIED",
                passed: false,
                capability: "C3 Spring Boot 3 web",
              },
              {
                n: 4,
                name: "Web layer",
                detail: "controllers and validation",
                done: false,
                capability: "C3 Spring Boot 3 web",
              },
              {
                n: 5,
                name: "Batch jobs",
                detail: "Spring Batch 5",
                done: false,
                capability: "C3 Spring Boot 3 web",
              },
            ]
          : undefined;
      return {
        slices,
        track: db.wf.id,
        name: name.replace(/-/g, " ").replace(/^./, (c) => c.toUpperCase()) + ` (${num})`,
        folder: f,
        all,
        closed: !!folder && folder !== all[0],
        verdict,
        passed: !!verdict,
        docs,
        impact,
        untested: impact ? impact.requirements.filter((r) => r.kind === "KEEP" && !r.tests.length).length : 0,
        baseline: {
          path: "baseline",
          exists: !bug,
          commit: "9c35825a1b",
          current: true,
          requirements: 64,
          kb: bug ? "" : "baseline",
        },
      };
    },
    async ExportChangeReport(folder, to) {
      const w = await this.TrackWork(folder);
      const path = `${w.folder}/change-report.${to || "md"}`;
      (db.files ||= {})[path] = "# " + w.name + "\n\n(the change report)";
      persist();
      return path;
    },
    // Code changes (core/codechanges.go): a sample of what a piece of work
    // changed, and one file before and after
    async CodeChanges(folder, commit) {
      if (commit)
        return {
          git: true,
          from: commit + "^",
          since: "commit",
          commit,
          files: [
            { path: "checkout/pay.go", status: "modified", added: 9, removed: 4 },
            { path: "checkout/pay_test.go", status: "modified", added: 22, removed: 0 },
          ],
        };
      return {
        git: true,
        from: "9c35825a1b7e",
        since: "start",
        files: [
          { path: "checkout/pay.go", status: "modified", added: 18, removed: 6 },
          { path: "wallet/credit.go", status: "added", added: 41, removed: 0 },
          { path: "checkout/pay_test.go", status: "modified", added: 22, removed: 0 },
          { path: "checkout/giftcard.go", status: "deleted", added: 0, removed: 27 },
          { path: "orders/payment.go", from: "orders/pay.go", status: "renamed", added: 3, removed: 2 },
          { path: "README.md", status: "modified", added: 1, removed: 1, before: true },
        ],
      };
    },
    async FileChanges(path) {
      // the demo has no git: the Change report's sample file, before and after
      return { ...(await api.FileCompare("", path)), path };
    },
    async FileCompare(folder, path) {
      const before = [
        "package checkout",
        "",
        'import "errors"',
        "",
        "// Pay charges the order to its payment method.",
        "func Pay(o Order) (Receipt, error) {",
        "\tif o.Total <= 0 {",
        '\t\treturn Receipt{}, errors.New("nothing to pay")',
        "\t}",
        '\tif o.GiftCard != "" {',
        "\t\treturn Receipt{}, ErrGiftCard",
        "\t}",
        "\treturn charge(o.Method, o.Total)",
        "}",
        "",
        ...Array.from({ length: 14 }, (_, i) => `// helper ${i + 1}: unchanged`),
        "func charge(m Method, cents int64) (Receipt, error) {",
        "\treturn m.Charge(cents)",
        "}",
      ];
      const after = [
        ...before.slice(0, 4),
        "// Pay charges the order: store credit first, then its payment method.",
        "func Pay(o Order, w Wallet) (Receipt, error) {",
        ...before.slice(6, 9),
        "\tcredit := min(w.Credit(o.Customer), o.Total)",
        "\tif credit > 0 {",
        "\t\tif err := w.Use(o.Customer, credit); err != nil {",
        "\t\t\treturn Receipt{}, err",
        "\t\t}",
        "\t}",
        "\treturn charge(o.Method, o.Total-credit)",
        "}",
        ...before.slice(14),
      ];
      // the same rows the Go side makes: git's diff, a removal then additions paired
      const ops = [];
      let i = 0;
      let j = 0;
      while (i < before.length || j < after.length) {
        if (i < before.length && j < after.length && before[i] === after[j]) {
          ops.push({ op: "same", left: before[i++], right: after[j++] });
          continue;
        }
        const k = after.indexOf(before[i], j);
        const m = before.indexOf(after[j], i);
        if (i < before.length && (k < 0 || (m >= 0 && m - i <= k - j)))
          ops.push({ op: "del", left: before[i++] });
        else ops.push({ op: "add", right: after[j++] });
      }
      const rows = [];
      let l = 0;
      let r = 0;
      for (let n = 0; n < ops.length; ) {
        if (ops[n].op === "same") {
          rows.push({ ...ops[n], l: ++l, r: ++r });
          n++;
          continue;
        }
        const dels = [];
        const adds = [];
        while (n < ops.length && ops[n].op === "del") dels.push(ops[n++].left);
        while (n < ops.length && ops[n].op === "add") adds.push(ops[n++].right);
        for (let k = 0; k < Math.max(dels.length, adds.length); k++) {
          if (k < dels.length && k < adds.length)
            rows.push({ op: "chg", left: dels[k], right: adds[k], l: ++l, r: ++r });
          else if (k < dels.length) rows.push({ op: "del", left: dels[k], l: ++l });
          else rows.push({ op: "add", right: adds[k], r: ++r });
        }
      }
      return { path, rows };
    },
    async NextSlice() {
      const i = db.wf.steps.findIndex((x) => x.id === "slice");
      if (i < 0) throw new Error("this workflow is not done in slices");
      db.wf.steps.slice(i).forEach((x) => ((x.status = "pending"), (x.feedback = "")));
      persist();
      emit({ type: "workflow.changed" });
    },
    async ResetWorkflow() {
      if (live) throw new Error("a step is still running");
      db.wf.steps.forEach((s) => (s.status = "pending"));
      if (MOCK_TRACKS[db.wf.id])
        db.wf.steps.forEach((s) => {
          s.feedback = "";
          s.input = trackWf(db.wf.id).steps.find((x) => x.id === s.id)?.input || "";
        });
      persist();
      emit({ type: "workflow.changed" });
    },
    async Compose(id, fb) {
      return compose(
        db.wf.steps.find((s) => s.id === id),
        fb,
      );
    },
    async RunPrompt(prompt, o = {}) {
      if (!prompt?.trim()) throw new Error("type a prompt first");
      if (live) throw new Error("another step is still running or waiting for approval");
      const asked = o.ask || prompt.trim(),
        ctxText = o.parents?.length ? contextFor(o.parents) : "";
      const meta = {
        ask: asked,
        runTitle: o.title || asked.split("\n")[0].slice(0, 100),
        parents: o.parents || [],
        job: o.job || "",
      };
      const startRun0 = startRun;
      // the conversation this run is in: the one it continues, or its own
      const parentConv = o.parents?.length ? runConv[o.parents[0]] || o.parents[0] : "";
      curPolicy = { conv: parentConv, mode: o.permissions || "reads", web: o.web !== false };
      const pol = curPolicy;
      const startRunP = async (st) => {
        const id = await startRun0({ ...st, ...meta, rawPrompt: ctxText + (st.rawPrompt || "") });
        runConv[id] = pol.conv ||= id;
        return id;
      };
      const q = prompt.trim(),
        req = (q.match(/\nRequest: (.*)/) || [])[1] || o.ask || q,
        short = req.length > 80 ? req.slice(0, 80) + "…" : req;
      const vague = /IF IT IS NOT CLEAR/.test(q) && /\b(report|the numbers|summary|status)\b/i.test(asked);
      if (/ask_user|ask me/i.test(asked) || vague) {
        // the agent asks you multiple-choice questions (ask_user); on
        // Flows › Start, a vague request is clarified first
        const id = "q" + Date.now();
        const clarify = [
          {
            id: "which",
            question: "Which report do you mean?",
            options: ["Failed orders", "Daily sales", "Stock levels"],
            recommended: ["Failed orders"],
            why: "The orders knowledge base mentions failed orders most.",
            allowOther: true,
          },
          {
            id: "period",
            question: "For which period?",
            options: ["Today", "Last 7 days", "This month"],
            recommended: ["Last 7 days"],
            allowOther: true,
          },
          {
            id: "fields",
            question: "What should it show?",
            options: ["Counts", "Order ids", "Reasons", "Totals"],
            multiple: true,
            recommended: ["Counts", "Reasons"],
          },
        ];
        const questions = vague
          ? clarify
          : [
              {
                id: "scope",
                question: "What should the refactor cover?",
                options: ["Only the billing module", "Billing and invoices", "The whole order service"],
                recommended: ["Only the billing module"],
                why: "Smallest change that fixes the bug; the rest can follow.",
              },
              {
                id: "tests",
                question: "Which tests should I run afterwards?",
                options: ["Unit tests", "Integration tests", "Contract tests"],
                multiple: true,
                recommended: ["Unit tests", "Integration tests"],
              },
              {
                id: "branch",
                question: "Branch name?",
                options: ["fix/billing-rounding", "refactor/billing"],
                recommended: ["fix/billing-rounding"],
                allowOther: true,
              },
            ];
        pendingQs[id] = {
          id,
          title: vague ? "A few things are not clear" : "Before I refactor billing",
          intro: vague
            ? "“" + short + "” could mean several things; the knowledge base does not settle it."
            : "Three quick decisions; the recommendations are chosen already.",
          questions,
          deadline: new Date(Date.now() + 900000).toISOString(),
        };
        setTimeout(() => emit({ type: "question.request", ...pendingQs[id] }), 300);
      }
      // Flows › Start › Save as knowledge: the entries, or a change to them
      if (
        /^Turn this conversation into knowledge base entries/.test(q) ||
        /^Here are the knowledge base entries as they are now:/.test(q)
      ) {
        const was =
          q.match(/as they are now:\n\n([\s\S]*)\n\nChange them as asked: ([\s\S]*?)\n\nKeep the rest/) || [];
        const today = new Date().toISOString().slice(0, 10);
        const notes = was[1]
          ? /fix these problems/.test(was[2])
            ? was[1].replace(/^tags: \[\]$/m, "tags: [order, payment]")
            : was[1] + `\n\nChanged as asked: ${was[2]}`
          : `---\nid: new-1\ntitle: Failed order\ntype: concept\nstatus: draft\nowner: Support\ntags: [order, payment]\nupdated: ${today}\nsource: Why did orders fail last week?\nrelated: [new-2]\n---\n\n## Summary\nA failed order is an order that payment declined or the warehouse rejected. Support follows up on each failed order within one working day.\n\n## Definition\nA failed order is an order whose \`orders.status\` is \`FAILED\`: payment was declined, or the warehouse rejected it.\n\n## Why it matters\nFailed orders are lost revenue until support follows them up. Operations reviews the reasons every Monday.\n\n## Example\n42 orders failed in the 7 days to Sunday, 31 of them for declined payments.\n\n## Sources\nWhy did orders fail last week?\n\n---\nid: new-2\ntitle: Failed orders by reason\ntype: reference\nstatus: draft\nowner: unassigned\ntags: []\nupdated: ${today}\nsource: Why did orders fail last week?\nas_of: ${today}\nrelated: [new-1]\n---\n\n## Summary\nThe count of failed orders by reason over the last 7 days, and the SQL that gives it.\n\n## Data\n| Reason | Orders |\n| --- | --- |\n| Payment declined | 31 |\n| Warehouse rejected | 11 |\n\n## Notes\nOrders retried by the customer appear twice.\n\n\`\`\`sql\nSELECT fail_reason, COUNT(*) AS orders\nFROM orders\nWHERE status = 'FAILED'\n  AND created_at >= CURRENT_DATE - INTERVAL '7 days'\nGROUP BY fail_reason\nORDER BY orders DESC;\n\`\`\`\n\n## Sources\nWhy did orders fail last week?`;
        return startRunP({
          id: "playground",
          title: "Playground",
          input: q,
          rawPrompt: q,
          gate: false,
          status: "pending",
          lastRun: "",
          script: [["say", notes]],
        });
      }
      if (/^Help me improve the Flow Studio tool "/.test(q)) {
        const js = (q.match(/```json\n([\s\S]*?)\n```/) || [])[1];
        let d = {};
        try {
          d = JSON.parse(js);
        } catch {
          /* no tool in the prompt */
        }
        const c = d.lang === "Bash" ? "#" : "//";
        const want = (q.split("## What I want\n")[1] || "").trim();
        const rev = {
          name: d.name,
          desc: d.desc,
          lang: d.lang,
          command: d.command,
          script: (d.script || "") + `\n${c} reads paths with spaces: arguments passed as an array`,
          params: d.params,
          secrets: d.secrets,
          deps: d.deps,
          why: "The path was split at a space; it is now passed as one argument.",
        };
        return startRunP({
          id: "playground",
          title: "Playground",
          input: q,
          rawPrompt: q,
          gate: false,
          status: "pending",
          lastRun: "",
          script: [
            ["Read", d.scriptPath || "package.json"],
            [
              "say",
              `I read the tool and its last test. You asked: “${want.split("\n")[0]}”.\n\nThe cause: the script splits the path argument at spaces. I pass it as one argument now.\n\n\`\`\`json\n${JSON.stringify(rev, null, 2)}\n\`\`\`\n\n(Browser preview: the desktop app runs the real agent.)`,
            ],
          ],
        });
      }
      if (
        /^You are helping in Flow Studio's file browser/.test(q) &&
        /packages|dependenc|build errors|Compile the project/i.test(req)
      ) {
        const pk = /packages|dependenc/i.test(req);
        return startRunP({
          id: "playground",
          title: "Playground",
          input: q,
          rawPrompt: q,
          gate: false,
          status: "pending",
          lastRun: "",
          script: [
            ["Read", "pom.xml"],
            ...(pk
              ? [["Bash", "./mvnw -q -B dependency:resolve"]]
              : [["Read", "src/main/java/com/acme/orders/domain/OrderStatus.java"]]),
            ["Bash", "./mvnw -q -B compile"],
            [
              "say",
              pk
                ? "All dependencies in pom.xml resolve through the configured registry; nothing was missing.\n\n• Checked imports against pom.xml: spring-boot-starter-web, spring-kafka and postgresql are declared with pinned versions.\n• `./mvnw -q -B dependency:resolve` downloaded 0 new artifacts.\n• `./mvnw -q -B compile` succeeds.\n\n(Browser preview: the desktop app lets the real agent edit pom.xml and run the build.)"
                : "The project compiles.\n\n• src/main/java/com/acme/orders/domain/OrderStatus.java:1 needed no changes.\n• `./mvnw -q -B compile` → BUILD SUCCESS.\n\n(Browser preview: the desktop app lets the real agent fix the code and rebuild.)",
            ],
          ],
        });
      }
      const script = [
        ["Read", "specs/001-orders/spec.md"],
        ["Read", "src/main/java/com/acme/orders/domain/OrderStatus.java"],
      ];
      if (o.tools && /dto|openapi|generat/i.test(q)) script.push(["ext", "gen-dto"]);
      if (/chart|graph|plot/i.test(req)) {
        // charts: drawn, then named without their extension (as AIs do)
        script.push([
          "chart",
          ["regional-sales", "Q2 sales by region", ["EU", "US", "APAC", "LATAM"], [420, 380, 260, 140]],
        ]);
        script.push([
          "chart",
          ["monthly-orders", "Orders per month", ["Jan", "Feb", "Mar", "Apr"], [120, 150, 135, 190]],
        ]);
        script.push([
          "say",
          "I made **two example charts** with made-up data:\n\n- **Bar chart:** Q2 sales across **four regions**.\n- **Monthly orders:** January to April.\n\nSaved outputs:\n\n- `out/charts/regional-sales`\n- `out/charts/monthly-orders`\n\nOpen [the regional chart](out/charts/regional-sales.svg) to look closer.",
        ]);
        return startRunP({
          id: "playground",
          title: "Playground",
          input: q,
          rawPrompt: q,
          gate: false,
          script,
          status: "pending",
          lastRun: "",
        });
      }
      if (/web|fetch|url|http|install|setup|set up/i.test(req))
        script.push(["WebFetch", "https://docs.example.com/install"]);
      script.push([
        "say",
        `Here is what I found for “${short}”:\n\n• The project is an **orders service** (**Java 21**, Maven) laid out hexagonally: domain, application, ports.\n• The spec in **specs/001-orders/spec.md** covers placing an order and **rejecting it when stock is missing**.\n• OrderStatus has **three states**: NEW, PLACED and REJECTED.\n\nThis is the browser preview's scripted agent; the desktop app sends your prompt to ${agent === "copilot" ? "the Copilot CLI" : "Claude Code"}.`,
      ]);
      if (o.parents?.length)
        script.unshift(["Read", resultsDir(o.parents[o.parents.length - 1]) + "/answer.md"]);
      return startRunP({
        id: "playground",
        title: "Playground",
        input: q,
        rawPrompt: q,
        gate: false,
        script,
        status: "pending",
        lastRun: "",
      });
    },
    async RunStep(id) {
      const i = db.wf.steps.findIndex((s) => s.id === id),
        st = db.wf.steps[i];
      if (!st) throw new Error(`no step "${id}"`);
      if (live) throw new Error("another step is still running or waiting for approval");
      if (i > 0 && db.wf.steps[i - 1].status !== "done")
        throw new Error(`cannot run ${st.title}: ${db.wf.steps[i - 1].title} is not approved yet`);
      if (st.cmd.startsWith("/speckit") && !skInfo().initialized)
        throw new Error(
          "this project is not set up for Spec Kit yet: use Set up Spec Kit on Spec workflow › Input first",
        );
      writeAgentContext();
      if (!st.input.trim()) throw new Error(`cannot run ${st.title}: inputs are missing`);
      // core buildcheck.go: code-changing track steps wait for a passing check
      const gated = [
        "/flowwright.reproduce",
        "/flowwright.characterize",
        "/flowwright.fix",
        "/flowwright.implement-change",
        "/flowwright.slice",
      ];
      if (gated.includes(st.cmd) && !db.build?.last?.ok && !db.build?.skip)
        throw new Error(
          `cannot run ${st.title} yet: the project's build check ${db.build?.last ? "failed" : "has not run yet"}: run it on the step (Build check), or go ahead without a working build`,
        );
      return startRun(st);
    },
    // the lead persona of each existing-project step (core trackpersonas.go)
    async TrackLeads() {
      if (db.wf.id?.startsWith("speckit")) return {};
      const out = {};
      for (const s of db.wf.steps) {
        const id = TRACK_LEADS[s.cmd.replace("/flowwright.", "")];
        const p = id && hnPersonas().find((x) => x.id === id);
        if (p) out[s.id] = { id, name: p.name, version: p.version, knowledge: hnKBUses(p) };
      }
      return out;
    },
    // the baseline's index of the code (core codemap.go)
    async CodeMap() {
      await wait(60);
      return mockCodeMap(db);
    },
    async FixCodeMap() {
      const st = db.wf.steps.find((s) => s.id === "discover");
      if (!st)
        throw new Error("this workflow has no Discover step: open Change, Refactor, Modernize or Migrate");
      if (!mockCodeMap(db).problems.length) throw new Error("the code map has no problems to fix");
      db.codeMapFixed = true;
      return this.RunStep("discover");
    },
    // the project's build check (core buildcheck.go): the demo is a Node
    // and Python project with Python missing; its tests fail once
    async BuildCheck() {
      await wait(40);
      const b = (db.build ||= { runs: 0 });
      const py = !!b.pythonInstalled;
      return clone({
        project: "",
        os: "darwin",
        stacks: [
          { id: "node", name: "Node.js", file: "package.json" },
          { id: "python", name: "Python", file: "requirements.txt" },
        ],
        tools: [
          {
            id: "node",
            name: "Node.js",
            for: "Node.js",
            need: "18",
            needWhy: "package.json engines",
            found: true,
            version: "20.11.1",
            ok: true,
            link: "https://nodejs.org/en/download",
          },
          { id: "npm", name: "npm", for: "Node.js", found: true, version: "10.2.4", ok: true },
          py
            ? {
                id: "python",
                name: "Python",
                for: "Python",
                need: "3.11",
                needWhy: ".python-version",
                found: true,
                version: "3.12.1",
                ok: true,
              }
            : {
                id: "python",
                name: "Python",
                for: "Python",
                need: "3.11",
                needWhy: ".python-version",
                found: false,
                ok: false,
                problem: "not installed (no `python3` on the PATH)",
                install: [{ label: "Homebrew", command: "brew install python" }],
                link: "https://www.python.org/downloads/",
              },
        ],
        commands: b.commands || [
          {
            id: "deps",
            label: "Install dependencies",
            command: "npm ci && python3 -m venv .venv && .venv/bin/python -m pip install -r requirements.txt",
          },
          { id: "build", label: "Build", command: "npm run build && .venv/bin/python -m compileall -q ." },
          { id: "test", label: "Test", command: "npm test && .venv/bin/python -m pytest" },
        ],
        edited: !!b.commands,
        ready: py,
        running: b.running || "",
        last: b.last || null,
        skip: b.skip || null,
      });
    },
    async SaveBuildCommands(cmds) {
      db.build ||= { runs: 0 };
      db.build.commands = (cmds || []).filter((c) => c.command?.trim()).length ? cmds : null;
      return this.BuildCheck();
    },
    async RunBuildCheck() {
      const b = (db.build ||= { runs: 0 });
      if (b.running) throw new Error("the build check is running already");
      const c = await this.BuildCheck();
      b.pythonInstalled = true; // the demo: as if it was installed meanwhile
      b.runs++;
      const results = [];
      const at = now();
      (async () => {
        for (const x of c.commands) {
          b.running = x.label;
          emit({ type: "buildcheck.changed", summary: x.label });
          await wait(700);
          const fail = x.id === "test" && b.runs === 1;
          results.push({
            id: x.id,
            command: x.command,
            exit: fail ? 1 : 0,
            seconds: 0.7 + Math.random() * 3,
            ok: !fail,
            output: fail
              ? "FAILED tests/test_discounts.py::test_staff_code - AssertionError: 0.75 != 0.8\n1 failed, 23 passed in 0.41s"
              : "ok",
          });
          if (fail) break;
        }
        b.running = "";
        b.last = { at, by: "you", results, ok: results.every((r) => r.ok) };
        if (b.last.ok) b.skip = null;
        persist();
        emit({ type: "buildcheck.changed", summary: "done" });
      })();
      return { ...c, running: c.commands[0]?.label || "" };
    },
    async SkipBuildCheck(why) {
      if (!why?.trim()) throw new Error("say why the steps may go ahead without a working build");
      (db.build ||= { runs: 0 }).skip = { at: now(), by: "you", why };
      persist();
      return this.BuildCheck();
    },
    // chats about a piece of Spec workflow work (core workrecord.go) and
    // the revisions they propose (core revisions.go): one waits in the demo
    async Works() {
      await wait(40);
      return [
        {
          ref: "changes/001-store-credit",
          kind: "change",
          title: "Store credit (001)",
          track: "Change existing code",
          current: true,
        },
        {
          ref: "bugs/001-zero-total",
          kind: "bug",
          title: "Zero total (001)",
          track: "Fix a bug",
          closed: true,
          verdict: "FIXED",
        },
        { ref: "baseline", kind: "baseline", title: "The project as it is (baseline)" },
      ];
    },
    async Revisions(work) {
      await wait(40);
      db.revisions ||= [
        {
          id: "rev-demo1",
          at: new Date().toISOString(),
          work: "baseline",
          kind: "baseline",
          doc: "baseline/glossary.md",
          reason: "Support also calls a reservation an allocation; add it so the AI finds it by either word",
          run: "run-chat-demo",
          before: MOCK_BASE["baseline/glossary.md"],
          after: MOCK_BASE["baseline/glossary.md"].replace("| hold |", "| hold, allocation |"),
          state: "pending",
        },
      ];
      return db.revisions.filter((r) => !work || r.work === work);
    },
    async ApplyRevision(id) {
      const r = (db.revisions || []).find((x) => x.id === id);
      if (!r || r.state !== "pending") throw new Error("no pending revision " + id);
      Object.assign(r, { state: "applied", by: "you", when: new Date().toISOString(), later: ["index.md"] });
      return r;
    },
    async DeclineRevision(id) {
      const r = (db.revisions || []).find((x) => x.id === id);
      if (!r || r.state !== "pending") throw new Error("no pending revision " + id);
      Object.assign(r, { state: "declined", by: "you", when: new Date().toISOString() });
      return r;
    },
    // open questions of a track step (core openquestions.go): the demo's
    // questions once the step has run, until they are answered
    async OpenQuestionsOf(id) {
      const st = db.wf.steps.find((s) => s.id === id);
      const asks = st && DEMO_QUESTIONS[st.cmd];
      if (!asks || !["paused", "done"].includes(st.status)) return { questions: [] };
      db.openQ ||= {};
      db.openQ[id] ??= [...asks.questions];
      return { doc: asks.doc, questions: db.openQ[id] };
    },
    async AnswerOpenQuestions(id, answers) {
      const done = (answers || []).filter((a) => (a.answer || "").trim()).map((a) => a.question);
      if (!done.length) throw new Error("write an answer to at least one question");
      const st = db.wf.steps.find((s) => s.id === id);
      db.openQ[id] = (db.openQ[id] || []).filter((q) => !done.includes(q));
      const fb =
        "The person answered open questions:\n" +
        answers.map((a) => `${a.question}\n   Answer: ${a.answer}`).join("\n");
      if (st.status === "paused" && live?.waiter) {
        await this.Decide(st.lastRun, "changes", fb);
        return st.lastRun;
      }
      return this.RunStep(id);
    },
    async Decide(runId, kind, feedback, by) {
      if (!live || live.id !== runId || !live.waiter)
        throw new Error(`run ${runId} is not waiting for approval`);
      // the harness (core harness.go): a named approver only; recorded first
      const step = db.wf.steps.find((x) => x.lastRun === runId)?.id;
      if (step && db.wf.id?.startsWith("speckit")) hnDecide(step, kind, feedback, by, runId);
      const w = live.waiter;
      live.waiter = null;
      w({ kind, feedback });
    },
    // an instruction for the running step's agent (core Run.Steer)
    async SteerRun(runId, text) {
      if (!live || live.id !== runId || live.waiter)
        throw new Error("the step is not running: instructions can be given only while the agent works");
      if (!String(text || "").trim()) throw new Error("write the instruction first");
    },
    // the slices of the change under way (core slices.go): none here
    // Run all slices (core/sliceloop.go): only the switch here
    async RunAllSlices() {
      db.wf.sliceLoop = true;
      persist();
      emit({ type: "workflow.changed" });
      return clone(db.wf);
    },
    async SetSliceAside() {
      return { slices: [], done: 0, passed: 0, left: 0 };
    },
    async SetSliceCommands(on) {
      db.wf.sliceCommands = !!on;
      persist();
      emit({ type: "workflow.changed" });
      return clone(db.wf);
    },
    async StopSliceLoop() {
      db.wf.sliceLoop = false;
      persist();
      emit({ type: "workflow.changed" });
      return clone(db.wf);
    },
    async SliceProgress() {
      return { slices: [], done: 0, passed: 0, left: 0 };
    },
    async CancelRun(runId) {
      if (!live || live.id !== runId) throw new Error(`run ${runId} is not live`);
      live.cancelled = true;
      if (live.waiter) {
        const w = live.waiter;
        live.waiter = null;
        w({ kind: "cancel" });
      }
    },
    async Live() {
      return live ? { id: live.id } : null;
    },
    // housekeeping: archive, groups, auto-archive, tool tags
    async ArchiveRuns(ids, archived) {
      let n = 0;
      for (const r of db.runs)
        if (ids.includes(r.id) && !(archived && r.state === "running")) {
          r.archived = archived;
          r.archivedAt = archived ? now() : undefined;
          n++;
        }
      persist();
      return n;
    },
    async GroupRuns(ids, group) {
      if (String(group).length > 80) throw new Error("a group name is at most 80 characters");
      for (const r of db.runs) if (ids.includes(r.id)) r.group = String(group || "").trim();
      persist();
    },
    async RunGroups() {
      return [...new Set(db.runs.map((r) => r.group).filter(Boolean))].sort();
    },
    async NotifySettings() {
      return clone({
        reviews: true,
        gates: true,
        permissions: true,
        longRuns: true,
        longRunMinutes: 1,
        costLimits: true,
        whenFocusedToo: false,
        ...db.notify,
      });
    },
    async SaveNotifySettings(n) {
      const m = +n.longRunMinutes;
      if (!(m >= 1 && m <= 240)) throw new Error("a long run is between 1 and 240 minutes");
      db.notify = { ...n, longRunMinutes: m };
      persist();
      return this.NotifySettings();
    },
    async SetWindowFocused() {},
    async Housekeeping() {
      return clone((db.housekeeping ||= { playgroundDays: 0, historyDays: 0 }));
    },
    async SaveHousekeeping(h) {
      const pd = +h.playgroundDays || 0,
        hd = +h.historyDays || 0,
        rd = +h.resultsDays || 0;
      if (pd < 0 || hd < 0 || rd < 0 || pd > 3650 || hd > 3650 || rd > 3650)
        throw new Error("days must be between 0 (never) and 3650");
      let n = 0;
      const t = Date.now();
      for (const r of db.runs) {
        if (r.archived || ["running", "paused", "review", "scheduled"].includes(r.state)) continue;
        const days = r.step === "playground" || r.kind === "playground" ? pd : hd;
        if (days > 0 && t - Date.parse(r.ended || r.started) >= days * 864e5) {
          r.archived = true;
          r.archivedAt = now();
          n++;
        }
      }
      // results folders: the demo has none on disk to delete
      db.housekeeping = {
        playgroundDays: pd,
        historyDays: hd,
        resultsDays: rd,
        lastRun: now(),
        lastArchived: n,
      };
      persist();
      return clone(db.housekeeping);
    },
    async ToolTags() {
      return clone((db.toolTags ||= {}));
    },
    // connectors (core connectors.go): a tool with its configuration fixed
    // and the parameters the AI decides per call
    // Spec workflow › Requirements (core specindex.go): a sample feature,
    // its requirements with the EARS check worked out ahead of time
    async SpecRequirements(feature) {
      if (db.specReq?.v !== 3) db.specReq = mockSpecReport(); // saved by an older preview
      const r = db.specReq;
      if (feature && !r.features.some((f) => f.name === feature)) throw new Error("no feature " + feature);
      return hnApplyStatus(clone(r));
    },
    // the Spec workflow's harness (core harness.go)
    async SpecHarness() {
      return hnView();
    },
    async AssignStep(step, responsible, approver, waiver) {
      const names = (responsible || []).map((x) => x.trim()).filter(Boolean);
      if (!names.length || !approver?.trim()) throw new Error("name who is responsible and who approves");
      const h = hn();
      const rule = HN_RULES.find((r) => r.step === step) || { step, responsible: [] };
      names.forEach((n, i) =>
        hnAddPerson(n, rule.responsible[Math.min(i, rule.responsible.length - 1)] || ""),
      );
      hnAddPerson(approver.trim(), "");
      h.assign[step] = {
        step,
        responsible: names,
        approver: approver.trim(),
        waiver: (waiver || "").trim(),
        at: new Date().toISOString(),
        by: h.me,
      };
      hnRecord({
        step,
        persona: rule.lead,
        person: h.me,
        action: "assigned",
        responsible: names,
        approver: approver.trim(),
        description: `${hnTitle(step)}: ${names.join(", ")} responsible, ${approver.trim()} approves`,
      });
      persist();
      return hnView();
    },
    async ApproveDoc(step, by, comment) {
      if (!by?.trim()) throw new Error("say who approves");
      hnDecide(step, "approve", comment, by, "");
      return hnView();
    },
    async People() {
      return clone(hn().people);
    },
    async SavePeople(ps) {
      hn().people = clone(ps);
      persist();
      return clone(hn().people);
    },
    async DecideProposal(feature, id, confirm, by) {
      if (!by?.trim()) throw new Error("say who decides: a person confirms or declines, never the AI");
      const h = hn();
      const p = h.proposals.find((x) => x.id === id);
      if (!p) throw new Error("no proposal " + id);
      if (p.state !== "open") throw new Error(`${id} was already ${p.state} by ${p.decidedBy}`);
      Object.assign(p, {
        state: confirm ? "confirmed" : "declined",
        decidedBy: by,
        decidedAt: new Date().toISOString(),
      });
      if (confirm)
        h.status[p.item] = {
          status: p.supersededBy ? "superseded" : "obsolete",
          supersededBy: p.supersededBy || "",
          reason: p.reason,
          statusBy: by,
          statusAt: p.decidedAt,
        };
      hnRecord({
        step: "clarify",
        persona: "product-owner",
        person: by,
        item: p.item,
        action: confirm ? (p.supersededBy ? "superseded" : "obsolete") : "declined",
        description: confirm
          ? `${h.status[p.item].status}${p.supersededBy ? " by " + p.supersededBy : ""}: ${p.reason} (${p.id})`
          : `Declined (${p.id})`,
      });
      persist();
      return hnView();
    },
    async ReviewStep(step) {
      hnStartReviews(step, db.wf?.steps?.find((x) => x.id === step)?.lastRun || "", false);
      return hnView();
    },
    async DismissFinding(step, reviewID, findingID, by, reason) {
      const h = hn();
      if (!by?.trim() || !reason?.trim()) throw new Error("say who dismisses the finding, and why");
      const a = h.assign[step];
      if (!a?.approver)
        throw new Error(`name ${hnTitle(step)}'s approver first: only they dismiss its findings`);
      if (a.approver.toLowerCase() !== by.trim().toLowerCase())
        throw new Error(
          `${a.approver} approves ${hnTitle(step)} (named for this step): approve as ${a.approver}, or change the approver`,
        );
      const r = (h.reviews || []).find((x) => x.id === reviewID);
      const f = r?.findings.find((x) => x.id === findingID);
      if (!f) throw new Error(`there is no finding ${findingID} in that review`);
      if (f.dismissed) throw new Error(`${findingID} is already dismissed`);
      f.dismissed = { by: a.approver, reason: reason.trim(), at: new Date().toISOString() };
      hnRecord({
        step,
        persona: r.persona,
        person: a.approver,
        run: r.run,
        item: f.id,
        action: "finding-dismissed",
        description: `${f.severity} ${f.id} (${r.personaName} review) dismissed: ${reason.trim()}`,
      });
      persist();
      return hnView();
    },
    async DecideWaiver(standard, approve, by, comment) {
      const h = hn();
      const a = h.assign.plan || {};
      const who = a.waiver || a.approver;
      if (!who) throw new Error("name Plan's approver (and its waiver approver, if another person) first");
      if (who.toLowerCase() !== (by || "").trim().toLowerCase())
        throw new Error(
          `${who} approves waivers for Plan (named for this step): decide as ${who}, or change the waiver approver`,
        );
      if (!approve && !comment?.trim()) throw new Error("say why the waiver is rejected");
      const r = h.compliance.find((x) => x.standard === standard);
      const e = {
        at: new Date().toISOString(),
        step: "plan",
        persona: "architect",
        person: who,
        item: standard,
        doc: "plan.md",
        action: approve ? "waiver-approved" : "waiver-rejected",
        description: comment?.trim() || "Waiver approved: " + r.reason,
      };
      r.waiver = e;
      h.record.push(e);
      persist();
      return hnView();
    },
    async Personas() {
      return hnPersonas();
    },
    async PersonaHistory(id) {
      const cur = hnPersonas().find((x) => x.id === id);
      if (!cur) throw new Error(`there is no persona "${id}"`);
      hnKeepPersona(cur);
      const kept = [...hn().personaVersions[id]];
      if (HN_BUILTIN[id] && !kept.some((v) => v.text === HN_BUILTIN[id]))
        kept.push({ version: 1, source: "built-in", text: HN_BUILTIN[id] });
      kept.sort((a, b) => b.version - a.version || b.source.localeCompare(a.source));
      const entries = (h) => h.record || [];
      const recs = [["", hn()], ...Object.entries(hn().features || {})];
      return kept.map((v, i) => {
        const ref = `${id}@${v.version}`;
        const runs = [];
        let changed = null;
        for (const [feature, h] of recs)
          for (const e of entries(h)) {
            if (e.persona !== id || e.personaVersion?.split(" ")[0] !== ref) continue;
            if (e.action === "persona-changed") changed = e;
            else if (e.action === "consulted" || e.action === "reviewed")
              runs.push({
                feature,
                step: e.step,
                run: e.run,
                at: e.at,
                how:
                  e.action === "reviewed"
                    ? "reviewed"
                    : e.description?.startsWith("Checked against")
                      ? "reviewed in the prompt"
                      : "led",
              });
          }
        runs.sort((a, b) => String(b.at).localeCompare(String(a.at)));
        return {
          version: v.version,
          source: v.source,
          current: v.text === cur.text,
          kept: true,
          text: v.text,
          diff: kept[i + 1] ? hnDiff(kept[i + 1].text, v.text) : [],
          changed,
          runs,
        };
      });
    },
    async SavePersona(text) {
      const fm = /^---\n([\s\S]*?)\n---/.exec(text)?.[1];
      if (fm == null)
        throw new Error("a persona starts with its settings between --- lines (id, name, version)");
      const get = (k) => (new RegExp("^" + k + ":\\s*([^#\\n]*)", "m").exec(fm)?.[1] || "").trim();
      const id = get("id"),
        version = Number(get("version"));
      if (!id) throw new Error("id is lowercase letters, digits and dashes, e.g. architect");
      const old = hnPersonas().find((x) => x.id === id);
      if (old && old.text !== text && version <= old.version)
        throw new Error(
          `raise the version above ${old.version} when you change it, so the record shows which wording was used`,
        );
      for (const k of ["knowledge", "standards"])
        for (const x of (get(k).replace(/^\[|\]$/g, "") || "")
          .split(",")
          .map((v) => v.trim())
          .filter(Boolean))
          if (!(db.kbs || []).some((kb) => kb.id === x))
            throw new Error(`there is no knowledge base "${x}": use the id shown in Library › Knowledge`);
      if (old) hnKeepPersona(old);
      (hn().personas ||= {})[id] = text;
      if (old?.text !== text) hnPersonaChanged(old, id, "");
      hnKeepPersona(hnPersonas().find((x) => x.id === id));
      persist();
      return hnPersonas();
    },
    async SetPersonaKnowledge(id, key, ids) {
      if (key !== "knowledge" && key !== "standards")
        throw new Error(`"${key}" is not a knowledge-base setting: use knowledge or standards`);
      const p = hnPersonas().find((x) => x.id === id);
      if (!p) throw new Error(`there is no persona "${id}"`);
      const [fm, ...rest] = p.text.replace(/^---\n/, "").split("\n---");
      let set = false;
      const lines = fm.split("\n").map((ln) => {
        const k = ln.split(":")[0].trim();
        if (k === "version") return "version: " + (p.version + 1);
        if (k !== key) return ln;
        set = true;
        const c = ln.indexOf(" #");
        return `${key}: [${ids.join(", ")}]` + (c >= 0 ? "  " + ln.slice(c).trim() : "");
      });
      if (!set) lines.push(`${key}: [${ids.join(", ")}]`);
      return this.SavePersona("---\n" + lines.join("\n") + "\n---" + rest.join("\n---"));
    },
    async ResetPersona(id) {
      const old = hnPersonas().find((x) => x.id === id);
      if (old) hnKeepPersona(old);
      delete (hn().personas ||= {})[id];
      if (old?.source === "project") hnPersonaChanged(old, id, "back to the built-in");
      persist();
      return hnPersonas();
    },
    async MarkObsolete(feature, item, supersededBy, reason, by) {
      if (!reason?.trim())
        throw new Error("give the reason: the clarification, conflict or change that makes it obsolete");
      const h = hn();
      const id = "P-" + (h.proposals.length + 1);
      h.proposals.push({
        id,
        item,
        supersededBy,
        reason,
        source: "you",
        by,
        at: new Date().toISOString(),
        state: "open",
      });
      hnRecord({
        person: by,
        item,
        action: "proposed",
        description: `Proposed ${supersededBy ? "superseded by " + supersededBy : "obsolete"}: ${reason} (${id})`,
      });
      return this.DecideProposal(feature, id, true, by);
    },
    // tracked steps' items (core queue.go)
    async StepQueue(step) {
      const all = (db.stepQueues ||= {});
      const tracked = ["clarify", "plan", "tasks", "implement", "verify"].includes(step);
      const q = tracked ? (all[step] ||= mockQueue(step)) : { items: [] };
      mockQueueCounts(q);
      return clone({
        ...q,
        step,
        tracked,
        approved: db.wf?.steps?.find((x) => x.id === step)?.status === "done",
      });
    },
    async SetStepQueue(step, runs, auto) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      Object.assign(q, { runs: runs || "together", auto: !!auto && step === "implement" });
      persist();
      return api.StepQueue(step);
    },
    async RunQueue(step) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      const open = q.items.filter((x) => x.state === "queued");
      const groups = q.runs === "item" ? open.map((x) => [x]) : [open];
      q.running = true;
      const next = () => {
        const g = groups.shift();
        if (q.stopping || !g || !g.length) {
          Object.assign(q, { running: false, current: [], stopping: false });
          persist();
          return;
        }
        for (const it of g) Object.assign(it, { state: "running", runs: (it.runs || 0) + 1, at: now() });
        q.current = g.map((x) => x.id);
        persist();
        setTimeout(() => {
          for (const it of g)
            if (step === "implement")
              Object.assign(
                it,
                q.auto
                  ? {
                      state: "done",
                      by: "the run's report (verified)",
                      verified: true,
                      evidence: "mvn test: 12 passed",
                      note: "",
                    }
                  : {
                      state: "review",
                      verified: true,
                      evidence: "mvn test: 12 passed",
                      note: "verified: accept it",
                    },
              );
            else Object.assign(it, { state: "done", by: "the check", note: "" });
          persist();
          next();
        }, 1400);
      };
      next();
    },
    async StopQueue(step) {
      ((db.stepQueues ||= {})[step] ||= mockQueue(step)).stopping = true;
      persist();
    },
    async QueueItemAction(step, id, action, note) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      const it = q.items.find((x) => x.id === id);
      if (!it) throw new Error("no item " + id);
      if (action === "waive" && !note?.trim()) throw new Error("say why it is waived");
      if (action === "accept" && step !== "implement")
        throw new Error("a requirement's check decides it here: redo it, or waive it");
      Object.assign(
        it,
        {
          accept: { state: "done", by: "you", note: "" },
          redo: { state: "queued", note: note || "run again", by: "redo" },
          reopen: { state: "queued", note: "", by: "" },
          waive: { state: "waived", by: "you", note },
        }[action],
        { at: now() },
      );
      persist();
      return api.StepQueue(step);
    },
    async SetQueueParallel(step, n) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      if (step !== "implement") throw new Error("only Implement's [P] tasks run side by side");
      q.parallel = Math.max(1, Math.min(4, n || 1));
      persist();
      return api.StepQueue(step);
    },
    async SetItemBudget(step, usd, tokens) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      Object.assign(q, { itemUsd: usd || 0, itemTokens: tokens || 0 });
      persist();
      return api.StepQueue(step);
    },
    async ExportPreset() {
      const d = ".codegen/exports/flowwright-trace";
      db.files[d + "/README.md"] =
        "# flowwright-trace: a Spec Kit preset\n\nCopy this folder into `.specify/presets/flowwright-trace/` and add it to `.specify/presets/.registry`.\n";
      persist();
      return d;
    },
    async SpecAttention() {
      const out = [];
      for (const step of ["clarify", "plan", "tasks", "implement", "verify"]) {
        const q =
          (db.stepQueues ||= {})[step] ||
          (step === "implement" ? ((db.stepQueues[step] = mockQueue(step)), db.stepQueues[step]) : null);
        if (!q || db.wf?.steps?.find((x) => x.id === step)?.status === "done") continue;
        const review = q.items.filter((x) => x.state === "review").length;
        const failed = q.items.filter((x) => x.state === "failed").length;
        if (review + failed)
          out.push({ step, title: db.wf?.steps?.find((x) => x.id === step)?.title || step, review, failed });
      }
      return out;
    },
    async ApproveQueue(step, by) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      mockQueueCounts(q);
      if (!q.complete)
        throw new Error(
          `${q.open} items still open in ${step}: each must be done or waived before the phase is approved`,
        );
      hnDecide(step, "approve", `All ${q.items.length} items done or waived`, by, "");
      const st = db.wf?.steps?.find((x) => x.id === step);
      if (st) st.status = "done";
      persist();
    },
    async PrepareTracking(feature) {
      const r = (db.specReq ||= mockSpecReport());
      return api.RunPrompt(
        `Prepare the Spec Kit feature \`${r.feature.dir}\` for Flow Studio's traceability, without changing what it says.`,
        {
          title: "Prepare " + r.feature.name + " for tracking",
        },
      );
    },
    // Knowledge: a file or folder anywhere on this computer (the desktop
    // app opens the system's picker)
    async PickKnowledgeFile() {
      return "/Users/you/Documents/Team Handbook/leave-policy.docx";
    },
    async PickKnowledgeFolder() {
      return "/Users/you/Documents/Team Handbook";
    },
    async ExportTrace(feature, format) {
      const r = (db.specReq ||= mockSpecReport());
      const p = r.feature.dir + "/traceability." + ({ csv: "csv", reqif: "reqif" }[format] || "md");
      db.files[p] =
        format === "csv"
          ? "requirement,status,design,tasks,tests\n" +
            r.matrix.rows
              .map((x) =>
                [x.id, x.status, x.design.join(" "), x.tasks.join(" "), x.tests.join(" ")].join(","),
              )
              .join("\n")
          : "# Traceability: " +
            r.feature.name +
            "\n\n| Requirement | Status | Design | Tasks | Tests |\n|---|---|---|---|---|\n" +
            r.matrix.rows
              .map(
                (x) =>
                  `| **${x.id}** ${x.text} | ${x.status} | ${x.design.join(", ") || "—"} | ${x.tasks.join(", ") || "—"} | ${x.tests.join(", ") || "—"} |`,
              )
              .join("\n");
      persist();
      return p;
    },
    async FixRequirementCase(feature, ids) {
      const r = (db.specReq ||= mockSpecReport());
      for (const it of r.items) {
        if (it.kind !== "requirement" || (ids?.length && !ids.includes(it.id))) continue;
        const f = it.ears?.findings?.find((x) => x.code === "case");
        if (!f) continue;
        it.text = f.fix;
        it.changed = now();
        it.ears.findings = it.ears.findings.filter((x) => x !== f);
      }
      persist();
      return clone(r);
    },
    async Connectors() {
      return clone(db.connectors || []);
    },
    async SaveConnector(c) {
      const e = extensions().find((x) => x.name === c.tool);
      if (!e) throw new Error(`no tool "${c.tool}"`);
      if (!(c.name || "").trim()) throw new Error("name the connector");
      const names = (e.params || []).map((p) => p.name);
      const dynamic = (c.dynamic || []).filter((n) => names.includes(n));
      const fixed = Object.fromEntries(
        Object.entries(c.fixed || {}).filter(
          ([k, v]) => names.includes(k) && !dynamic.includes(k) && String(v).trim(),
        ),
      );
      for (const p of e.params || [])
        if (p.required && !dynamic.includes(p.name) && !fixed[p.name])
          throw new Error(`${p.name} is required: give it a value, or let the AI decide it`);
      db.connectors ||= [];
      let id = c.id;
      if (!id) {
        const base =
          c.name
            .toLowerCase()
            .replace(/[^a-z0-9]+/g, "-")
            .replace(/^-|-$/g, "") || "connector";
        id = base;
        for (let i = 2; db.connectors.some((x) => x.id === id); i++) id = base + "-" + i;
      }
      const out = {
        id,
        name: c.name.trim(),
        desc: c.desc || "",
        tool: c.tool,
        fixed,
        dynamic,
        updated: now(),
      };
      db.connectors = [...db.connectors.filter((x) => x.id !== id), out].sort((a, b) =>
        a.name.localeCompare(b.name),
      );
      persist();
      return clone(out);
    },
    async DeleteConnector(id) {
      db.connectors = (db.connectors || []).filter((x) => x.id !== id);
      persist();
    },
    // a connector's own credentials, <NAME>.<id> (core connector_creds.go)
    async ConnectorCredentials(id, tool) {
      const c = id ? (db.connectors || []).find((x) => x.id === id) : null;
      if (id && !c) throw new Error(`no connector "${id}"`);
      const e = extensions().find((x) => x.name === (c ? c.tool : tool));
      if (!e) throw new Error(`no tool "${c ? c.tool : tool}"`);
      return (e.secrets || []).map((x) => {
        const st = infoOf(x);
        const own = c && (db.connSecrets || {})[x.name + "." + c.id];
        return own ? { ...st, via: own, own: true } : st;
      });
    },
    async SetConnectorSecret(id, name, value, scope) {
      const c = (db.connectors || []).find((x) => x.id === id);
      if (!c) throw new Error(`no connector "${id}"`);
      if (!String(value).trim()) return;
      (db.connSecrets ||= {})[name + "." + id] = scope === "project" ? "project" : "session";
      persist();
    },
    // what ran in these runs, for an AI that continues from them (core executedIn)
    async ExecutedIn(runs) {
      const lines = [];
      for (const id of runs || [])
        for (const e of db.events[id] || [])
          if (e.type === "tool.call")
            lines.push(
              `- ${e.tool || e.data?.tool || "tool"} ${JSON.stringify(e.args || e.data?.args || {})} → worked`,
            );
      return lines.join("\n");
    },
    async PrepareConnectors(ids) {
      return (ids || []).map((id) => {
        const c = (db.connectors || []).find((x) => x.id === id);
        return c
          ? { id, name: c.name, ready: true, note: "credentials ready" }
          : { id, name: id, ready: false, note: "this connector no longer exists" };
      });
    },
    async SetChatConnectors(flow, id, ids) {
      const sess = db.chats?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      for (const x of ids || [])
        if (!(db.connectors || []).some((c) => c.id === x)) throw new Error(`no connector "${x}"`);
      sess.connectors = [...new Set(ids || [])];
      persist();
      return clone(sess);
    },
    async SetChatSkills(flow, id, skills) {
      const sess = db.chats?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      const seen = new Set();
      sess.skills = (skills || []).filter((x) => x.path && !seen.has(x.path) && seen.add(x.path));
      persist();
      return clone(sess);
    },
    async ToolConnections() {
      return clone(db.connections || {});
    },
    async SaveToolConnection(tool, args) {
      db.connections ||= {};
      const clean = Object.fromEntries(Object.entries(args || {}).filter(([k, v]) => k && String(v).trim()));
      if (Object.keys(clean).length) db.connections[tool] = { args: clean, updated: now() };
      else delete db.connections[tool];
      persist();
      return clone(db.connections);
    },
    async RunConnector(tool, args) {
      const e = extensions().find((x) => x.name === tool);
      if (!e) throw new Error(`no tool "${tool}"`);
      const missing = (e.secrets || []).filter(
        (x) => !x.optional && ["ask", "missing"].includes(infoOf(x).via),
      );
      if (missing.length)
        throw new Error(
          `${missing.map((x) => x.name).join(", ")} has no value: set it for this session or the project`,
        );
      await wait(700);
      const out =
        e.sampleOutput ||
        JSON.stringify(
          [
            { id: "R-1", status: "open", owner: "ana", total: 120.5, ...args },
            { id: "R-2", status: "closed", owner: "bo", total: 80 },
          ],
          null,
          2,
        );
      const path = `.codegen/connections/${slug(tool)}/${new Date().toISOString().replace(/\D/g, "").slice(0, 14)}.json`;
      db.files[path] = out;
      persist();
      return { path, kind: "data", bytes: out.length, preview: out.slice(0, 400) };
    },
    async KnowledgeBases() {
      return clone(db.kbs || []);
    },
    async SaveKnowledgeBase(kb) {
      const name = String(kb.name || "").trim();
      if (!name) throw new Error("name the knowledge base");
      const sources = (kb.sources || []).filter((x) => String(x.value || "").trim());
      if (!sources.length)
        throw new Error("add at least one source: a folder, a file, a web page, a GitHub link or a tool");
      for (const x of sources) {
        if (x.kind === "github") {
          const g = parseGitHub(x.value);
          if (!g) throw new Error(`"${x.value}" is not a GitHub link: use ${GITHUB_HINT}`);
          x.value = g.link;
        }
        // the Knowledge Builder's kinds (core kbsources.go)
        if (["website", "signedin", "confluence"].includes(x.kind) && !/^https?:\/\/[^/\s]+/i.test(x.value))
          throw new Error(`${x.value}: give the whole address, starting with https://`);
        if (x.kind === "confluence" && !String(x.args?.secret || "").trim())
          throw new Error(
            `${x.value}: name the secret that holds your Confluence token (Settings › Secrets)`,
          );
      }
      db.kbs ||= [];
      const i = db.kbs.findIndex((k) => k.id === kb.id);
      let id = kb.id || slug(name) || "knowledge";
      if (!kb.id) for (let n = 2; db.kbs.some((k) => k.id === id); n++) id = slug(name) + "-" + n;
      const next = {
        stats: { documents: 0, passages: 0, tables: 0, bytes: 0 },
        ...(i >= 0 ? db.kbs[i] : {}),
        ...kb,
        id,
        name,
        sources,
      };
      if (i >= 0) db.kbs[i] = next;
      else db.kbs.push(next);
      persist();
      return clone(next);
    },
    async IndexKnowledgeBase(id) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb) throw new Error("no knowledge base " + id);
      await wait(900);
      // what each source gives in the preview
      const per = (x) =>
        x.kind === "folder"
          ? 12
          : x.kind === "github"
            ? 8
            : x.kind === "confluence"
              ? 14
              : x.kind === "website" || x.kind === "signedin"
                ? 1 + 2 * (Number(x.args?.follow) || 0)
                : 1;
      const docs = kb.sources.reduce((n, x) => n + per(x), 0);
      kb.stats = {
        sources: kb.sources.map((x) => ({
          key: x.kind + ":" + x.value,
          documents: per(x),
          ...(x.args?.exclude ? { filtered: 1 } : {}),
        })),
        documents: docs,
        passages: docs * 7,
        tables: kb.sources.some((x) => /\.(csv|json)$/.test(x.value)) ? 1 : 0,
        bytes: docs * 4200,
        // indexed before: only the changed files are read again
        kept: kb.indexed ? Math.max(0, docs - (kb.changed ? 2 : 0)) : 0,
      };
      kb.indexed = now();
      delete kb.changed;
      persist();
      onKnowledge(id, "indexed", { entries: String(kb.stats?.documents ?? "") });
      return clone(kb);
    },
    // Save as knowledge: the browser preview checks entries roughly (the
    // app checks every template: kbskill entries.go)
    async KnowledgeEntriesPrompt(source) {
      return `Turn this conversation into knowledge base entries in the app's templates. The source is this conversation: write source: ${source || "Conversation"}. Answer with the entries only, each starting with its "---" metadata block.`;
    },
    async CheckKnowledgeEntries(n) {
      return mockEntryChecks(String(n.markdown || "")).problems;
    },
    async SaveKnowledgeEntries(n) {
      const { entries, problems } = mockEntryChecks(String(n.markdown || ""));
      if (problems.some((p) => p.block))
        throw new Error(
          "Nothing was saved: these knowledge entries do not follow their templates. Fix them and save again.",
        );
      let kb = n.kb ? (db.kbs || []).find((k) => k.id === n.kb) : { name: n.name, desc: n.desc, sources: [] };
      if (!kb) throw new Error("no knowledge base " + n.kb);
      let sources = (kb.sources || []).filter((x) => !(n.files || []).includes(x.value));
      for (const f of n.files || []) delete db.files[f];
      const files = [];
      for (const e of entries) {
        db.entryIds = (db.entryIds || 0) + 1;
        const id = "kb-" + String(db.entryIds).padStart(4, "0");
        const file = `.codegen/knowledge/notes/${id}-${slug(e.title) || "entry"}.md`;
        db.files[file] =
          e.text.replace(/^id:.*$/m, "id: " + id).replace(/^status:.*$/m, "status: draft") + "\n";
        files.push(file);
        if (!sources.some((x) => x.value === file)) sources.push({ kind: "file", value: file });
      }
      kb = await api.SaveKnowledgeBase({ ...kb, desc: kb.desc || n.desc || "", sources });
      return { kb: await api.IndexKnowledgeBase(kb.id), files, ids: [], problems: problems };
    },
    // Knowledge › View: the documents as indexed (the browser preview splits
    // the project's files at their headings; a folder shows sample documents)
    async KnowledgeDocuments(id) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb) throw new Error("no knowledge base " + id);
      if (!kb.indexed) throw new Error("it is not indexed yet: index it first");
      return kbDocs(kb).map(({ text, ...d }) => d);
    },
    async KnowledgeDocument(id, name) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      const d = kb && kbDocs(kb).find((x) => x.name === name);
      if (!d) throw new Error(name + " is not in this knowledge base");
      const { text, ...e } = d;
      if (d.kind === "table") {
        const [head, ...rows] = text
          .trim()
          .split("\n")
          .map((l) => l.split(","));
        return { ...e, head, rowsShown: rows, file: db.files[name] != null ? name : "" };
      }
      return { ...e, passages: kbPassages(name, d.title, text), file: db.files[name] != null ? name : "" };
    },
    // the Knowledge Builder (core kbbuild.go, internal/kbbuild): the
    // preview fits the passages to the budget the same way, a little
    // simpler (no shares by priority, only an order by it)
    async KnowledgeBuild(id) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb) throw new Error("no knowledge base " + id);
      const ws = ((db.kbBuild ||= {})[id] ||= { kb: id, step: "sources", settings: {}, pins: {} });
      ws.settings = kbBuildFixed(ws.settings);
      const sources = (kb.sources || []).map((x) => ({
        key: x.kind + ":" + x.value,
        label:
          (x.args?.chat
            ? "Conversation: " + x.args.chat
            : x.args?.diagram
              ? "Diagram: " + x.args.diagram
              : x.args?.from || x.value) +
          (x.args?.sheets || x.args?.cells
            ? " (" + [x.args.sheets, x.args.cells].filter(Boolean).join(", ") + ")"
            : ""),
        kind: x.kind,
      }));
      const out = { workspace: structuredClone(ws), sources, indexed: kb.indexed || "" };
      if (kb.indexed) {
        const texts = {};
        out.gathered = kbGather(ws, sources, kb, texts);
        out.structure = kbStructure(ws, out.gathered, (k) => ws.edits?.[k]?.text || texts[k]?.original || "");
      }
      return out;
    },
    // a conversation into the builder (core kbchat.go): saved as a file,
    // added as a source with any of its own the person ticked, indexed, and
    // the builder at Shape with it first. The preview has no recorded runs,
    // so the answers are the screen's.
    async KnowledgeFromChat(c) {
      const turns = (c.turns || []).filter((t) => String(t.answer || "").trim());
      if (!turns.length) throw new Error("the conversation has no answers yet");
      let kb = c.kb
        ? (db.kbs || []).find((k) => k.id === c.kb)
        : { name: (c.name || "").trim(), desc: c.desc || "", sources: [] };
      if (!kb) throw new Error("no knowledge base " + c.kb);
      if (!kb.name) throw new Error("name the knowledge base");
      const firstQ = ((c.turns || []).find((t) => (t.q || "").trim())?.q || "").trim();
      const title = ((c.title || "").trim() || firstQ.replace(/\s+/g, " ") || "Conversation").slice(0, 80);
      let file = c.file || "";
      if (file && !/^\.codegen\/knowledge\/chats\/[^/]+\.md$/.test(file))
        throw new Error(file + " is not a saved file of this kind");
      if (!file) {
        const base = slug(title) || "notes";
        file = `.codegen/knowledge/chats/${base}.md`;
        for (let i = 2; db.files[file] != null; i++) file = `.codegen/knowledge/chats/${base}-${i}.md`;
      }
      // each question a heading, the answer's own headings a level down
      db.files[file] = turns
        .map(
          (t) =>
            `# ${(t.q || "Answer").replace(/\s+/g, " ").slice(0, 90)}\n\n${t.answer.replace(/^(#{1,5})(\s)/gm, "#$1$2").trim()}\n`,
        )
        .join("\n");
      const sources = [...(kb.sources || [])];
      const add = (x) => !sources.some((y) => y.kind === x.kind && y.value === x.value) && sources.push(x);
      add({ kind: "file", value: file, args: { chat: title } });
      for (const x of c.sources || [])
        if (["folder", "file", "url"].includes(x.kind) && x.value) add({ kind: x.kind, value: x.value });
      kb = await api.SaveKnowledgeBase({ ...kb, sources });
      await api.KnowledgeBuild(kb.id);
      const ws = db.kbBuild[kb.id],
        key = "file:" + file;
      ws.step = "shape";
      ws.from = { title, source: key, file, turns: turns.length, at: new Date().toISOString() };
      ws.settings = kbBuildFixed({
        ...ws.settings,
        goal: ws.settings.goal || firstQ.slice(0, 200),
        priority: { ...(ws.settings.priority || {}), [key]: "high" },
      });
      persist();
      return { kb: await api.IndexKnowledgeBase(kb.id), file };
    },
    // Diagrams (core kbdiagram.go): the preview's AI reads a picture by its
    // file name; the picture itself is kept in memory (blobs), as
    // attachments are
    async AddKnowledgeDiagram(id, name, data) {
      const mime = (String(data).match(/^data:([^;,]+)/) || [])[1] || "";
      const ext = { "image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp" }[
        mime
      ];
      if (!ext)
        throw new Error(
          "choose a PNG, JPEG, GIF or WebP picture (export a drawing or a PDF page as one first)",
        );
      await api.KnowledgeBuild(id);
      const ws = db.kbBuild[id];
      ws.diagrams ||= [];
      const raw = String(name || "")
        .replace(/\.[^.]+$/, "")
        .replace(/[-_]+/g, " ")
        .trim();
      const title =
        !raw || /^(pasted|image)/i.test(raw) ? "Diagram" : raw[0].toUpperCase() + raw.slice(1, 80);
      const dir = `.codegen/knowledge/diagrams/${id}/`;
      let base = slug(title) || "diagram";
      for (let i = 2; ws.diagrams.some((d) => d.file === dir + base + ".md"); i++)
        base = `${slug(title)}-${i}`;
      const image = dir + base + ext;
      const b64 = String(data).replace(/^data:[^,]*,/, "");
      blobs.set(image, { rel: image, b64, mime, size: Math.floor((b64.length * 3) / 4) });
      ws.diagrams.push({
        id: "d" + Math.random().toString(36).slice(2, 10),
        title,
        name: String(name || ""),
        image,
        file: dir + base + ".md",
        added: now(),
      });
      persist();
      return api.KnowledgeBuild(id);
    },
    async AnalyzeKnowledgeDiagram(id, diagram, note) {
      await api.KnowledgeBuild(id);
      const d = (db.kbBuild[id].diagrams || []).find((x) => x.id === diagram);
      if (!d) throw new Error("that picture is no longer in this knowledge base");
      await wait(900);
      const n = (d.name + " " + d.title + " " + (note || "")).toLowerCase();
      const kind = /seq/.test(n)
        ? "sequence"
        : /activ|flow/.test(n)
          ? "activity"
          : /process|bpmn|business/.test(n)
            ? "process"
            : /arch|component/.test(n)
              ? "architecture"
              : "other";
      const answered = (d.questions || []).filter((q) => q.a?.trim());
      const text =
        kind === "sequence"
          ? "It shows how a card payment is approved.\n\n## Participants\n\nShop, Payment service, Bank.\n\n## Messages\n\n1. Shop sends the payment to the Payment service.\n2. The Payment service asks the Bank to approve it.\n3. The Bank answers approved or declined.\n4. The Payment service tells the Shop.\n\n```mermaid\nsequenceDiagram\n  Shop->>Payment service: pay\n  Payment service->>Bank: approve?\n  Bank-->>Payment service: approved / declined\n  Payment service-->>Shop: result\n```"
          : "It shows how a refund is handled.\n\n## Steps\n\n1. The customer asks for a refund.\n2. Support checks the order.\n3. Over 500 EUR? Yes: a manager approves it. No: go on.\n4. Finance pays it back.\n\n```mermaid\nflowchart TD\n  A[Customer asks] --> B[Support checks]\n  B --> C{Over 500 EUR?}\n  C -- yes --> D[Manager approves]\n  C -- no --> E[Finance pays]\n  D --> E\n```";
      const asks =
        kind === "sequence"
          ? ["What does the dashed arrow back to the Shop mean?", 'Who is "PSP" in the note at the bottom?']
          : [
              "Who is the manager who approves: a team lead or Finance?",
              "What happens when a refund is declined?",
            ];
      const read = answered.length
        ? text + "\n\n" + answered.map((q) => `- ${q.q.replace(/\?$/, "")}: ${q.a}`).join("\n")
        : text;
      if (d.text && d.text !== read)
        d.versions = [...(d.versions || []), { text: d.text, by: d.by, at: d.at }].slice(-10);
      Object.assign(d, {
        kind: d.kind || kind,
        text: read,
        by: "ai",
        at: now(),
        run: "preview",
        questions: [...answered, ...asks.filter((q) => !answered.some((a) => a.q === q)).map((q) => ({ q }))],
      });
      return kbDiagramWrite(id, d);
    },
    async SaveKnowledgeDiagram(id, diagram, e) {
      const kinds = [
        "sequence",
        "activity",
        "process",
        "architecture",
        "data",
        "state",
        "org",
        "screen",
        "other",
      ];
      if (e.kind && !kinds.includes(e.kind)) throw new Error(`"${e.kind}" is not a kind of diagram`);
      await api.KnowledgeBuild(id);
      const d = (db.kbBuild[id].diagrams || []).find((x) => x.id === diagram);
      if (!d) throw new Error("that picture is no longer in this knowledge base");
      if ((e.title || "").trim()) d.title = e.title.trim().slice(0, 80);
      d.kind = e.kind || "";
      const text = (e.text || "").trim();
      if (text !== (d.text || "")) {
        if (d.text) d.versions = [...(d.versions || []), { text: d.text, by: d.by, at: d.at }].slice(-10);
        Object.assign(d, { text, by: "you", at: now() });
      }
      d.questions = (e.questions || [])
        .filter((q) => (q.q || "").trim())
        .map((q) => ({ q: q.q.trim(), ...(q.a?.trim() ? { a: q.a.trim() } : {}) }));
      if (!d.text) {
        persist();
        return api.KnowledgeBuild(id);
      }
      return kbDiagramWrite(id, d);
    },
    async RestoreKnowledgeDiagram(id, diagram, version) {
      await api.KnowledgeBuild(id);
      const d = (db.kbBuild[id].diagrams || []).find((x) => x.id === diagram);
      const v = d?.versions?.[version];
      if (!v) throw new Error("no such version: open the picture again");
      d.versions = [...d.versions, { text: d.text, by: d.by, at: d.at }].slice(-10);
      Object.assign(d, { text: v.text, by: "you", at: now() });
      return kbDiagramWrite(id, d);
    },
    async RemoveKnowledgeDiagram(id, diagram) {
      await api.KnowledgeBuild(id);
      const ws = db.kbBuild[id];
      const d = (ws.diagrams || []).find((x) => x.id === diagram);
      if (!d) throw new Error("that picture is no longer in this knowledge base");
      const only = (db.kbs || []).find((k) => k.id === id)?.sources || [];
      if (only.length === 1 && only[0].value === d.file)
        throw new Error("it is all this knowledge base reads: add another source first");
      ws.diagrams = ws.diagrams.filter((x) => x !== d);
      blobs.delete(d.image);
      delete db.files[d.file];
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (kb?.sources.some((x) => x.value === d.file)) {
        await api.SaveKnowledgeBase({ ...kb, sources: kb.sources.filter((x) => x.value !== d.file) });
        await api.IndexKnowledgeBase(id);
      }
      persist();
      return api.KnowledgeBuild(id);
    },
    async SaveKnowledgeBuild(id, step, settings) {
      await api.KnowledgeBuild(id);
      const ws = db.kbBuild[id];
      if (["sources", "gather", "shape", "structure", "publish"].includes(step)) ws.step = step;
      ws.settings = kbBuildFixed(settings || {});
      persist();
      return api.KnowledgeBuild(id);
    },
    async PinKnowledgeItems(id, keys, pin) {
      if (!["", "keep", "drop"].includes(pin || "")) throw new Error(`"${pin}": keep, drop, or empty`);
      await api.KnowledgeBuild(id);
      const ws = db.kbBuild[id];
      for (const k of keys || []) {
        if (pin) ws.pins[k] = pin;
        else delete ws.pins[k];
      }
      persist();
      return api.KnowledgeBuild(id);
    },
    // Shape (core kbshape.go): the preview's AI is a few rules: shorten,
    // merge, a replacement named in the note, an order by title, and
    // conflicts between passages under the same heading with other numbers
    async KnowledgeItem(id, key) {
      const { ws, texts, text } = await kbShape$(id);
      const x = texts[key];
      if (!x) throw new Error("that passage is no longer in the knowledge base");
      const t = text(key);
      return {
        key,
        doc: x.it.doc,
        title: x.it.title,
        heading: x.it.heading,
        text: t,
        original: x.original,
        stamp: kbStamp(t),
        edited: x.it.edited || "",
        versions: structuredClone(ws.edits?.[key]?.versions || []),
      };
    },
    async SaveKnowledgeItem(id, key, text, stamp) {
      if (!String(text || "").trim())
        throw new Error("a passage needs some words: to leave it out, use Leave out");
      const { ws, texts, text: cur } = await kbShape$(id);
      if (!texts[key]) throw new Error("that passage is no longer in the knowledge base");
      if (kbStamp(cur(key)) !== stamp)
        throw new Error("this passage changed since you opened it: open it again");
      kbSetEdit(ws, texts[key], text.replace(/[ \n]+$/, ""), "you");
      persist();
      return api.KnowledgeBuild(id);
    },
    async RestoreKnowledgeItem(id, key, version) {
      const { ws, texts } = await kbShape$(id);
      const x = texts[key];
      if (!x) throw new Error("that passage is no longer in the knowledge base");
      const vs = ws.edits?.[key]?.versions || [];
      if (version >= vs.length) throw new Error("no such version");
      kbSetEdit(ws, x, version < 0 ? x.original : vs[version].text, "you");
      persist();
      return api.KnowledgeBuild(id);
    },
    async ForgetKnowledgeEdit(id, key) {
      await api.KnowledgeBuild(id);
      delete db.kbBuild[id].edits?.[key];
      persist();
      return api.KnowledgeBuild(id);
    },
    async CorrectKnowledgeItems(id, keys, note) {
      if (!String(note || "").trim()) throw new Error("say what to correct");
      if (!keys?.length) throw new Error("choose the passages to correct");
      const { g, texts, text } = await kbShape$(id);
      await wait(700);
      const xs = g.items.filter((it) => keys.includes(it.key)).map((it) => texts[it.key]);
      const changes = [];
      const mk = (x, after, remove) => ({
        key: x.it.key,
        title: x.it.title,
        heading: x.it.heading,
        before: text(x.it.key),
        ...(remove ? { remove: true } : { after }),
        stamp: kbStamp(text(x.it.key)),
        by: "ai",
        note,
      });
      if (/merge|combine/i.test(note) && xs.length > 1) {
        changes.push(mk(xs[0], xs.map((x) => text(x.it.key).trim()).join("\n\n")));
        for (const x of xs.slice(1)) changes.push(mk(x, "", true));
      } else
        for (const x of xs) {
          const t = text(x.it.key);
          const sentences = t.match(/[^.!?]+[.!?]+/g) || [t];
          const after = /short|brief|condense/i.test(note)
            ? sentences.length > 1
              ? sentences[0].trim()
              : t
                  .split(/\s+/)
                  .slice(0, Math.max(4, Math.ceil(t.split(/\s+/).length * 0.6)))
                  .join(" ") + "…"
            : t
                .replace(/\s+([,.])/g, "$1")
                .replace(/  +/g, " ")
                .trim();
          if (after && after !== t.trim()) changes.push(mk(x, after));
        }
      return { changes, unchanged: xs.length - changes.length, runs: ["preview"] };
    },
    async FindKnowledgeChanges(id, find, withText, note) {
      find = String(find || "").trim();
      if (!find) throw new Error("say what to find");
      const { g, texts, text } = await kbShape$(id);
      const re = new RegExp(find.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"), "gi");
      let to = withText || "";
      if (note) {
        await wait(600);
        to = (note.match(/(?:write it|to|as|into)\s+["“]?([^\s"”]+)/i) || [])[1] || "";
      }
      const out = { changes: [], unchanged: 0, runs: note ? ["preview"] : [] };
      for (const it of g.items) {
        const t = text(it.key);
        if (!t.toLowerCase().includes(find.toLowerCase())) continue;
        const after = to || !note ? t.replace(re, to) : t;
        if (after === t) {
          out.unchanged++;
          continue;
        }
        const x = texts[it.key];
        out.changes.push({
          key: it.key,
          title: x.it.title,
          heading: x.it.heading,
          before: t,
          after,
          stamp: kbStamp(t),
          by: note ? "ai" : "you",
          note: note || `${find} → ${withText}`,
        });
      }
      return out;
    },
    async ApplyKnowledgeChanges(id, changes) {
      if (!changes?.length) throw new Error("choose the changes to keep");
      const { ws, texts, text } = await kbShape$(id);
      for (const c of changes) {
        if (!texts[c.key]) throw new Error("that passage is no longer in the knowledge base");
        if (kbStamp(text(c.key)) !== c.stamp)
          throw new Error(
            `"${texts[c.key].it.title}" changed since this was proposed: nothing was kept. Propose it again`,
          );
      }
      for (const c of changes)
        if (c.remove) ws.pins[c.key] = "drop";
        else if (String(c.after || "").trim())
          kbSetEdit(ws, texts[c.key], c.after, c.by === "ai" ? "ai" : "you", c.note);
      persist();
      return api.KnowledgeBuild(id);
    },
    async OrderKnowledgeItems(id) {
      const { g } = await kbShape$(id);
      const kept = g.items.filter((it) => it.kept);
      if (kept.length < 2) throw new Error("there is nothing to order: fewer than two passages are kept");
      await wait(600);
      const keys = [...kept]
        .sort((a, b) => (a.heading || a.title).localeCompare(b.heading || b.title))
        .map((it) => it.key);
      return { keys, run: "preview" };
    },
    async SaveKnowledgeOrder(id, keys) {
      await api.KnowledgeBuild(id);
      const ws = db.kbBuild[id];
      if (keys?.length) ws.order = [...new Set(keys)];
      else delete ws.order;
      persist();
      return api.KnowledgeBuild(id);
    },
    async FindKnowledgeConflicts(id) {
      const { ws, g, text } = await kbShape$(id);
      await wait(800);
      const kept = g.items.filter((it) => it.kept);
      const nums = (t) => (t.match(/\d+(?:[.,]\d+)?/g) || []).join(",");
      const found = [];
      for (let i = 0; i < kept.length; i++)
        for (let j = i + 1; j < kept.length; j++) {
          const a = kept[i];
          const b = kept[j];
          const h = (it) =>
            (it.heading || it.title)
              .split("›")
              .pop()
              .trim()
              .toLowerCase()
              .replace(/\s*period$/, "");
          if (h(a) !== h(b) || a.doc === b.doc) continue;
          if (!nums(text(a.key)) || nums(text(a.key)) === nums(text(b.key))) continue;
          const says = (it) => (text(it.key).match(/[^.!?]*\d[^.!?]*[.!?]?/) || [text(it.key)])[0].trim();
          found.push({
            id: "c-" + a.key + "-" + b.key,
            topic: a.heading || a.title,
            sides: [
              { key: a.key, says: says(a) },
              { key: b.key, says: says(b) },
            ],
            found: now(),
          });
        }
      const settled = (ws.conflicts || []).filter((c) => c.choice);
      ws.conflicts = [...settled, ...found.filter((c) => !settled.some((x) => x.id === c.id))];
      persist();
      return api.KnowledgeBuild(id);
    },
    async ResolveKnowledgeConflict(id, conflict, choice, use, note) {
      if (!["", "use", "both", "ask"].includes(choice || "")) throw new Error(`"${choice}": use, both, ask`);
      await api.KnowledgeBuild(id);
      const ws = db.kbBuild[id];
      const c = (ws.conflicts || []).find((x) => x.id === conflict);
      if (!c) throw new Error("that conflict is no longer there: find conflicts again");
      for (const k of c.pinned || []) if (ws.pins[k] === "drop") delete ws.pins[k];
      Object.assign(c, { pinned: [], use: "", note: "" });
      if (choice === "use") {
        if (!c.sides.some((sd) => sd.key === use)) throw new Error("choose one of the conflict's passages");
        c.use = use;
        for (const sd of c.sides)
          if (sd.key !== use && !ws.pins[sd.key]) (ws.pins[sd.key] = "drop"), c.pinned.push(sd.key);
      }
      if (choice === "ask") c.note = String(note || "").trim();
      c.choice = choice || "";
      persist();
      return api.KnowledgeBuild(id);
    },
    // Structure (core kbstructure.go) in the preview
    async SortKnowledgeItems(id) {
      const { ws, g, text } = await kbShape$(id);
      await wait(800);
      ws.classes ||= {};
      for (const it of g.items.filter((x) => x.kept)) {
        if (ws.classes[it.key]?.by === "you") continue;
        const t = text(it.key);
        const c = /\b(must|must not|may not|should)\b/i.test(t)
          ? ["business-rule", 80]
          : /\b(within|until|at most|only when|limit)\b/i.test(t)
            ? ["business-rule", 70]
            : /\b(open|ships?|carriers?)\b.*\d|\d.*\b(working days|days)\b/i.test(t)
              ? ["reference", 65]
              : /^\s*(how to|1\.)/im.test(it.heading + "\n" + t)
                ? ["how-to", 70]
                : /\b(owner|steward)\b/i.test(t)
                  ? ["data-ownership", 75]
                  : /\b(confidential|restricted|retention|retain)\b/i.test(t)
                    ? ["data-classification", 75]
                    : /\b(comes from|feeds|lineage|loaded into)\b/i.test(t)
                      ? ["data-lineage", 70]
                      : it.kind === "table"
                        ? ["reference", 75]
                        : /\b(is a|means|stands for)\b/i.test(t)
                          ? [kbWords(t) < 40 ? "term" : "concept", 65]
                          : [kbGuess(it).type, 45];
        ws.classes[it.key] = { type: c[0], sure: c[1], by: "ai" };
      }
      persist();
      return api.KnowledgeBuild(id);
    },
    async SetKnowledgeTypes(id, keys, type) {
      if (type && !KB_TYPE[type]) throw new Error(`"${type}" is not a type of entry the AI writes`);
      await api.KnowledgeBuild(id);
      const ws = db.kbBuild[id];
      ws.classes ||= {};
      for (const k of keys || [])
        if (type) ws.classes[k] = { type, sure: 100, by: "you" };
        else delete ws.classes[k];
      persist();
      return api.KnowledgeBuild(id);
    },
    async PlanKnowledgeEntries(id, group) {
      const { ws, g, text } = await kbShape$(id);
      const kept = g.items.filter((x) => x.kept);
      if (!kept.length) throw new Error("nothing is kept: keep passages in Gather first");
      ws.group = group === "type" ? "type" : "";
      ws.entries = kbCarry(kbPlanEntries(ws, kept, text), ws.entries);
      persist();
      return api.KnowledgeBuild(id);
    },
    async RepartitionKnowledge(id, note) {
      const { ws, g } = await kbShape$(id);
      const kept = g.items.filter((x) => x.kept);
      if (kept.length < 2) throw new Error("there is nothing to group: fewer than two passages are kept");
      await wait(800);
      // the preview's AI: one entry per type across the documents
      const by = new Map();
      for (const it of kept) {
        const t = kbClassOf(ws, it).type;
        if (!by.has(t)) by.set(t, []);
        by.get(t).push(it.key);
      }
      const entries = [...by].map(([type, items]) => ({
        title: (KB_TYPE[type]?.pick || type).replace(/^./, (c) => c.toUpperCase()).slice(0, 70),
        type,
        items,
      }));
      return { entries: kbNamed(entries), run: "preview", note };
    },
    async SaveKnowledgePlan(id, entries) {
      const { ws, g } = await kbShape$(id);
      const kept = new Set(g.items.filter((x) => x.kept).map((x) => x.key));
      const seen = new Map();
      const plan = (entries || []).map((e) => {
        const p = {
          title: String(e.title || "").slice(0, 70),
          type: e.type,
          items: [...new Set(e.items || [])],
          ...(e.parts > 1 ? { part: e.part, parts: e.parts } : {}),
        };
        if (!p.title.trim()) throw new Error("an entry needs a title");
        if (!KB_TYPE[p.type]) throw new Error(`"${p.title}": "${p.type}" is not a type the AI writes`);
        if (!p.items.length) throw new Error(`"${p.title}" has no passages`);
        for (const k of p.items) {
          if (!kept.has(k)) throw new Error(`"${p.title}" has a passage that is not kept`);
          if (seen.has(k) && !(p.parts > 1 && seen.get(k) === p.items[0]))
            throw new Error(`a passage is in two entries, "${p.title}" and another: move it to one`);
          seen.set(k, p.items[0]);
        }
        return p;
      });
      ws.entries = kbCarry(kbNamed(plan), ws.entries);
      persist();
      return api.KnowledgeBuild(id);
    },
    async WriteKnowledgeEntries(id, ids) {
      const st = await api.KnowledgeBuild(id);
      const { ws, text } = await kbShape$(id);
      const todo = st.structure.entries.filter((e) =>
        ids?.length ? ids.includes(e.id) : !e.markdown || e.stale,
      );
      if (!todo.length) throw new Error("every entry is written: choose one to write again");
      await wait(900);
      for (const e of todo.slice(0, 40)) {
        const p = ws.entries.find((x) => x.id === e.id);
        const passages = kbPlanText(p, text);
        kbRewrite(p, kbWriteEntry(p, passages, e.sources), kbStamp(passages), "ai");
      }
      persist();
      return api.KnowledgeBuild(id);
    },
    async SaveKnowledgeEntry(id, entry, markdown, by) {
      const { entries } = mockEntryChecks(String(markdown || ""));
      if (entries.length !== 1) throw new Error('an entry is one "---" metadata block and its headings');
      const { ws, text } = await kbShape$(id);
      const p = (ws.entries || []).find((x) => x.id === entry);
      if (!p) throw new Error("that entry is no longer planned: open Structure again");
      if (KB_TYPE[entries[0].type]) p.type = entries[0].type;
      if (entries[0].title) p.title = entries[0].title.slice(0, 70);
      kbRewrite(
        p,
        markdown.replace(/^id:.*$/m, "id: new-" + p.num),
        kbStamp(kbPlanText(p, text)),
        by === "ai" ? "ai" : "you",
      );
      persist();
      return api.KnowledgeBuild(id);
    },
    async RestoreKnowledgeEntry(id, entry, version) {
      const { ws, text } = await kbShape$(id);
      const p = (ws.entries || []).find((x) => x.id === entry);
      if (!p) throw new Error("that entry is no longer planned: open Structure again");
      const v = (p.versions || [])[version];
      if (!v) throw new Error("no such version: open the entry again");
      kbRewrite(p, v.text.replace(/^title:.*$/m, "title: " + p.title), kbStamp(kbPlanText(p, text)), "you");
      persist();
      return api.KnowledgeBuild(id);
    },
    // Publish (core kbpublish.go): the preview's Confluence is a list of
    // pages by title (db.confPages); files are not written, only listed
    async SaveKnowledgePublish(id, settings) {
      await api.KnowledgeBuild(id);
      db.kbBuild[id].publish = structuredClone(settings || {});
      persist();
      return api.KnowledgeBuild(id);
    },
    async ChooseKnowledgePublishPath(name, kind) {
      const base = "/Users/you/Documents/" + (slug(name) || "knowledge");
      return kind === "folder" ? base : base + ".zip";
    },
    async PublishKnowledge(id, settings, dry, overwrite) {
      const set = structuredClone(settings || {});
      set.confluence ||= {};
      set.connector ||= {};
      if (!set.drafts && !set.path && !set.confluence.on && !set.connector.on)
        throw new Error("choose where to publish");
      await api.SaveKnowledgePublish(id, set);
      const st = await api.KnowledgeBuild(id);
      const kb = db.kbs.find((k) => k.id === id);
      const at = new Date().toISOString();
      const rep = { dry: !!dry, at, outcomes: [], counts: {}, left: [] };
      const add = (o) => (rep.outcomes.push(o), (rep.counts[o.action] = (rep.counts[o.action] || 0) + 1));
      const es = [];
      for (const e of st.structure?.entries || []) {
        if (!e.markdown)
          rep.left.push({ entry: e.id, title: e.title, action: "skip", note: "not written yet" });
        else if (e.block)
          rep.left.push({
            entry: e.id,
            title: e.title,
            action: "skip",
            note: "a problem stops it being saved: fix it in Structure",
          });
        else es.push(e);
      }
      if (!es.length)
        throw new Error("no entries are ready: write them in Structure, and fix what stops saving");
      const ws = db.kbBuild[id];
      const pub = structuredClone(ws.published || {});
      if (set.drafts) {
        let into = set.into === "new" ? "" : set.into || id;
        const name = set.into === "new" ? set.intoName || kb.name + " entries" : "";
        const target = into ? db.kbs.find((k) => k.id === into) : null;
        if (into && !target)
          add({ target: "drafts", title: into, action: "fail", note: "there is no knowledge base " + into });
        else if (dry)
          es.forEach((e) =>
            add({
              target: "drafts",
              entry: e.id,
              title: e.title,
              action: "save",
              note:
                "as a draft in " +
                (target
                  ? target.id === id
                    ? "this knowledge base"
                    : target.name
                  : "a new knowledge base, " + name),
            }),
          );
        else {
          const r = await api.SaveKnowledgeEntries({
            kb: into,
            name,
            files: pub.kb && pub.kb === into ? pub.files : [],
            source: kb.name,
            markdown: es.map((e) => e.markdown.trim()).join("\n\n"),
          });
          pub.kb = r.kb.id;
          pub.files = r.files;
          es.forEach((e, i) =>
            add({
              target: "drafts",
              entry: e.id,
              title: e.title,
              action: "save",
              note: "as a draft in " + r.kb.name,
              link: r.files[i] || "",
            }),
          );
        }
      }
      if (set.path) {
        const zip = /\.zip$/i.test(set.path);
        es.forEach((e) =>
          add({
            target: "files",
            entry: e.id,
            title: e.title,
            action: "write",
            link: `${e.pack || "other"}/${e.type}/${String(e.num).padStart(3, "0")}-${slug(e.title) || "entry"}.md`,
            note: zip ? "in " + set.path.split("/").pop() : "",
          }),
        );
      }
      if (set.confluence.on) {
        const c = set.confluence;
        let host = "";
        try {
          host = new URL(c.link).origin;
        } catch {
          add({
            target: "confluence",
            title: "Confluence",
            action: "fail",
            note: "paste a link to a Confluence space or page, starting with https://",
          });
        }
        if (host && !c.secret)
          add({
            target: "confluence",
            title: "Confluence",
            action: "fail",
            note: "name the secret that holds your Confluence token (Settings › Secrets)",
          });
        else if (host) {
          const pages = (db.confPages ||= {});
          const mode = c.exists || "update";
          const put = (entry, title) => {
            const old = pages[title];
            const o = { target: "confluence", entry, title, action: "create" };
            if (old) {
              o.page = old.id;
              o.link = host + "/wiki/spaces/X/pages/" + old.id;
              o.action =
                mode === "skip"
                  ? "skip"
                  : old.made
                    ? "update"
                    : mode === "overwrite"
                      ? "overwrite"
                      : mode === "append"
                        ? "append"
                        : "skip";
              if (o.action === "skip")
                o.note =
                  mode === "update"
                    ? "a page of this title is there, not made by this: left as it is"
                    : "a page of this title is there: left as it is";
              if (o.action === "overwrite" && !dry && !(overwrite || []).includes(old.id))
                Object.assign(o, { action: "skip", note: "not replaced: you did not confirm this page" });
            }
            if (!dry && o.action !== "skip") {
              const pg = old || { id: String(1000 + Object.keys(pages).length) };
              if (o.action !== "append") pg.made = true;
              pages[title] = pg;
              o.page = pg.id;
              o.link = host + "/wiki/spaces/X/pages/" + pg.id;
            }
            add(o);
          };
          put("", kb.name + ": knowledge");
          es.forEach((e) => put(e.id, e.title));
        }
      }
      if (set.connector.on) {
        const t = extensions().find((x) => x.name === set.connector.tool);
        if (!t)
          add({
            target: "connector",
            title: set.connector.tool || "Connector",
            action: "fail",
            note: `no tool "${set.connector.tool || ""}"`,
          });
        else
          es.forEach((e) =>
            add({ target: "connector", entry: e.id, title: e.title, action: "write", note: t.name }),
          );
      }
      if (!dry) {
        pub.last = rep;
        ws.published = pub;
        // a new knowledge base, once made, is where the drafts go next time
        if (ws.publish?.into === "new" && pub.kb) Object.assign(ws.publish, { into: pub.kb, intoName: "" });
      }
      persist();
      if (!dry) {
        const n = new Set(
          rep.outcomes
            .filter((o) => o.entry && o.action !== "fail" && o.action !== "skip")
            .map((o) => o.entry),
        ).size;
        onKnowledge(id, "published", { entries: String(n), report: JSON.stringify(rep).slice(0, 20000) });
      }
      return rep;
    },
    async FixKnowledgeEntry(id, entry, note) {
      const st = await api.KnowledgeBuild(id);
      const e = st.structure.entries.find((x) => x.id === entry);
      if (!e) throw new Error("that entry is no longer planned: open Structure again");
      if (!e.markdown) throw new Error("write it first");
      if (!e.problems.length && !String(note || "").trim())
        throw new Error("it has no problems: say what to change");
      await wait(700);
      let after = e.markdown;
      if (!/^##\s+Summary\s*$/m.test(after))
        after = after.replace(/\n---\n/, "\n---\n\n## Summary\nWhat this entry covers.\n");
      if (!/^##\s+Sources\s*$/m.test(after))
        after = after.trimEnd() + `\n\n## Sources\n${e.sources.join("; ")}\n`;
      if (/^tags:\s*\[\s*\]\s*$/m.test(after)) after = after.replace(/^tags:.*$/m, "tags: [knowledge]");
      after = after.replace(
        /\nNot stated in source\./g,
        "\nNot stated in source. (Check it with the owner.)",
      );
      return { entry, before: e.markdown, after, problems: mockEntryChecks(after).problems, run: "preview" };
    },
    // condensing a knowledge base (core kbcondense.go): the preview
    // shortens each document a little and flags one for review; a document
    // with three or more "##" headings is done in sections, one per heading
    async PlanCondense(id) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb?.indexed) throw new Error("index it first: condensing reads its documents as indexed");
      const docs = kbDocs(kb).filter((d) => d.kind !== "table");
      const parts = condenseParts(docs);
      const done = new Set(
        ((db.condense || {})[id]?.docs || [])
          .filter((d) => d.review !== "rejected" && d.format === 3)
          .map((d) => d.source || d.name),
      );
      const toDo = parts.filter((d) => !done.has(d.name)).length;
      // of those, the ones you edited by hand: kept unless you choose otherwise
      const edited = ((db.condense || {})[id]?.docs || []).filter(
        (d) => d.edited && d.file && !done.has(d.source || d.name),
      ).length;
      return {
        edited,
        documents: docs.length,
        parts: parts.length,
        split: new Set(parts.filter((p) => p.doc).map((p) => p.doc)).size,
        toDo,
        calls: toDo + 1,
        tables: kbDocs(kb).length - docs.length,
        parallel: 3,
        model: "gpt-5-mini",
      };
    },
    async CondenseStatus(id) {
      const st = clone((db.condense || {})[id] || { kb: id, docs: [] });
      st.oldFormat = (st.docs || []).filter((d) => d.file && d.format !== 3).length;
      return st;
    },
    async StopCondense(id) {
      const st = (db.condense || {})[id];
      if (st) st.stop = true;
    },
    async CondenseKnowledgeBase(id, redoEdited) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb?.indexed) throw new Error("index it first: condensing reads its documents as indexed");
      db.condense ||= {};
      const prev = db.condense[id] || { docs: [] };
      // done again, unless you edited it by hand and did not ask to redo those
      prev.docs = prev.docs.filter(
        (d) => (d.review !== "rejected" && d.format === 3) || (d.edited && d.file && !redoEdited),
      );
      const have = new Set(prev.docs.map((d) => d.source || d.name));
      const todo = condenseParts(kbDocs(kb).filter((d) => d.kind !== "table")).filter(
        (d) => !have.has(d.name),
      );
      const st = (db.condense[id] = {
        ...prev,
        kb: id,
        running: true,
        done: 0,
        total: todo.length,
        started: now(),
        error: "",
      });
      (async () => {
        for (const d of todo) {
          if (st.stop) break;
          // each document: an Ask AI run (core sideai.go), one conversation
          try {
            const rid = await api.RunPrompt("Condense " + d.title, {
              title: "Condense the knowledge base " + kb.name,
              ask: "Condense " + d.title,
              parents: st.conversation ? [st.conversation] : [],
              job: "Condense " + kb.name,
            });
            st.run = rid;
            st.conversation ||= rid;
          } catch {
            /* the preview runs one at a time */
          }
          emit({
            type: "kb.condense",
            summary: "Condense " + d.title,
            kb: id,
            done: st.done,
            total: st.total,
            running: true,
            run: st.run,
            conversation: st.conversation,
            calls: st.done,
            callsPlan: st.total + 1,
          });
          await wait(500);
          for (let i = 0; live && i < 100; i++) await wait(200);
          // one knowledge entry per topic, as core kbcondense_entries.go
          // writes them: the properties block, then the type's template
          const src = d.doc || d.name;
          const entries = [
            { type: "business-rule", kind: "rules and policy", title: d.title + " rules" },
            { type: "how-to", kind: "procedural", title: "How to handle " + d.title.toLowerCase() },
          ];
          db.entryIds ||= 0;
          entries.forEach((e, i) => {
            const kbid = "kb-" + String(++db.entryIds).padStart(4, "0");
            const extra =
              e.type === "how-to"
                ? "actor: support agent\n"
                : "effective: unknown\nauthority: Not stated in source.\n";
            const body =
              e.type === "how-to"
                ? `## Summary\n<!-- kb: ${e.kind} how-to | The steps, in order. -->\nThe steps for ${d.title.toLowerCase()}, in order.\n\n## Before you start\nNot stated in source.\n\n## Steps\n1. The steps, in order.\n\n## Expected result\nNot stated in source.`
                : `## Summary\n<!-- kb: ${e.kind} business-rule | The rules, in short. -->\n${d.title}: the facts and rules, in short.\n\n## Rule\n- ${d.title}: the facts and rules, in short.\n\n## Exceptions\nNot stated in source.`;
            const md = `---\nid: ${kbid}\ntitle: ${e.title}\ntype: ${e.type}\nstatus: draft\nowner: unassigned\ntags: [${slug(d.title)}]\nupdated: ${new Date().toISOString().slice(0, 10)}\nsource: ${src}\n${extra}schema: 1\n---\n\n# ${e.title}\n\n${body}`;
            const file = `.codegen/knowledge/condensed/${id}/docs/${slug(src)}/${kbid}-${slug(e.title)}.md`;
            db.files[file] = md + "\n";
            st.docs.push({
              name: d.name + "#" + kbid,
              title: d.title + " › " + e.title,
              doc: src,
              part: (d.part || 0) * 1000 + i + 1,
              source: d.name,
              entry: kbid,
              original: d.text,
              file,
              bytes: i === 0 ? d.text.length : 0,
              size: Math.round(d.text.length * 0.25),
              missing: i === 0 && st.docs.length === 0 ? ["FIN-7", "2 days"] : [],
              at: now(),
              format: 3,
            });
          });
          st.done++;
        }
        st.summary =
          "## Topics\n- " +
          kb.name +
          "\n\n## Key terms\nrefund (money back), freight (pallet)\n\n## Answers questions like\n- Can I return an opened item?";
        st.running = false;
        st.finished = now();
        if (st.stop) st.error = "stopped: the rest is not condensed";
        delete st.stop;
        persist();
        emit({
          type: "kb.condense",
          summary: "done",
          kb: id,
          done: st.done,
          total: st.total,
          running: false,
        });
      })();
      return clone(st);
    },
    async CondensedDocument(id, name) {
      const docs = (db.condense || {})[id]?.docs || [];
      const d = docs.find((x) => x.name === name);
      if (d) return { ...clone(d), markdown: db.files[d.file] || "" };
      // a document's or a part's entries (core condensedDocument)
      const secs = docs.filter((x) => x.doc === name || x.source === name);
      if (!secs.length) throw new Error(name + " is not condensed yet");
      const rv = secs.some((x) => x.review === "rejected")
        ? "rejected"
        : secs.every((x) => x.review === "approved")
          ? "approved"
          : "";
      return {
        name,
        title: name,
        review: rv,
        bytes: secs.reduce((n, x) => n + x.bytes, 0),
        size: secs.reduce((n, x) => n + x.size, 0),
        missing: secs.flatMap((x) => x.missing || []),
        markdown: secs
          .map((x) => `# ${x.title.split(" › ").slice(1).join(" › ")}\n\n${db.files[x.file] || ""}`)
          .join("\n\n"),
        original: [...new Map(secs.map((x) => [x.source || x.name, x.original || ""])).values()].join("\n\n"),
      };
    },
    async ReviewCondensed(id, names, verdict) {
      const st = (db.condense || {})[id];
      if (!st?.docs?.length) throw new Error("condense it first");
      if (st.running) throw new Error("it is condensing: review when it is done");
      let n = 0;
      for (const d of st.docs)
        if (names.includes(d.name) || names.includes(d.doc)) {
          d.review = verdict || "";
          n++;
        }
      if (!n) throw new Error("none of those is condensed");
      persist();
      return clone(st);
    },
    async SetKnowledgeUse(id, use) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb) throw new Error("no knowledge base " + id);
      if (use && !(db.condense || {})[id]?.docs?.length) throw new Error("condense it first");
      kb.use = use || "";
      persist();
      return clone(kb);
    },
    // feedback on an answer (core feedback.go): the preview proposes one
    // correction for a knowledge base and one step for a skill
    async ProposeFeedback(r) {
      if (!String(r.comment || "").trim() && r.rating !== "down")
        throw new Error("say what was right or wrong, so the AI knows what to propose");
      await wait(600);
      const kb = (db.kbs || []).find((k) => (r.kbs || []).includes(k.id)) || (db.kbs || [])[0];
      const q = String(r.question || "")
        .split("\n")[0]
        .slice(0, 200);
      const text = String(r.comment || "It was wrong.").trim();
      return {
        proposals: [
          {
            kind: "knowledge",
            target: kb?.id || "",
            targetName: kb?.name || "Corrections",
            new: !kb,
            title: "Correction",
            text: "- " + text,
            why: "The answer did not have this.",
            question: q,
          },
          {
            kind: "skill",
            target: "answer-checks",
            targetName: "answer-checks",
            new: true,
            title: "Check before answering",
            text: "1. Search the knowledge base for the latest rule first.\n2. " + text,
            why: "A step to follow next time.",
            question: q,
          },
        ],
        usage: { inputTokens: 1200, outputTokens: 180 },
      };
    },
    async ApplyFeedback(p) {
      await wait(300);
      if (p.kind === "skill") {
        const file = `.codegen/skills/project/${p.target}/SKILL.md`;
        db.files[file] =
          (db.files[file] ||
            `---\nname: ${p.target}\ndescription: Rules and steps learned from feedback\n---\n\n## Learned from feedback\n`) +
          `\n### ${p.title}\n\n${p.text}\n`;
        persist();
        return { kind: "skill", target: p.target, name: p.target, file, version: "v1" };
      }
      const kb = (db.kbs || []).find((k) => k.id === p.target);
      const id = kb?.id || slug(p.targetName || "corrections");
      const file = `.codegen/knowledge/notes/corrections-${id}.md`;
      db.files[file] = (db.files[file] || "# Corrections and decisions\n") + `\n## ${p.title}\n\n${p.text}\n`;
      persist();
      return { kind: "knowledge", target: id, name: kb?.name || p.targetName, file };
    },
    // preparing pages for Confluence (core kbconfluence.go): the preview
    // makes a sample tree of business and technical pages
    async PlanConfluence(id) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb?.indexed) throw new Error("index it first");
      const ps = kbDocs(kb)
        .filter((d) => d.kind === "text")
        .flatMap((d) => kbPassages(d.name, d.title, d.text));
      const cond = (db.condense || {})[id]?.docs || [];
      return {
        source: cond.length && cond.every((d) => d.format === 3) ? "condensed" : "original",
        business: ps.filter((p) => p.kind === "business").length,
        technical: ps.filter((p) => p.kind === "technical").length,
        oldFormat: cond.filter((d) => d.file && d.format !== 3).length,
        pages: ((db.confluence || {})[id]?.tree?.pages || []).length,
        model: "gpt-5-mini",
      };
    },
    async ConfluenceStatus(id) {
      const st = clone(
        (db.confluence || {})[id] || { kb: id, kinds: [], tree: { name: "", pages: [] }, sections: 0 },
      );
      // pages older than the sections (core markStale): here, one a page
      // edited since they were prepared
      const pages = st.tree?.pages?.length || 0;
      if (pages && !st.running && st.finished) {
        const edited = ((db.condense || {})[id]?.docs || []).filter((d) => d.edited > st.finished);
        st.stale = Math.min(pages, edited.length);
      }
      return st;
    },
    async StopConfluence(id) {
      const st = (db.confluence || {})[id];
      if (st) st.stop = true;
    },
    async PrepareConfluence(id, kinds) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb?.indexed)
        throw new Error("index it first: the pages are written from its documents as indexed");
      kinds = (kinds || []).length ? kinds : ["business", "technical"];
      const all = mockConfluencePages().filter((p) => kinds.includes(p.kind));
      db.confluence ||= {};
      const was = db.confluence[id] || {};
      const st = (db.confluence[id] = {
        kb: id,
        kinds,
        exported: was.exported,
        exportedAt: was.exportedAt,
        running: true,
        done: 0,
        total: all.length,
        started: now(),
        source: "original",
        sections: all.length * 3,
        tree: { name: kb.name, pages: [] },
        calls: 0,
        callsPlan: all.length + 1,
      });
      (async () => {
        await wait(600);
        for (const p of all) {
          if (st.stop) break;
          emit({
            type: "kb.confluence",
            summary: "Write the Confluence page " + p.title,
            kb: id,
            done: st.done,
            total: st.total,
            running: true,
            calls: st.done + 1,
            callsPlan: st.callsPlan,
          });
          await wait(350);
          st.tree.pages.push({ ...p, file: `.codegen/knowledge/confluence/${id}/pages/${p.id}.md` });
          st.done++;
        }
        st.running = false;
        st.finished = now();
        if (st.stop) st.error = "stopped: the rest of the pages are not written";
        delete st.stop;
        persist();
        emit({
          type: "kb.confluence",
          summary: "done",
          kb: id,
          done: st.done,
          total: st.total,
          running: false,
        });
      })();
      return clone(st);
    },
    async ConfluencePage(id, page) {
      const st = (db.confluence || {})[id];
      const t = st?.tree || { name: id, pages: [] };
      const md =
        page === "index"
          ? mockMasterIndex(t)
          : mockPageMarkdown(
              t,
              t.pages.find((p) => p.id === page),
            );
      if (!md) throw new Error("no page " + page);
      const p = t.pages.find((x) => x.id === page) || { id: "index", title: t.name + ": knowledge index" };
      return { ...clone(p), markdown: md, storage: mockStorage(md) };
    },
    async ExportConfluence(id) {
      const st = (db.confluence || {})[id];
      if (!st?.tree?.pages?.length) throw new Error("no pages are prepared yet");
      await wait(300);
      st.exported = `~/Downloads/${slug(st.tree.name || id)}-confluence.zip`;
      st.exportedAt = now();
      persist();
      return st.exported;
    },
    async SearchKnowledgeBase(id, q, kind = "") {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb) throw new Error("no knowledge base " + id);
      const words = q.toLowerCase().match(/[a-z0-9]{3,}/g) || [];
      return kbDocs(kb)
        .filter((d) => d.kind === "text")
        .flatMap((d) => kbPassages(d.name, d.title, d.text))
        .filter((p) => !kind || p.kind === kind)
        .map((p) => [p, words.filter((w) => (p.heading + " " + p.text).toLowerCase().includes(w)).length])
        .filter(([, n]) => n > 0)
        .sort((a, b) => b[1] - a[1])
        .slice(0, 20)
        .map(([p]) => ({ ...p, version: kb.use === "condensed" ? "condensed" : "original" }));
    },
    // a zip of knowledge bases, connectors and skills (core libraryzip.go):
    // the preview keeps the last export, to import it again
    async ExportLibraryZip(sel) {
      const n = sel.kbs.length + sel.connectors.length + sel.skills.length;
      if (!n) throw new Error("choose at least one knowledge base, connector or skill");
      db.libZip = {
        exported: new Date().toISOString(),
        kbs: clone((db.kbs || []).filter((k) => sel.kbs.includes(k.id))),
        connectors: clone((db.connectors || []).filter((c) => sel.connectors.includes(c.id))),
        skills: sel.skills,
      };
      persist();
      return {
        path: "~/Downloads/library.zip",
        name: "library.zip",
        files: n * 3,
        bytes: n * 4096,
        notes: [],
      };
    },
    async PickLibraryZip() {
      const z = db.libZip;
      if (!z) throw new Error("this is not a Flow Studio library zip (it has no manifest.json from Export)");
      const skills = new Set((db.libraries || []).filter((l) => l.kind === "skill").map((l) => l.name));
      return {
        path: "~/Downloads/library.zip",
        exported: z.exported,
        items: [
          ...z.kbs.map((k) => ({
            kind: "kb",
            id: k.id,
            name: k.name,
            desc: k.desc,
            exists: (db.kbs || []).some((x) => x.id === k.id),
          })),
          ...z.connectors.map((c) => ({
            kind: "connector",
            id: c.id,
            name: c.name,
            desc: c.desc,
            exists: (db.connectors || []).some((x) => x.id === c.id),
          })),
          ...z.skills.map((n) => ({ kind: "skill", id: n, name: n, exists: skills.has(n) })),
        ],
      };
    },
    async ImportLibraryZip(path, replace) {
      const z = db.libZip;
      const res = { imported: [], skipped: [], notes: [] };
      for (const k of z.kbs) {
        const i = (db.kbs ||= []).findIndex((x) => x.id === k.id);
        if (i >= 0 && !replace) res.skipped.push("knowledge base " + k.name + " (the project has it)");
        else {
          i >= 0 ? (db.kbs[i] = clone(k)) : db.kbs.push(clone(k));
          res.imported.push("knowledge base " + k.name);
        }
      }
      for (const c of z.connectors) {
        const i = (db.connectors ||= []).findIndex((x) => x.id === c.id);
        if (i >= 0 && !replace) res.skipped.push("connector " + c.name + " (the project has it)");
        else {
          i >= 0 ? (db.connectors[i] = clone(c)) : db.connectors.push(clone(c));
          res.imported.push("connector " + c.name);
          res.notes.push(
            `Connector ${c.name}: its credentials are not in the zip; set them on its card if ${c.tool} needs any.`,
          );
        }
      }
      for (const n of z.skills) res.skipped.push("skill " + n + " (the project has it)");
      persist();
      return res;
    },
    // what Ask AI sends with a question (core knowledgebrief.go)
    async KnowledgeBrief(ids, q) {
      const kbs = (db.kbs || []).filter((k) => ids.includes(k.id) && k.indexed);
      if (!kbs.length) return "";
      const hits = [];
      for (const k of kbs)
        for (const p of await this.SearchKnowledgeBase(k.id, q)) hits.push({ ...p, kb: k.name });
      return (
        "\n\n---\nKNOWLEDGE BASES connected to this conversation:\n" +
        kbs.map((k) => `- ${k.name} (kb "${k.id}")${k.desc ? ": " + k.desc : ""}`).join("\n") +
        (hits.length
          ? "\nThe app searched them with this question; the best passages are below, best first.\n" +
            hits
              .slice(0, 6)
              .map(
                (h, i) =>
                  `\n[K${i + 1}] ${h.kb} · ${h.title} › ${h.heading} (${h.name}, ${h.version})\n${h.text}`,
              )
              .join("\n")
          : "\nThe app searched them with this question and found nothing.")
      );
    },
    // the knowledge bases whose files changed since they were indexed (the
    // preview: those marked changed)
    async KnowledgeChanged() {
      return (db.kbs || []).filter((k) => k.indexed && k.changed).map((k) => k.id);
    },
    async DeleteKnowledgeBase(id) {
      db.kbs = (db.kbs || []).filter((k) => k.id !== id);
      if (db.tags) delete db.tags["kb:" + id];
      persist();
    },
    // knowledge base and skill tags, kept in the project (core tags.go)
    async Tags() {
      return clone((db.tags ||= { "skill:global/acme-java-style": ["java", "standards"] }));
    },
    async SetTags(key, tags) {
      if (!/^(kb|skill):./.test(key || ""))
        throw new Error("tag a knowledge base (kb:<id>) or a skill (skill:<scope>/<name>)");
      const clean = [
        ...new Set(
          (tags || [])
            .map((t) =>
              String(t).trim().replace(/^#+/, "").toLowerCase().split(/\s+/).filter(Boolean).join("-"),
            )
            .filter((t) => t && t.length <= 40),
        ),
      ];
      if (clean.length > 20) throw new Error("at most 20 tags each");
      db.tags ||= {};
      if (clean.length) db.tags[key] = clean;
      else delete db.tags[key];
      persist();
      return clone(db.tags);
    },
    async ToolCategories() {
      const chosen = db.toolCats || {};
      const out = {};
      for (const b of BUILTINS) out["builtin:" + b.name] = { category: builtinCategory(b.name, b.group) };
      for (const e of extensions())
        out[e.name] = chosen[e.name]
          ? { category: chosen[e.name], set: true }
          : { category: guessCategory(e.name, e.desc) };
      return out;
    },
    async PresentationStyles() {
      return { styles: clone(DECK_STYLES), dir: "~/.flowwright/library/presentation-styles", problems: [] };
    },
    async SetToolCategory(tool, category) {
      if (String(tool).startsWith("builtin:")) throw new Error("a built-in tool's category is fixed");
      db.toolCats ||= {};
      if (category) db.toolCats[tool] = category;
      else delete db.toolCats[tool];
      persist();
      return this.ToolCategories();
    },
    async SetToolTags(tool, tags) {
      const clean = [
        ...new Set(
          (tags || [])
            .map((t) => String(t).trim().toLowerCase().split(/\s+/).join("-"))
            .filter((t) => t && t.length <= 40),
        ),
      ];
      if (clean.length > 20) throw new Error("at most 20 tags per tool");
      db.toolTags ||= {};
      if (clean.length) db.toolTags[tool] = clean;
      else delete db.toolTags[tool];
      persist();
      return clone(db.toolTags);
    },
    async Runs(limit) {
      return clone(db.runs.filter((r) => r.workspace === db.root).slice(0, limit || 50));
    },
    // another folder's library items (Settings › This folder)
    async BringInFolder(dir) {
      if (!String(dir || "").trim()) throw new Error("give the folder's full path");
      return { added: 3 };
    },
    // every folder's runs (Activity › History)
    async AllRuns(limit) {
      return clone(db.runs.slice(0, limit || 50));
    },
    // the history database (store/backup.go) and the trigger queue (core/trigger_queue.go)
    async HistoryDBInfo() {
      return {
        open: true,
        path: "~/Library/Application Support/codegen/history.db",
        bytes: 3485696,
        runs: db.runs.length,
        lessons: (db.lessons || []).length,
        toolCalls: 42,
        queued: (db.trigQueue || []).length,
        backups: clone(db.backups || []),
        folder: "~/Library/Application Support/codegen/backups",
      };
    },
    async BackupHistoryNow() {
      await wait(300);
      const name = "history-" + new Date().toISOString().slice(0, 10) + ".db";
      db.backups = [
        { name, path: "~/Library/Application Support/codegen/backups/" + name, bytes: 3407872, at: now() },
        ...(db.backups || []).filter((b) => b.name !== name),
      ].slice(0, 7);
      persist();
      return clone(db.backups[0]);
    },
    async TriggerQueue() {
      return clone(db.trigQueue || []);
    },
    async CancelQueued(id) {
      db.trigQueue = (db.trigQueue || []).filter((q) => q.id !== id);
      persist();
      setTimeout(() => emit({ type: "trigger.queued", summary: "A waiting run was cancelled" }), 20);
    },
    // lessons from reviews (core/lessons.go)
    async FlowLessons(flowID) {
      return clone((db.lessons || []).filter((l) => l.flow === flowID && l.workspace === db.root));
    },
    async AddFlowLesson(flowID, step, text) {
      text = String(text || "").trim();
      if (!text) throw new Error("a lesson needs some text");
      const same = (db.lessons ||= []).find(
        (l) => l.flow === flowID && l.step === step && l.text.toLowerCase() === text.toLowerCase(),
      );
      if (same) return clone(Object.assign(same, { off: false }));
      const l = {
        id: Date.now(),
        workspace: db.root,
        flow: flowID,
        step,
        text,
        source: "manual",
        created: now(),
        used: 0,
      };
      db.lessons.unshift(l);
      persist();
      return clone(l);
    },
    async UpdateLesson(id, text, off) {
      const l = (db.lessons || []).find((x) => x.id === id);
      if (!l) throw new Error("no such lesson");
      Object.assign(l, { text: String(text).trim() || l.text, off: !!off });
      persist();
    },
    async DeleteLesson(id) {
      db.lessons = (db.lessons || []).filter((x) => x.id !== id);
      persist();
    },
    // tool reliability (core/toolstats.go): from the recorded tool results
    async ToolStats() {
      const calls = [];
      for (const r of db.runs.filter((x) => x.workspace === db.root))
        for (const e of db.events[r.id] || [])
          if (e.type === "tool.result" && e.tool) calls.push({ ...e, at: e.ts });
      calls.sort((a, b) => String(b.at).localeCompare(String(a.at)));
      const out = {};
      for (const c of calls) {
        const s = (out[c.tool] ||= { tool: c.tool, calls: 0, failed: 0, recent: [], typicalMs: 0, ms: [] });
        if (!s.lastAt) s.lastAt = c.at;
        if (c.ok === false && !s.lastError)
          Object.assign(s, { lastError: String(c.output || "failed").slice(0, 200), lastFailAt: c.at });
        if (s.calls < 10) {
          s.calls++;
          s.recent.push(c.ok !== false);
          if (c.ok === false) s.failed++;
        }
        if (c.ok !== false && c.duration_ms) s.ms.push(c.duration_ms);
      }
      for (const s of Object.values(out)) {
        s.ms.sort((a, b) => a - b);
        s.typicalMs = s.ms[Math.floor(s.ms.length / 2)] || 0;
        delete s.ms;
      }
      return out;
    },
    async ToolArgExamples(tool) {
      const seen = new Set(),
        out = [];
      for (const r of db.runs.filter((x) => x.workspace === db.root))
        for (const e of db.events[r.id] || [])
          if (e.type === "tool.call" && e.tool === tool && e.args && Object.keys(e.args).length) {
            const k = JSON.stringify(e.args);
            if (!seen.has(k) && out.length < 3) seen.add(k) && out.push(e.args);
          }
      return out;
    },
    // search inside runs (core: the history database's full-text index): all
    // words must appear, the last may be the start of one; snippets mark
    // the matches between \x01 and \x02
    async SearchHistory(q, limit) {
      await wait(80);
      const words = String(q || "")
        .toLowerCase()
        .split(/[^\p{L}\p{N}_]+/u)
        .filter(Boolean);
      if (!words.length) return [];
      const S1 = String.fromCharCode(1),
        S2 = String.fromCharCode(2);
      const has = (t) => words.every((w) => t.toLowerCase().includes(w));
      const snip = (t) => {
        const low = t.toLowerCase(),
          at = Math.max(0, low.indexOf(words[0]) - 40);
        let out = (at ? "…" : "") + t.slice(at, at + 160);
        for (const w of words)
          out = out.replace(
            new RegExp("(" + w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + ")", "i"),
            S1 + "$1" + S2,
          );
        return out;
      };
      const hits = [];
      for (const r of db.runs.filter((x) => x.workspace === db.root)) {
        const texts = [
          ["run", [r.title, r.ask, r.workflow, r.step, r.trigger].filter(Boolean).join("\n")],
          ...(db.events[r.id] || []).map((e) => [
            e.type,
            [
              e.summary,
              ...["text", "output", "content", "prompt", "message", "error", "feedback"].map(
                (k) => e[k] ?? e.data?.[k],
              ),
            ]
              .filter((x) => typeof x === "string" && x)
              .join("\n"),
          ]),
        ].filter(([, t]) => t && has(t));
        if (texts.length)
          hits.push({ run: clone(r), field: texts[0][0], snippet: snip(texts[0][1]), matches: texts.length });
      }
      return hits.slice(0, limit || 50);
    },
    // (archived runs stay in Runs, with archived: true; the lists filter them)
    async RunEvents(id) {
      return clone(db.events[id] || []);
    },
    async RunEventsBrief(id) {
      return clone(db.events[id] || []);
    },
    async Extensions() {
      return extensions();
    },
    async FlowBuiltinTools() {
      return flowBuiltins();
    },
    async AgentTools() {
      const app = [
        ["save_flow", "flows", "Save a flow (Flow Designer format)"],
        ["schedule_flow", "flows", "Schedule a flow"],
        ["run_flow", "flows", "Run a flow"],
        ["history_search", "flows", "Search the run history"],
        ["save_tool", "tools", "Propose a tool revision"],
      ].map(([name, group, title]) => ({ name, group, title, desc: title, app: true }));
      return [
        ...app,
        ...BUILTINS.map((b) => ({
          name: b.name,
          title: b.title,
          group: b.group,
          desc: b.description,
          readOnly: b.readOnly,
        })),
      ];
    },
    async BuiltinTools() {
      return unlocked ? clone(BUILTINS) : [];
    },
    async CallBuiltin(name, a = {}) {
      if (!unlocked)
        throw new Error(
          "built-in tools can only be viewed and tried in admin mode; agents can still use them",
        );
      // a few tools emulated over the preview's in-memory files; the desktop app runs the real Go tools
      await wait(120);
      const files = Object.keys(db.files).sort();
      const num = (s) => s.split("\n");
      switch (name) {
        case "read_file": {
          const p = a.path;
          if (!(p in db.files)) throw new Error(`${p} does not exist`);
          const ls = num(db.files[p]),
            s0 = Math.max(1, a.start_line || 1),
            e0 = Math.min(ls.length, a.end_line || ls.length),
            w = String(e0).length;
          return (
            `== ${p} (lines ${s0}-${e0} of ${ls.length})\n` +
            ls
              .slice(s0 - 1, e0)
              .map((l, i) => `${String(s0 + i).padStart(w)} | ${l}`)
              .join("\n")
          );
        }
        case "list_directory":
          return "./ (workspace root)\n" + files.map((f) => "  " + f).join("\n");
        case "file_search": {
          const re = new RegExp(
            "^" +
              (a.pattern || "*")
                .replace(/[.+^$()|]/g, "\\$&")
                .replace(/\{([^}]*)\}/g, (_, x) => "(" + x.split(",").join("|") + ")")
                .replace(/\*\*\//g, "(.*/)?")
                .replace(/\*\*/g, ".*")
                .replace(/\*/g, "[^/]*")
                .replace(/\?/g, "[^/]") +
              "$",
          );
          const hits = files.filter((f) => re.test(a.pattern?.includes("/") ? f : f.split("/").pop()));
          return hits.length
            ? `${hits.length} files match "${a.pattern}":\n${hits.join("\n")}`
            : `No files match "${a.pattern}".`;
        }
        case "text_search":
        case "find_usages": {
          const q = a.query || a.symbol || "",
            re = new RegExp(
              a.is_regex ? q : q.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"),
              /[A-Z]/.test(q) ? "" : "i",
            );
          let n = 0;
          const out = [];
          for (const f of files) {
            const hits = num(db.files[f])
              .map((l, i) => [i + 1, l])
              .filter(([, l]) => re.test(l));
            if (hits.length) {
              n += hits.length;
              out.push(f + "\n" + hits.map(([i, l]) => `  ${i}: ${l.trim()}`).join("\n"));
            }
          }
          return n
            ? `${n} matches in ${out.length} files for "${q}":\n\n${out.join("\n\n")}`
            : `No matches for "${q}".`;
        }
        case "todo_list":
          return (
            "Todo list:\n" +
            (a.items || [])
              .map((t, i) => `${i + 1}. ${t.status === "done" ? "[x]" : "[ ]"} ${t.title || t}`)
              .join("\n")
          );
      }
      return `${name} runs in the desktop app; the browser preview only emulates read_file, list_directory, file_search, text_search, find_usages and todo_list.`;
    },
    async AdminStatus() {
      return status();
    },
    async CreateAdminKey(name, pass) {
      if (!name?.trim()) throw new Error("enter the admin's name (shown on every tool they publish)");
      if ((pass || "").length < 10) throw new Error("use a passphrase of at least 10 characters");
      if (adm.key) throw new Error("an admin key already exists on this computer; unlock it instead");
      const id =
        "sw1-" +
        hash(name + Date.now())
          .padStart(16, "0")
          .slice(0, 16);
      adm.key = { id, name: name.trim(), pub: btoa(id).padEnd(44, "="), check: hash(pass) };
      unlocked = true;
      savAdm();
      return status();
    },
    async UnlockAdmin(pass) {
      if (!adm.key) throw new Error("there is no admin key on this computer; create one first");
      await wait(400);
      if (hash(pass) !== adm.key.check) throw new Error("wrong passphrase");
      unlocked = true;
      return status();
    },
    async LockAdmin() {
      unlocked = false;
      auditAdd("admin.lock", "the admin key", "locked");
    },
    async AdminPolicySnippet() {
      if (!adm.key) throw new Error("create an admin key first");
      return (
        JSON.stringify(
          { admins: [{ name: adm.key.name, publicKey: adm.key.pub }], allowLocalTrust: false },
          null,
          2,
        ) + "\n"
      );
    },
    async TrustAdminKey() {},
    async UntrustAdminKey() {},
    async ManagedTools() {
      return managedView();
    },
    async SaveManagedTool(e) {
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      if (!/^[a-z][a-z0-9_-]{0,39}$/.test(e.name))
        throw new Error("name must start with a letter and use lowercase letters, digits, - and _ (max 40)");
      const old = adm.managed.find((t) => t.name === e.name);
      const rec = {
        ...clone(e),
        kind: "script",
        scope: "managed",
        managed: {
          version: (old?.managed?.version || 0) + 1,
          signedBy: adm.key.id,
          signer: adm.key.name,
          signedAt: now(),
          status: "verified",
        },
      };
      adm.managed = [...adm.managed.filter((t) => t.name !== e.name), rec].sort((a, b) =>
        a.name.localeCompare(b.name),
      );
      savAdm();
      emit({ type: "workspace.files", summary: "managed tools changed", changes: [] });
      return { ...rec, status: "managed", approved: true };
    },
    async DeleteManagedTool(name) {
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      adm.managed = adm.managed.filter((t) => t.name !== name);
      savAdm();
    },
    // tool files (mirrors internal/core/toolshare.go)
    async ExportTools(names = [], exts = []) {
      if (!names?.length && !exts?.length) throw new Error("choose at least one tool to export");
      const tags = db.toolTags || {};
      const tools = names.map((n) => {
        const e = db.exts.find((x) => x.name === n);
        if (!e || isManaged(n) || (e.kind && e.kind !== "script")) throw new Error(`${n} cannot be exported`);
        const { name, desc, lang, params, secrets, perms, command, script, deps, output, outputBy, prompt } =
          e;
        return {
          name,
          desc,
          lang,
          params,
          secrets,
          perms,
          command,
          script: script || db.files[e.scriptPath] || "",
          deps,
          output,
          outputBy,
          prompt,
          tags: tags[n],
        };
      });
      const extensions = exts.map((id) => ({
        name: id.split("/")[1],
        files: { "extension.mjs": btoa("export default {}\n") },
      }));
      return {
        file: JSON.stringify(
          { format: "specwright-tools", version: 1, exported: now(), tools, extensions },
          null,
          2,
        ),
        warnings: [],
      };
    },
    async PreviewToolImport(data) {
      let b;
      try {
        b = JSON.parse(data);
      } catch (e) {
        throw new Error("not a tool file: " + e.message);
      }
      if (b.format !== "specwright-tools") throw new Error("not a Flow Studio tool file");
      if (!b.tools?.length && !b.extensions?.length) throw new Error("the file has no tools");
      const free = (n) => {
        for (let k = 2; ; k++)
          if (!db.exts.some((x) => x.name === n + "-" + k) && !isManaged(n + "-" + k)) return n + "-" + k;
      };
      const tools = (b.tools || []).map((t) => {
        if (!/^[a-z][a-z0-9_-]{0,39}$/.test(t.name || ""))
          throw new Error(`tool ${t.name}: not a valid name`);
        const exists = db.exts.some((x) => x.name === t.name),
          managed = isManaged(t.name);
        return {
          tool: { ...t, files: undefined },
          exists,
          managed,
          suggest: exists || managed ? free(t.name) : "",
          files: Object.keys(t.files || {}).sort(),
        };
      });
      const extensions = (b.extensions || []).map((x) => ({
        name: x.name,
        desc: x.desc,
        tools: x.tools,
        files: Object.keys(x.files || {}).sort(),
        entry: x.files?.["extension.mjs"] ? atob(x.files["extension.mjs"]) : "",
        exists: false,
      }));
      return { tools, extensions };
    },
    async ImportTools(data, actions = {}) {
      const pv = await api.PreviewToolImport(data);
      const res = { imported: [], skipped: [], notes: [] };
      for (const x of pv.extensions) {
        if ((actions["ext:" + x.name] || "import") === "skip") res.skipped.push("extension " + x.name);
        else {
          res.imported.push("extension " + x.name);
          res.notes.push(
            `Copilot extension ${x.name} is in .github/extensions/${x.name}: approve it on the Tools screen`,
          );
        }
      }
      for (const it of pv.tools) {
        let a = actions[it.tool.name] || (it.exists || it.managed ? "skip" : "import"),
          name = it.tool.name;
        if (a === "skip") {
          res.skipped.push(name);
          continue;
        }
        if (a.startsWith("copy:")) name = a.slice(5).trim();
        else if (a === "import" && (it.exists || it.managed))
          throw new Error(`a tool named ${name} already exists`);
        const rec = {
          ...clone(it.tool),
          name,
          kind: "script",
          scope: "project",
          approved: false,
          status: "needs approval",
          scriptPath: `.codegen/tools/project/${name}.${it.tool.lang === "Python" ? "py" : it.tool.lang === "Node.js" ? "js" : "sh"}`,
        };
        delete rec.tags;
        db.files[rec.scriptPath] = rec.script || "";
        const k = db.exts.findIndex((x) => x.name === name);
        if (k >= 0) db.exts[k] = rec;
        else db.exts.push(rec);
        if (it.tool.tags?.length) (db.toolTags ||= {})[name] = it.tool.tags;
        if (it.tool.secrets?.length)
          res.notes.push(
            `${name} needs secret(s) ${it.tool.secrets.map((x) => x.name).join(", ")}: no values come with the file`,
          );
        res.imported.push(name);
      }
      persist();
      return res;
    },
    async SaveExtension(e) {
      if (e.scope === "managed" || e.managed || isManaged(e.name)) refuse(e.name);
      if (!/^[a-z][a-z0-9_-]{0,39}$/.test(e.name))
        throw new Error("name must start with a letter and use lowercase letters, digits, - and _ (max 40)");
      if (e.scope === "global" && !e.lastTest?.pass)
        throw new Error("global tools must pass a test before they can be submitted");
      const rec = {
        ...clone(e),
        kind: e.kind || "script",
        approved: true,
        approvedAt: now(),
        scriptPath: `.codegen/tools/${e.scope === "global" ? "global" : "project"}/${e.name}.${e.lang === "Python" ? "py" : e.lang === "Node.js" ? "js" : "sh"}`,
      };
      rec.command = (rec.command || "").replace(/\S*\.codegen\/tools\/\S+/, rec.scriptPath);
      rec.status = e.scope === "global" ? "in review" : e.lastTest?.pass ? "tested" : "untested";
      db.files[rec.scriptPath] = rec.script || "";
      const k = db.exts.findIndex((x) => x.name === rec.name);
      if (k >= 0) db.exts[k] = rec;
      else db.exts.push(rec);
      persist();
      return rec;
    },
    async ApproveExtension(name) {
      if (isManaged(name)) refuse(name);
      const e = extensions().find((x) => x.name === name);
      if (!e) throw new Error(`no extension named "${name}"`);
      const rec = { ...e, approved: true, status: "untested", approvedAt: now() };
      auditAdd("tool.approved", name, "approved", (e.kind || "script") + " tool");
      const k = db.exts.findIndex((x) => x.name === name);
      if (k >= 0) db.exts[k] = rec;
      else db.exts.push(rec);
      persist();
      return rec;
    },
    async ArchiveTool(name) {
      if (isManaged(name)) refuse(name);
      const e = extensions().find((x) => x.name === name);
      if (!e) throw new Error(`no extension named "${name}"`);
      if (e.kind === "npm")
        throw new Error(
          `${name} is the npm script ext:${name} in package.json: delete it there and it disappears from Tools`,
        );
      const d = new Date(),
        p2 = (n) => String(n).padStart(2, "0");
      const path = `.codegen/archive/${d.getFullYear()}${p2(d.getMonth() + 1)}${p2(d.getDate())}-${p2(d.getHours())}${p2(d.getMinutes())}${p2(d.getSeconds())}`;
      if (e.kind === "copilot") {
        const ext = e.dir.split("/").pop(),
          tools = extensions()
            .filter((x) => x.kind === "copilot" && x.dir === e.dir)
            .map((x) => x.name);
        delete cxProject[ext];
        db.exts = db.exts.filter((x) => !(x.kind === "copilot" && x.dir === e.dir));
        persist();
        return { path, tools, moved: [e.dir] };
      }
      db.exts = db.exts.filter((x) => x.name !== name);
      persist();
      return { path, tools: [name], moved: e.scriptPath ? [e.scriptPath] : [] };
    },
    async DeleteExtension(name) {
      if (isManaged(name)) refuse(name);
      db.exts = db.exts.filter((e) => e.name !== name);
      persist();
    },
    async GenerateScript(r) {
      if (!(r.description || "").trim())
        throw new Error(
          r.current ? "describe what to change in the script" : "describe what the script should do",
        );
      await wait(900);
      const lang =
        r.language ||
        (/json|api|http/i.test(r.description)
          ? "node"
          : /csv|data|parse|report/i.test(r.description)
            ? "python"
            : "bash");
      const ext = { bash: ".sh", python: ".py", node: ".mjs" }[lang];
      const slugged =
        r.description
          .toLowerCase()
          .replace(/[^a-z0-9]+/g, "-")
          .replace(/^-|-$/g, "")
          .split("-")
          .slice(0, 4)
          .join("-") || "script";
      const name = r.fileName || slugged + ext;
      const head = {
        bash: "#!/usr/bin/env bash",
        python: "#!/usr/bin/env python3",
        node: "#!/usr/bin/env node",
      }[lang];
      const c = lang === "bash" ? "#" : lang === "python" ? "#" : "//";
      let body =
        lang === "bash"
          ? `set -euo pipefail\n\nif [[ "\${1:-}" == "-h" || "\${1:-}" == "--help" ]]; then\n  echo "usage: $0 [folder]" >&2\n  exit 0\nfi\ndir="\${1:-src}"\n\n# ${r.description}\ngrep -rn "TODO" "$dir" || true\n`
          : lang === "python"
            ? `import sys\n\n\ndef main(argv):\n    if len(argv) < 2 or argv[1] in ("-h", "--help"):\n        print("usage: %s <file>" % argv[0], file=sys.stderr)\n        return 2\n    # ${r.description}\n    with open(argv[1], encoding="utf-8") as f:\n        print(sum(1 for _ in f))\n    return 0\n\n\nif __name__ == "__main__":\n    sys.exit(main(sys.argv))\n`
            : `const [, , arg] = process.argv;\nif (!arg || arg === "-h" || arg === "--help") { console.error("usage: ${name} <url>"); process.exit(2); }\n// ${r.description}\nconst res = await fetch(arg);\nconsole.log(JSON.stringify(await res.json(), null, 2));\n`;
      if (r.current)
        body =
          r.current.split("\n").slice(1).join("\n").replace(/\n*$/, "\n") +
          `${c} Changed: ${r.description}\n`;
      return {
        fileName: name,
        content: r.current ? head + "\n" + body : `${head}\n${c} ${r.description.split("\n")[0]}\n${body}`,
        summary:
          (r.current ? "Updated: " : "") +
          r.description.split("\n")[0] +
          ". Run: .codegen/scripts/" +
          name +
          " --help",
      };
    },
    async GenerateExtensionTrace(r) {
      const t0 = Date.now();
      const tool = await this.GenerateExtension(r);
      const hist = (r.history || [])
        .map(
          (h) =>
            `- revision ${h.revision}${h.ask ? ", asked: " + h.ask : ""}${h.test ? "; test: " + h.test : ""}`,
        )
        .join("\n");
      return {
        tool,
        prompt:
          (r.draft ? "Revise this tool.\n\n" : "Write a tool.\n\nDescription: " + (r.prompt || "") + "\n") +
          (r.change ? "## The developer's instructions\n" + r.change + "\n" : "") +
          (r.failure ? "\nThe test failed: " + (r.failure.summary || "") + "\n" : "") +
          (hist ? "\n## What was tried before\n" + hist + "\n" : "") +
          "\n(browser preview: the desktop app shows the whole prompt)",
        reply: "```json\n" + JSON.stringify(tool, null, 2) + "\n```",
        why: r.draft
          ? r.failure
            ? "Quoted the path argument and pinned the dependency."
            : "Applied: " + (r.change || "")
          : "",
        model: r.model || "default",
        ms: Date.now() - t0,
      };
    },
    async ToolFromReply(text, draft) {
      const m = text.match(/```json\s*(\{[\s\S]*?\})\s*```/);
      if (!m)
        throw new Error("no tool in this answer: ask the AI to end with the whole tool as one JSON object");
      const d = JSON.parse(m[1]);
      const { why, ...rest } = d;
      return {
        tool: {
          ...clone(draft),
          ...rest,
          revision: (draft.revision || 1) + 1,
          status: "untested",
          lastTest: null,
        },
        reply: text,
        why: why || "",
      };
    },
    async GenerateExtension(r) {
      const lang = r.draft ? r.draft.lang : pickRuntime(r.runsIn);
      const lines = r.failure
        ? [
            "Reading the failed test",
            "Finding the cause",
            "Rewriting the script",
            "Re-checking secrets stay out of the code",
          ]
        : r.draft
          ? ["Updating script and parameters", "Re-checking secrets stay out of the prompt"]
          : [
              `Choosing a runtime: ${lang}${r.runsIn === "Auto" ? " (Node.js → Go → Java → Bash)" : ""}`,
              "Writing the script",
              "Defining parameters and secrets",
              "Checking against security-baseline",
            ];
      for (const l of lines) {
        await wait(380);
        emit({ type: "gen.model.text", summary: l });
      }
      await wait(300);
      if (
        r.failure &&
        (r.draft.deps || []).length &&
        r.failure.checks.some((c) => c.label === "Dependencies installed" && !c.ok)
      ) {
        const pin =
          {
            "Node.js": (x) => x + "@8.13.1",
            Python: (x) => x + "==3.2.3",
            Go: (x) => x + "@v5.7.1",
            Java: (x) => x + ":42.7.4",
          }[r.draft.lang] || ((x) => x);
        return {
          ...r.draft,
          deps: r.draft.deps.map((x) => (/(@[\w.^~-]+$|==|:[\w.-]+:[\w.-]+$)/.test(x) ? x : pin(x))),
          revision: (r.draft.revision || 1) + 1,
        };
      }
      if (r.failure) {
        // rewrite from the tool's purpose, keeping its name
        const fresh = makeDraft(r.draft.desc || r.draft.name, lang, []);
        fresh.command = fresh.command.replace("/" + fresh.name + ".", "/" + r.draft.name + ".");
        return {
          ...r.draft,
          ...fresh,
          name: r.draft.name,
          secrets: r.draft.secrets,
          deps: fresh.deps || r.draft.deps,
          script: fresh.script + `\n${lang === "Bash" ? "#" : "//"} fixed after a failed test`,
          revision: (r.draft.revision || 1) + 1,
        };
      }
      if (r.draft) {
        const d = clone(r.draft),
          c = d.lang === "Bash" ? "#" : "//";
        d.script += /timeout/i.test(r.change)
          ? `\n${c} timeout: 30s enforced by the runner`
          : `\n${c} change: ${r.change.trim()}`;
        d.revision = (d.revision || 1) + 1;
        return d;
      }
      return {
        ...makeDraft(r.prompt, lang, r.connects || []),
        kind: "script",
        status: "untested",
        revision: 1,
        prompt: r.prompt,
      };
    },
    async FlowOps() {
      return {
        ops: FLOW_OPS,
        mergeModes: ["concat", "json-object", "json-array", "template"],
        formats: ["md", "txt", "html", "csv", "json"],
        condOps: COND_OPS,
        condMatches: ["all", "any", "none"],
        aggFns: AGG_FNS,
        aggregateModes: ["group", "window"],
        rowFormats: ["auto", "json", "csv", "lines"],
      };
    },
    // --- Chatflows (core/chatflow.go): sessions in memory, answers made up ---
    async Chatflows() {
      return Object.values(db.flows)
        .filter((f) => f.nodes.some((n) => n.type === "chat"))
        .map((f) => {
          const chat = f.nodes.find((n) => n.type === "chat");
          const reach = (id, up) => {
            const seen = new Set();
            const walk = (x) =>
              f.edges
                .filter((e) => (up ? e.to === x : e.from === x))
                .forEach((e) => {
                  const y = up ? e.from : e.to;
                  if (!seen.has(y)) {
                    seen.add(y);
                    walk(y);
                  }
                });
            walk(id);
            return seen;
          };
          const setupIds = reach(chat.id, true);
          return {
            id: f.id,
            name: f.name,
            desc: f.description || "",
            inputs: f.inputs || [],
            skills: f.skills || [],
            starters: (chat.starters || []).filter((x) => x.trim()),
            setup: f.nodes
              .filter((n) => setupIds.has(n.id) && n.type !== "start")
              .map((n) => n.title || n.id),
            tools: f.edges
              .filter((e) => e.from === chat.id)
              .map((e) => {
                const n = f.nodes.find((x) => x.id === e.to);
                const set = reach(n.id, false);
                set.add(n.id);
                return {
                  id: n.id,
                  title: n.title || n.id,
                  steps: f.nodes.filter((x) => set.has(x.id)).map((x) => x.id),
                };
              }),
            vars: (f.vars || []).map((v) => v.name),
            secrets: (f.secrets || []).map((v) => v.name),
            asks: [],
            costLimit: chat.costLimit || 0,
            instructions: (chat.instructions || "").trim(),
            model: chat.model || "",
          };
        });
    },
    async ChatSessions(flow) {
      const c = (db.chats ||= { sessions: [], messages: {}, data: {} });
      return clone(
        c.sessions
          .filter((x) => !flow || x.flow === flow)
          .sort((a, b) => String(b.updated).localeCompare(String(a.updated))),
      );
    },
    async ChatSession(flow, id) {
      const x = (db.chats?.sessions || []).find((s) => s.flow === flow && s.id === id);
      if (!x) throw new Error("no session " + id);
      return clone(x);
    },
    async ChatMessages(flow, id) {
      return clone(db.chats?.messages[flow + "/" + id] || []);
    },
    async ChatData(flow, id, name) {
      return db.chats?.data[flow + "/" + id]?.[name] ?? "";
    },
    // a rough copy of the Go index: CSV-like data is a table, the rest text
    async ChatCatalog(flow, id) {
      const s = db.chats?.sessions.find((x) => x.flow === flow && x.id === id);
      if (!s) throw new Error("no session " + id);
      return (s.data || [])
        .filter((d) => !(d.step || "").startsWith("data."))
        .map((d) => {
          const text = db.chats.data[flow + "/" + id]?.[d.name] ?? "";
          let rows = null;
          try {
            const v = JSON.parse(text);
            if (Array.isArray(v) && v.length && v.every((x) => x && typeof x === "object"))
              rows = [Object.keys(v[0]).join(","), ...v.map(() => "")];
          } catch {
            /* not JSON */
          }
          const lines = rows || text.trim().split("\n");
          const sep = [",", "\t", "|"].find((x) => lines[0].includes(x));
          const table = lines.length > 1 && !!sep;
          return table
            ? {
                name: d.name,
                title: d.title,
                kind: "table",
                table: d.name
                  .replace(/\.[^.]+$/, "")
                  .replace(/[^a-z0-9]+/gi, "_")
                  .toLowerCase(),
                columns: lines[0]
                  .split(sep)
                  .map((n) => n.trim())
                  .filter(Boolean)
                  .map((n) => ({ name: n, type: "TEXT" })),
                rows: lines.length - 1,
                bytes: text.length,
              }
            : {
                name: d.name,
                title: d.title,
                kind: "text",
                passages: Math.max(1, Math.ceil(text.length / 1200)),
                bytes: text.length,
              };
        });
    },
    // Chatflow memory (Go: chatmemory.go): from the mock's own sessions
    async ChatMemoryHints(flow) {
      const c = db.chats || { sessions: [], messages: {} };
      const ss = c.sessions.filter((x) => x.flow === flow);
      const label = (inp) =>
        Object.keys(inp || {})
          .filter((k) => String(inp[k] || "").trim())
          .sort()
          .map((k) => k + " " + String(inp[k]).trim().slice(0, 40))
          .join(" · ");
      const args = new Map();
      for (const x of ss) {
        const l = label(x.inputs);
        if (!l) continue;
        const a = args.get(l) || { inputs: { ...x.inputs }, label: l, uses: 0 };
        a.uses++;
        args.set(l, a);
      }
      const qs = new Map();
      for (const x of ss)
        for (const m of c.messages[flow + "/" + x.id] || [])
          if (m.role === "user" && m.text && !m.text.startsWith("/"))
            qs.set(m.text, (qs.get(m.text) || 0) + 1);
      const open = ss
        .filter((x) => x.messages > 2)
        .slice(0, 1)
        .map((x) => ({ text: "Why did the US slow down?", session: x.id, when: x.updated }));
      return {
        open,
        args: [...args.values()].sort((a, b) => b.uses - a.uses).slice(0, 5),
        questions: [...qs]
          .filter(([, n]) => n >= 2)
          .sort((a, b) => b[1] - a[1])
          .slice(0, 6)
          .map(([q]) => q),
      };
    },
    // a saved query: a question asked in another session that shares two
    // longer words with this one (the Go side matches the recipes' words)
    // memory controls: off per Chatflow, export, clear (the Go side: chatmemoryctl.go)
    async ChatMemoryOff(flow) {
      return !!(db.memoryOff || {})[flow.replace(/-v\d+$/, "")];
    },
    async SetChatMemoryOff(flow, off) {
      (db.memoryOff ||= {})[flow.replace(/-v\d+$/, "")] = !!off;
      persist();
    },
    async ExportChatMemory(flow) {
      const ms = await this.ChatMemory(flow, "");
      const live = ms.filter((m) => m.status !== "forgotten");
      const kinds = [
        ["preference", "Preferences"],
        ["recipe", "Saved queries"],
        ["question", "Questions asked"],
      ];
      return (
        `# What ${flow} remembers\n` +
        kinds
          .map(([k, t]) => {
            const l = live.filter((m) => m.kind === k);
            return l.length ? `\n## ${t}\n\n` + l.map((m) => `- ${m.text}`).join("\n") + "\n" : "";
          })
          .join("")
      );
    },
    async ClearChatMemory(flow) {
      const fam = flow.replace(/-v\d+$/, "");
      const before = (db.memories || []).length;
      db.memories = (db.memories || []).filter((m) => m.family !== fam);
      persist();
      return before - db.memories.length;
    },
    // Settings › Your preferences (the Go side: preferences.go)
    async UserPreferences() {
      return clone(db.userPrefs || { text: "", timezone: "", chats: true, flows: true });
    },
    async SaveUserPreferences(p) {
      const text = String(p.text || "").trim();
      if ([...text].length > 2000)
        throw new Error("keep it under 2000 characters: it goes into every prompt");
      db.userPrefs = { text, timezone: String(p.timezone || "").trim(), chats: !!p.chats, flows: !!p.flows };
      persist();
      return clone(db.userPrefs);
    },
    async ProjectPreferences() {
      return { path: ".codegen/preferences.md", text: "", exists: false };
    },
    async MoveToUserPreferences(flow, id) {
      const m = (db.memories || []).find((x) => x.id === id && x.kind === "preference");
      if (!m) throw new Error("only a preference can be moved to your preferences");
      const p = await this.UserPreferences();
      if (!p.text.split("\n").some((l) => l.trim().toLowerCase() === m.text.toLowerCase()))
        p.text = (p.text + "\n" + m.text).trim();
      m.status = "forgotten";
      return this.SaveUserPreferences(p);
    },
    async ChatRecipeMatch(flow, question) {
      const c = db.chats || { sessions: [], messages: {} };
      const words = (t) => new Set(t.toLowerCase().match(/[a-z]{4,}/g) || []);
      const qw = words(question);
      for (const x of c.sessions.filter((x) => x.flow === flow))
        for (const m of c.messages[flow + "/" + x.id] || []) {
          if (m.role !== "user" || m.text.trim() === question.trim()) continue;
          const n = [...words(m.text)].filter((w) => qw.has(w)).length;
          if (n >= 2)
            return {
              id: "recipe-" + x.id,
              question: m.text,
              sql: "SELECT region, sum(amount) AS total FROM setup_sales GROUP BY region ORDER BY total DESC",
              uses: 1,
              lastUsed: m.at,
            };
        }
      return null;
    },
    // a flow from a saved query (as the Go side builds it: the setup, the
    // query, a table, a report)
    async FlowFromRecipe(flow, recipeId) {
      const src = db.flows[flow];
      if (!src) throw new Error("no flow " + flow);
      const c = db.chats || { sessions: [], messages: {} };
      const s = c.sessions.find((x) => "recipe-" + x.id === recipeId);
      const q = (c.messages[flow + "/" + (s?.id || "")] || []).find((m) => m.role === "user")?.text;
      if (!q) throw new Error("that saved query is not this Chatflow's");
      const chat = (src.nodes || []).find((n) => n.type === "chat");
      const setup = new Set(["start"]);
      for (let grew = true; grew; ) {
        grew = false;
        for (const e of src.edges || [])
          if ((e.to === chat?.id || setup.has(e.to)) && !setup.has(e.from) && e.from !== chat?.id) {
            setup.add(e.from);
            grew = true;
          }
      }
      const steps = [...setup].filter((x) => x !== "start");
      const nodes = (src.nodes || []).filter((n) => setup.has(n.id));
      const maxX = Math.max(0, ...nodes.map((n) => n.x || 0));
      const f = await this.SaveFlow({
        name: q.slice(0, 80),
        description: `Made from a saved query of the Chatflow “${src.name}”: its setup steps, then the query, as a report.`,
        inputs: src.inputs || [],
        context: src.context,
        skills: src.skills || [],
        nodes: [
          ...nodes,
          {
            id: "query",
            type: "transform",
            op: "sql",
            title: "Query",
            x: maxX + 240,
            y: 120,
            template:
              "SELECT region, sum(amount) AS total FROM " +
              (steps[0] || "sales") +
              " GROUP BY region ORDER BY total DESC",
          },
          { id: "table", type: "transform", op: "json-md-table", title: "Table", x: maxX + 480, y: 120 },
          {
            id: "report",
            type: "output",
            format: "md",
            title: "Report",
            x: maxX + 720,
            y: 120,
            template: "# " + q + "\n\n{{steps.table}}\n",
            actions: [{ type: "save", path: "out/report.md" }, { type: "show" }],
          },
        ],
        edges: [
          ...(src.edges || []).filter((e) => setup.has(e.from) && setup.has(e.to)),
          ...steps.map((x) => ({ from: x, to: "query" })),
          { from: "query", to: "table" },
          { from: "table", to: "report" },
        ],
      });
      return f.flow?.id || f.id;
    },
    async RunChatRecipe(flow, id, recipeId) {
      const c = db.chats;
      const sess = c?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      const src = c.sessions.find((x) => "recipe-" + x.id === recipeId);
      const q = (c.messages[flow + "/" + (src?.id || "")] || []).find((m) => m.role === "user");
      if (!q) throw new Error("that saved query is not this Chatflow's");
      const msgs = (c.messages[flow + "/" + id] ||= []);
      msgs.push({ id: "m" + Date.now(), role: "user", text: q.text, at: now() });
      msgs.push({
        id: "m" + (Date.now() + 1),
        role: "assistant",
        at: now(),
        text: "Answered with a saved query, without the AI.\n\n| region | total |\n| --- | --- |\n| EU | 182400 |\n| US | 161000 |\n| APAC | 98200 |\n",
        steps: [{ tool: "data.query", title: "Run the saved query", durationMs: 12 }],
        recipe: recipeId,
        usage: { dataRuns: 1, recipes: 1, durationMs: 12 },
      });
      sess.messages += 2;
      sess.updated = now();
      sess.usage = {
        ...(sess.usage || {}),
        dataRuns: (sess.usage?.dataRuns || 0) + 1,
        recipes: (sess.usage?.recipes || 0) + 1,
      };
      persist();
      emit({ type: "chat.message", flow, session: id, summary: "Answered" });
      return clone(msgs[msgs.length - 1]);
    },
    // memories the mock keeps (preferences only): ChatMemory / UpdateChatMemory
    async ChatMemory(flow, query = "") {
      const fam = flow.replace(/-v\d+$/, "");
      const terms = query.toLowerCase().split(/\s+/).filter(Boolean);
      const kinds = terms.filter((w) => w.startsWith("kind:")).map((w) => w.slice(5));
      const words = terms.filter((w) => !w.includes(":"));
      // the questions asked, as the Go side records them
      const asked = new Map();
      for (const x of (db.chats?.sessions || []).filter((x) => x.flow === flow))
        for (const m of db.chats.messages[flow + "/" + x.id] || [])
          if (m.role === "user" && m.text && !m.text.startsWith("/")) {
            const q = asked.get(m.text) || { uses: 0, lastUsed: m.at };
            asked.set(m.text, { uses: q.uses + 1, lastUsed: m.at, session: x.id });
          }
      const mem = (db.memories ||= []);
      for (const [text, q] of asked) {
        let m = mem.find((x) => x.family === fam && x.kind === "question" && x.text === text);
        if (!m)
          mem.push(
            (m = {
              id: "memq" + mem.length + Date.now(),
              family: fam,
              flow,
              kind: "question",
              text,
              status: "kept",
              created: q.lastUsed,
            }),
          );
        Object.assign(m, q);
      }
      return clone(
        mem
          .filter(
            (m) =>
              (m.family === fam || (m.family === "*" && m.kind === "preference")) &&
              (!terms.length || m.status !== "forgotten") &&
              (!kinds.length || kinds.includes(m.kind)) &&
              words.every((w) => m.text.toLowerCase().includes(w)),
          )
          .map((m) => ({ uses: 1, lastUsed: m.created, ...m }))
          .sort((a, b) => (b.pinned ? 1 : 0) - (a.pinned ? 1 : 0) || (b.uses || 0) - (a.uses || 0)),
      );
    },
    // a summary for each session with an answer (the Go side writes them at session end)
    async ChatSummaries(flow) {
      const ss = (db.chats?.sessions || []).filter((x) => x.flow === flow && x.messages >= 2);
      return ss
        .sort((a, b) => String(b.updated).localeCompare(String(a.updated)))
        .map((x) => ({
          session: x.id,
          flow,
          family: flow,
          argsSig: Object.entries(x.inputs || {})
            .filter(([, v]) => v)
            .map(([k, v]) => k + "=" + v)
            .sort()
            .join(";"),
          summary: `Asked “${x.title}”; EU leads on revenue (€182,400), the US follows (€161,000).`,
          topics: ["revenue by region"],
          openQuestions: x.messages > 2 ? ["Why did the US slow down?"] : [],
          updated: x.updated,
        }));
    },
    async ChatMemorySettings() {
      return { aiSummaries: db.memorySettings?.aiSummaries ?? true };
    },
    async SaveChatMemorySettings(st) {
      db.memorySettings = { aiSummaries: !!st.aiSummaries };
      persist();
      return clone(db.memorySettings);
    },
    async UpdateChatMemory(flow, id, c = {}) {
      const fam = flow.replace(/-v\d+$/, "");
      const m = (db.memories || []).find((x) => x.id === id && (x.family === fam || x.family === "*"));
      if (!m) throw new Error("no memory " + id + " in this Chatflow");
      if (c.everywhere !== undefined && c.everywhere !== null) {
        if (m.kind !== "preference") throw new Error("only a preference can apply to every Chatflow");
        m.family = c.everywhere ? "*" : fam;
        m.flow = flow;
      }
      if (c.status) m.status = c.status;
      if (c.pinned !== undefined && c.pinned !== null) m.pinned = c.pinned;
      if (c.text) m.text = c.text;
      persist();
      return clone(m);
    },
    async StartChatSession(flow, inputs = {}) {
      const info = (await api.Chatflows()).find((f) => f.id === flow);
      if (!info) throw new Error(flow + " is not a Chatflow");
      const c = (db.chats ||= { sessions: [], messages: {}, data: {} });
      const t = new Date();
      const id =
        t.toISOString().slice(0, 19).replace(/[-:]/g, "").replace("T", "-") +
        "-" +
        Math.random().toString(36).slice(2, 8);
      const shown = {};
      for (const i of info.inputs) if (i.type !== "secret") shown[i.name] = inputs[i.name] ?? i.default ?? "";
      const sess = {
        id,
        flow,
        flowName: info.name,
        title: "",
        created: now(),
        updated: now(),
        status: "setup",
        inputs: shown,
        messages: 0,
        data: [],
      };
      c.sessions.push(sess);
      persist();
      setTimeout(() => {
        const k = flow + "/" + id;
        c.data[k] = {};
        for (const step of info.setup) {
          const name = "setup-" + step.toLowerCase().replace(/[^a-z0-9]+/g, "-") + ".json";
          c.data[k][name] = JSON.stringify([
            { region: "EU", revenue: 182400 },
            { region: "US", revenue: 161000 },
          ]);
          sess.data.push({ name, title: step, setup: true, bytes: c.data[k][name].length, at: now() });
        }
        Object.assign(sess, { status: "ready", setupAt: now(), updated: now() });
        persist();
        emit({ type: "chat.session", flow, session: id, status: "ready", summary: "Ready" });
      }, 900);
      return clone(sess);
    },
    async SendChatMessage(flow, id, text, files = []) {
      const c = db.chats;
      const sess = c?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      if (sess.status !== "ready") throw new Error("the session is still setting up");
      const k = flow + "/" + id;
      const msgs = (c.messages[k] ||= []);
      if (!sess.memoryUsed) {
        // what the first prompt takes from memory, as the Go side counts it
        const fam = flow.replace(/-v\d+$/, "");
        const prefs = (db.memories || []).filter(
          (m) => m.family === fam && m.kind === "preference" && m.status !== "forgotten",
        );
        const earlier = c.sessions.filter((x) => x.flow === flow && x.id !== id && x.messages >= 2);
        sess.memoryUsed = {
          preferences: prefs.filter((m) => m.status !== "guessed").length,
          guessed: prefs.filter((m) => m.status === "guessed").length,
          summaries: Math.min(3, earlier.length),
          actions: 0,
          at: now(),
        };
      }
      const q = { id: "m" + Date.now(), role: "user", text: text.trim(), at: now(), files };
      msgs.push(q);
      sess.messages++;
      if (!sess.title) sess.title = text.trim().slice(0, 60);
      sess.updated = now();
      persist();
      const answer =
        `From this session's data (${sess.data.map((d) => d.title).join(", ") || "no setup data"}):\n\n` +
        `| region | revenue |\n| --- | ---: |\n| EU | 182,400 |\n| US | 161,000 |\n\n` +
        `**EU** is ahead on “${text.trim().slice(0, 60)}”.`;
      // the chat runs its first tool (a mock result), shown as a chip
      const info = (await api.Chatflows()).find((f) => f.id === flow);
      const tool = info?.tools?.[0];
      const steps = [];
      if (tool) {
        const dataName = `m${String(sess.messages).padStart(3, "0")}-${tool.id}.json`;
        ((c.data ||= {})[k] ||= {})[dataName] = JSON.stringify(
          [
            { region: "EU", growth: 0.18 },
            { region: "US", growth: 0.06 },
          ],
          null,
          2,
        );
        steps.push({
          tool: tool.id,
          title: tool.title,
          args: { [tool.id + ".question"]: text.trim() },
          data: dataName,
          durationMs: 800,
        });
        setTimeout(
          () =>
            emit({
              type: "chat.step",
              flow,
              session: id,
              tool: tool.id,
              title: tool.title,
              status: "running",
            }),
          200,
        );
        setTimeout(
          () =>
            emit({
              type: "chat.step",
              flow,
              session: id,
              tool: tool.id,
              title: tool.title,
              status: "done",
              durationMs: 800,
              data: dataName,
            }),
          1000,
        );
      }
      // a lasting wish in the question ("in euros", "always …") becomes a
      // guessed preference, as the Go side does from the answer's Remember: line
      const remember = [];
      const pref = /\b(in euros|in dollars|always|never|from now on|leave out|prefer)\b/i.exec(text);
      if (pref) {
        const m = {
          id: "mem" + Date.now(),
          flow,
          family: flow.replace(/-v\d+$/, ""),
          session: id,
          kind: "preference",
          text: /euros/i.test(text)
            ? "Amounts in €"
            : /dollars/i.test(text)
              ? "Amounts in $"
              : text
                  .trim()
                  .replace(/[.!]+$/, "")
                  .slice(0, 120),
          status: "guessed",
          created: now(),
        };
        // a clash (the Go side: chatclash.go): another amount currency
        const other = (db.memories || []).find(
          (x) =>
            x.family === m.family &&
            x.kind === "preference" &&
            x.status !== "forgotten" &&
            /^Amounts in [€$]/.test(x.text) &&
            /^Amounts in [€$]/.test(m.text) &&
            x.text.slice(0, 12) !== m.text.slice(0, 12),
        );
        (db.memories ||= []).push(m);
        remember.push({
          id: m.id,
          text: m.text,
          ...(other ? { clashId: other.id, clashText: other.text } : {}),
        });
      }
      const t0 = tool ? 1100 : 400;
      const parts = answer.split("\n\n");
      parts.forEach((p, i) =>
        setTimeout(
          () => emit({ type: "chat.text", flow, session: id, text: p, summary: p.slice(0, 80) }),
          t0 + i * 350,
        ),
      );
      setTimeout(
        () => {
          // what the answer took (as the Go side measures it)
          const copilot = db.setup?.provider === "copilot";
          const usage = {
            prompts: steps.length + 1,
            modelCalls: steps.length + 2,
            premiumRequests: copilot ? steps.length + 1 : 0,
            inputTokens: 2600 + 900 * steps.length + Math.round(Math.random() * 400),
            outputTokens: 380 + Math.round(Math.random() * 200),
            cachedTokens: 1900 + 700 * steps.length,
            costUsd: copilot ? 0 : 0.004 + 0.002 * steps.length,
            toolRuns: steps.length,
            durationMs: t0 + parts.length * 350 + 200,
          };
          msgs.push({
            id: "m" + Date.now(),
            role: "assistant",
            text: answer,
            at: now(),
            steps,
            followups: ["Why is EU ahead?", "How about last year?", "Chart it by region"],
            remember,
            usage,
            agent: copilot ? "copilot" : "claude",
            model: copilot ? "gpt-5" : "claude-sonnet",
          });
          const su = (sess.usage ||= {});
          for (const [key, v] of Object.entries(usage)) su[key] = (su[key] || 0) + v;
          sess.costUsd = (sess.costUsd || 0) + usage.costUsd;
          sess.tokens = (sess.tokens || 0) + usage.inputTokens + usage.outputTokens;
          sess.messages++;
          sess.updated = now();
          persist();
          emit({ type: "chat.message", flow, session: id, summary: "Answered" });
        },
        t0 + parts.length * 350 + 200,
      );
      return clone(q);
    },
    async StopChatMessage() {},
    async AttachChatFile(flow, id, name, content) {
      const c = db.chats;
      const sess = c?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      const safe = name.replace(/[^A-Za-z0-9._-]+/g, "-");
      const d = {
        name: "file-" + safe,
        title: name,
        step: "attachment",
        bytes: Math.round((content.length * 3) / 4),
        at: now(),
      };
      let text = "";
      try {
        text = atob(content);
      } catch {
        text = "(binary)";
      }
      ((c.data ||= {})[flow + "/" + id] ||= {})[d.name] = text;
      sess.data = [...(sess.data || []).filter((x) => x.name !== d.name), d];
      persist();
      return clone(d);
    },
    async RefreshChatSession(flow, id) {
      const sess = db.chats?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      sess.status = "setup";
      persist();
      emit({ type: "chat.session", flow, session: id, status: "setup", summary: "Refreshing" });
      setTimeout(() => {
        Object.assign(sess, { status: "ready", setupAt: now(), refreshed: true });
        persist();
        emit({ type: "chat.session", flow, session: id, status: "ready", summary: "Refreshed" });
      }, 900);
      return clone(sess);
    },
    async RenameChatSession(flow, id, title) {
      const sess = db.chats?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      sess.title = title.trim().slice(0, 60);
      persist();
      return clone(sess);
    },
    async DeleteChatSession(flow, id) {
      const c = db.chats;
      if (c) c.sessions = c.sessions.filter((s) => !(s.flow === flow && s.id === id));
      persist();
    },
    // a flow's agent skills (internal/core/flowskill.go)
    async FlowSkills(id) {
      return flowSkillsOf(id);
    },
    async PublishFlowSkill(id) {
      if (!db.flows[id]) throw new Error(`no flow "${id}"`);
      (db.flowSkills ||= {})[id] = true;
      return flowSkillsOf(id);
    },
    async RemoveFlowSkill(id) {
      if (db.flowSkills) delete db.flowSkills[id];
      return flowSkillsOf(id);
    },
    async Flows() {
      return Object.values(db.flows)
        .map(flowSummary)
        .sort((a, b) => String(b.updated).localeCompare(String(a.updated)));
    },
    async LoadFlow(id) {
      if (!db.flows[id]) throw new Error(`no flow "${id}"`);
      // an outside edit the backend had to repair (window.__mockEditFlow(id, { repairs: [...] })): said once
      const repairs = db.flows[id].repairs;
      if (repairs) {
        delete db.flows[id].repairs;
        persist();
      }
      return {
        ...applyStepIDs(clone(db.flows[id])),
        rev: flowRev(db.flows[id]),
        ...(repairs ? { repairs } : {}),
      };
    },
    async NewFlow(name) {
      const id = uniqueFlowId(slug(name));
      db.flows[id] = {
        version: 1,
        id,
        name: name || "New flow",
        inputs: [],
        context: { text: "", files: [] },
        skills: [],
        nodes: [{ id: "start", type: "start", title: "Inputs", x: 40, y: 120 }],
        edges: [],
        updated: new Date().toISOString(),
      };
      persist();
      return clone(db.flows[id]);
    },
    // the AI designer (scripted here: options built from the project's tools by keywords)
    async DesignFlows(r) {
      await wait(1200);
      return designFlows(r);
    },
    async WizardList() {
      await wait(40);
      return Object.values(wizards())
        .map((s) => ({
          id: s.id,
          title: s.title,
          phase: s.phase,
          updated: s.updated,
          drafts: s.drafts.filter((d) => !d.discarded).length,
          unclear: s.requirements.filter((r) => r.status === "not-clear").length,
        }))
        .sort((a, b) => String(b.updated).localeCompare(String(a.updated)));
    },
    async WizardLoad(id) {
      await wait(40);
      return clone(wizGet(id));
    },
    async WizardDelete(id) {
      delete wizards()[id];
      persist();
    },
    async WizardStartWith(request, model, intent) {
      return this.WizardStart(request, model, intent);
    },
    async WizardStart(request, model, intent) {
      if (!String(request || "").trim()) throw new Error("describe what the flow should do");
      const s = {
        ...(intent ? { intent } : {}),
        id: new Date().toISOString().replace(/\D/g, "").slice(0, 14) + "-" + slug(request.slice(0, 40)),
        title: request.slice(0, 80),
        created: now(),
        phase: "requirements",
        request: request.trim(),
        model: model || "",
        requirements: [],
        questions: [],
        spec: { inputs: [], outputs: [], constraints: [], secrets: [] },
        plan: "",
        drafts: [],
        log: [{ at: now(), phase: "requirements", summary: "You described the flow", usage: {} }],
        applied: [],
      };
      await wizUnderstand(s);
      wizUsage(s);
      return wizSave(s);
    },
    async WizardUpdate(id, e) {
      const s = wizGet(id);
      wizEdit(s, e);
      if (e.phase) s.phase = e.phase;
      return wizSave(s);
    },
    async WizardClarify(id, e) {
      const s = wizGet(id);
      wizEdit(s, e);
      await wizUnderstand(s);
      wizUsage(s);
      return wizSave(s);
    },
    async WizardPlan(id, fb) {
      const s = wizGet(id);
      await wizPlan(s, fb);
      wizUsage(s);
      return wizSave(s);
    },
    async WizardDraft(id, n, fb) {
      const s = wizGet(id);
      wizProgress(s, "drafts", `Making ${n} draft flows from the ${s.plan ? "plan" : "request"}`);
      await wait(1500);
      // the person wants the results on a dashboard: told to the designer
      // as the app's WizIntent brief does
      const dash = s.intent?.dashboard ? " Show the results on a dashboard." : "";
      const r = designFlows({ prompt: s.request + dash + " " + (fb || "") });
      const made = r.options.slice(0, Math.max(1, Math.min(4, n || 3))).map((o) => wizAddDraft(s, o));
      wizLog(
        s,
        "drafts",
        `Making ${made.length} draft flows from the ${s.plan ? "plan" : "request"}`,
        "(browser preview) Build flows that follow the plan; try each with sample data.",
        "Drafts: " +
          made.map((d) => `${d.title} (${d.errors ? d.errors + " problems" : "checks out"})`).join("; "),
        1500,
      );
      s.phase = "drafts";
      wizUsage(s);
      return wizSave(s);
    },
    async WizardRevise(id, draftID, fb) {
      const s = wizGet(id),
        p = s.drafts.find((d) => d.id === draftID);
      if (!p) throw new Error(`no draft "${draftID}"`);
      wizProgress(s, "drafts", `Revising ${p.title} v${p.version}`);
      await wait(1300);
      const o =
        designFlows({ prompt: s.request + " " + (fb || "") }).options.find((x) => x.title === p.title) ||
        designFlows({ prompt: s.request }).options[0];
      const d = wizAddDraft(s, { ...o, flow: { ...o.flow, name: p.flow.name } }, p.id, fb);
      wizLog(
        s,
        "drafts",
        `Revising ${p.title} v${p.version}: ${fb || "fix and improve"}`,
        `(browser preview) Revise this draft: ${fb}`,
        `${d.title} v${d.version}: ${d.errors ? "problems" : "checks out"}`,
        1300,
      );
      wizUsage(s);
      return wizSave(s);
    },
    async WizardDiscard(id, draftID, discard) {
      const s = wizGet(id),
        d = s.drafts.find((x) => x.id === draftID);
      if (!d) throw new Error(`no draft "${draftID}"`);
      d.discarded = !!discard;
      return wizSave(s);
    },
    async WizardSaveDraftTest(id, draftID, test) {
      const s = wizGet(id),
        d = s.drafts.find((x) => x.id === draftID);
      if (!d) throw new Error(`no draft "${draftID}"`);
      d.test = test;
      return wizSave(s);
    },
    async WizardRunDraft(id, draftID, o = {}) {
      const s = wizGet(id),
        d = s.drafts.find((x) => x.id === draftID);
      if (!d) throw new Error(`no draft "${draftID}"`);
      const f = {
        ...clone(d.flow),
        id: ("draft-" + s.id + "-" + d.id).slice(0, 60),
        name: d.title + " (draft)",
      };
      const st = startFlowRun(f, {
        inputs: o.inputs || {},
        review: "none",
        trial: { draft: s.id + "/" + d.id },
      });
      d.runs = [...(d.runs || []), st.id];
      wizLog(s, "drafts", `You ran ${d.title} v${d.version} for real (run ${st.id})`);
      wizSave(s);
      return st;
    },
    async WizardApply(id, draftID, name) {
      const s = wizGet(id),
        d = s.drafts.find((x) => x.id === draftID);
      if (!d) throw new Error(`no draft "${draftID}"`);
      const nm = String(name || d.flow.name || d.title).trim();
      const f = {
        ...clone(d.flow),
        id: uniqueFlowId(slug(nm)),
        name: nm,
        description: d.flow.description || d.summary,
        designed: `Made with the flow wizard: “${s.request.slice(0, 200)}”.`,
        context: {
          text:
            "Requirements (from the flow wizard):\n" + s.requirements.map((r) => "- " + r.text).join("\n"),
          files: [],
        },
        skills: d.flow.skills || [],
        updated: new Date().toISOString(),
      };
      // what starts it (core WizIntent.applyStart)
      const it = s.intent || {};
      let starts = "";
      if (it.trigger && ["schedule", "files", "flow"].includes(it.start)) {
        const t = { ...clone(it.trigger), kind: it.start, enabled: true };
        t.id = { schedule: "schedule", files: "files", flow: "after-flow" }[t.kind];
        t.name = { schedule: "Schedule", files: "When files change", flow: "After another flow" }[t.kind];
        const has = (n) => (f.inputs || []).some((x) => x.name === n);
        if (t.kind === "files" && has("changed_files")) t.inputs = { changed_files: "{{trigger.files}}" };
        if (t.kind === "flow" && has("previous_output")) t.inputs = { previous_output: "{{trigger.output}}" };
        f.triggers = [...(f.triggers || []), t];
        starts = ", which starts by itself " + describeTrigger(t, (id) => db.flows[id]?.name || id);
      }
      db.flows[f.id] = f;
      d.applied = f.id;
      // see its results on a dashboard (core WizardApply, Intent.Dashboard)
      const ap = { draft: d.id, flow: f.id, at: now() };
      if (it.dashboard) {
        try {
          const dash = await this.DashboardFromFlow(f.id);
          ap.dashboard = dash.id;
          starts += `, and the dashboard ${dash.name} to see its results`;
        } catch (e) {
          s.notes = [...(s.notes || []), `The dashboard could not be made: ${e.message}.`];
        }
      }
      s.applied = [...(s.applied || []), ap];
      s.phase = "applied";
      wizLog(s, "apply", `You applied ${d.title} v${d.version} as the flow ${f.name}${starts}`);
      wizSave(s);
      return { flow: clone(f), issues: validateFlow(f) };
    },
    // fixing one step from Run flows (scripted here)
    async FixFlowStep(r) {
      await wait(900);
      return fixFlowStep(r);
    },
    async TryStepFix(fix) {
      const base = await api.FlowRun(fix.runId),
        f = runFlowCopy(base);
      if (!f) throw new Error("the flow is gone");
      const i = f.nodes.findIndex((x) => x.id === fix.stepId);
      if (i < 0) throw new Error(`the step ${fix.stepId} is no longer in the flow`);
      f.nodes[i] = { ...fix.node, id: fix.stepId, x: f.nodes[i].x, y: f.nodes[i].y };
      const errs = validateFlow(f).filter((x) => x.level === "error");
      if (errs.length)
        throw new Error("the changed flow does not check out: " + errs.map((x) => x.message).join(" "));
      const prev = base.trial?.steps || [],
        before = prev.find((x) => x.id === fix.stepId)?.before || fix.before;
      const trial = {
        baseRun: base.trial?.baseRun || base.id,
        steps: [
          ...prev.filter((x) => x.id !== fix.stepId),
          { id: fix.stepId, before, node: fix.node, why: fix.why },
        ],
        reused: [],
      };
      const changed = new Set(trial.steps.map((x) => x.id)),
        li = loopStacks(f),
        order = flowOrder(f),
        anc = (id) => flowAnc(f, id);
      const rerun = new Set();
      for (const c of changed)
        for (const l of li.stack[c] || []) {
          rerun.add(l);
          rerun.add(li.gather[l]);
        }
      const reuse = {};
      for (const id of order) {
        const n = f.nodes.find((x) => x.id === id),
          ps = base.steps.find((x) => x.id === id);
        if (
          changed.has(id) ||
          id === "start" ||
          n.type === "output" ||
          rerun.has(id) ||
          (li.stack[id] || []).length ||
          [...changed].some((c) => anc(id).has(c)) ||
          ps?.status !== "done"
        )
          continue;
        reuse[id] = { output: ps.output || "", branches: ps.branches };
      }
      for (const [l, g] of Object.entries(li.gather))
        if (!!reuse[l] !== !!reuse[g]) {
          delete reuse[l];
          delete reuse[g];
        }
      trial.reused = order.filter((id) => reuse[id]);
      return startFlowRun(f, { inputs: { ...(base.options?.inputs || {}) }, review: "none", reuse, trial });
    },
    async PlanRerun(runId, stepId) {
      const base = await api.FlowRun(runId),
        f = runFlowCopy(base),
        n = f?.nodes.find((x) => x.id === stepId);
      if (!n) throw new Error(`the flow has no step ${stepId}`);
      const changed = new Set([stepId, ...(base.trial?.steps || []).map((x) => x.id)]);
      const reuse = trialReuseM(f, base, changed);
      const title = (id) => f.nodes.find((x) => x.id === id)?.title || id;
      return {
        stepId,
        title: n.title || n.id,
        received: parentsOf(f, stepId)
          .filter((id) => id !== "start")
          .map((id) => ({ id, title: title(id), output: reuse[id]?.output || "", editable: !!reuse[id] })),
        inputs: f.inputs || [],
        values: Object.fromEntries(
          (f.inputs || [])
            .filter((i) => i.type !== "secret")
            .map((i) => [i.name, base.options?.inputs?.[i.name] ?? ""]),
        ),
        reused: flowOrder(f)
          .filter((id) => reuse[id])
          .map(title),
        rerun: flowOrder(f)
          .filter((id) => id !== "start" && !reuse[id])
          .map(title),
      };
    },
    async RerunFromStep(r) {
      const base = await api.FlowRun(r.runId),
        f = runFlowCopy(base);
      if (!f?.nodes.some((x) => x.id === r.stepId) || r.stepId === "start")
        throw new Error(`the flow has no step ${r.stepId} to run from`);
      const trial = {
        baseRun: base.trial?.baseRun || base.id,
        steps: [...(base.trial?.steps || [])],
        from: r.stepId,
        edited: [],
        inputsChanged: [],
      };
      const reuse = trialReuseM(f, base, new Set([r.stepId, ...trial.steps.map((x) => x.id)]));
      const ps = new Set(parentsOf(f, r.stepId));
      for (const [id, out] of Object.entries(r.received || {})) {
        if (!ps.has(id)) throw new Error(`${id} does not give the step its input`);
        if (!reuse[id]) throw new Error(`the result of ${id} cannot be changed here`);
        if (reuse[id].output !== out) {
          reuse[id] = { ...reuse[id], output: out };
          trial.edited.push(id);
        }
      }
      const inputs = { ...(base.options?.inputs || {}) };
      for (const [k, v] of Object.entries(r.inputs || {}))
        if (inputs[k] !== v) {
          inputs[k] = v;
          trial.inputsChanged.push(k);
        }
      trial.reused = flowOrder(f).filter((id) => reuse[id]);
      return startFlowRun(f, { inputs, review: "none", reuse, trial });
    },
    async TryStepEdit(runId, node) {
      const base = await api.FlowRun(runId),
        f = runFlowCopy(base),
        was = f?.nodes.find((x) => x.id === node.id);
      if (!was) throw new Error(`the flow has no step ${node.id}`);
      if (was.type !== node.type)
        throw new Error("a step's kind cannot change here: change it in the designer");
      return api.TryStepFix({
        runId,
        flowId: base.flowId,
        stepId: node.id,
        before: was,
        node,
        why: "Changed by hand",
      });
    },
    async SaveTrialAsVersion(runId) {
      const st = await api.FlowRun(runId);
      if (!st.trial?.steps?.length) throw new Error("this run changed no steps: there is nothing to save");
      const res = await api.SaveFlowVersion(st.flowId, runFlowCopy(st));
      const live = flowLive.get(runId);
      if (live) {
        live.st.trial.applied = true;
        live.st.trial.savedAs = res.flow.id;
      }
      return res;
    },
    async TryVersionOnRun(flowId, runId) {
      const base = await api.FlowRun(runId),
        f = clone(db.flows[flowId]),
        was = runFlowCopy(base);
      if (!f || !was) throw new Error("the flow is gone");
      const same = (a, b) =>
        JSON.stringify({ ...a, x: 0, y: 0 }) === JSON.stringify({ ...b, x: 0, y: 0 }) &&
        parentsOf(f, a.id).sort().join() === parentsOf(was, a.id).sort().join();
      const changed = f.nodes
        .filter((n) => {
          const o = was.nodes.find((x) => x.id === n.id);
          return !o || !same(n, o);
        })
        .map((n) => n.id);
      const reuse = trialReuseM(f, base, new Set(changed));
      const trial = {
        baseRun: base.id,
        against: base.id,
        againstFlow: base.flowId,
        changed,
        steps: [],
        reused: flowOrder(f).filter((id) => reuse[id]),
      };
      return startFlowRun(f, { inputs: { ...(base.options?.inputs || {}) }, review: "none", reuse, trial });
    },
    async VersionRuns(flowId) {
      const fam = familyOf(flowId);
      return clone(
        db.runs.filter(
          (r) =>
            r.step === "flow" &&
            !r.archived &&
            r.workspace === db.root &&
            ["done", "failed"].includes(r.state) &&
            familyOf(r.workflow) === fam,
        ),
      );
    },
    async ApplyStepFix(runId) {
      const st = await api.FlowRun(runId);
      if (!st.trial?.steps?.length) throw new Error("this run is not a trial of a change");
      const f = db.flows[st.flowId];
      if (!f) throw new Error("the flow is gone");
      for (const t of st.trial.steps) {
        const i = f.nodes.findIndex((x) => x.id === t.id);
        if (i < 0) throw new Error(`the step ${t.id} is no longer in the flow`);
        f.nodes[i] = { ...t.node, id: t.id, x: f.nodes[i].x, y: f.nodes[i].y };
      }
      f.updated = new Date().toISOString();
      persist();
      const live = flowLive.get(runId);
      if (live) {
        live.st.trial.applied = true;
        live.st.changes.push("changed " + st.trial.steps.map((t) => t.node.title || t.id).join(", "));
      }
      return { flow: clone(f), issues: validateFlow(f) };
    },
    async SaveFlowVersion(baseID, f) {
      const base = db.flows[baseID];
      if (!base) throw new Error(`no flow "${baseID}"`);
      const family = base.parent || base.id;
      let rev = 2;
      for (const x of Object.values(db.flows))
        if ((x.id === family || x.parent === family) && (x.revision || 0) >= rev) rev = x.revision + 1;
      const name = base.name.replace(/\s*\(v\d+\)$/, "");
      if (!base.revision && !base.parent) base.revision = 1;
      const v = {
        ...clone(f),
        id: uniqueFlowId(slug(name) + "-v" + rev),
        name: `${name} (v${rev})`,
        parent: family,
        revision: rev,
        updated: new Date().toISOString(),
      };
      db.flows[v.id] = v;
      persist();
      return { flow: clone(v), issues: validateFlow(v) };
    },
    async SaveFlow(f) {
      await wait(60);
      f = clone(f);
      if (!f.id) f.id = uniqueFlowId(slug(f.name));
      // the file changed since this copy was loaded: refused, as in Go
      if (f.rev && db.flows[f.id] && flowRev(db.flows[f.id]) !== f.rev)
        throw new Error(
          `flow changed on disk: ${f.name} changed on disk since it was opened here; load the new version, or keep yours to overwrite it`,
        );
      delete f.rev;
      delete f.repairs;
      f.updated = new Date().toISOString();
      // tags and group tidied as the app does (flow/tags.go)
      f.group = String(f.group || "")
        .split("/")
        .map((x) => x.trim().replace(/\s+/g, " "))
        .filter(Boolean)
        .join(" / ");
      f.tags = [
        ...new Set(
          (f.tags || [])
            .map((t) =>
              String(t)
                .toLowerCase()
                .trim()
                .replace(/^#/, "")
                .replace(/[^\p{L}\p{N}_./]+/gu, "-")
                .replace(/^-+|-+$/g, ""),
            )
            .filter(Boolean),
        ),
      ].sort();
      if (!f.group) delete f.group;
      if (!f.tags.length) delete f.tags;
      db.flows[f.id] = f;
      persist();
      const st = { flow: { ...clone(f), rev: flowRev(f) }, issues: validateFlow(f) };
      if (f.tests?.length) st.tests = mockFlowTests(f); // run on save, as the app does (core/flows.go)
      return st;
    },
    // saved flow tests (core/flowtests.go): the preview checks what it can
    // without running steps: expectations name steps the flow has
    async RunFlowTests(id) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      return mockFlowTests(f);
    },
    async TryFlowTests(f) {
      return mockFlowTests(f);
    },
    async KeepRunAsTest(runID, name) {
      const st = await this.FlowRun(runID);
      if (st.status !== "done") throw new Error("only a run that finished can be kept as a test");
      if (!db.flows[st.flowId]) throw new Error(`no flow "${st.flowId}"`);
      const f = clone(db.flows[st.flowId]);
      const nodes = Object.fromEntries((f.nodes || []).map((n) => [n.id, n]));
      const test = { inputs: {}, mocks: {}, expect: [] };
      for (const i of f.inputs || [])
        if (i.type !== "secret" && st.options?.inputs?.[i.name] != null)
          test.inputs[i.name] = st.options.inputs[i.name];
      for (const s of st.steps || []) {
        const n = nodes[s.id];
        if (!n || s.status !== "done") continue;
        if (["tool", "ai"].includes(n.type)) test.mocks[s.id] = s.output || "";
        else if (n.type === "output" && (s.output || "").trim())
          test.expect.push({ step: s.id, notEmpty: true });
      }
      let k = (f.tests || []).length + 1;
      while ((f.tests || []).some((t) => t.id === `test-${k}`)) k++;
      const label = name || "Run of " + new Date(st.started).toLocaleString();
      f.tests = [...(f.tests || []), { id: `test-${k}`, name: label, test }];
      return this.SaveFlow({ ...f, rev: flowRev(db.flows[f.id]) });
    },
    async DeleteFlow(id) {
      delete db.flows[id];
      persist();
    },
    // list headings (core/layout.go): kept per project, nothing in the flows or tools
    async ListLayout() {
      const l = ((db.lists ||= {})[db.root] ||= {
        tools: { headings: [], items: {} },
        flows: { headings: [], items: {} },
      });
      return clone(l);
    },
    async SaveListLayout(l) {
      const tidy = (s) => {
        const headings = [];
        for (const h of s?.headings || []) {
          const x = String(h).split(/\s+/).filter(Boolean).join(" ").slice(0, 60);
          if (x && !headings.some((y) => y.toLowerCase() === x.toLowerCase())) headings.push(x);
        }
        const items = {};
        for (const [k, v] of Object.entries(s?.items || {})) if (headings.includes(v)) items[k] = v;
        return { headings, items };
      };
      (db.lists ||= {})[db.root] = { tools: tidy(l.tools), flows: tidy(l.flows) };
      persist();
      return clone(db.lists[db.root]);
    },
    // a tool file's tools, for the Admin screen to publish one (core/toolshare.go)
    async ReadToolFile(data) {
      let b;
      try {
        b = JSON.parse(data);
      } catch (e) {
        throw new Error("not a tool file: " + e.message);
      }
      if (b.format !== "specwright-tools" || !(b.tools || []).length)
        throw new Error("the file has no tools");
      return b.tools.map((t) => ({
        ...t,
        kind: "script",
        scope: "project",
        status: "untested",
        secrets: t.secrets || [],
        params: t.params || [],
      }));
    },
    // chart (builtin/chart.go): a PNG of a chart, saved in the project
    async ChartPNG(svg, path) {
      if (!/data-specwright-chart="1"/.test(svg || ""))
        throw new Error("this is not a Flow Studio chart (no chart data in it)");
      const title = ((svg.match(/<title>([^<]*)<\/title>/) || [])[1] || "chart")
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, "-")
        .replace(/^-|-$/g, "");
      return (
        path ||
        `out/charts/${title || "chart"}-${new Date().toISOString().slice(0, 19).replace(/[-:T]/g, "")}.png`
      );
    },
    // ask_user (core/questions.go): questions waiting for the person
    async PendingQuestions() {
      return clone(Object.values(pendingQs));
    },
    async AnswerQuestions(id, answers, recommended) {
      const q = pendingQs[id];
      if (!q) throw new Error("these questions are no longer waiting (answered, timed out or stopped)");
      delete pendingQs[id];
      emit({
        type: "question.resolved",
        run_id: q.run_id,
        id,
        by: recommended ? "person (the recommendations)" : "person",
      });
      const lines = q.questions.map((x) => {
        const a = (answers || []).find((y) => y.id === x.id) || {};
        return `- ${x.question} → ${[...(a.selected || []), a.other ? "Other: " + a.other : ""].filter(Boolean).join(", ") || "(none)"}`;
      });
      emit({ type: "notify", title: "Your answers were sent", message: lines.join("\n") });
    },
    async SetFlowTags(id, tags) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      f.tags = [
        ...new Set(
          (tags || []).map((t) => String(t).trim().toLowerCase().split(/\s+/).join("-")).filter(Boolean),
        ),
      ].sort();
      f.updated = new Date().toISOString();
      persist();
      return clone(f.tags);
    },
    async RenameFlow(id, name) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      name = String(name || "").trim();
      if (!name) throw new Error("give the flow a name");
      let nid = slug(name);
      f.name = name;
      if (nid !== id) {
        nid = uniqueFlowId(nid);
        delete db.flows[id];
        f.id = nid;
        db.flows[nid] = f;
        for (const g of Object.values(db.flows)) {
          for (const t of g.triggers || []) if (t.after?.flow === id) t.after.flow = nid;
          if (g.parent === id) g.parent = nid;
          for (const n of g.nodes || [])
            if (/run_flow$/.test(n.tool || "") && n.args?.flow_id === id) n.args.flow_id = nid;
        }
        const l = (db.lists ||= {})[db.root];
        if (l?.flows?.items?.[id]) {
          l.flows.items[nid] = l.flows.items[id];
          delete l.flows.items[id];
        }
      }
      f.updated = new Date().toISOString();
      persist();
      return {
        flow: clone(f),
        issues: validateFlow(f),
        notes: nid !== id ? [`Renamed: its file is now .codegen/flows/${nid}.json (was ${id}.json).`] : [],
      };
    },
    async RenameTool(old, name) {
      const e = db.exts.find((x) => x.name === old);
      if (!e) throw new Error(`no extension named "${old}"`);
      if (e.kind !== "script" || e.scope !== "project") throw new Error(`${old} cannot be renamed here`);
      if (!/^[a-z][a-z0-9_-]{0,39}$/.test(name))
        throw new Error("a tool name starts with a letter and uses lowercase letters, digits, - and _");
      if (db.exts.some((x) => x.name === name)) throw new Error(`there is already a tool named ${name}`);
      e.command = (e.command || "").split(old).join(name);
      if (e.scriptPath) e.scriptPath = e.scriptPath.split(old).join(name);
      e.name = name;
      for (const g of Object.values(db.flows))
        for (const n of g.nodes || []) {
          if (n.tool === old) n.tool = name;
          for (const a of n.actions || []) if (a.tool === old) a.tool = name;
        }
      if (db.toolTags?.[old]) {
        db.toolTags[name] = db.toolTags[old];
        delete db.toolTags[old];
      }
      const l = (db.lists ||= {})[db.root];
      if (l?.tools?.items?.[old]) {
        l.tools.items[name] = l.tools.items[old];
        delete l.tools.items[old];
      }
      persist();
      return clone(e);
    },
    async ValidateFlow(f) {
      return validateFlow(f);
    },
    async FlowShapes(f, samples) {
      return shapesOf(f, samples);
    },
    async ParseSchema(text) {
      return parseSchema(text);
    },
    async ExportFlow(id) {
      const f = db.flows[id];
      const files = {};
      for (const p of [...f.skills.map((x) => x.path), ...(f.context.files || [])])
        if (p in db.files) files[p] = btoa(unescape(encodeURIComponent(db.files[p])));
      return JSON.stringify(
        { format: "specwright-flow", version: 1, exported: new Date().toISOString(), flow: f, files },
        null,
        2,
      );
    },
    async ImportFlow(text) {
      let b;
      try {
        b = JSON.parse(text);
      } catch (e) {
        throw new Error("not a flow file: " + e.message);
      }
      const f = b.format === "specwright-flow" ? b.flow : b;
      if (!f?.nodes || !f.name) throw new Error("not a Flow Studio flow (export one from Flows › Designer)");
      f.id = uniqueFlowId(f.id || slug(f.name));
      f.updated = new Date().toISOString();
      db.flows[f.id] = f;
      // an imported flow's triggers stay off here until turned on (core/triggerallow.go)
      if ((f.triggers || []).length) (db.notHere ||= {})[f.id] = true;
      persist();
      return { flow: clone(f), issues: validateFlow(f), notes: [] };
    },
    async PreviewFlowStep(f, id, d) {
      await wait(80);
      const n = f.nodes.find((x) => x.id === id),
        input = f.edges
          .filter((e) => e.to === id)
          .map((e) => d.steps?.[e.from] ?? "")
          .join("\n\n"),
        src = n.source ? render(n.source, d) : input,
        rnd = (m) => render(m, d);
      if (["start", "tool", "ai", "improve"].includes(n.type))
        return {
          error: "tools and AI steps run when the flow runs; enter sample output for this step instead",
        };
      try {
        if (n.type === "transform") return { output: transform(n, src, d) };
        if (n.type === "filter") return { output: filterRows(n, src, rnd) };
        if (n.type === "aggregate") return { output: aggregateRows(n, src, rnd) };
        if (n.type === "decision")
          return {
            output:
              n.decide === "ai"
                ? "→ the AI decides when the flow runs"
                : decide(n, src, rnd)
                    .map((b) => "→ " + branchLabel(n, b))
                    .join("\n"),
          };
        if (n.type === "output")
          return { output: convert(n.template ? render(n.template, d) : input, n.format) };
        if (n.type === "merge" && n.mode === "template") return { output: render(n.template, d) };
        if (n.type === "merge" && (n.mode === "json-object" || n.mode === "json-array")) {
          const ps = f.edges.filter((e) => e.to === id).map((e) => e.from),
            val = (p) => {
              try {
                return JSON.parse(d.steps?.[p] ?? "");
              } catch {
                return d.steps?.[p] ?? "";
              }
            };
          const v =
            n.mode === "json-array"
              ? ps.map(val)
              : Object.fromEntries(ps.map((p) => [f.nodes.find((x) => x.id === p)?.title || p, val(p)]));
          return { output: JSON.stringify(v, null, 2) };
        }
        // Context, Merge, Loop and Gather: the data as it comes in (the app works them out)
        return { output: src };
      } catch (e) {
        return { error: e.message };
      }
    },
    // flow commands need approval per project (mirrors internal/core/flowcommands.go)
    async FlowCommands(id) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      return flowCmds(f);
    },
    async FlowAIActions(id) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      const hasAI = (f.nodes || []).some(
        (n) =>
          ["ai", "improve", "decision", "context", "filter", "aggregate", "chat", "tool"].includes(n.type) ||
          (n.type === "transform" && n.op === "ai"),
      );
      return { hasAI, allowed: [...(((db.aiOK ||= {})[db.root] ||= {})[id] || [])] };
    },
    async SetFlowAIActions(id, kinds) {
      if (!db.flows[id]) throw new Error(`no flow "${id}"`);
      const bad = (kinds || []).find((k) => !["commands", "flows", "send", "network"].includes(k));
      if (bad) throw new Error("unknown kind of AI action: " + bad);
      ((db.aiOK ||= {})[db.root] ||= {})[id] = [...new Set(kinds || [])].sort();
      persist();
      return this.FlowAIActions(id);
    },
    async ApproveFlowCommands(id, steps) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      const ok = ((db.cmdOK ||= {})[db.root] ||= []);
      const cmds = flowCmds(f).filter((c) => steps.includes(c.step));
      if (!cmds.length) throw new Error("no such command step in this flow");
      for (const c of cmds) if (!ok.includes(c.command.trim())) ok.push(c.command.trim());
      persist();
      return flowCmds(f);
    },
    async RunFlow(id, o = {}) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      const todo = flowCmds(f).filter((c) => !c.approved);
      if (todo.length)
        throw new Error(
          "this flow runs commands that are not approved yet: " +
            todo.map((c) => `${c.title} ($ ${c.command})`).join("; ") +
            ". Review and approve them in Flows › Runs first",
        );
      const errs = validateFlow(f).filter((i) => i.level === "error");
      if (errs.length) throw new Error("fix the flow first: " + errs.map((i) => i.message).join(" "));
      o = { ...o, inputs: { ...(o.inputs || {}) } };
      const secrets = {};
      for (const i of f.inputs) {
        o.inputs[i.name] = inputValue(i, o.inputs[i.name] || "", (o.files || {})[i.name] || []);
        if (i.required && i.type !== "secret" && !o.inputs[i.name].trim() && o.forEach?.input !== i.name)
          throw new Error(`${i.label || i.name} is required`);
        if (i.type === "secret") {
          const label = i.label || i.name,
            src = i.source || "ask",
            r = kcNorm(i.keychain, i.name);
          if (o.forEach?.input === i.name)
            throw new Error(`${label} is a secret: a run cannot repeat once per line of it`);
          let v = o.inputs[i.name];
          if (v && (o.saveSecrets || []).includes(i.name)) kcSetRef(r, v);
          if (!v && (src === "keychain" || src === "auto")) v = kcGetRef(r) || "";
          if (!v && src === "keychain")
            throw new Error(
              `${label}: nothing found in ${kcWhere(r)}. Type it in the run form (tick “Save to Keychain” to keep it), or add it with Keychain Access`,
            );
          if (!v && src === "env") throw new Error(`${label}: the environment variable ${i.env} is not set`);
          if (!v && src === "auto" && i.required)
            throw new Error(
              `${label}: not found in ${kcWhere(r)}${i.env ? " or $" + i.env : ""}; type it in the run form`,
            );
          if (!v && i.required && src === "ask") throw new Error(`${label} is required`);
          if (!v && src === "prompt") v = "prompted-in-preview"; // the desktop app asks in a dialog once the run starts
          secrets[i.name] = v;
          o.inputs[i.name] = v ? SECRET_MASK : "";
        }
      }
      runSecrets.set(o, secrets);
      // a Chatflow runs only its setup (the steps before the Chat step), for a chat or alone
      const chatNode = f.nodes.find((n) => n.type === "chat");
      if (chatNode) {
        const up = new Set(),
          walk = (id) =>
            f.edges
              .filter((e) => e.to === id)
              .forEach((e) => {
                if (!up.has(e.from)) {
                  up.add(e.from);
                  walk(e.from);
                }
              });
        walk(chatNode.id);
        const g = clone(f);
        g.nodes = g.nodes.filter((n) => up.has(n.id));
        g.edges = g.edges.filter((e) => up.has(e.from) && up.has(e.to));
        if (o.chat?.role === "setup-only") return startFlowRun(g, { ...o, chat: { role: "setup-only" } });
        const sess = await api.StartChatSession(id, o.inputs);
        sess.setupRun = "";
        const st = startFlowRun(g, { ...o, chat: { role: "setup", session: sess.id } });
        const rec = db.chats.sessions.find((x) => x.id === sess.id);
        if (rec) rec.setupRun = st.id;
        persist();
        return st;
      }
      return startFlowRun(clone(f), o);
    },
    async FlowRun(id) {
      const l = flowLive.get(id);
      if (l) return l.redact ? l.redact(l.st) : clone(l.st);
      const st =
        [...(db.events[id] || [])].reverse().find((e) => e.type === "flow.state")?.state || pastFlowState(id);
      if (!st) throw new Error(`no flow run "${id}"`);
      return clone({
        ...st,
        status: ["running", "review", "scheduled"].includes(st.status) ? "interrupted" : st.status,
      });
    },
    // triggers (browser preview: state kept in the mock; runs start when the user presses Run now)
    async FlowTriggers(flowID) {
      await wait(60);
      const out = [];
      for (const f of Object.values(db.flows)) {
        if (flowID && f.id !== flowID) continue;
        for (const t of f.triggers || []) {
          const key = f.id + "/" + t.id,
            st = ((db.trig ||= {})[key] ||= { runs: 0, missed: 0, since: now() });
          const s = t.schedule || {};
          const ok = t.kind === "schedule" && !checkSchedule(s);
          const up = ok ? upcoming(s, new Date(), new Date(st.since), 3, st.runs || 0) : [];
          out.push({
            flowId: f.id,
            flowName: f.name,
            trigger: clone(t),
            state: {
              ...st,
              secrets: undefined,
              nextRun: up[0] ? up[0].toISOString() : "",
              done: ok && !up.length,
              lastStatus: db.runs.find((r) => r.id === st.lastRunId)?.state || st.lastStatus,
              // the folders outside the project a files trigger watches (the part before a wildcard)
              watching:
                t.kind === "files" && t.enabled
                  ? (t.files?.paths || [])
                      .filter((g) => /^[/~]/.test(g.trim()))
                      .map(
                        (g) =>
                          g
                            .trim()
                            .split("/")
                            .filter(
                              (x, i, a) => !/[*?{[]/.test(x) && !a.slice(0, i).some((y) => /[*?{[]/.test(y)),
                            )
                            .join("/") || "/",
                      )
                  : undefined,
            },
            describe:
              t.kind === "schedule"
                ? ok
                  ? describeSchedule(s)
                  : ""
                : describeTrigger(t, (id) =>
                    id.startsWith("kb:")
                      ? db.kbs?.find((k) => k.id === id.slice(3))?.name || id.slice(3)
                      : db.flows[id]?.name || id,
                  ),
            upcoming: up.map((d) => d.toISOString()),
            secretsNeeded: (f.inputs || []).filter((i) => i.type === "secret").map((i) => i.name),
            secretsSaved: Object.keys(st.secrets || {}),
            keyIn: "keychain",
            notHere: !!t.enabled && !!db.notHere?.[f.id],
          });
        }
      }
      return out;
    },
    async AllowFlowTriggers(flowID) {
      await wait(40);
      if (!db.flows[flowID]) throw new Error(`no flow "${flowID}"`);
      if (db.notHere) delete db.notHere[flowID];
      persist();
    },
    async PreviewSchedule(s) {
      const p = checkSchedule(s);
      if (p) throw new Error(p);
      return upcoming(s, new Date(), new Date(), 5).map((d) => d.toISOString());
    },
    async SaveTriggerSecrets(flowID, triggerID, values) {
      const st = ((db.trig ||= {})[flowID + "/" + triggerID] ||= { runs: 0, missed: 0, since: now() });
      st.secrets ||= {};
      for (const [k, v] of Object.entries(values || {})) {
        if (v) st.secrets[k] = "(encrypted)";
        else delete st.secrets[k];
      }
      persist();
      return Object.keys(st.secrets).sort();
    },
    async RunTriggerNow(flowID, triggerID) {
      const f = db.flows[flowID],
        t = (f?.triggers || []).find((x) => x.id === triggerID);
      if (!t) throw new Error(`the flow ${flowID} has no trigger ${triggerID}`);
      return fireTrigger(f, t, "run now", {}, []);
    },
    async FlowRuns(limit) {
      return clone(
        db.runs
          .filter((r) => r.step === "flow" && !r.archived && r.workspace === db.root)
          .slice(0, limit || 100),
      );
    },
    async DecideFlow(id, d) {
      const l = flowLive.get(id);
      if (!l?.decide) throw new Error("the run is not waiting for a review");
      auditAdd("flow.review", l.flowName || id, d.action, d.prompt || d.command || "", id);
      l.decide(d);
    },
    async StopFlowRun(id) {
      const l = flowLive.get(id);
      if (!l) throw new Error(`run ${id} is not live`);
      l.stop = true;
      if (l.decide) l.decide({ action: "stop" });
    },
    async FlowCredentials(id) {
      const f = db.flows[id],
        used = new Set(
          f.nodes
            .flatMap((n) => [
              n.type === "tool" ? n.tool : null,
              ...(n.actions || []).filter((a) => a.type === "tool").map((a) => a.tool),
            ])
            .filter(Boolean),
        );
      const out = new Map();
      for (const e of [...db.exts, ...adm.managed])
        if (used.has(e.name))
          for (const s of e.secrets || []) {
            const c = out.get(s.name) || { ...infoOf(s), desc: s.desc, tools: [] };
            if (c.via === "ask" && s.name in kcStore) c.via = "keychain";
            c.tools.push(e.name);
            out.set(s.name, c);
          }
      return [...out.values()];
    },
    // the secrets key: the preview pretends there is no keychain, so the
    // file warning and the passphrase lock can be tried
    async SecretKeyStatus() {
      return {
        ...(S_KEY.store === "passphrase" ? S_KEY : { store: "file" }),
        path: "~/.specwright/triggers/key",
      };
    },
    async ProtectSecretKey(pass) {
      if ((pass || "").length < 10) throw new Error("use a passphrase of at least 10 characters");
      Object.assign(S_KEY, { store: "passphrase", locked: false, pass });
      return this.SecretKeyStatus();
    },
    async UnlockSecretKey(pass) {
      if (pass !== S_KEY.pass) throw new Error("wrong passphrase");
      S_KEY.locked = false;
      return this.SecretKeyStatus();
    },
    async LockSecretKey() {
      S_KEY.locked = true;
      return this.SecretKeyStatus();
    },
    async KeychainAvailable() {
      return true;
    },
    // keychain items: Flow Studio's own (service "SpecWright", by name) live in kcStore
    async CheckKeychain(ref) {
      const r = kcNorm(ref);
      return { available: true, found: !!kcGetRef(r), where: kcWhere(r) };
    },
    async SaveToKeychain(ref, value) {
      const r = kcNorm(ref);
      if (!r.account || !value) throw new Error("an account and a value are needed");
      if (/[\r\n]/.test(value)) throw new Error("a value saved in the keychain must be on one line");
      kcSetRef(r, value);
    },
    async FlowSecretStatus(id) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      return f.inputs
        .filter((i) => i.type === "secret")
        .map((i) => {
          const src = i.source || "ask",
            r = kcNorm(i.keychain, i.name),
            kcHas = !!kcGetRef(r),
            envHas = false; // the browser preview has no environment
          const where =
            src === "env"
              ? "$" + (i.env || "")
              : src === "auto" && !kcHas && i.env
                ? kcWhere(r) + " or $" + i.env
                : kcWhere(r);
          return {
            name: i.name,
            source: src,
            found:
              src === "keychain" ? kcHas : src === "env" ? envHas : src === "auto" ? kcHas || envHas : false,
            where: src === "ask" || src === "prompt" ? "" : where,
          };
        });
    },
    async SaveSecretToKeychain(name, value) {
      if (!name || !value) throw new Error("a name and a value are needed");
      kcStore[name] = value;
    },
    async RemoveSecretFromKeychain(name) {
      delete kcStore[name];
    },
    // project secrets: encrypted in the project on the Go side; values never come back
    async ProjectSecrets() {
      const ps = (db.projectSecrets ||= {});
      return Object.keys(ps)
        .sort()
        .map((name) => ({ name, desc: ps[name].desc, updated: ps[name].updated, readable: true }));
    },
    async SetProjectSecret(name, value, desc) {
      if (!/^[A-Za-z_][A-Za-z0-9_.-]{0,127}$/.test(name || ""))
        throw new Error(`name "${name}": start with a letter or _, then letters, digits, _ . or -`);
      const ps = (db.projectSecrets ||= {});
      if (!value && !ps[name]) throw new Error("give " + name + " a value");
      ps[name] = { value: value || ps[name].value, desc: (desc || "").trim(), updated: now() };
      persist();
    },
    async DeleteProjectSecret(name) {
      const ps = (db.projectSecrets ||= {});
      if (!ps[name]) throw new Error("there is no project secret " + name);
      delete ps[name];
      persist();
    },
    async SecretRefUses() {
      const by = {};
      for (const f of Object.values(db.flows || {})) {
        const text = JSON.stringify(f);
        for (const m of text.matchAll(
          /\{\{\s*(project_secret|keychain)\.([A-Za-z_][A-Za-z0-9_.-]*)\s*\}\}/gi,
        )) {
          const store = m[1].toLowerCase(),
            key = store + "." + m[2];
          const u = (by[key] ||= {
            store,
            name: m[2],
            flows: [],
            found: store === "keychain" ? m[2] in kcStore : !!db.projectSecrets?.[m[2]],
          });
          if (!u.flows.includes(f.name)) u.flows.push(f.name);
        }
      }
      return Object.keys(by)
        .sort()
        .map((k) => by[k]);
    },
    async RunResults(id) {
      const r = db.runs.find((x) => x.id === id);
      if (!r) throw new Error(`no run ${id}`);
      const dir = r.results || resultsDir(id);
      const files = Object.keys(db.files)
        .filter((p) => p.startsWith(dir + "/"))
        .map((p) => p.slice(dir.length + 1))
        .sort();
      return { id, dir, abs: db.root + "/" + dir, files, ready: files.length > 0 };
    },
    async RunThread(id) {
      const t = thread(id);
      if (!t.length) throw new Error(`no run ${id}`);
      return clone(t);
    },
    async RecentRuns(limit) {
      return clone(
        db.runs
          .filter((r) => !r.archived && r.workspace === db.root)
          .slice(0, limit || 50)
          .map((r) => digest(r.id)),
      );
    },
    async RevealPath(p) {
      throw new Error("The browser preview cannot open Finder; the desktop app shows " + p + " there.");
    },
    async Libraries() {
      return annotated();
    },
    // the GitHub CLI's account (the preview: a sample one)
    async GitHubUser() {
      return { login: "ana-dev", name: "Ana Developer", first: "Ana" };
    },
    // a GitHub repository's skills (the preview has no network: a sample set)
    async GitHubSkills(link) {
      const g = parseGitHub(link);
      if (!g) throw new Error(`"${link}" is not a GitHub link: use ${GITHUB_HINT}`);
      await wait(700);
      if (/no-skills|docs$/i.test(g.label)) throw new Error(`${g.label} has no skills (no SKILL.md files)`);
      const have = (n) => `.codegen/skills/project/${n}/SKILL.md` in db.files;
      const skills = Object.entries(GH_SAMPLE).map(([name, x]) => ({
        name,
        desc: x.desc,
        path: (g.path ? g.path + "/" : "skills/") + name,
        files: Object.keys(x.files),
        scripts: Object.keys(x.files).filter((f) => f.startsWith("scripts/")).length,
        exists: have(name),
      }));
      return { source: g.link, commit: "3f2a9c1d0b7e", skills };
    },
    async ImportGitHubSkills(r) {
      const g = parseGitHub(r.link);
      if (!g) throw new Error(`"${r.link}" is not a GitHub link`);
      if (!r.names?.length) throw new Error("choose at least one skill to import");
      await wait(500);
      for (const name of r.names) {
        const x = GH_SAMPLE[name];
        if (!x) throw new Error(`${g.label} has no skill ${name}`);
        const dir = `.codegen/skills/project/${name}/`;
        if (dir + "SKILL.md" in db.files) {
          if (!r.replace)
            throw new Error(`the project already has a skill ${name}: tick Replace to overwrite it`);
          recordVer(name, "", "before import");
          for (const f of Object.keys(db.files)) if (f.startsWith(dir)) delete db.files[f];
        }
        for (const [f, c] of Object.entries(x.files)) db.files[dir + f] = c;
        recordVer(name, g.ref || "3f2a9c1", g.link);
      }
      persist();
      return annotated();
    },
    async SkillVersions(name) {
      return vList(projSkill(name));
    },
    async SaveSkillVersion(name, version, note) {
      const l = projSkill(name);
      saveVer(l, (version || "").trim(), "saved", (note || "").trim(), false);
      persist();
      return vList(l);
    },
    async UseSkillVersion(name, version) {
      let l = projSkill(name);
      if (!vmeta(name).versions.some((v) => v.version === version))
        throw new Error(`${name} has no version ${version}`);
      saveVer(l, "", "unsaved changes", "saved before using " + version, true);
      const from = `.codegen/skill-versions/${name}/${version}/`;
      if (!l.dir)
        db.files[l.path] = db.files[from + "SKILL.md"]; // a single-file skill
      else {
        for (const f of Object.keys(db.files)) if (f.startsWith(l.dir + "/")) delete db.files[f];
        for (const f of Object.keys(db.files))
          if (f.startsWith(from)) db.files[l.dir + "/" + f.slice(from.length)] = db.files[f];
      }
      l = projSkill(name);
      Object.assign(vmeta(name), { current: version, hash: snapHash(skillSnap(l)) });
      persist();
      return vList(l);
    },
    async DeleteSkillVersion(name, version) {
      const l = projSkill(name),
        m = vmeta(name);
      if (vList(l).current === version)
        throw new Error(`${version} is the version in use: use another one first`);
      m.versions = m.versions.filter((v) => v.version !== version);
      const dir = `.codegen/skill-versions/${name}/${version}/`;
      for (const f of Object.keys(db.files)) if (f.startsWith(dir)) delete db.files[f];
      persist();
      return vList(l);
    },
    async ManagedLibraries() {
      return clone(adm.libs.map((l) => ({ ...l, status: "verified", source: "app" })));
    },
    async SaveManagedLibrary(name, desc, content) {
      await wait(250);
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      if (!/^[a-z0-9][a-z0-9._-]{0,59}$/.test(name || ""))
        throw new Error(
          "name must start with a lowercase letter or digit and use lowercase letters, digits, '.', '-' and '_' (max 60)",
        );
      if (!content?.trim()) throw new Error("the skill is empty");
      const old = adm.libs.find((l) => l.name === name);
      const dir = `.codegen/skills/global/${name}/`;
      const files = old
        ? old.files || {}
        : Object.fromEntries(
            Object.keys(db.files)
              .filter((f) => f.startsWith(dir) && f !== dir + "SKILL.md")
              .map((f) => [f.slice(dir.length), db.files[f]]),
          );
      const rec = {
        name,
        desc: desc || "",
        content,
        files,
        version: (old?.version || 0) + 1,
        signedBy: adm.key?.id || "sw1-mock",
        signer: adm.key?.name || "Admin",
        signedAt: new Date().toISOString(),
      };
      adm.libs = [...adm.libs.filter((l) => l.name !== name), rec].sort((a, b) =>
        a.name.localeCompare(b.name),
      );
      savAdm();
      return annotated();
    },
    async SaveManagedLibraryFile(name, file, content, oldFile) {
      await wait(200);
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      const ok = (x) =>
        !!x &&
        x !== "SKILL.md" &&
        x.split("/").length <= 6 &&
        x.split("/").every((s) => /^[A-Za-z0-9_][A-Za-z0-9._-]{0,79}$/.test(s));
      if (!ok(file)) throw new Error("folder and file names use letters, digits, '.', '-' and '_'");
      if (!content?.trim()) throw new Error("the file is empty");
      const cur = adm.libs.find((l) => l.name === name);
      if (!cur) throw new Error(`publish the corporate skill ${name} first, then add files to it`);
      const files = { ...(cur.files || {}) };
      if (file in files && oldFile !== file) throw new Error(`${name} already has a file ${file}`);
      if (oldFile && oldFile !== file) delete files[oldFile];
      files[file] = content;
      const rec = {
        ...cur,
        files,
        version: cur.version + 1,
        signedBy: adm.key?.id || "sw1-mock",
        signer: adm.key?.name || "Admin",
        signedAt: new Date().toISOString(),
      };
      adm.libs = adm.libs.map((l) => (l.name === name ? rec : l));
      savAdm();
      return annotated();
    },
    async DeleteManagedLibraryFile(name, file) {
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      const cur = adm.libs.find((l) => l.name === name);
      if (!cur || !(file in (cur.files || {}))) throw new Error(`${name} has no file ${file}`);
      const files = { ...cur.files };
      delete files[file];
      adm.libs = adm.libs.map((l) =>
        l.name === name ? { ...cur, files, version: cur.version + 1, signedAt: new Date().toISOString() } : l,
      );
      savAdm();
      return annotated();
    },
    async DeleteManagedLibrary(name) {
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      adm.libs = adm.libs.filter((l) => l.name !== name);
      savAdm();
      return annotated();
    },
    async SaveProjectLibrary(r) {
      await wait(150);
      const name = (r.name || "").trim().replace(r.kind === "skill" ? /\.md$/ : /$^/, "");
      if (r.kind === "skill" && !/^[a-z0-9][a-z0-9._-]{0,59}$/.test(name))
        throw new Error(
          "skill names use lowercase letters, digits, '.', '-' and '_' (they become a folder name)",
        );
      if (r.kind === "script" && !/^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$/.test(name))
        throw new Error("script file names use letters, digits, '.', '-' and '_', e.g. gen-dto.sh");
      if (!r.content?.trim()) throw new Error(`the ${r.kind} is empty`);
      let rel = r.kind === "skill" ? `.codegen/skills/project/${name}/SKILL.md` : `.codegen/scripts/${name}`;
      if (r.kind === "skill" && r.oldPath === `.codegen/skills/project/${name}.md`) rel = r.oldPath;
      if (r.oldPath !== rel && rel in db.files) throw new Error(`a ${r.kind} called ${name} already exists`);
      const before = r.kind === "skill" && r.oldPath && libraries().find((l) => l.path === r.oldPath);
      if (before) recordVer(before.name, "", "before edit");
      if (r.kind === "skill" && r.oldPath && r.oldPath !== rel && r.oldPath.endsWith("/SKILL.md")) {
        // a skill folder keeps its docs and scripts
        const from = r.oldPath.replace(/\/SKILL\.md$/, "/"),
          to = rel.replace(/\/SKILL\.md$/, "/");
        for (const f of Object.keys(db.files))
          if (f.startsWith(from) && f !== r.oldPath) {
            db.files[to + f.slice(from.length)] = db.files[f];
            delete db.files[f];
          }
      }
      db.files[rel] = r.content;
      if (r.oldPath && r.oldPath !== rel) {
        delete db.files[r.oldPath];
        const oldName = r.oldPath
            .replace(/\/SKILL\.md$|\.md$/, "")
            .split("/")
            .pop(),
          oldId = `project:${r.kind}:${oldName}`,
          newId = `project:${r.kind}:${name}`;
        db.profile.project = (db.profile.project || []).map((x) => (x === oldId ? newId : x));
      }
      if (r.kind === "skill") recordVer(name, "", "edited");
      persist();
      return annotated();
    },
    async SaveSkillFile(r) {
      await wait(120);
      const clean = (x) =>
        String(x || "")
          .trim()
          .replace(/^\/+|\/+$/g, "");
      const ok = (x) =>
        !!x &&
        x !== "SKILL.md" &&
        x.split("/").length <= 6 &&
        x.split("/").every((s) => /^[A-Za-z0-9_][A-Za-z0-9._-]{0,79}$/.test(s));
      const rel = clean(r.path),
        old = clean(r.oldPath);
      if (!ok(rel))
        throw new Error(
          rel === "SKILL.md"
            ? "SKILL.md is the skill itself; edit it with Edit"
            : "folder and file names use letters, digits, '.', '-' and '_'",
        );
      if (!r.content?.trim()) throw new Error("the file is empty");
      const name = (r.skill || "").trim(),
        dir = `.codegen/skills/project/${name}`;
      if (!(dir + "/SKILL.md" in db.files)) {
        if (`${dir}.md` in db.files) {
          db.files[dir + "/SKILL.md"] = db.files[`${dir}.md`];
          delete db.files[`${dir}.md`];
        } else throw new Error(`there is no project skill called ${name}; create it first`);
      }
      if (old !== rel && dir + "/" + rel in db.files) throw new Error(`${name} already has a file ${rel}`);
      db.files[dir + "/" + rel] = r.content;
      if (old && old !== rel) delete db.files[dir + "/" + old];
      persist();
      return annotated();
    },
    async DeleteSkillFile(skill, file) {
      const k = `.codegen/skills/project/${skill}/${file}`;
      if (!(k in db.files) || file.includes("..")) throw new Error(`${k}: no such file`);
      delete db.files[k];
      persist();
      return annotated();
    },
    async DeleteProjectLibrary(path) {
      if (!/^\.codegen\/(skills\/project|scripts)\//.test(path || "") || path.includes(".."))
        throw new Error(
          /skills\/global/.test(path)
            ? "corporate libraries are managed by an admin; unlock admin mode to change them"
            : `${path} is not a project skill or script`,
        );
      delete db.files[path];
      if (path.endsWith("/SKILL.md")) {
        const d = path.slice(0, -"SKILL.md".length);
        for (const f of Object.keys(db.files)) if (f.startsWith(d)) delete db.files[f];
      }
      persist();
      return annotated();
    },
    // the paths PreviewFile can open (core ExistingFiles)
    async ExistingFiles(paths) {
      const ok = await Promise.all(
        (paths || []).map((p) =>
          this.PreviewFile(p).then(
            () => true,
            () => false,
          ),
        ),
      );
      return (paths || []).filter((_, i) => ok[i]);
    },
    async PreviewFile(path) {
      await wait(80);
      const p = String(path || "")
        .trim()
        .replace(/^[`'"]|[`'"]$/g, "")
        .replace(/^\.\//, "");
      const blob = blobs.get(p) || [...blobs.entries()].find(([k]) => ("/" + k).endsWith("/" + p))?.[1];
      if (blob) {
        const kind = blob.mime.startsWith("image/")
          ? "image"
          : blob.mime === "application/pdf"
            ? "pdf"
            : blob.mime.startsWith("text/")
              ? "text"
              : "binary";
        return {
          path: db.root + "/" + blob.rel,
          rel: blob.rel,
          name: blob.rel.split("/").pop(),
          size: blob.size,
          mod: new Date().toISOString(),
          kind,
          mime: blob.mime,
          ...(kind === "text"
            ? { text: new TextDecoder().decode(Uint8Array.from(atob(blob.b64), (c) => c.charCodeAt(0))) }
            : kind === "binary"
              ? {}
              : { data: blob.b64 }),
        };
      }
      const files = Object.keys(db.files);
      let rel = files.includes(p)
        ? p
        : files.filter((f) => ("/" + f).endsWith("/" + p)).sort((a, b) => a.length - b.length)[0];
      if (!rel) {
        const dir = files.filter((f) => f.startsWith(p.replace(/\/$/, "") + "/"));
        if (dir.length)
          return {
            path: db.root + "/" + p,
            rel: p,
            name: p.split("/").pop(),
            size: 0,
            kind: "dir",
            entries: [
              ...new Set(
                dir.map(
                  (f) =>
                    f.slice(p.length + 1).split("/")[0] + (f.slice(p.length + 1).includes("/") ? "/" : ""),
                ),
              ),
            ],
          };
        throw new Error(
          p.startsWith("/") || p.startsWith("~")
            ? `${p}: the browser preview can only show project files; the desktop app opens any file`
            : `${p} was not found in the project`,
        );
      }
      const text = db.files[rel],
        matches = files.filter((f) => f !== rel && ("/" + f).endsWith("/" + p));
      return {
        path: db.root + "/" + rel,
        rel,
        name: rel.split("/").pop(),
        size: text.length,
        mod: new Date().toISOString(),
        kind: "text",
        mime: "text/plain",
        text,
        matches,
      };
    },
    async SaveAttachment(name, data) {
      await wait(150);
      const b64 = String(data).replace(/^data:[^,]*,/, ""),
        size = Math.floor((b64.length * 3) / 4);
      if (!size) throw new Error("the file is empty");
      const safe =
        (name || "attachment").replace(/[^A-Za-z0-9._-]+/g, "-").replace(/^[-.]+|[-.]+$/g, "") ||
        "attachment";
      const mime = (String(data).match(/^data:([^;,]+)/) || [])[1] || "";
      const kind = mime.startsWith("image/")
        ? "image"
        : mime === "application/pdf" || /\.pdf$/i.test(safe)
          ? "pdf"
          : mime.startsWith("text/")
            ? "text"
            : "file";
      const stamp = new Date().toISOString().replace(/[-:T]/g, "").slice(0, 14);
      const rel = `.codegen/attachments/${stamp.slice(0, 8)}-${stamp.slice(8)}-${safe}`;
      blobs.set(rel, { rel, b64, mime: mime || "application/octet-stream", size });
      return { path: rel, name, size, mime, kind };
    },
    // tool metadata and direct tests (browser preview: rules as in Go, runs simulated)
    async InspectTool(d) {
      await wait(300);
      let base = d;
      let source = "the tool's definition";
      if (d.kind === "copilot" && !(d.params || []).length) {
        base = {
          ...d,
          params: [
            {
              name: "path",
              type: "string",
              required: true,
              desc: "Path to an existing .html file inside the workspace.",
            },
          ],
        };
        source = "the extension's own schema";
      }
      const r = inferParams(base);
      if (base !== d)
        r.changes.unshift({
          param: "*",
          what: `read ${base.params.length} parameter(s) from the extension's schema`,
        });
      return { ...r, source, notes: [] };
    },
    async RefineToolWithAI(d, _model, ask) {
      await wait(1200);
      const { params } = inferParams(d);
      for (const p of params) {
        if (!p.desc) p.desc = `The ${p.name.replace(/_/g, " ")} the tool works on.`;
        if (!p.example)
          p.example =
            p.type === "integer"
              ? "10"
              : p.format === "path"
                ? "README.md"
                : p.format === "directory"
                  ? "src"
                  : p.format === "date"
                    ? "2026-11-01"
                    : (p.enum || [])[0] || "";
      }
      const before = Object.fromEntries((d.params || []).map((p) => [p.name, p]));
      const changes = params
        .filter((p) => JSON.stringify(p) !== JSON.stringify(before[p.name]))
        .map((p) => ({
          param: p.name,
          what: before[p.name]
            ? "described, with an example" +
              (before[p.name].type !== p.type ? `; type ${before[p.name].type} → ${p.type}` : "")
            : "added",
        }));
      const args = Object.fromEntries(
        params.filter((p) => p.required || p.example).map((p) => [p.name, p.example || p.default || "x"]),
      );
      const tests = [
        { name: "Typical call", args, expect: { contains: [], fields: [], fail: false } },
        ...(params.some((p) => p.required)
          ? [{ name: "Refuses a missing argument", args: {}, expect: { fail: true } }]
          : []),
      ];
      changes.push({ param: "tests", what: `${tests.length} test case(s)` });
      return {
        params,
        output: d.output || null,
        tests,
        changes,
        why:
          `(browser preview) Read ${d.script ? "the script" : "the command"} of ${d.name}: what it reads, the values it accepts and what it prints.` +
          (ask ? ` It took your request into account: “${ask.split("\n")[0]}”.` : ""),
        notes: [],
      };
    },
    async SaveToolMeta(name, m) {
      await wait(80);
      const i = db.exts.findIndex((x) => x.name === name);
      if (i < 0) throw new Error(`no tool named ${name}`);
      Object.assign(db.exts[i], {
        params: m.params || [],
        output: m.output || null,
        tests: m.tests || [],
        metaAt: now(),
      });
      persist();
      return clone(db.exts[i]);
    },
    async SaveToolGuide(name, g) {
      await wait(80);
      const i = db.exts.findIndex((x) => x.name === name);
      if (i < 0) throw new Error(`no tool named ${name}`);
      if (db.exts[i].managed) throw new Error("admin-managed tools are changed in the catalog");
      const empty = !g || (!g.summary?.trim() && !g.when?.length && !g.how?.length && !g.examples?.length);
      db.exts[i].guide = empty ? null : { ...clone(g), updated: now() };
      persist();
      return clone(db.exts[i]);
    },
    async GenerateToolGuide(d, _model, ask) {
      await wait(1200);
      const params = d.params || [];
      const ex = (title, text, pick) => ({
        title,
        text,
        args: Object.fromEntries(params.filter(pick).map((p) => [p.name, p.example || p.default || ""])),
        sample: "",
        result: "",
      });
      return {
        why: "Read its parameters and description (preview: a sample guide)" + (ask ? `; asked: ${ask}` : ""),
        guide: {
          summary: d.desc || `Runs ${d.name}.`,
          when: [`You need ${d.name} as one step of a flow.`, "A later step should use what it prints."],
          how: [
            "Fill its required fields; the others keep their defaults.",
            "Use {{input}} or {{input_file}} to give it the previous step's output.",
          ],
          examples: [
            ex("Required fields only", "The smallest call that works.", (p) => p.required),
            ex("Every field", "Every parameter with its example value.", (p) => p.example || p.default),
          ],
        },
      };
    },
    async RunToolExample(d, ex, secrets = {}) {
      const data = {
        input: ex.sample || "",
        input_file: ex.sample ? "/tmp/specwright-example/input.txt" : "",
      };
      const render = (t) =>
        String(t ?? "").replace(/\{\{\s*([a-z_.]+)\s*\}\}/g, (m, v) =>
          v === "input" || v === "sample.buffer_output" || v === "steps.sample" || v === "sample.output"
            ? data.input
            : v === "input_file" || v === "sample.output_file"
              ? data.input_file
              : m,
        );
      const args = Object.fromEntries(Object.entries(ex.args || {}).map(([k, v]) => [k, render(v)]));
      return api.RunToolWith(d, args, secrets, null);
    },
    async RunToolWith(d, args = {}, secrets = {}, expect = null) {
      await wait(500);
      const { args: checked, problems } = checkArgs(d, args);
      if (problems.length)
        return {
          args: checked,
          problems,
          output: "",
          ok: false,
          durationMs: 0,
          checks: [{ label: "The arguments fit the parameters", ok: false, note: problems.join("; ") }],
        };
      const missing = (d.secrets || []).filter(
        (s) => !secrets?.[s.name] && !(s.name in kcStore) && !(s.name in secrets),
      );
      const words = (d.command || "").replace(/\{\{(\w+)\}\}/g, (_, k) =>
        checked[k] === undefined
          ? ""
          : typeof checked[k] === "object"
            ? JSON.stringify(checked[k])
            : String(checked[k]),
      );
      const out =
        d.sampleOutput ||
        `${d.name}: ok\n${Object.entries(checked)
          .map(([k, v]) => `${k} = ${typeof v === "object" ? JSON.stringify(v) : v}`)
          .join("\n")}`;
      const ok = !missing.length;
      const x = expect || {};
      const checks = [
        x.fail
          ? { label: "It fails, as expected", ok: !ok }
          : {
              label: "It runs without an error",
              ok,
              note: ok ? "" : "secrets: " + missing.map((s) => s.name).join(", ") + " has no value",
            },
      ];
      for (const c of x.contains || [])
        checks.push({ label: `The output contains "${c}"`, ok: out.includes(c) });
      return {
        args: checked,
        command: words.trim(),
        output: ok ? out : "",
        error: ok ? "" : "secrets: no value for " + missing.map((s) => s.name).join(", "),
        ok,
        durationMs: 180 + Math.round(Math.random() * 300),
        checks,
      };
    },
    async RunToolTests(d, tests, secretVals = {}) {
      tests = tests || d.tests || [];
      if (!tests.length)
        throw new Error(`${d.name} has no test cases yet: run it with arguments and save the run as one`);
      const out = [];
      for (const t of tests) {
        const run = await api.RunToolWith(d, t.args || {}, secretVals, t.expect || {});
        let pass = run.checks.length > 0 && run.checks.every((c) => c.ok);
        if (t.expect?.fail && run.problems?.length) pass = true;
        out.push({ name: t.name, pass, run });
      }
      // a saved tool's cases are its last test (as the desktop app records it)
      const x = db.exts.find(
        (e) => e.name === d.name && (e.script || "") === (d.script || "") && e.command === d.command,
      );
      if (x && x.kind !== "copilot") {
        const n = out.filter((r) => r.pass).length;
        x.lastTest = {
          pass: n === out.length,
          summary: `${n} of ${out.length} test cases passed (run with arguments, no AI)`,
          checks: out.map((r) => ({ label: "Test case: " + r.name, ok: r.pass })),
          steps: [],
          at: now(),
        };
        if (x.status !== "in review") x.status = x.lastTest.pass ? "tested" : "untested";
        persist();
      }
      return out;
    },
    async TestExtensionWith(d, q, files = []) {
      const r = await api.TestExtension(d, q);
      if (files.length) r.steps.unshift({ k: "attach", v: files.join("\n") });
      return r;
    },
    async TestExtension(d, q) {
      if (!q.trim()) throw new Error("write what you would ask the agent");
      await wait(1600);
      const deps = d.deps || [];
      let installStep = null;
      if (deps.length) {
        const reg = {
          "Node.js": db.pkg?.npm?.registry || "https://registry.npmjs.org/",
          Python: db.pkg?.pip?.indexUrl || "https://pypi.org/simple",
          Go: db.pkg?.go?.proxy || "https://proxy.golang.org,direct",
          Java: db.pkg?.maven?.mirrorUrl || "https://repo.maven.apache.org/maven2",
        }[d.lang];
        const unpinned = deps.filter((x) => !/(@[\w.^~-]+$|==|:[\w.-]+:[\w.-]+$)/.test(x));
        const cmd =
          {
            "Node.js": "$ npm install --no-audit --no-fund --no-package-lock --omit=dev",
            Python: "$ python3 -m venv .venv\n$ .venv/bin/python -m pip install -r requirements.txt",
            Go: "$ go get " + deps.join(" ") + "\n$ go mod tidy\n$ go build -o bin/" + d.name + " .",
            Java: "$ mvn -q -B -s .codegen/cache/maven-settings.xml dependency:copy-dependencies",
          }[d.lang] || "";
        if (!cmd)
          return {
            pass: false,
            steps: [{ k: "out", v: "error: Bash tools cannot declare dependencies" }],
            checks: [{ label: "Dependencies installed", ok: false }],
            output: "",
            at: now(),
            summary: "Failed: Bash tools cannot have dependencies.",
          };
        const proxy = db.pkg?.proxy?.https || db.pkg?.proxy?.http;
        const log = [cmd, `registry: ${reg}${proxy ? " via " + proxy.replace(/:[^:@/]+@/, ":xxxxx@") : ""}`];
        if (unpinned.length) {
          log.push(`error: ${unpinned[0]}: no exact version given; the installer refuses floating versions`);
          return {
            pass: false,
            steps: [
              { k: "install", v: log.join("\n") },
              { k: "out", v: `error: installing ${unpinned.join(", ")} failed` },
            ],
            checks: [{ label: "Dependencies installed", ok: false }],
            output: "",
            at: now(),
            summary: `Failed: installing ${deps.join(", ")} did not work. Check the package names and versions, or the proxy and registry under Packages & proxy.`,
          };
        }
        log.push(...deps.map((x) => "added " + x), "Dependencies installed.");
        installStep = { k: "install", v: log.join("\n") };
      }
      let missing = [],
        secretErr = "";
      try {
        await resolveSecrets(d, d.secrets);
      } catch (e) {
        secretErr = e.message;
        missing = d.secrets || [];
      }
      const call = d.call || {};
      const placeholders = [...(d.command || "").matchAll(/\{\{(\w+)\}\}/g)].map((m) => m[1]);
      const argsOK =
        (d.params || []).every(
          (p) => !p.required || (call[p.name] != null && placeholders.includes(p.name)),
        ) && placeholders.every((n) => (d.params || []).some((p) => p.name === n));
      const prints = /console\.log|echo |printf|print\(|fmt\.Print|System\.out/.test(d.script || "");
      const ran = !missing.length && argsOK;
      const out = missing.length
        ? `secrets: ${secretErr}`
        : !argsOK
          ? "error: arguments do not match the command placeholders"
          : prints
            ? d.sampleOutput || "ok"
            : "(no output)";
      const steps = [
        ...(installStep ? [installStep] : []),
        {
          k: "say",
          v: `Read the tool schema for ${d.name} (${d.params.length} parameter${d.params.length === 1 ? "" : "s"}).`,
        },
        { k: "call", v: JSON.stringify({ tool: d.name, arguments: call }, null, 2) },
        { k: "run", v: "$ " + (d.command || "").replace(/\{\{(\w+)\}\}/g, (_, n) => call[n] ?? "").trim() },
        { k: "out", v: out },
      ];
      const checks = [
        ...(installStep ? [["Dependencies installed", true]] : []),
        ["Agent picked this tool for the request", true],
        ["Arguments match the parameter schema", argsOK],
        ["Exit code 0", ran],
        ["Output answers the request", ran && prints],
        ["No secret values in prompt or output", true],
        ["Finished within 30 s", true],
      ].map(([label, ok]) => ({ label, ok }));
      const pass = checks.every((c) => c.ok);
      const failed = checks
        .filter((c) => !c.ok)
        .map((c) => c.label.toLowerCase())
        .join("; ");
      return {
        pass,
        steps,
        checks,
        output: out,
        at: now(),
        summary: pass
          ? `The tool answered “${q.trim()}” correctly.`
          : `Failed: ${failed}.${missing.length ? ` ${secretErr}.` : ""}`,
      };
    },
    async PackageSettings() {
      db.pkg ||= seed().pkg;
      const pub = clone(db.pkg);
      for (const k of ["http", "https"])
        pub.proxy[k] = (pub.proxy[k] || "").replace(/\/\/([^:@/]+):[^@/]*@/, "//$1:xxxxx@");
      return {
        saved: pub,
        caches: ".codegen/cache/{npm,pip,go-mod,m2}",
        tools: { npm: true, python3: true, go: true, mvn: false, java: false },
        detected: {
          proxy: { http: "", https: "", noProxy: "" },
          caFile: "",
          npm: { registry: "https://registry.npmjs.org/" },
          pip: { indexUrl: "https://pypi.org/simple", extraIndexUrl: "", trustedHost: "" },
          go: {
            proxy: "https://proxy.golang.org,direct",
            private: "",
            noSumDb: "",
            sumDb: "sum.golang.org",
            insecure: "",
            toolchain: "auto",
          },
          maven: { mirrorUrl: "https://repo.maven.apache.org/maven2", mirrorOf: "central" },
        },
      };
    },
    async SavePackageSettings(s) {
      if (!db.speckitAvailable) skDownload(); // proxies set up for the first time: fetch Spec Kit through them
      for (const u of [
        s.proxy.http,
        s.proxy.https,
        s.npm.registry,
        s.pip.indexUrl,
        s.pip.extraIndexUrl,
        s.maven.mirrorUrl,
      ])
        if (u && !/^[a-z]+:\/\/[^/]+/i.test(u))
          throw new Error(`"${u}" is not a URL (want e.g. https://host:port/path)`);
      const old = db.pkg || {};
      const next = clone(s);
      for (const k of ["http", "https"])
        if (/:xxxxx@/.test(next.proxy[k])) next.proxy[k] = old.proxy?.[k] || next.proxy[k];
      db.pkg = next;
      persist();
    },
    async CheckRegistries() {
      await wait(900);
      const s = db.pkg,
        via = s.proxy.https || s.proxy.http || "direct";
      const bad = /127\.0\.0\.1|localhost/.test(via);
      const row = (eco, base, path) => ({
        ecosystem: eco,
        url: base.replace(/\/$/, "") + path,
        ok: !bad,
        status: bad ? "proxyconnect tcp: connection refused" : "200 OK",
        via: via.replace(/:[^:@/]+@/, ":xxxxx@"),
        ms: 80 + Math.round(Math.random() * 300),
      });
      return [
        row("npm", s.npm.registry || "https://registry.npmjs.org", "/-/ping"),
        row("pip", s.pip.indexUrl || "https://pypi.org/simple", "/pip/"),
        row("go", (s.go.proxy || "https://proxy.golang.org").split(",")[0], "/golang.org/x/text/@v/list"),
        row(
          "maven",
          s.maven.mirrorUrl || "https://repo.maven.apache.org/maven2",
          "/org/apache/maven/plugins/maven-dependency-plugin/maven-metadata.xml",
        ),
      ];
    },
    async PickCAFile() {
      return "";
    },
    async SetSecret(name, value) {
      if (value) secrets[name] = value;
      else delete secrets[name];
    },
    async SecretStatus(names) {
      return Object.fromEntries(names.map((n) => [n, ["session", "env"].includes(infoOf({ name: n }).via)]));
    },
    // Settings › Signed-in sites (browser preview: no real Chrome window)
    async BrowserState() {
      return {
        ...mockBrowser,
        domains: [...mockBrowser.domains],
        signIns: mockBrowser.signIns.filter((r) => mockBrowser.domains.includes(r.domain)),
        signInHosts: [...(mockBrowser.signInHosts || [])],
        providers: [
          {
            id: "entra",
            name: "Microsoft Entra ID (Azure AD)",
            hosts: [
              "login.microsoftonline.com",
              "login.microsoft.com",
              "login.windows.net",
              "login.live.com",
              "autologon.microsoftazuread-sso.com",
              "b2clogin.com",
              "ciamlogin.com",
              "login.microsoftonline.us",
              "login.partner.microsoftonline.cn",
            ],
            hint: 'A sign-in lasts 12 hours after you close the window. If Microsoft asks "Stay signed in?", choose Yes: reads then sign in again by themselves for as long as your organization allows. With AD FS, also add your AD FS host.',
          },
          {
            id: "okta",
            name: "Okta",
            hosts: ["okta.com", "oktapreview.com", "okta-emea.com"],
            hint: 'A sign-in lasts 12 hours after you close the window. Tick "Keep me signed in" so reads sign in again by themselves for longer.',
          },
          { id: "google", name: "Google Workspace", hosts: ["accounts.google.com"] },
        ],
      };
    },
    async SetBrowserDomains(domains) {
      const clean = [];
      for (const x of domains || []) {
        const d = String(x)
          .trim()
          .toLowerCase()
          .replace(/^[a-z]+:\/\//, "")
          .replace(/^\*?\./, "")
          .split(/[/?#]/)[0];
        if (!d.includes(".") && d !== "localhost")
          throw new Error(`"${x}" is not a domain (e.g. intranet.example.com)`);
        if (!clean.includes(d)) clean.push(d);
      }
      mockBrowser.domains = clean.sort();
      return this.BrowserState();
    },
    async SetBrowserSignInHosts(hosts) {
      mockBrowser.signInHosts = [...new Set(hosts)].sort();
      return this.BrowserState();
    },
    async BrowserSignIn(url) {
      mockBrowser.signInOpen = true;
      mockBrowser.session = true;
      // "closed" after a while; then the sign-in is checked with a read
      setTimeout(async () => {
        mockBrowser.signInOpen = false;
        const h = new URL(url).hostname;
        mockBrowser.checking = mockBrowser.domains.find((d) => h === d || h.endsWith("." + d)) || "";
        const r = await mockTestRead(url);
        await new Promise((res) => setTimeout(res, 1500));
        mockNoteRead(url, r);
        mockBrowser.checking = "";
      }, 6000);
    },
    async BrowserSignOut() {
      if (mockBrowser.signInOpen) throw new Error("close the sign-in window first");
      mockBrowser.session = false;
      mockBrowser.signIns = [];
    },
    // Test read: not signed in → the site sends the browser to Microsoft's
    // sign-in (a sign-in host or not); signed in → the page
    // a crash report waiting (set localStorage "codegen.mock.crash" to see one)
    // how Metrics works out hours saved (core.HoursSavedRules)
    // what a step will cost: its runs (the step, its reviews) × a run's
    // cost (core/estimate.go). The mock is Copilot with 1× models unless a
    // multiplier is set.
    async StepEstimate(step) {
      const w = await api.Workflow();
      const s = w.steps.find((x) => x.id === step);
      if (!s) throw new Error(`no step "${step}"`);
      const reviews =
        { constitution: 1, clarify: 2, plan: 1, tasks: 3, implement: 2, document: 1 }[step] || 0;
      const slice = s.cmd === "/flowwright.slice";
      const model = w.model || "gpt-5.6-luna";
      const m = (db.multipliers || {})[model] || 1;
      const runs = ["1 run"];
      if (reviews) runs.push(`${reviews} review${reviews > 1 ? "s" : ""} at its gate`);
      if (slice) runs.push("up to 6 fix rounds, and a last fix by the most capable model");
      const low = (1 + reviews) * m;
      const high = (slice ? 8 + reviews : 1 + reviews) * m;
      const basis = (db.multipliers || {})[model]
        ? `${model}'s multiplier in Settings (${m}×)`
        : `the average of your last 6 runs of ${model}`;
      return { step, title: s.title, unit: "premium", low, high, model, runs, basis };
    },
    async EstimateWorkflow() {
      const w = await api.Workflow();
      const steps = [];
      for (const s of w.steps) if (s.status !== "done") steps.push(await api.StepEstimate(s.id));
      const sum = (k) => steps.reduce((a, e) => a + e[k], 0);
      return { unit: "premium", low: sum("low"), high: sum("high"), steps };
    },
    // every run of the open workflow since it was last started over
    async WorkflowSpend() {
      const w = await api.Workflow();
      const rs = db.runs.filter(
        (r) => r.workflow === (w.id || "speckit") && (!w.since || r.started >= w.since),
      );
      const sum = (k) => rs.reduce((a, r) => a + ((r.usage || {})[k] || 0), 0);
      return { runs: rs.length, premiumRequests: sum("premium_requests"), costUSD: sum("cost_usd") };
    },
    async ModelMultipliers() {
      return { ...(db.multipliers || {}) };
    },
    async SaveModelMultipliers(m) {
      db.multipliers = Object.fromEntries(Object.entries(m || {}).filter(([k, v]) => k.trim() && v > 0));
      persist();
    },
    async SaveStepHours(hours) {
      if (!hours || !Object.keys(hours).length) delete db.stepHours;
      else {
        for (const [k, v] of Object.entries(hours)) {
          if (!(k in HOURS)) throw new Error(`"${k}" is not a spec workflow step`);
          if (v < 0 || v > 1000) throw new Error(`${cap(k)}: give between 0 and 1,000 hours`);
        }
        db.stepHours = { hours, setBy: "Ana Dev", setAt: now() };
      }
      return api.HoursSavedRules();
    },
    async ReportTimeSaved(id, minutes) {
      if (minutes < 0 || minutes > 480) throw new Error("give between 0 and 480 minutes");
      if (!db.ledger.some((e) => e.run_id === id && sourceOf(e) === "ask"))
        throw new Error("only a finished Ask AI answer can be counted");
      db.selfReports ||= {};
      if (minutes) db.selfReports[id] = minutes;
      else delete db.selfReports[id];
      return api.RunHoursSaved(id);
    },
    async HoursSavedRules() {
      const hrs = stepHrs();
      return {
        stepHours: Object.keys(HOURS).map((step) => ({ step, hours: hrs[step] })),
        defaults: Object.entries(HOURS).map(([step, hours]) => ({ step, hours })),
        setBy: db.stepHours?.setBy || "",
        setAt: db.stepHours?.setAt,
        selfReportLimit: 480,
        flowStepMinutes: {
          ai: 20,
          improve: 20,
          context: 15,
          tool: 10,
          merge: 5,
          transform: 5,
          loop: 5,
          gather: 5,
          output: 5,
        },
      };
    },
    async LastCrash() {
      if (!localStorage.getItem("codegen.mock.crash")) return null;
      localStorage.removeItem("codegen.mock.crash");
      return {
        at: new Date(Date.now() - 90e3).toISOString(),
        kind: "app",
        path: "~/Library/Application Support/codegen/crashes/crash-2026-12-08-141502-app.log",
        text: "panic: assignment to entry in nil map\n\ngoroutine 81 [running]:\nworkflowstudio/internal/core.(*Hub).example(...)\n",
      };
    },
    // a clicked link, read for the panel: a signed-in site as the person
    async ReadLinkPage(url) {
      await new Promise((r) => setTimeout(r, 600));
      let u;
      try {
        u = new URL(url);
      } catch {
        return { url, problem: "other", error: "not a web address (http or https)" };
      }
      const h = u.hostname;
      if (mockBrowser.domains.some((d) => h === d || h.endsWith("." + d))) {
        if (!mockBrowser.session)
          return { url, signedIn: true, problem: "signin", error: "the sign-in has expired" };
        return {
          url,
          signedIn: true,
          title: "Release checklist · Team wiki",
          text: "Release checklist\n\n1. Freeze the branch on Monday.\n2. Run the full test suite and the smoke tests on staging.\n3. Ask QA to sign off in the release ticket.\n4. Tag the release and deploy with the pipeline.\n\nOwner: Platform team",
        };
      }
      return {
        url,
        title: "Example page",
        text:
          "This is the text of " + url + " as the app reads it.\n\nThe page itself opens in your browser.",
      };
    },
    // the person's own browser: the preview has none to hand over to
    async OpenURL(url) {
      console.info("[preview] would open in the browser:", url);
    },
    async BrowserTestRead(url) {
      const r = await mockTestRead(url);
      mockNoteRead(url, r);
      return r;
    },
    async SecretInfo(list) {
      return (list || []).map(infoOf);
    },
    async AnswerSecrets(id, values, remember) {
      const r = pendingAsks.get(id);
      if (!r) throw new Error("that request is no longer waiting");
      r({ values, remember });
    },
    // MCP servers: one found in the preview project's .mcp.json, one remote
    async MCPServers() {
      const imported = {};
      for (const e of db.exts.filter((x) => x.kind === "mcp")) {
        (imported[e.entry] ||= {
          name: e.entry,
          command: e.command,
          env: e.secrets || [],
          source: "this project",
          imported: true,
          tools: [],
        }).tools.push(e.name);
      }
      const found = [
        {
          name: "issues",
          command: "npx -y @example/issues-mcp@1.4.0",
          env: [{ name: "ISSUES_TOKEN", desc: "" }],
          source: ".mcp.json",
          imported: false,
          tools: [],
        },
        {
          name: "docs-search",
          command: "",
          remote: "https://mcp.example.com/mcp",
          env: [],
          source: "Copilot CLI",
          imported: false,
          tools: [],
        },
      ].filter((s) => !imported[s.name]);
      return [...Object.values(imported), ...found];
    },
    async ImportMCPServer(s) {
      if (!/^[a-z][a-z0-9_-]{0,39}$/.test(s.name || ""))
        throw new Error(
          "the server's name must start with a letter and use lowercase letters, digits, - and _ (max 40)",
        );
      if (!(s.command || "").trim()) throw new Error("give the command that starts the server");
      await wait(700);
      const defs = [
        {
          tool: "search_issues",
          desc: "Search issues by text.",
          params: [{ name: "query", type: "string", required: true, desc: "What to look for" }],
        },
        {
          tool: "get_issue",
          desc: "Read one issue.",
          params: [{ name: "id", type: "string", required: true, desc: "The issue's key" }],
        },
      ];
      db.exts = db.exts.filter((e) => !(e.kind === "mcp" && e.entry === s.name));
      const taken = new Set([...db.exts.map((e) => e.name), ...flowBuiltins().map((b) => b.name)]);
      const names = [];
      for (const d of defs) {
        const name = taken.has(d.tool) ? s.name + "-" + d.tool.replace(/_/g, "-") : d.tool;
        taken.add(name);
        names.push(name);
        db.exts.push({
          name,
          desc: d.desc,
          kind: "mcp",
          scope: "project",
          status: "untested",
          params: d.params,
          secrets: s.env || [],
          perms: ["runs the MCP server " + s.name],
          command: s.command,
          entry: s.name,
          tool: d.tool,
          revision: 1,
          approved: true,
        });
      }
      return { server: s.name, tools: names };
    },
    async RemoveMCPServer(name) {
      const gone = db.exts.filter((e) => e.kind === "mcp" && e.entry === name).map((e) => e.name);
      if (!gone.length) throw new Error("no tools of the MCP server " + name + " in this project");
      db.exts = db.exts.filter((e) => !(e.kind === "mcp" && e.entry === name));
      return gone;
    },
    async CopilotExtensions() {
      const user = {
        name: "html-formatter",
        source: "user",
        dir: "~/.copilot/extensions/html-formatter",
        entry: "extension.mjs",
        desc: "Formats an existing .html or .htm file in the workspace in place using Prettier.",
        tools: [
          {
            name: "format_html",
            desc: "Format an existing HTML file in the current workspace with Prettier. Modifies the file in place; accepts a workspace-relative or absolute path.",
          },
        ],
        files: [
          "README.md",
          "extension.mjs",
          "formatter.mjs",
          "formatter.test.mjs",
          "package-lock.json",
          "package.json",
          "sdk-loader.mjs",
        ],
        size: 9420,
        deps: { prettier: "3.6.2" },
        modules: true,
      };
      const out = [
        { ...user, inProject: !!cxProject[user.name], projectSame: cxProject[user.name] === "same" },
      ];
      for (const n of Object.keys(cxProject))
        out.push({
          ...user,
          name: n,
          source: "project",
          dir: db.root + "/.github/extensions/" + n,
          modules: true,
          fromUser: n === user.name,
          inProject: false,
          projectSame: false,
        });
      return out;
    },
    async LoadCopilotExtension(name, replace, install) {
      if (cxProject[name] && !replace)
        throw new Error(".github/extensions/" + name + " already exists in this project");
      await wait(install ? 900 : 300);
      cxProject[name] = "same";
      return {
        path: ".github/extensions/" + name,
        tools: name === "html-formatter" ? ["format_html"] : [],
        log: install
          ? [
              "$ npm install --no-audit --no-fund --no-package-lock --omit=dev --loglevel=error",
              "added 1 package in 0.8s",
              "Added .github/extensions/*/node_modules/ to .gitignore.",
            ]
          : [],
      };
    },
    async RemoveCopilotExtension(name) {
      delete cxProject[name];
      db.exts = db.exts.filter((e) => !(e.kind === "copilot" && e.dir === ".github/extensions/" + name));
      return {
        path:
          ".codegen/archive/" + new Date().toISOString().replace(/[-:]/g, "").replace("T", "-").slice(0, 15),
        tools: name === "html-formatter" ? ["format_html"] : [],
        moved: [".github/extensions/" + name],
      };
    },
    async Models() {
      return [
        {
          agent: "claude",
          current: "",
          models: [
            {
              id: "opus",
              label: "Opus",
              note: "Most capable for long, complex coding work",
              tier: "best",
              alias: true,
            },
            {
              id: "fable",
              label: "Fable",
              note: "Frontier reasoning for the hardest problems",
              tier: "best",
              alias: true,
            },
            {
              id: "sonnet",
              label: "Sonnet",
              note: "Fast and strong; a good everyday default",
              tier: "balanced",
              alias: true,
            },
            {
              id: "haiku",
              label: "Haiku",
              note: "Fastest and cheapest, for quick questions",
              tier: "fast",
              alias: true,
            },
            { id: "claude-opus-5-5", label: "Claude Opus 5.5", tier: "best" },
            { id: "claude-fable-5-1", label: "Claude Fable 5.1", tier: "best" },
            { id: "claude-sonnet-5-5", label: "Claude Sonnet 5.5", tier: "balanced" },
            { id: "claude-haiku-5-5", label: "Claude Haiku 5.5", tier: "fast" },
          ],
        },
        {
          agent: "copilot",
          current: "",
          models: [
            { id: "auto", label: "Auto", note: "Copilot picks a model for each request", tier: "auto" },
            { id: "claude-sonnet-5.5", label: "Claude Sonnet 5.5", tier: "balanced" },
            { id: "claude-opus-5.5", label: "Claude Opus 5.5", tier: "best" },
            { id: "gpt-5.6-sol", label: "GPT 5.6 Sol", tier: "balanced" },
          ],
        },
        {
          agent: "mock",
          current: "",
          models: [
            { id: "mock-fast", label: "Mock fast", tier: "fast" },
            { id: "mock-best", label: "Mock best", tier: "best" },
          ],
        },
      ];
    },
    async ProjectPermissions() {
      return permRules.map((r) => ({ ...r }));
    },
    async RemoveProjectPermission(tool, match) {
      const i = permRules.findIndex((r) => r.tool === tool && (r.match || "") === (match || ""));
      if (i >= 0) permRules.splice(i, 1);
      auditAdd("permission.rule-removed", tool, "", match ? "only " + match : "any use");
    },
    async AuditRecord(q) {
      await wait(60);
      const all = auditPick(q || {});
      return { entries: all.slice(0, q?.limit || 500), total: all.length, intact: true };
    },
    async ExportAudit(q, format) {
      const es = auditPick(q || {}).reverse();
      const path = "/Users/you/Downloads/workflow-studio-audit." + (format === "jsonl" ? "jsonl" : "csv");
      auditAdd("audit.exported", path, "", `${es.length} entries as ${format === "jsonl" ? "jsonl" : "csv"}`);
      return path;
    },
    async AnswerPermission(id, decision, note) {
      const r = pendingPerms.get(id);
      if (!r) throw new Error("that request is no longer waiting");
      r({ decision, note });
    },
    async CancelSecrets(id) {
      const r = pendingAsks.get(id);
      if (r) r({ cancel: true });
    },
  };
  // what the mock leaves out answers with an error (mockBackend.test.js
  // keeps that list known)
  const missing = methods.filter((m) => !api[m]);
  for (const m of missing)
    api[m] = async () => {
      throw new Error(m + " is not available in the browser preview");
    };
  Object.defineProperty(api, "missing", { value: missing });
  return api;
}

// mockEntryChecks: the browser preview's rough version of the app's checks
// on knowledge entries: a metadata block with title, type and tags, and a
// Summary and Sources section in each
function mockEntryChecks(md) {
  const parts = md.split(/^---\s*$/m);
  const entries = [];
  for (let i = 1; i + 1 < parts.length; i += 2) {
    const head = parts[i];
    const body = parts[i + 1] || "";
    const field = (k) => (head.match(new RegExp("^" + k + ":\\s*(.*)$", "m"))?.[1] || "").trim();
    entries.push({
      title: field("title"),
      type: field("type"),
      tags: field("tags"),
      body,
      text: `---${head}---${body}`.trim(),
    });
  }
  const problems = [];
  if (!entries.length)
    problems.push({
      entry: 0,
      check: "B1",
      block: true,
      text: 'No entries: each entry starts with a "---" metadata block.',
    });
  entries.forEach((e, i) => {
    const add = (check, block, text) => problems.push({ entry: i + 1, title: e.title, check, block, text });
    if (!e.title || !e.type) add("B1", true, "The metadata block lacks a title or a type.");
    if (!e.tags || e.tags === "[]") add("B3", true, "Give 1 to 5 tags.");
    if (!/^##\s+Summary\s*$/m.test(e.body)) add("B5", true, "It lacks ## Summary.");
    if (!/^##\s+Sources\s*$/m.test(e.body)) add("B5", true, "It lacks ## Sources.");
    if (/Not stated in source\./.test(e.body))
      add("B11", false, 'Some sections are "Not stated in source.": check whether you know the answer.');
  });
  return { entries, problems };
}
