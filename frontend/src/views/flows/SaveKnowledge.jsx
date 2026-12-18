// Save as knowledge (Flows › Start): a conversation into a knowledge base,
// in three steps.
//   1 Condense  the AI writes knowledge entries in the app's templates (the
//               request, with the templates, is the backend's
//               KnowledgeEntriesPrompt)
//   2 Review    the person edits them, or asks the AI to change them; the
//               app checks each entry against its template as they go, and
//               an entry that fails a blocking check cannot be saved
//   3 Save      into a new or an existing knowledge base, indexed
//               (core knowledgeentries.go); saving again from the same
//               conversation replaces its entries
import { useEffect } from "react";
import { backend } from "../../api/backend.js";
import { S, update, toast, errMsg } from "../../store.js";
import { Icon, Spinner } from "../../ui.jsx";
import { mdRender } from "../../lib/markdown.js";
import { Activity } from "../../components/Activity.jsx";
import { addSource } from "../../components/Sources.jsx";
import { toolSteps } from "../Playground.jsx";
import { loadKnowledge } from "../Knowledge.jsx";
import { openKBView } from "../KBView.jsx";
import { answerOf, endOf } from "./intro.js";
import { revise, fixPrompt, notesOf, titleOf, descOf, entryTitles, problemGroups } from "./knowledgeNotes.js";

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

// sourceOf: the conversation's name, written in each entry's source
const sourceOf = (x) => (x.turns[0]?.q || "").split("\n")[0].slice(0, 80).trim();

const condense = async (x) => {
  const s = sv(x);
  s.run = "";
  s.took = "";
  s.step = 0;
  s.problems = null;
  let prompt;
  try {
    prompt = await backend.KnowledgeEntriesPrompt(sourceOf(x));
  } catch (e) {
    return toast(errMsg(e), "error");
  }
  runAI(x, prompt, "Save as knowledge: " + sourceOf(x));
};

// check: the app's checks on the entries as they are now (a moment after
// the last change, and only the newest answer counts)
let checkTimer = 0;
function check(x, now = false) {
  const s = sv(x);
  clearTimeout(checkTimer);
  const md = s.md;
  const go = async () => {
    try {
      const ps = await backend.CheckKnowledgeEntries({ kb: s.kb || "", markdown: md, source: sourceOf(x) });
      if (s.md === md) {
        s.problems = ps || [];
        update();
      }
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  if (now) go();
  else checkTimer = setTimeout(go, 400);
}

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
    s.problems = null;
    check(x, true);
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
            The AI turns this conversation into knowledge entries, one topic each, written to the app's
            templates. You review them, and they go into a knowledge base the AI can search later.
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
            <Spinner /> Writing the conversation as knowledge entries…
          </p>
          <Activity steps={toolSteps(evs, sv(x).run)} />
        </>
      ) : (
        <>
          {problem && (
            <div className="banner error">{problem.summary || problem.message || "It failed."}</div>
          )}
          {ended && !problem && <p className="muted">The AI wrote no entries.</p>}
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
    runAI(x, revise(s.md, c), "Revise the knowledge entries");
  };
  const { block, warn } = problemGroups(s.problems);
  const checking = s.problems == null;
  const titles = entryTitles(s.md);
  return (
    <div className="skn-step">
      <div className="skn-bar">
        <span className="muted">
          {titles.length === 1 ? "1 entry" : `${titles.length} entries`}. Check them: they are what the AI
          will find later. Edit them, or ask for a change.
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
          aria-label="The entries, in Markdown"
          value={s.md}
          disabled={working}
          spellCheck={false}
          onChange={(e) => ((s.md = e.target.value), check(x), update())}
        />
      )}
      <Checks block={block} warn={warn} checking={checking} />
      <div className="skn-ask">
        <input
          type="text"
          value={s.change || ""}
          disabled={working}
          aria-label="Ask the AI to change the entries"
          placeholder={
            working ? "Changing the entries…" : "Ask for a change, e.g. add the region column to the SQL"
          }
          onChange={(e) => ((s.change = e.target.value), update())}
          onKeyDown={(e) => e.key === "Enter" && ask()}
        />
        <button className="btn secondary" disabled={working || !(s.change || "").trim()} onClick={ask}>
          {working ? (
            <>
              <Spinner /> Changing…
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
        {block.length > 0 && (
          <button
            className="btn secondary"
            disabled={working}
            onClick={() => runAI(x, fixPrompt(s.md, block), "Fix the knowledge entries")}
          >
            Fix with AI
          </button>
        )}
        <button
          className="btn primary"
          disabled={working || !s.md.trim() || checking || block.length > 0}
          title={block.length ? "Fix what the checks found first" : ""}
          onClick={() => ((s.step = 2), update())}
        >
          Next: save
        </button>
      </div>
    </div>
  );
}

// Checks: what the app's checks found in the entries
function Checks({ block, warn, checking }) {
  if (checking)
    return (
      <p className="muted skn-checks">
        <Spinner /> Checking the entries against their templates…
      </p>
    );
  if (!block.length && !warn.length)
    return (
      <p className="skn-checks ok">
        <Icon.check /> Every entry follows its template.
      </p>
    );
  const where = (p) => (p.entry ? `${p.title || "Entry " + p.entry}: ` : "");
  return (
    <div className="skn-checks" role="status">
      {block.length > 0 && (
        <>
          <b>Fix before saving</b>
          <ul className="skn-problems is-block">
            {block.map((p, i) => (
              <li key={i}>
                {where(p)}
                {p.text}
              </li>
            ))}
          </ul>
        </>
      )}
      {warn.length > 0 && (
        <details open={!block.length}>
          <summary>Worth a look ({warn.length})</summary>
          <ul className="skn-problems">
            {warn.map((p, i) => (
              <li key={i}>
                {where(p)}
                {p.text}
              </li>
            ))}
          </ul>
        </details>
      )}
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
      const r = await backend.SaveKnowledgeEntries({
        kb: s.kb,
        name: s.name,
        desc: s.desc,
        files: s.saved && s.saved.kb === s.kb ? s.saved.files : [],
        source: sourceOf(x),
        markdown: s.md,
      });
      s.saved = { kb: r.kb.id, name: r.kb.name, files: r.files || [], docs: r.kb.stats?.documents || 0 };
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
          ? `Replaces the ${s.saved.files.length === 1 ? "entry" : s.saved.files.length + " entries"} saved before`
          : "Each entry is saved as its own Markdown file under .codegen/knowledge/notes, then indexed."}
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
              <Spinner /> Saving and indexing…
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
