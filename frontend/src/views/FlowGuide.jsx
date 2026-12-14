// Flow step guide: how to use each kind of flow step, with examples whose
// results are previewed live and that open in the Flow designer.
import { HtmlFrame, MdView } from "../Diagrams.jsx";
import { useEffect, useRef, useState } from "react";
import { backend } from "../backend.js";
import { Pane } from "../Pane.jsx";
import { S, update, toast, errMsg } from "../store.js";
import { GUIDE, exampleFlow, hasToolGuide, toolGuideSection } from "./flowGuide.js";
import { StepIcon, openFlowInDesigner } from "./flows/model.jsx";
import { RenderPreview, chartOf } from "../ContentView.jsx";
import { Icon, ListHead, LearnMore } from "../ui.jsx";
import { PAGES, helpFor, pageText } from "../guidePages.js";

// the guides of the workspace's tools (project, global, managed, Copilot)
const toolSections = () => (S.ws?.extensions || []).filter(hasToolGuide).map(toolGuideSection);

// Open the guide at a step type (from the Flow designer).
// opens the Help panel at a step type, beside what you are doing
export function openFlowGuide(type) {
  S.help = { type: type || "" };
  update();
}

// opens the Help panel at the guide's section for a screen (guidePages.js)
export function openHelpFor(view) {
  S.help = helpFor(view);
  update();
}

// a page of the guide, scrolled to its section
function GuidePage({ page, heading }) {
  const [text, setText] = useState(null);
  const [err, setErr] = useState("");
  const box = useRef(null);
  useEffect(() => {
    let live = true;
    setText(null);
    setErr("");
    pageText(page)
      .then((t) => live && setText(t))
      .catch((e) => live && setErr(errMsg(e)));
    return () => {
      live = false;
    };
  }, [page]);
  useEffect(() => {
    const el = box.current;
    if (!el || text == null) return;
    const h = heading && [...el.querySelectorAll("h2, h3")].find((x) => x.textContent.trim() === heading);
    (h || el).scrollIntoView({ block: "start" });
  }, [text, heading]);
  if (err) return <div className="banner error">{err}</div>;
  if (text == null) return <p className="muted">Loading…</p>;
  return (
    <div ref={box}>
      <MdView className="rich md help-md" text={text} />
    </div>
  );
}

// the whole guide, as a screen (every step and example in one page)
export function openFullGuide(type) {
  S.help = null;
  S.guide = type || "";
  S.view = "flowguide";
  update();
}

export const GUIDE_TYPES = new Set(GUIDE.map((g) => g.type));

// text with {{variables}} and `code` shown as code
function Rich({ text }) {
  const parts = String(text).split(/(\{\{[^}]*\}\}|`[^`]+`)/g);
  return (
    <>
      {parts.map((p, i) =>
        p.startsWith("{{") || p.startsWith("`") ? (
          <code key={i} className="inline-code" data-nofile>
            {p.replace(/^`|`$/g, "")}
          </code>
        ) : (
          p
        ),
      )}
    </>
  );
}

const previews = {}; // "<type>/<n>" → { output, error }
// built-in tool steps the app can preview (drawn, nothing saved)
const PREVIEWED = new Set(["builtin:chart", "builtin:table", "builtin:dashboard"]);

// fixedResult: the section's examples show the result written with them
// (AI steps; tools that reach real data, which a preview must not run).
const fixedResult = (g) => g.type === "ai" || g.type === "improve" || !!g.resultLabel;

function stepSettings(n) {
  const c = { ...n };
  for (const k of ["id", "type", "x", "y", "title", "sample"]) delete c[k];
  return JSON.stringify(c, null, 2);
}

export async function tryExample(g, ex) {
  if (!S.ws)
    return toast(
      "Open a workspace first (Spec workflow › Setup or Input): the example is saved as a flow in it.",
    );
  try {
    // a second copy of the same example gets "(2)", and so on, so the flow list tells them apart
    const names = new Set(((await backend.Flows().catch(() => [])) || []).map((x) => x.name));
    let name = "Example: " + ex.title;
    for (let k = 2; names.has(name); k++) name = `Example: ${ex.title} (${k})`;
    const base = await backend.NewFlow(name);
    const { flow } = exampleFlow(ex);
    await backend.SaveFlow({
      ...base,
      name,
      description: g.tool
        ? `An example from the guide of the tool ${g.name}.` +
          (ex.toolExample?.sample ? " Its first step is sample input; replace it with your own step." : "")
        : `An example from the Flow step guide (${g.name}). Its first steps produce sample data; replace them with your own tools.`,
      inputs: flow.inputs,
      nodes: flow.nodes,
      edges: flow.edges,
    });
    toast(`Saved as the flow “${name}”. Delete it when you are done.`);
    openFlowInDesigner(base.id, ex.focus);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

function Example({ g, ex, k }) {
  const key = g.type + "/" + k,
    [, redraw] = useState(0),
    [live, setLive] = useState(null);
  const { flow, steps } = exampleFlow(ex);
  const node = flow.nodes.find((n) => n.id === ex.focus);
  const title = (id) => flow.nodes.find((n) => n.id === id)?.title || id;
  const feeds = flow.edges
    .filter((e) => e.to === ex.focus)
    .map((e) => e.from)
    .filter((id) => id in steps);
  const after = flow.edges.filter((e) => e.from === ex.focus);
  // the path: every step in order, the example's step highlighted
  const order = [];
  const visit = (id) => {
    if (order.includes(id)) return;
    order.push(id);
    flow.edges.filter((e) => e.from === id).forEach((e) => visit(e.to));
  };
  visit("start");
  useEffect(() => {
    if (previews[key] || fixedResult(g)) return;
    previews[key] = { busy: true };
    const fl = { id: "guide", name: "guide", ...flow, skills: [], context: { text: "" } };
    (async () => {
      // charts and tables before the step are drawn first (a dashboard shows them)
      const all = { ...steps };
      for (const id of order) {
        const n = flow.nodes.find((x) => x.id === id);
        if (id === ex.focus || !n || id in all || !PREVIEWED.has(n.tool)) continue;
        const r = await backend.PreviewFlowStep(fl, id, { inputs: {}, steps: all }).catch(() => null);
        if (r?.output) all[id] = r.output;
      }
      return backend.PreviewFlowStep(fl, ex.focus, { inputs: {}, steps: all });
    })()
      .then((r) => {
        previews[key] = r || {};
        redraw((x) => x + 1);
      })
      .catch((e) => {
        previews[key] = { error: errMsg(e) };
        redraw((x) => x + 1);
      });
  }, [key]);
  const res = fixedResult(g) ? { output: ex.result, ai: true } : previews[key] || { busy: true };
  return (
    <div className="guide-ex">
      <h4>{ex.title}</h4>
      <p>
        <Rich text={ex.text} />
      </p>
      <div className="guide-path">
        {order
          .filter((id) => id !== "start")
          .map((id, i) => {
            const n = flow.nodes.find((x) => x.id === id),
              br = flow.edges.find((e) => e.to === id && e.branch);
            return (
              <span key={id} className={"guide-chip" + (id === ex.focus ? " focus" : "")}>
                {i > 0 && (
                  <span className="muted">
                    {br
                      ? `◆ ${br.branch === "else" ? "Otherwise" : (flow.nodes.find((x) => x.id === br.from)?.branches || []).find((b) => b.id === br.branch)?.label || br.branch} →`
                      : "→"}
                  </span>
                )}
                <StepIcon n={n} tools={[]} size={20} />
                {n.title || id}
              </span>
            );
          })}
      </div>
      <div className="guide-grid">
        {feeds.map((id) => (
          <div key={id}>
            <div className="muted">Input · {title(id)}</div>
            <pre className="code guide-pre">{steps[id]}</pre>
          </div>
        ))}
        <div>
          <div className="muted">{node.title || node.id} · settings</div>
          <pre className="code guide-pre">{stepSettings(node)}</pre>
        </div>
        <div>
          <div className="muted">
            {res.ai
              ? g.resultLabel || "Result · an example answer (the AI's will vary)"
              : "Result · previewed by the app"}
          </div>
          {res.busy ? (
            <p className="muted">Previewing…</p>
          ) : res.error ? (
            <div className="banner error">{res.error}</div>
          ) : chartOf(res.output) && node.type !== "output" ? (
            <RenderPreview text={res.output} format="html" />
          ) : /^\s*<!doctype html/i.test(res.output || "") ? (
            <HtmlFrame
              className={
                "fl-html guide-html" + (res.output.includes("data-specwright-dashboard") ? " guide-dash" : "")
              }
              html={res.output}
            />
          ) : node.type === "output" && node.format === "html" ? (
            <HtmlFrame className="fl-html guide-html" html={res.output} />
          ) : (
            <pre className="code guide-pre">{res.output}</pre>
          )}
          {after.length > 0 && node.type !== "decision" && (
            <small className="muted">Then: {after.map((e) => title(e.to)).join(", ")}</small>
          )}
        </div>
      </div>
      {live && (
        <div className="guide-live">
          <div className="muted">Result · just run</div>
          {live.busy ? (
            <p className="muted">Running {g.name}…</p>
          ) : (
            <>
              {(live.problems?.length || live.error) && (
                <div className="banner error">{(live.problems || []).join("; ") || live.error}</div>
              )}
              {live.output && <pre className="code guide-pre">{live.output}</pre>}
              {live.durationMs != null && (
                <small className="muted">
                  {live.ok ? "OK" : "Failed"} · {live.durationMs} ms
                </small>
              )}
            </>
          )}
        </div>
      )}
      <div className="row-actions">
        {ex.toolExample && (
          <button
            className="btn secondary"
            disabled={live?.busy}
            title="Runs the tool with this example's arguments (the sample is the previous step's output)"
            onClick={async () => {
              setLive({ busy: true });
              try {
                setLive(await backend.RunToolExample(g.tool, ex.toolExample, {}));
              } catch (e) {
                setLive({ error: errMsg(e) });
              }
            }}
          >
            Run example
          </button>
        )}
        <button
          className="btn secondary"
          onClick={() => tryExample(g, ex)}
          title="Saves this example as a flow in the workspace and opens it in Flows › Designer"
        >
          Try it in the designer
        </button>
      </div>
    </div>
  );
}

function Section({ g }) {
  return (
    <section className="card guide-step" id={"guide-" + g.type}>
      <div className="guide-head">
        <StepIcon n={g.icon || { type: g.type }} tools={[]} size={40} />
        <div>
          <h2>{g.name}</h2>
          <p className="wf-desc">
            <Rich text={g.summary} />
          </p>
        </div>
      </div>
      <div className="guide-cols">
        <div>
          <h3>When to use it</h3>
          <ul>
            {g.when.map((w, i) => (
              <li key={i}>
                <Rich text={w} />
              </li>
            ))}
          </ul>
        </div>
        <div>
          <h3>Settings</h3>
          <dl className="guide-dl">
            {g.settings.map(([k, v]) => (
              <div key={k}>
                <dt>{k}</dt>
                <dd>
                  <Rich text={v} />
                </dd>
              </div>
            ))}
          </dl>
        </div>
      </div>
      <h3>How to use it</h3>
      <ol className="guide-how">
        {g.how.map((h, i) => (
          <li key={i}>
            <Rich text={h} />
          </li>
        ))}
      </ol>
      <h3>Examples</h3>
      {g.examples.map((ex, k) => (
        <Example key={k} g={g} ex={ex} k={k} />
      ))}
    </section>
  );
}

// how flows pass data, and where to start: the guide's introduction
function GuideIntro() {
  return (
    <div className="card">
      <h2>How the flow steps work</h2>
      <p className="wf-desc">
        A flow passes data from step to step along its connections: each step gets the output of the steps
        connected into it, and any step can read an earlier one by its step id,{" "}
        <code className="inline-code" data-nofile>
          {"{{<step id>.buffer_output}}"}
        </code>{" "}
        (its text) or{" "}
        <code className="inline-code" data-nofile>
          {"{{<step id>.output_file}}"}
        </code>{" "}
        (the file it was saved in). Below, each step type is explained with examples. The results shown are
        produced by the app from the sample data, and <b>Try it in the designer</b> saves an example as a flow
        you can open, change and run.
      </p>
      <LearnMore summary="More: the Data panel, and AI that builds and fixes flows">
        <p className="wf-desc">
          Every step's inspector has a <b>Data</b> panel: the fields it gets and gives (nested objects and
          lists, with types), whether the shape is declared (by a tool or an AI step's expected reply), worked
          out from the steps before, or learned from sample data or the last run. Click a field to use it
          where you are typing; path boxes suggest the fields, and the flow is checked for fields that are not
          there.
        </p>
        <p className="wf-desc">
          Not sure where to start? <b>✦ New flow with AI</b> (in the Flows list) turns a plain description
          into a few ready-made flows built from your tools, with AI steps only where needed. After a run,{" "}
          <b>Flows › Runs</b> offers <b>✦ Fix with AI</b> on a failed step and <b>✦ Improve</b> on a finished
          one: the AI changes only that step, you try the change (the steps before it reuse the run's results)
          and apply it to the flow when the result is right.
        </p>
      </LearnMore>
    </div>
  );
}

export function FlowGuide() {
  const [cur, setCur] = useState(S.guide || GUIDE[0].type);
  const tools = toolSections();
  useEffect(() => {
    if (!S.guide) return;
    const el = document.getElementById("guide-" + S.guide);
    if (el) el.scrollIntoView({ block: "start" });
    S.guide = "";
  }, [S.guide]);
  const go = (t) => {
    setCur(t);
    document.getElementById("guide-" + t)?.scrollIntoView({ behavior: "smooth", block: "start" });
  };
  return (
    <div className="files guide">
      <Pane k="flowguide" v="--pane-l" pane=".ftree" min={200} max={480} label="Resize the step list" />
      <nav className="ftree" aria-label="Flow steps">
        <ListHead title="Flow step guide" />
        <div style={{ padding: "0 8px 8px" }}>
          <button
            className="link"
            onClick={() => {
              S.view = "flows";
              update();
            }}
          >
            ← Back to Flows
          </button>
        </div>
        {GUIDE.map((g) => (
          <button
            key={g.type}
            className={"run-item guide-nav" + (cur === g.type ? " active" : "")}
            onClick={() => go(g.type)}
          >
            <StepIcon n={g.icon || { type: g.type }} tools={[]} size={22} />
            <span>
              <b>{g.name}</b>
              <small>{g.examples.length} examples</small>
            </span>
          </button>
        ))}
        <div className="guide-group muted">Your tools</div>
        {tools.length === 0 && (
          <p className="muted guide-none">
            No tool has a guide yet. Open a tool on the Tools screen, then Test › Guide &amp; examples.
          </p>
        )}
        {tools.map((g) => (
          <button
            key={g.type}
            className={"run-item guide-nav" + (cur === g.type ? " active" : "")}
            onClick={() => go(g.type)}
          >
            <StepIcon n={g.icon} tools={S.ws?.extensions || []} size={22} />
            <span>
              <b>{g.name}</b>
              <small>
                {g.examples.length} examples · {g.tool.scope || "project"}
              </small>
            </span>
          </button>
        ))}
      </nav>
      <section className="view guide-main">
        <GuideIntro />
        {GUIDE.map((g) => (
          <Section key={g.type} g={g} />
        ))}
        {tools.length > 0 && (
          <div className="card">
            <h2>Your tools</h2>
            <p className="wf-desc">
              Guides written for the tools of this project and of your global library (and admin-managed
              tools). Edit a guide on the Tools screen: open the tool, then Test › Guide &amp; examples.
              <b> Run example</b> runs the tool; <b>Try it in the designer</b> saves the example as a flow.
            </p>
          </div>
        )}
        {tools.map((g) => (
          <Section key={g.type} g={g} />
        ))}
      </section>
    </div>
  );
}

// HelpPanel: the guide beside your work. It opens at the step you asked
// about (or the one selected in the designer); Esc closes it.
export function HelpPanel() {
  const h = S.help;
  useEffect(() => {
    if (!h) return;
    const key = (e) => {
      if (e.key === "Escape" && !S.dialog) {
        S.help = null;
        update();
      }
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [!!h]);
  if (!h) return null;
  const all = [...GUIDE, ...toolSections()];
  const g = h.page ? null : all.find((x) => x.type === h.type);
  // a guide page ("page:<name>") or a step type ("" for how flows work)
  const set = (v) => {
    S.help = v.startsWith("page:") ? { page: v.slice(5), heading: "" } : { type: v };
    update();
  };
  return (
    <aside className="help-panel" aria-label="Help">
      <header className="help-head">
        <h2>Help</h2>
        <select
          aria-label="What to read about"
          value={h.page ? "page:" + h.page : g ? g.type : ""}
          onChange={(e) => set(e.target.value)}
        >
          <optgroup label="Guide">
            {PAGES.map(([name, title]) => (
              <option key={name} value={"page:" + name}>
                {title}
              </option>
            ))}
          </optgroup>
          <option value="">How flow steps work</option>
          <optgroup label="Flow steps">
            {GUIDE.map((x) => (
              <option key={x.type} value={x.type}>
                {x.name}
              </option>
            ))}
          </optgroup>
          {toolSections().length > 0 && (
            <optgroup label="Your tools">
              {toolSections().map((x) => (
                <option key={x.type} value={x.type}>
                  {x.name}
                </option>
              ))}
            </optgroup>
          )}
        </select>
        {!h.page && (
          <button className="link" onClick={() => openFullGuide(h.type)}>
            Open the full step guide
          </button>
        )}
        <button
          className="icon-btn"
          aria-label="Close help"
          title="Close (Esc)"
          onClick={() => {
            S.help = null;
            update();
          }}
        >
          <Icon.x />
        </button>
      </header>
      <div className="help-body">
        {h.page ? <GuidePage page={h.page} heading={h.heading} /> : g ? <Section g={g} /> : <GuideIntro />}
      </div>
    </aside>
  );
}
