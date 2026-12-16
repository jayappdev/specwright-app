// ask_user (core/questions.go): multiple-choice questions an agent or a
// flow step asks you. Shown on every page while they wait; the
// recommended answers are chosen already, you change what you want (or
// write your own where allowed) and send. The call waits until you answer,
// go with the recommendations, or its time runs out.
// A flow's human task (core/humantask.go) comes the same way, with who it
// is for, text fields (no options) and optional questions.
import { useEffect, useState } from "react";
import { backend } from "./api/backend.js";
import { S, update, toast, errMsg } from "./store.js";
import { Logo } from "./Logo.jsx";
import { QuestionsHead, QuestionCard, AnswerTiles, TextAnswer } from "./components/QuestionCards.jsx";

// a question answered in words only
const textOnly = (q) => q.allowOther && !(q.options || []).length;

// the recommendations (and a text field's default) as the starting answers
const initial = (qs) =>
  Object.fromEntries(
    (qs || []).map((q) => [
      q.id,
      {
        selected: [...(q.recommended?.length ? q.recommended : [])],
        other: q.default || "",
        useOther: textOnly(q) && !!q.default,
      },
    ]),
  );

export async function loadPendingQuestions() {
  const p = (await backend.PendingQuestions?.().catch(() => [])) || [];
  for (const q of p)
    if (!S.questionAsks.some((x) => x.id === q.id))
      S.questionAsks.push({ ...q, run: q.run_id || "", deadline: q.deadline });
  update();
}

function left(deadline) {
  const ms = new Date(deadline) - Date.now();
  if (!(ms > 0)) return "";
  const m = Math.floor(ms / 60000),
    s = Math.floor((ms % 60000) / 1000);
  return m >= 1 ? `${m} min` : `${s} s`;
}

export function QuestionPrompt() {
  const req = S.questionAsks[0];
  const [ans, setAns] = useState({});
  const [busy, setBusy] = useState(false);
  const [, tick] = useState(0);
  useEffect(() => {
    setAns(initial(req?.questions));
    setBusy(false);
  }, [req?.id]);
  useEffect(() => {
    if (!req) return;
    const t = setInterval(() => tick((n) => n + 1), 1000);
    return () => clearInterval(t);
  }, [req?.id]);
  if (!req) return null;
  const done = () => {
    S.questionAsks = S.questionAsks.filter((r) => r.id !== req.id);
    update();
  };
  const send = async (recommended) => {
    setBusy(true);
    const answers = (req.questions || []).map((q) => {
      const a = recommended ? initial([q])[q.id] : ans[q.id] || { selected: [] };
      return { id: q.id, selected: a.selected, other: a.useOther ? a.other : "" };
    });
    try {
      await backend.AnswerQuestions(req.id, answers, !!recommended);
    } catch (e) {
      toast(errMsg(e), "error");
    }
    done();
  };
  const set = (q, a) => setAns({ ...ans, [q.id]: { ...(ans[q.id] || { selected: [] }), ...a } });
  const qs = req.questions || [];
  const isAnswered = (q) => {
    const a = ans[q.id];
    return !!a && (a.selected.length > 0 || !!(a.useOther && a.other.trim()));
  };
  const unanswered = qs.filter((q) => !q.optional && !isAnswered(q));
  const optionalLeft = qs.filter((q) => q.optional && !isAnswered(q)).length;
  const flow = S.flowRuns[req.run];
  return (
    <div className="modal-scrim" role="presentation">
      <form
        className="card modal question-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="qp-title"
        onSubmit={(e) => {
          e.preventDefault();
          if (!unanswered.length) send(false);
        }}
      >
        <div className="card-head">
          <Logo size={28} />
          <h3 id="qp-title">{req.title || "Questions for you"}</h3>
          {S.questionAsks.length > 1 && (
            <span className="badge">{S.questionAsks.length - 1} more waiting</span>
          )}
        </div>
        <p className="wf-desc">
          {req.for ? (
            <>
              A task for <b>{req.for}</b>
              {flow ? (
                <>
                  {" "}
                  from the flow <b>{flow.flowName}</b>
                </>
              ) : null}
              . Answer it only if you are {req.for}, or answer for them with their say-so: your answer is
              recorded in their name.{" "}
            </>
          ) : flow ? (
            <>
              The flow <b>{flow.flowName}</b> waits at <b>{req.step}</b> for your answers.{" "}
            </>
          ) : req.step ? (
            <>
              The agent asks during <b>{req.step}</b>.{" "}
            </>
          ) : null}
          {req.for ? "The defaults are filled in already." : "The recommended answers are chosen already."}
          {req.deadline && left(req.deadline) && (
            <>
              {" "}
              Without an answer in {left(req.deadline)},{" "}
              {req.for ? "the flow does what it was set to do then." : "the recommendations are taken."}
            </>
          )}
        </p>
        {req.intro && <p>{req.intro}</p>}
        <div className="qa-asks">
          <QuestionsHead
            title={qs.length === 1 ? "One question" : `${qs.length} questions`}
            filled={qs.length - unanswered.length - optionalLeft}
            total={qs.length}
          />
          {qs.map((q, i) => {
            const a = ans[q.id] || { selected: [], other: "", useOther: false };
            const pick = (o) => {
              if (q.multiple)
                set(q, {
                  selected: a.selected.includes(o) ? a.selected.filter((x) => x !== o) : [...a.selected, o],
                });
              else set(q, { selected: [o], useOther: false });
            };
            return (
              <QuestionCard
                key={q.id}
                n={i + 1}
                text={q.question}
                done={isAnswered(q)}
                meta={
                  [q.multiple && "Choose any", q.optional && !/optional/i.test(q.question) && "Optional"]
                    .filter(Boolean)
                    .join(" · ") || null
                }
                why={q.why && <>Why the recommendation: {q.why}</>}
              >
                {(q.options || []).length > 0 && (
                  <AnswerTiles
                    label={q.question}
                    options={q.options}
                    picked={a.selected}
                    pick={pick}
                    multiple={q.multiple}
                    tag={(o) => (q.recommended || []).includes(o)}
                    tagLabel={req.for ? "Default" : "Recommended"}
                    other={
                      q.allowOther
                        ? {
                            value: a.other || "",
                            on: !!a.useOther,
                            toggle: () => set(q, { useOther: !a.useOther }),
                            set: (t) =>
                              set(q, { other: t, useOther: true, ...(q.multiple ? {} : { selected: [] }) }),
                          }
                        : null
                    }
                  />
                )}
                {textOnly(q) && (
                  <TextAnswer
                    label={q.question}
                    value={a.other || ""}
                    placeholder={q.optional ? "Optional" : "Your answer"}
                    set={(t) => set(q, { other: t, useOther: true, selected: [] })}
                  />
                )}
              </QuestionCard>
            );
          })}
        </div>
        {unanswered.length > 0 && (
          <p className="muted">Not answered yet: {unanswered.map((q) => qs.indexOf(q) + 1).join(", ")}</p>
        )}
        <div className="row-actions">
          <button className="btn primary" type="submit" disabled={busy || unanswered.length > 0}>
            Send answers
          </button>
          <button className="btn secondary" type="button" disabled={busy} onClick={() => send(true)}>
            {req.for ? "Use the defaults" : "Use the recommendations"}
          </button>
        </div>
      </form>
    </div>
  );
}
