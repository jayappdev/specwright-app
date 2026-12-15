// A track step's open questions (core openquestions.go): what the step
// asked and nobody answered, left in its document as
// [NEEDS CLARIFICATION: …]. Each gets a box; the answers go to the step
// (as its requested changes when it waits for approval, else it runs again
// with them). Feature has its own Clarify step instead.
import { useEffect } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";

const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

// the step's open questions, loaded again when its runs or status change
export function useOpenQuestions(st) {
  const key = `${st.id}|${st.status}|${st.lastRun || ""}`;
  useEffect(() => {
    if (!backend.OpenQuestionsOf) return;
    let gone = false;
    backend
      .OpenQuestionsOf(st.id)
      .then((q) => {
        if (gone) return;
        S.oq = { ...(S.oq || {}), [st.id]: { ...(q || {}), questions: q?.questions || [], key } };
        update();
      })
      .catch(() => {});
    return () => (gone = true);
  }, [key]);
  const q = S.oq?.[st.id];
  return q?.key === key ? q.questions : [];
}

// openCount: how many open questions the step has (for Approve)
export const openCount = (st) => S.oq?.[st.id]?.questions?.length || 0;

export function OpenQuestionsCard({ st, waiting, autopilot }) {
  const qs = useOpenQuestions(st);
  if (!qs.length || st.status === "running") return null;
  const oq = S.oq[st.id],
    answers = (oq.answers ||= {});
  const n = qs.filter((q) => (answers[q] || "").trim()).length;
  const send = async () => {
    try {
      oq.busy = true;
      update();
      await backend.AnswerOpenQuestions(
        st.id,
        qs.map((q) => ({ question: q, answer: answers[q] || "" })),
      );
      oq.answers = {};
      toast(
        waiting
          ? "Answers sent: the step updates its document."
          : `${st.title} runs again with your answers.`,
      );
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      oq.busy = false;
      update();
    }
  };
  return (
    <section className="card wf-open-q" aria-label="Open questions">
      <header>
        <Icon.warn />
        <div>
          <b>{plural(qs.length, "open question", "open questions")}</b>
          <p className="muted">
            {st.title} could not settle {qs.length === 1 ? "this" : "these"} without you
            {oq.doc ? (
              <>
                {" "}
                (in <code className="inline-code">{oq.doc}</code>)
              </>
            ) : null}
            . Answer what you can: {waiting ? "the step updates its document" : "the step runs again"} with
            your answers{autopilot && st.status === "done" ? ". Autopilot waits for them" : ""}.
          </p>
        </div>
      </header>
      <ol>
        {qs.map((q) => (
          <li key={q}>
            <label className="field">
              <span>{q}</span>
              <textarea
                rows={2}
                value={answers[q] || ""}
                placeholder="Your answer"
                onChange={(e) => ((answers[q] = e.target.value), update())}
              />
            </label>
          </li>
        ))}
      </ol>
      <div className="wf-open-q-actions">
        <button className="btn primary" disabled={!n || oq.busy} onClick={send}>
          {oq.busy
            ? "Sending…"
            : `Send ${n ? plural(n, "answer", "answers") : "answers"} and ${waiting ? "update" : "rerun"} ${st.title}`}
        </button>
        {n > 0 && n < qs.length && (
          <span className="muted">{plural(qs.length - n, "question stays", "questions stay")} open</span>
        )}
      </div>
    </section>
  );
}
