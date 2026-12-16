// Questions for you, as cards: one look wherever the app asks (the flow
// wizard's clarify step, an agent's or a flow step's questions, a spec
// step's open questions). The callers keep their own answers and wording;
// these parts only draw them, so every question reads the same way.
import { Icon } from "../ui.jsx";

// QuestionsHead: what the questions are for, and how far you are.
export function QuestionsHead({ title, sub, filled, total, suggest, suggestLabel = "Use the suggestions" }) {
  return (
    <header className="qa-head">
      <div>
        <h3>{title}</h3>
        {sub && <p className="muted">{sub}</p>}
      </div>
      {total > 0 && (
        <div className="qa-progress">
          <span>
            {filled} of {total} answered
          </span>
          <span className="qa-meter" aria-hidden="true">
            <i style={{ width: `${(100 * filled) / total}%` }} />
          </span>
          {suggest && (
            <button type="button" className="link" onClick={suggest}>
              {suggestLabel}
            </button>
          )}
        </div>
      )}
    </header>
  );
}

// QuestionCard: the number (a tick once answered), the question, a line of
// details, why it is asked, the answer, and what happens if you skip it.
export function QuestionCard({ n, text, done, meta, why, assume, children }) {
  return (
    <article className={"qa-card" + (done ? " done" : "")}>
      <div className="qa-card-head">
        <span className="qa-num" aria-hidden="true">
          {done ? <Icon.check /> : n}
        </span>
        <div className="qa-card-title">
          <div className="qa-q">{text}</div>
          {meta && <div className="qa-meta">{meta}</div>}
        </div>
      </div>
      {why && <p className="qa-why">{why}</p>}
      {children}
      {!done && assume && <p className="qa-assume">{assume}</p>}
    </article>
  );
}

// AnswerTiles: the answers as tiles, one to pick (radio) or any (checkbox),
// with a tag such as Suggested on some, and a tile to write your own.
// other is { value, on, set(text) } when your own answer is allowed.
export function AnswerTiles({ label, options, picked, pick, multiple, yesno, tag, tagLabel, other }) {
  const isOn = (o) => picked.includes(o);
  return (
    <div
      className={"qa-opts" + (yesno ? " yesno" : "")}
      role={multiple ? "group" : "radiogroup"}
      aria-label={label}
    >
      {options.map((o) =>
        multiple ? (
          <label key={o} className={"qa-opt" + (isOn(o) ? " on" : "")}>
            <input type="checkbox" className="qa-check" checked={isOn(o)} onChange={() => pick(o)} />
            <span className="qa-opt-text">{o}</span>
            {tag?.(o) && <span className="qa-tag">{tagLabel}</span>}
          </label>
        ) : (
          <button
            key={o}
            type="button"
            role="radio"
            aria-checked={isOn(o)}
            className={"qa-opt" + (isOn(o) ? " on" : "")}
            onClick={() => pick(o)}
          >
            <span className="qa-radio" aria-hidden="true" />
            <span className="qa-opt-text">{o}</span>
            {tag?.(o) && <span className="qa-tag">{tagLabel}</span>}
          </button>
        ),
      )}
      {other && (
        <label className={"qa-opt qa-opt-other" + (other.on ? " on" : "")}>
          {multiple ? (
            <input type="checkbox" className="qa-check" checked={other.on} onChange={() => other.toggle()} />
          ) : (
            <span className="qa-radio" aria-hidden="true" />
          )}
          <input
            value={other.value}
            placeholder="Something else…"
            aria-label={`Another answer to: ${label}`}
            onChange={(e) => other.set(e.target.value)}
          />
        </label>
      )}
    </div>
  );
}

// TextAnswer: an answer in your own words, with the suggestion one click away.
export function TextAnswer({ label, value, set, placeholder, suggestion }) {
  return (
    <div className="qa-text-answer">
      <textarea
        rows={2}
        value={value}
        aria-label={label}
        placeholder={placeholder || (suggestion ? `e.g. ${suggestion}` : "Your answer")}
        onChange={(e) => set(e.target.value)}
      />
      {suggestion && !value.trim() && (
        <button type="button" className="link" onClick={() => set(suggestion)}>
          Use the suggestion
        </button>
      )}
    </div>
  );
}
