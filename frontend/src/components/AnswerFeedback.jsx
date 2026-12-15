// AnswerFeedback: a thumbs up or down and a comment on an answer (Ask AI,
// Flows › Start). One AI request turns it into proposals (core
// feedback.go): a fact or correction for a knowledge base (what to do), a
// rule or step for a skill (how to do). The person edits each and adds it,
// or skips it; nothing changes until they do.
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { FileLink } from "../FileLinks.jsx";

const fb = (id) => ((S.feedback ||= {})[id] ||= { open: false, rating: "", comment: "", busy: false });

async function propose(f, { question, answer, sources, from, runId }) {
  f.busy = true;
  f.res = null;
  update();
  try {
    const res = await backend.ProposeFeedback({
      rating: f.rating,
      comment: f.comment.trim(),
      question: question || "",
      answer: answer || "",
      kbs: (sources || []).filter((s) => s.kind === "kb").map((s) => s.value),
      skills: (sources || []).filter((s) => s.kind === "skill").map((s) => s.value),
      from,
      run: runId,
    });
    f.res = { ...res, proposals: (res.proposals || []).map((p) => ({ ...p, state: "" })) };
  } catch (e) {
    toast(errMsg(e), "error");
  }
  f.busy = false;
  update();
}

async function apply(p) {
  p.state = "busy";
  update();
  try {
    p.applied = await backend.ApplyFeedback(p);
    p.state = "added";
    toast(
      p.kind === "skill"
        ? `Added to the skill ${p.applied.name}${p.applied.version ? ` (version ${p.applied.version})` : ""}.`
        : `Added to the knowledge base ${p.applied.name}, and indexed.`,
    );
  } catch (e) {
    p.state = "";
    toast(errMsg(e), "error");
  }
  update();
}

const where = (p) =>
  p.kind === "skill"
    ? p.new
      ? `a new project skill “${p.targetName}”`
      : `the skill “${p.targetName}”`
    : p.new
      ? `a new knowledge base “${p.targetName}”`
      : `the knowledge base “${p.targetName}”`;

// the thumbs, beside an answer's Copy button
export function FeedbackButtons({ runId }) {
  const f = fb(runId);
  const pick = (r) => {
    f.rating = f.rating === r && f.open ? "" : r;
    f.open = !!f.rating || f.open;
    update();
  };
  return (
    <span className="afb-thumbs" role="group" aria-label="Feedback on this answer">
      <button
        className={"afb-thumb" + (f.rating === "up" ? " on" : "")}
        aria-pressed={f.rating === "up"}
        title="Good answer: say what to keep doing"
        onClick={() => pick("up")}
      >
        <Icon.thumbUp />
      </button>
      <button
        className={"afb-thumb" + (f.rating === "down" ? " on" : "")}
        aria-pressed={f.rating === "down"}
        title="Not right: say what was wrong, so the knowledge or skill gets corrected"
        onClick={() => pick("down")}
      >
        <Icon.thumbDown />
      </button>
    </span>
  );
}

// the panel under the answer, once a thumb is picked
export function FeedbackPanel(props) {
  const f = fb(props.runId);
  if (!f.open) return null;
  const canPropose = !f.busy && (f.comment.trim() || f.rating === "down");
  return (
    <section className="afb" aria-label="Feedback">
      <label className="afb-label" htmlFor={"afb-" + props.runId}>
        {f.rating === "down"
          ? "What was wrong? What should it know, or do, next time?"
          : "What was right that it should keep doing, or know from now on?"}
      </label>
      <textarea
        id={"afb-" + props.runId}
        rows={3}
        value={f.comment}
        placeholder={
          f.rating === "down"
            ? "e.g. The return window is 30 days since November, not 14. Check the warranty before refunding."
            : "e.g. Always show the order number with the total, as here."
        }
        onChange={(e) => ((f.comment = e.target.value), update())}
      />
      <div className="afb-row">
        <button className="btn btn-sm" disabled={!canPropose} onClick={() => propose(f, props)}>
          {f.busy ? (
            <>
              <span className="spinner" /> Proposing…
            </>
          ) : (
            "Propose changes"
          )}
        </button>
        <span className="muted afb-note">
          One AI request: it proposes facts for a knowledge base and steps for a skill. Nothing changes until
          you add them.
        </span>
        <button className="btn secondary btn-sm" onClick={() => ((f.open = false), update())}>
          Close
        </button>
      </div>
      {f.res && !f.res.proposals.length && <p className="muted">{f.res.note || "Nothing to add."}</p>}
      {f.res?.proposals.map((p, i) => (
        <div
          key={i}
          className={"afb-prop" + (p.state === "added" ? " done" : p.state === "skipped" ? " skipped" : "")}
        >
          <div className="afb-prop-head">
            <span className={"badge " + (p.kind === "skill" ? "badge-info" : "badge-ok")}>
              {p.kind === "skill" ? "How to do · skill" : "What to do · knowledge"}
            </span>
            <span className="muted">to {where(p)}</span>
          </div>
          {p.why && <p className="muted afb-why">{p.why}</p>}
          <input
            aria-label="Title"
            value={p.title}
            disabled={!!p.state}
            onChange={(e) => ((p.title = e.target.value), update())}
          />
          <textarea
            aria-label="What to add"
            rows={Math.min(8, Math.max(2, p.text.split("\n").length))}
            value={p.text}
            disabled={!!p.state}
            onChange={(e) => ((p.text = e.target.value), update())}
          />
          {p.state === "added" ? (
            <p className="afb-done">
              <Icon.check /> Added{p.applied?.version ? ` as version ${p.applied.version}` : ""}
              {p.applied?.file && (
                <>
                  {" "}
                  to <FileLink path={p.applied.file}>{p.applied.file}</FileLink>
                </>
              )}
            </p>
          ) : p.state === "skipped" ? (
            <p className="muted">Skipped.</p>
          ) : (
            <div className="afb-row">
              <button
                className="btn btn-sm"
                disabled={p.state === "busy" || !p.text.trim()}
                onClick={() => apply(p)}
              >
                {p.state === "busy" ? <span className="spinner" /> : null} Add
              </button>
              <button
                className="btn secondary btn-sm"
                disabled={p.state === "busy"}
                onClick={() => ((p.state = "skipped"), update())}
              >
                Skip
              </button>
            </div>
          )}
        </div>
      ))}
    </section>
  );
}
