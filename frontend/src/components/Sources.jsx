// The sources a conversation is connected to (Flows › Start and Ask AI):
// the + menu to add files, web pages, folders, databases, project tools,
// knowledge bases, connectors and skills, its switches, and the chips for
// what is connected. intro.js sourcesBlock tells the AI about them.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useLayer } from "../shortcuts.js";
import { backend } from "../api/backend.js";
import { S, update, toast, refreshExtensions, featureOn } from "../store.js";
import { Icon } from "../ui.jsx";
import { askText, askFields } from "../Dialog.jsx";
import { attachBlob } from "../Attachments.jsx";
import { openConnectTool } from "./ConnectTool.jsx";
import { openFilePicker } from "./filePick.js";
import { groupByCategory } from "../lib/toolCategories.js";
import { loadToolCats } from "../views/tools/Finder.jsx";
import { loadKnowledge } from "../views/Knowledge.jsx";
import { DATA_FILES } from "../views/flows/intro.js";
import { condensedOf } from "../views/KnowledgeCondense.jsx";

// kbReads: which version of a knowledge base the AI reads, once it is
// condensed ("" before: only the originals exist)
const KB_READS = { "": "originals", condensed: "condensed", both: "originals + condensed" };
function kbReads(id) {
  const kb = (S.kn?.list || []).find((k) => k.id === id);
  if (!kb) return "";
  if (!kb.use && !condensedOf(id)?.docs?.some((d) => d.file)) return "";
  return KB_READS[kb.use || ""];
}
import { openGitHubImport } from "./GitHubImport.jsx";

// prepareConnectors: the connectors' connections and credentials, checked
// (and asked for) before the AI starts; one that is not ready is marked
// (sourcesBlock tells the AI) and said so
export async function prepareConnectors(sources) {
  const conns = (sources || []).filter((s) => s.kind === "connector");
  if (!conns.length) return;
  const cks = (await backend.PrepareConnectors?.(conns.map((s) => s.value)).catch(() => null)) || [];
  for (const s of conns) {
    const ck = cks.find((c) => c.id === s.value);
    s.notReady = ck && !ck.ready ? ck.note : "";
  }
  const bad = conns.filter((s) => s.notReady);
  if (bad.length) toast(bad.map((s) => `${s.label || s.value}: ${s.notReady}`).join(" · "), "error");
}

export const SRC_ICON = {
  file: Icon.file,
  folder: Icon.folder,
  url: Icon.link,
  data: Icon.metrics,
  tool: Icon.tool,
  kb: Icon.book,
  connector: Icon.tool,
  skill: Icon.spark,
  work: Icon.workflow,
  dashboard: Icon.metrics,
};
export const srcLabel = (x) =>
  x.label ||
  (x.kind === "url"
    ? x.value.replace(/^https?:\/\//, "").slice(0, 40)
    : x.value.split("/").slice(-2).join("/"));

// addSource: connect one to a conversation's state x (x.sources); extra:
// more about it for the AI (a connector's desc and dynamic)
export function addSource(x, kind, value, label, args, extra) {
  const had = x.sources.find((s) => s.kind === kind && s.value === value);
  if (had) {
    if (args) had.args = args;
  } else x.sources.push({ kind, value, ...(label ? { label } : {}), ...(args ? { args } : {}), ...extra });
  update();
}

// connectTool: a project tool's parameters and credentials (the Connect
// dialog), then the tool as a source — and its data, fetched now
export function connectTool(x, name) {
  const had = x.sources.find((s) => s.kind === "tool" && s.value === name);
  openConnectTool(name, {
    mode: "chat",
    args: had?.args,
    onDone: ({ args, data }) => {
      addSource(x, "tool", name, null, args);
      if (data) addSource(x, data.kind, data.path, name + " data");
    },
  });
}

// addDashboard: one of the project's dashboards, as it is now or as one of
// its runs left it (the AI reads it, and may change it when asked)
async function addDashboard(x) {
  const list = (await backend.Dashboards?.().catch(() => [])) || [];
  if (!list.length)
    return toast("The project has no dashboards yet: make one in Flows › Dashboards.", "error");
  const names = list.map((d) => d.name);
  const got = await askFields("Connect a dashboard", {
    message:
      "The AI reads its design and data, and can change it when you ask (the old design is kept as a version).",
    ok: "Next",
    fields: [{ name: "dash", label: "Dashboard", options: names, value: names[0], required: true }],
  });
  const d = got && list.find((x) => x.name === got.dash);
  if (!d) return;
  const runs = (await backend.DashboardRuns?.(d.id).catch(() => [])) || [];
  let run = null;
  if (runs.length) {
    const label = (r) =>
      new Date(r.at).toLocaleString([], {
        month: "short",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      }) +
      " · " +
      r.why +
      " · " +
      r.status +
      " · " +
      r.id;
    const now = "As it is now";
    const pick = await askFields("Which data?", {
      message: "The dashboard as it is now, or as one of its runs left it.",
      ok: "Connect",
      fields: [
        { name: "run", label: "Data", options: [now, ...runs.map(label)], value: now, required: true },
      ],
    });
    if (!pick) return;
    run = runs.find((r) => label(r) === pick.run) || null;
  }
  const at = run
    ? new Date(run.at).toLocaleString([], {
        month: "short",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      })
    : "";
  x.sources = x.sources.filter((s) => !(s.kind === "dashboard" && s.value === d.id));
  addSource(
    x,
    "dashboard",
    d.id,
    d.name + (run ? " · run of " + at : " · now"),
    null,
    run ? { run: run.id } : {},
  );
}

async function addWebPage(x) {
  const u = await askText("Connect a web page", {
    message: "The AI fetches it when it helps, for the rest of this conversation.",
    placeholder: "https://…",
    ok: "Connect",
  });
  const v = (u || "").trim();
  if (!v) return;
  if (!/^https?:\/\/\S+$/i.test(v)) return toast("That is not a web address (http:// or https://).", "error");
  addSource(x, "url", v);
}

// uploadFiles: files from this computer, saved in the project
// (.codegen/attachments) and connected as files
export async function uploadFiles(x, files) {
  const tmp = [],
    added = [];
  for (const f of [...files]) {
    const a = await attachBlob(tmp, f); // says itself why one could not be saved
    if (a?.path) {
      addSource(x, "file", a.path, a.name);
      added.push(a.name);
    }
  }
  if (added.length)
    toast(
      added.length === 1
        ? `Added ${added[0]} to the conversation.`
        : `Added ${added.length} files to the conversation.`,
    );
}

// the switches: [state key, icon, label, what it does, default]
export const SWITCHES = [
  ["guide", Icon.book, "Flow Studio guide", "Answer questions about the app from its guide", true],
  ["prefs", Icon.user, "Your preferences", "How you like answers (Settings › Your preferences)", true],
  ["memory", Icon.history, "Memory", "What chats have learned", true],
  ["web", Icon.search, "Web access", "Fetch web pages when it helps", true],
  ["allTools", Icon.pkg, "All project tools", "Let the AI pick any approved tool", false],
];

// Sources: the + menu (add files, web pages, folders, databases, tools,
// knowledge bases, connectors and skills; switches) and chips for what is
// connected, or switched away from its default.
//   x         the conversation's state: x.sources, and a key per switch
//   switches  which switches to offer (default: all of SWITCHES)
//   extra     more menu items: [[icon, label, onClick]]
export function Sources({ x, switches = SWITCHES, extra = [] }) {
  const [open, setOpen] = useState(false);
  const [toolsOpen, setToolsOpen] = useState(false);
  const [sub, setSub] = useState(""); // the open list: kb | skill
  const wrap = useRef(null),
    upload = useRef(null);
  useEffect(() => {
    if (S.ws && !S.ws.extensions) refreshExtensions();
    if (S.ws && !S.toolCats) loadToolCats();
  }, [S.ws?.root]);
  // the knowledge bases and skills to connect, when the menu opens
  useEffect(() => {
    if (!open || !S.ws) return;
    loadKnowledge();
    backend
      .Libraries?.()
      .then((l) => ((S.knSkills = (l || []).filter((x) => x.kind === "skill")), update()))
      .catch(() => {});
  }, [open]);
  // closes on a click outside, or Escape
  useLayer(open, () => setOpen(false));
  useEffect(() => {
    if (!open) return;
    const close = (e) => !wrap.current?.contains(e.target) && setOpen(false);
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  // open where there is room: right or left, below or above, and no
  // taller than the space it has (it scrolls)
  useLayoutEffect(() => {
    const w = wrap.current,
      m = w?.querySelector(".fi-add-menu");
    if (!open || !m) return;
    w.classList.remove("to-left", "to-top", "to-bottom");
    m.style.maxHeight = "";
    if (m.getBoundingClientRect().right > window.innerWidth - 8) w.classList.add("to-left");
    const b = w.getBoundingClientRect(),
      below = window.innerHeight - b.bottom - 16,
      above = b.top - 16,
      need = m.scrollHeight;
    const up = need > below && above > below;
    w.classList.add(up ? "to-top" : "to-bottom");
    m.style.maxHeight = Math.max(160, Math.min(need, up ? above : below)) + "px";
  }, [open, toolsOpen, sub]);
  const tools = (S.ws?.extensions || []).filter((e) => e.approved || /managed/.test(e.scope || ""));
  const act = (fn) => () => {
    setOpen(false);
    fn();
  };
  const off = switches.filter(([k, , , , def]) => !!x[k] !== def);
  return (
    <div className="fi-sources" aria-label="Context of this conversation">
      <div className={"fi-add" + (open ? " is-open" : "")} ref={wrap}>
        <button
          className="fi-plus"
          aria-haspopup="menu"
          aria-expanded={open}
          title="Add context: files, web pages, folders, databases, tools"
          onClick={() => setOpen(!open)}
        >
          <Icon.plus />
        </button>
        <input
          ref={upload}
          type="file"
          multiple
          hidden
          onChange={(e) => {
            // copy the files first: clearing the field empties its live
            // FileList in WebKit (the desktop app's web view)
            const f = [...(e.target.files || [])];
            e.target.value = "";
            if (f.length) uploadFiles(x, f);
          }}
        />
        {open && (
          <div className="fi-add-menu" role="menu" aria-label="Add context">
            <button role="menuitem" onClick={act(() => upload.current?.click())}>
              <Icon.clip /> Upload files
            </button>
            <button role="menuitem" onClick={act(() => addWebPage(x))}>
              <Icon.link /> Web page…
            </button>
            {featureOn("dashboards") && (
              <button role="menuitem" onClick={act(() => addDashboard(x))}>
                <Icon.metrics /> Dashboard…
              </button>
            )}
            {extra.map(([I, label, fn]) => (
              <button key={label} role="menuitem" onClick={act(fn)}>
                <I /> {label}
              </button>
            ))}
            <hr />
            <button
              role="menuitem"
              onClick={act(() =>
                openFilePicker({
                  onPick: (k, v) => addSource(x, k, v),
                  title: "Connect a project file or folder",
                }),
              )}
            >
              <Icon.folder /> Project files or folders…
            </button>
            <button
              role="menuitem"
              onClick={act(() =>
                openFilePicker({
                  onPick: (_, f) => addSource(x, "data", f),
                  only: DATA_FILES,
                  title: "Connect a database",
                  message:
                    "An SQLite file, or CSV, TSV or JSON files (a folder for several). The AI queries them read-only.",
                }),
              )}
            >
              <Icon.metrics /> Database or data files…
            </button>
            <button role="menuitem" aria-expanded={toolsOpen} onClick={() => setToolsOpen(!toolsOpen)}>
              <Icon.tool /> Project tools
              <span className={"fi-menu-chev" + (toolsOpen ? " on" : "")} aria-hidden="true">
                ›
              </span>
            </button>
            {toolsOpen && (
              <div className="fi-menu-sub" role="group" aria-label="Project tools">
                {tools.length ? (
                  groupByCategory(tools, S.toolCats, (t) => t.name).map(([c, list]) => (
                    <div key={c.id} className="fi-menu-cat">
                      <small title={c.desc}>{c.label}</small>
                      {list.slice(0, 12).map((t) => (
                        <button
                          key={t.name}
                          role="menuitemcheckbox"
                          aria-checked={x.sources.some((s) => s.kind === "tool" && s.value === t.name)}
                          title={t.desc}
                          onClick={act(() => connectTool(x, t.name))}
                        >
                          {t.name}
                        </button>
                      ))}
                    </div>
                  ))
                ) : (
                  <p className="muted">None yet: make one on the Tools screen (an API, a database…).</p>
                )}
              </div>
            )}
            <button
              role="menuitem"
              aria-expanded={sub === "kb"}
              onClick={() => setSub(sub === "kb" ? "" : "kb")}
            >
              <Icon.book /> Knowledge bases
              <span className={"fi-menu-chev" + (sub === "kb" ? " on" : "")} aria-hidden="true">
                ›
              </span>
            </button>
            {sub === "kb" && (
              <div className="fi-menu-sub" role="group" aria-label="Knowledge bases">
                {(S.kn?.list || [])
                  .filter((kb) => kb.indexed)
                  .map((kb) => (
                    <button
                      key={kb.id}
                      role="menuitemcheckbox"
                      aria-checked={x.sources.some((s) => s.kind === "kb" && s.value === kb.id)}
                      title={
                        (kb.desc ? kb.desc + ". " : "") +
                        (kbReads(kb.id)
                          ? `The AI reads its ${kbReads(kb.id)} (set on its card in Knowledge).`
                          : "")
                      }
                      onClick={act(() => addSource(x, "kb", kb.id, kb.name))}
                    >
                      {kb.name}
                      {kbReads(kb.id) && (
                        <span className={"fi-kb-ver v-" + (kb.use || "orig")}>{kbReads(kb.id)}</span>
                      )}
                    </button>
                  ))}
                {!(S.kn?.list || []).some((kb) => kb.indexed) && <p className="muted">None indexed yet.</p>}
                <button onClick={act(() => ((S.view = "knowledge"), update()))}>Manage knowledge…</button>
              </div>
            )}
            <button
              role="menuitem"
              aria-expanded={sub === "work"}
              title="A Feature, a bug or a change from the Spec workflow, or the project's baseline: chat about its decisions, its code and its documents"
              onClick={() => {
                setSub(sub === "work" ? "" : "work");
                backend
                  .Works?.()
                  .then((l) => ((S.works = l || []), update()))
                  .catch(() => {});
              }}
            >
              <Icon.workflow /> Spec workflow work
              <span className={"fi-menu-chev" + (sub === "work" ? " on" : "")} aria-hidden="true">
                ›
              </span>
            </button>
            {sub === "work" && (
              <div className="fi-menu-sub" role="group" aria-label="Spec workflow work">
                {(S.works || []).map((w) => (
                  <button
                    key={w.ref}
                    role="menuitemcheckbox"
                    aria-checked={x.sources.some((s) => s.kind === "work" && s.value === w.ref)}
                    title={w.ref}
                    onClick={act(() => addSource(x, "work", w.ref, w.title))}
                  >
                    {w.title}
                    <small className="muted">
                      {" "}
                      {w.track || w.kind}
                      {w.verdict ? " · " + w.verdict : w.current ? " · current" : ""}
                    </small>
                  </button>
                ))}
                {!(S.works || []).length && <p className="muted">No Spec workflow work yet.</p>}
              </div>
            )}
            <button
              role="menuitem"
              aria-expanded={sub === "conn"}
              onClick={() => setSub(sub === "conn" ? "" : "conn")}
            >
              <Icon.tool /> Connectors
              <span className={"fi-menu-chev" + (sub === "conn" ? " on" : "")} aria-hidden="true">
                ›
              </span>
            </button>
            {sub === "conn" && (
              <div className="fi-menu-sub" role="group" aria-label="Connectors">
                {(S.connectors || []).map((c) => (
                  <button
                    key={c.id}
                    role="menuitemcheckbox"
                    aria-checked={x.sources.some((s) => s.kind === "connector" && s.value === c.id)}
                    title={c.desc}
                    onClick={act(() =>
                      addSource(x, "connector", c.id, c.name, null, {
                        desc: c.desc,
                        dynamic: c.dynamic,
                        tool: c.tool,
                      }),
                    )}
                  >
                    {c.name}
                  </button>
                ))}
                {!(S.connectors || []).length && <p className="muted">None yet.</p>}
                <button onClick={act(() => ((S.view = "knowledge"), update()))}>Manage connectors…</button>
              </div>
            )}
            <button
              role="menuitem"
              aria-expanded={sub === "skill"}
              onClick={() => setSub(sub === "skill" ? "" : "skill")}
            >
              <Icon.spark /> Skills
              <span className={"fi-menu-chev" + (sub === "skill" ? " on" : "")} aria-hidden="true">
                ›
              </span>
            </button>
            {sub === "skill" && (
              <div className="fi-menu-sub" role="group" aria-label="Skills">
                {(S.knSkills || []).flatMap((sk) => [
                  <button
                    key={sk.path}
                    role="menuitemcheckbox"
                    aria-checked={x.sources.some((s) => s.kind === "skill" && s.value === sk.path)}
                    title={sk.note || sk.path}
                    onClick={act(() =>
                      addSource(
                        x,
                        "skill",
                        sk.path,
                        sk.name,
                        null,
                        sk.dir ? { dir: sk.dir, files: sk.files } : {},
                      ),
                    )}
                  >
                    {sk.name}
                    {sk.version && <span className="muted"> · {sk.version}</span>}
                  </button>,
                  // its other saved versions (Library › Skills)
                  ...(sk.versions || [])
                    .filter((v) => v !== sk.version)
                    .slice(0, 3)
                    .map((v) => {
                      const dir = `.codegen/skill-versions/${sk.name}/${v}`;
                      return (
                        <button
                          key={dir}
                          className="fi-menu-ver"
                          role="menuitemcheckbox"
                          aria-checked={x.sources.some(
                            (s) => s.kind === "skill" && s.value === dir + "/SKILL.md",
                          )}
                          title={`Version ${v} of ${sk.name}`}
                          onClick={act(() =>
                            addSource(x, "skill", dir + "/SKILL.md", `${sk.name} ${v}`, null, { dir }),
                          )}
                        >
                          <span className="muted">{sk.name} · </span>
                          {v}
                        </button>
                      );
                    }),
                ])}
                {!(S.knSkills || []).length && <p className="muted">No skills yet.</p>}
                <button
                  className="fi-menu-more"
                  title="Copy skills from a GitHub repository into the project"
                  onClick={act(() => openGitHubImport())}
                >
                  <Icon.repo /> Import from GitHub…
                </button>
              </div>
            )}
            {switches.length > 0 && <hr />}
            {switches.map(([k, I, label, hint]) => (
              <label key={k} className="fi-menu-switch" title={hint}>
                <I />
                <span>{label}</span>
                <input
                  type="checkbox"
                  role="switch"
                  checked={!!x[k]}
                  onChange={(e) => ((x[k] = e.target.checked), update())}
                />
                <i className="fi-toggle" aria-hidden="true" />
              </label>
            ))}
          </div>
        )}
      </div>
      {x.sources.map((s, i) => {
        const I = SRC_ICON[s.kind] || Icon.file;
        return (
          <span
            key={s.kind + s.value}
            className={"fi-src" + (s.kind === "kb" && kbReads(s.value) ? " has-ver" : "")}
            title={s.kind === "kb" && kbReads(s.value) ? `The AI reads its ${kbReads(s.value)}` : s.value}
          >
            <I /> <span>{srcLabel(s)}</span>
            {s.kind === "kb" && kbReads(s.value) && (
              <span
                className={"fi-kb-ver v-" + ((S.kn?.list || []).find((k) => k.id === s.value)?.use || "orig")}
              >
                {kbReads(s.value)}
              </span>
            )}
            <button
              aria-label={"Remove " + srcLabel(s)}
              onClick={() => ((x.sources = x.sources.filter((_, j) => j !== i)), update())}
            >
              <Icon.x />
            </button>
          </span>
        );
      })}
      {off.map(([k, I, label, , def]) => (
        <button
          key={k}
          className="fi-src fi-src-off"
          title={(def ? label + " is off" : label + " is on") + " (click to undo)"}
          onClick={() => ((x[k] = def), update())}
        >
          <I /> {def ? "No " + label.toLowerCase().replace("flowwright ", "") : label}
        </button>
      ))}
    </div>
  );
}
