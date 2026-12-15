// Save as knowledge (Flows › Start): a conversation into a knowledge base,
// in three steps.
//   1 Condense  the AI writes Markdown notes: the business context, what was
//               found, the SQL and commands that got it (knowledgeNotes.js)
//   2 Review    the person edits them, or asks the AI to change them
//   3 Save      into a new or an existing knowledge base, indexed
//               (core knowledgenotes.go); saving again from the same
//               conversation replaces its notes file
import { useEffect } from "react";
import { backend } from "../../api/backend.js";
import { S, update, toast, errMsg } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { mdRender } from "../../lib/markdown.js";
import { Activity } from "../../components/Activity.jsx";
import { addSource } from "../../components/Sources.jsx";
import { toolSteps } from "../Playground.jsx";
import { loadKnowledge } from "../Knowledge.jsx";
import { openKBView } from "../KBView.jsx";
import { answerOf, endOf } from "./intro.js";
import { CONDENSE, revise, notesOf, titleOf, descOf } from "./knowledgeNotes.js";

const STEPS = ["Condense", "Review", "Save"];

const sv = (x) => (x.save ||= { open: false, step: 0, run: "", took: "", md: "", kb: "" });

// condense (or revise): one AI run continuing the conversation's last turn
async function runAI(x, prompt, title) {
  const s = sv(x);
  const last = x.turns[x.turns.length - 1];
  if (!last) return;
  try {
    const id = await backend.RunPrompt(prompt, {
      tools: false,
      model: x.model,
      permissions: "reads",
      web: false,
      memory: false,
      parents: [s.run || last.id],
      ask: title,
      title,
    });
    S.loaded[id] = true;
    S.events[id] ||= [];
    s.run = id;
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

const condense = (x) => {
  const s = sv(x);
  s.run = "";
  s.took = "";
  s.step = 0;
  runAI(x, CONDENSE, "Save as knowledge: " + (x.turns[0]?.q || "").split("\n")[0].slice(0, 80));
};

export function openSaveKnowledge(x, open = true) {
  const s = sv(x);
  s.open = open;
  if (open) {
    if (!S.kn?.list) loadKnowledge();
    if (!s.run && !s.md) condense(x);
  }
  update();
}

export function SaveKnowledge({ x, busy }) {
  const s = sv(x);
  const evs = (s.run && S.events[s.run]) || [];
  const ended = s.run ? endOf(evs) : "";
  const working = !!s.run && !ended;
  // the AI's notes, once its run ends: on to Review
  useEffect(() => {
    if (!s.run || !ended || s.took === s.run) return;
    s.took = s.run;
    const md = notesOf(answerOf(evs));
    if (!md) return update();
    const first = !s.md;
    s.md = md;
    s.change = "";
    if (first || !s.name) s.name = titleOf(md);
    if (first || !s.desc) s.desc = descOf(md);
    s.step = 1;
    update();
  }, [s.run, ended]);
  return (
    <section className={"fi-auto fi-skn" + (s.open ? " is-open" : "")} aria-label="Save as knowledge">
      <button
        className="fi-auto-head"
        aria-expanded={!!s.open}
        disabled={busy && !s.open}
        onClick={() => openSaveKnowledge(x, !s.open)}
      >
        <span className="fi-auto-icon" aria-hidden="true">
          <Icon.book />
        </span>
        <span className="fi-auto-title">
          <b>Save as knowledge</b>
          <span className="muted">
            The AI condenses this conversation into notes (the business context, what was found, the SQL that
            got it), you review them, and they go into a knowledge base the AI can search later.
          </span>
        </span>
        <span className="fi-auto-chev" aria-hidden="true">
          ›
        </span>
      </button>
      {s.open && (
        <div className="fi-qw">
          <ol className="fi-qw-steps" aria-label="Steps">
            {STEPS.map((k, i) => (
              <li key={k} className={(i === s.step ? "on " : "") + (i < s.step ? "done" : "")}>
                <button
                  type="button"
                  disabled={i > s.step || working || (i > 0 && !s.md)}
                  onClick={() => ((s.step = i), update())}
                  aria-current={i === s.step ? "step" : undefined}
                >
                  <span className="fi-qw-dot">{i < s.step ? <Icon.check /> : i + 1}</span>
                  {k}
                </button>
              </li>
            ))}
          </ol>
          <div className="fi-qw-body">
            {s.step === 0 && <Condense x={x} evs={evs} working={working} ended={ended} />}
            {s.step === 1 && <Review x={x} evs={evs} working={working} />}
            {s.step === 2 && <Save x={x} />}
          </div>
        </div>
      )}
    </section>
  );
}

function Condense({ x, evs, working, ended }) {
  const problem = evs.find((e) => ["error", "budget.exceeded"].includes(e.type));
  return (
    <div className="skn-step">
      {working ? (
        <>
          <p className="skn-working">
            <span className="spinner" /> Condensing the conversation into notes…
          </p>
          <Activity steps={toolSteps(evs, sv(x).run)} />
        </>
      ) : (
        <>
          {problem && (
            <div className="banner error">{problem.summary || problem.message || "It failed."}</div>
          )}
          {ended && !problem && <p className="muted">The AI wrote no notes.</p>}
          <button className="btn primary" onClick={() => condense(x)}>
            {ended ? "Try again" : "Condense this conversation"}
          </button>
        </>
      )}
    </div>
  );
}

function Review({ x, evs, working }) {
  const s = sv(x);
  const ask = () => {
    const c = (s.change || "").trim();
    if (!c || working) return;
    runAI(x, revise(s.md, c), "Revise the knowledge notes");
  };
  return (
    <div className="skn-step">
      <div className="skn-bar">
        <span className="muted">
          Check the notes: they are what the AI will find later. Edit them, or ask for a change.
        </span>
        <span className="seg" role="group" aria-label="Show">
          <button aria-pressed={!s.preview} onClick={() => ((s.preview = false), update())}>
            Edit
          </button>
          <button aria-pressed={!!s.preview} onClick={() => ((s.preview = true), update())}>
            Preview
          </button>
        </span>
      </div>
      {s.preview ? (
        <div className="rich md skn-preview" dangerouslySetInnerHTML={{ __html: mdRender(s.md) }} />
      ) : (
        <textarea
          className="skn-md"
          aria-label="The notes, in Markdown"
          value={s.md}
          disabled={working}
          spellCheck={false}
          onChange={(e) => ((s.md = e.target.value), update())}
        />
      )}
      <div className="skn-ask">
        <input
          type="text"
          value={s.change || ""}
          disabled={working}
          aria-label="Ask the AI to change the notes"
          placeholder={
            working ? "Changing the notes…" : "Ask for a change, e.g. add the region column to the SQL"
          }
          onChange={(e) => ((s.change = e.target.value), update())}
          onKeyDown={(e) => e.key === "Enter" && ask()}
        />
        <button className="btn secondary" disabled={working || !(s.change || "").trim()} onClick={ask}>
          {working ? (
            <>
              <span className="spinner" /> Changing…
            </>
          ) : (
            "Change"
          )}
        </button>
      </div>
      {working && <Activity steps={toolSteps(evs, s.run)} />}
      <div className="skn-acts">
        <button className="btn secondary" disabled={working} onClick={() => condense(x)}>
          Condense again
        </button>
        <button
          className="btn primary"
          disabled={working || !s.md.trim()}
          onClick={() => ((s.step = 2), update())}
        >
          Next: save
        </button>
      </div>
    </div>
  );
}

function Save({ x }) {
  const s = sv(x);
  const list = S.kn?.list || [];
  const into = list.find((k) => k.id === s.kb);
  const save = async () => {
    s.saving = true;
    update();
    try {
      const r = await backend.SaveKnowledgeNotes({
        kb: s.kb,
        name: s.name,
        desc: s.desc,
        file: s.saved && s.saved.kb === s.kb ? s.saved.file : "",
        title: titleOf(s.md) || s.name,
        markdown: s.md,
      });
      s.saved = { kb: r.kb.id, name: r.kb.name, file: r.file, docs: r.kb.stats?.documents || 0 };
      s.kb = r.kb.id; // saving again replaces these notes
      await loadKnowledge();
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      s.saving = false;
      update();
    }
  };
  const connected = s.saved && x.sources.some((t) => t.kind === "kb" && t.value === s.saved.kb);
  return (
    <div className="skn-step">
      <div className="seg skn-where" role="group" aria-label="Where to save">
        <button aria-pressed={!s.kb} onClick={() => ((s.kb = ""), update())}>
          New knowledge base
        </button>
        <button
          aria-pressed={!!s.kb}
          disabled={!list.length}
          title={list.length ? "" : "No knowledge bases yet"}
          onClick={() => ((s.kb = s.kb || list[0]?.id || ""), update())}
        >
          Add to an existing one
        </button>
      </div>
      {!s.kb ? (
        <>
          <label className="skn-field">
            <span>Name</span>
            <input value={s.name || ""} onChange={(e) => ((s.name = e.target.value), update())} />
          </label>
          <label className="skn-field">
            <span>What it holds</span>
            <textarea rows={2} value={s.desc || ""} onChange={(e) => ((s.desc = e.target.value), update())} />
            <small className="muted">The AI reads this to decide when to search it.</small>
          </label>
        </>
      ) : (
        <label className="skn-field">
          <span>Knowledge base</span>
          <select value={s.kb} onChange={(e) => ((s.kb = e.target.value), update())}>
            {list.map((k) => (
              <option key={k.id} value={k.id}>
                {k.name}
              </option>
            ))}
          </select>
          {into?.desc && <small className="muted">{into.desc}</small>}
        </label>
      )}
      <p className="muted skn-file">
        <Icon.file />{" "}
        {s.saved && s.saved.kb === s.kb
          ? `Replaces ${s.saved.file}`
          : "Saved as a Markdown file under .codegen/knowledge/notes, then indexed."}
      </p>
      <div className="skn-acts">
        <button className="btn secondary" onClick={() => ((s.step = 1), update())}>
          Back
        </button>
        <button
          className="btn primary"
          disabled={s.saving || (!s.kb && !(s.name || "").trim())}
          onClick={save}
        >
          {s.saving ? (
            <>
              <span className="spinner" /> Saving and indexing…
            </>
          ) : s.saved && s.saved.kb === s.kb ? (
            "Save again"
          ) : (
            "Save as knowledge"
          )}
        </button>
      </div>
      {s.saved && (
        <div className="banner skn-done" role="status">
          <Icon.check /> Saved to <b>{s.saved.name}</b> and indexed ({s.saved.docs} document
          {s.saved.docs === 1 ? "" : "s"}).
          <span className="skn-done-acts">
            <button
              className="btn secondary btn-sm"
              disabled={connected}
              onClick={() => addSource(x, "kb", s.saved.kb, s.saved.name)}
            >
              {connected ? "Connected" : "Connect to this conversation"}
            </button>
            <button
              className="btn secondary btn-sm"
              onClick={() => {
                S.view = "knowledge";
                openKBView(s.saved.kb);
              }}
            >
              View it
            </button>
          </span>
        </div>
      )}
    </div>
  );
}
