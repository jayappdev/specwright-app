// Build from this conversation: under an answer on Flows › Start and in
// Ask AI. The conversation is saved as a source of a knowledge base (new or
// one there is), with any of the sources it used that you tick, and the
// Knowledge Builder opens at Shape on it (core kbchat.go). Sources stay one
// step back, to add or take out what it reads.
//   BuildFromChat  the panel; x: {turns: [{q, id}], sources}
import { backend } from "../../api/backend.js";
import { S, update, toast, errMsg } from "../../store.js";
import { Icon, Spinner } from "../../ui.jsx";
import { answerOf } from "./intro.js";

// lazily: Knowledge.jsx and KBView.jsx import the Ask AI screen, which
// shows this panel
const knowledge = () => import("../Knowledge.jsx");
const kbView = () => import("../KBView.jsx");

// the conversation's sources a knowledge base can read too
const READABLE = { folder: "Folder", file: "File", url: "Web page" };

const bf = (x) => (x.kbb ||= { open: false, kb: "", name: "", desc: "", use: {}, done: null });

const firstQ = (x) => (x.turns.find((t) => (t.q || "").trim())?.q || "").split("\n")[0].trim();

// turns: each question with its run, so the whole answer is read from what
// was recorded; the screen's copy goes too, for a run still on its way
// a name from the question: up to 60 characters, cut between words
const nameOf = (q) => {
  if (q.length <= 60) return q.replace(/[?.!]+$/, "");
  return q.slice(0, 60).replace(/[\s,;:]+\S*$/, "");
};

export const chatTurns = (turns) =>
  turns.map((t) => ({ run: t.id || "", q: t.q || "", answer: answerOf(S.events[t.id] || []) }));

export async function openBuild(x, open = true) {
  const s = bf(x);
  s.open = open;
  if (open) {
    if (!s.name) s.name = nameOf(firstQ(x));
    if (!S.kn?.list) await (await knowledge()).loadKnowledge();
    // a knowledge base the conversation already reads is the likely place
    const conn = x.sources.find((t) => t.kind === "kb" && (S.kn?.list || []).some((k) => k.id === t.value));
    if (!s.kb && !s.done && conn) s.kb = conn.value;
  }
  update();
}

export function BuildFromChat({ x, busy }) {
  const s = bf(x);
  const list = S.kn?.list || [];
  const into = list.find((k) => k.id === s.kb);
  const readable = x.sources.filter((t) => READABLE[t.kind]);
  // a turn whose events are not loaded here (an earlier one in Ask AI) is
  // read from what was recorded
  const answered = x.turns.filter((t) => !S.events[t.id] || answerOf(S.events[t.id]).trim()).length;
  const again = s.done && s.done.kb === s.kb;
  const go = async () => {
    s.saving = true;
    update();
    try {
      const r = await backend.KnowledgeFromChat({
        kb: s.kb,
        name: s.name,
        desc: s.desc,
        title: firstQ(x),
        file: again ? s.done.file : "",
        turns: chatTurns(x.turns),
        sources: readable
          .filter((t) => s.use[t.kind + ":" + t.value])
          .map((t) => ({ kind: t.kind, value: t.value })),
      });
      s.done = { kb: r.kb.id, file: r.file };
      s.kb = r.kb.id; // building again replaces this conversation's copy
      if (r.error)
        toast(
          "Saved, but it could not be read: " + r.error + ". Correct its sources in the builder.",
          "error",
        );
      await (await knowledge()).loadKnowledge();
      if (S.knBuild) delete S.knBuild[r.kb.id]; // the builder reads it afresh
      S.view = "knowledge";
      (await kbView()).openKBView(r.kb.id, { tab: "build" });
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      s.saving = false;
      update();
    }
  };
  return (
    <section className={"fi-auto fi-skn" + (s.open ? " is-open" : "")} aria-label="Build a knowledge base">
      <button
        className="fi-auto-head"
        aria-expanded={!!s.open}
        disabled={busy && !s.open}
        onClick={() => openBuild(x, !s.open)}
      >
        <span className="fi-auto-icon" aria-hidden="true">
          <Icon.book />
        </span>
        <span className="fi-auto-title">
          <b>Build a knowledge base from this</b>
          <span className="muted">
            Opens the Knowledge Builder on this conversation, at Shape: edit and correct its passages, sort
            them into templates and write them as entries. You can add or change its sources there too.
          </span>
        </span>
        <span className="fi-auto-chev" aria-hidden="true">
          ›
        </span>
      </button>
      {s.open && (
        <div className="fi-qw-body skn-step kbc-body">
          <div className="seg skn-where" role="group" aria-label="Which knowledge base">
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
                <textarea
                  rows={2}
                  value={s.desc || ""}
                  onChange={(e) => ((s.desc = e.target.value), update())}
                />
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
              <small className="muted">
                {into?.desc ? into.desc + " " : ""}The conversation is added to its sources; the others stay.
              </small>
            </label>
          )}
          <fieldset className="kbc-srcs">
            <legend>What it reads</legend>
            <label className="kbc-src">
              <input type="checkbox" checked disabled />
              <span>
                This conversation{" "}
                <span className="muted">
                  ({answered} answer{answered === 1 ? "" : "s"}, read first)
                </span>
              </span>
            </label>
            {readable.map((t) => {
              const k = t.kind + ":" + t.value;
              return (
                <label className="kbc-src" key={k}>
                  <input
                    type="checkbox"
                    checked={!!s.use[k]}
                    onChange={(e) => ((s.use[k] = e.target.checked), update())}
                  />
                  <span>
                    {READABLE[t.kind]}: {t.label || t.value}{" "}
                    <span className="muted">(this conversation used it)</span>
                  </span>
                </label>
              );
            })}
            <small className="muted">
              {readable.length
                ? "Tick the sources it used to read them too. "
                : "The conversation used no folders, files or web pages. "}
              In the builder, step 1 (Sources) adds websites, Confluence and connectors, or takes any out.
            </small>
          </fieldset>
          <div className="skn-acts">
            <button
              className="btn primary"
              disabled={s.saving || !answered || (!s.kb && !(s.name || "").trim())}
              title={answered ? "" : "Wait for an answer first"}
              onClick={go}
            >
              {s.saving ? (
                <>
                  <Spinner /> Saving and reading…
                </>
              ) : again ? (
                "Update and open the builder"
              ) : (
                "Open in the builder"
              )}
            </button>
          </div>
        </div>
      )}
    </section>
  );
}
