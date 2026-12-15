// What the AI did for an answer, condensed: one line ("Read 2 files,
// loaded 1 skill and used 3 tools ⌃") that opens to the steps, each with
// its icon and title; a step with details opens to them (its input and
// result). Ask AI, the Start page and Chats use it (activity.js words it).
import { useState } from "react";
import { Icon } from "../ui.jsx";
import { summarize } from "../lib/activity.js";
import { Logo } from "../Logo.jsx";

const ICON = {
  skill: Icon.clip,
  read: Icon.file,
  search: Icon.search,
  command: Icon.terminal,
  edit: Icon.pencil,
  web: Icon.link,
  data: Icon.metrics,
  chart: Icon.metrics,
  tool: Icon.tool,
};

// steps: [{ key, kind, title, state: running | ok | failed, note, detail: () => node }]
export function Activity({ steps, defaultOpen = false }) {
  const [open, setOpen] = useState(defaultOpen);
  const [shown, setShown] = useState({});
  if (!steps?.length) return null;
  const running = steps.some((s) => s.state === "running");
  const failed = steps.filter((s) => s.state === "failed").length;
  return (
    <div className={"act" + (open ? " is-open" : "")}>
      <button className="act-sum" aria-expanded={open} onClick={() => setOpen(!open)}>
        {running && <span className="spinner" aria-hidden="true" />}
        <span>
          {summarize(steps)}
          {running ? "…" : ""}
        </span>
        {failed > 0 && <span className="act-bad">{failed} failed</span>}
        <span className="act-chev" aria-hidden="true">
          ›
        </span>
      </button>
      {open && (
        <ul className="act-list">
          {steps.map((s) => {
            const I = ICON[s.kind] || Icon.tool;
            const isOpen = !!shown[s.key];
            return (
              <li key={s.key} className={"act-step" + (s.state === "failed" ? " is-bad" : "")}>
                <div className="act-row">
                  <span className="act-icon" aria-hidden="true">
                    {s.state === "running" ? <span className="spinner" /> : <I />}
                  </span>
                  <span className="act-title">{s.title}</span>
                  {s.note && <span className="act-note">{s.note}</span>}
                  {s.state === "failed" && <span className="act-bad">failed</span>}
                  {s.detail && s.state !== "running" && (
                    <button
                      className={"act-more" + (isOpen ? " on" : "")}
                      aria-expanded={isOpen}
                      aria-label={(isOpen ? "Hide" : "Show") + " the details of " + s.title}
                      onClick={() => setShown({ ...shown, [s.key]: !isOpen })}
                    >
                      ›
                    </button>
                  )}
                </div>
                {isOpen && s.detail && <div className="act-detail">{s.detail()}</div>}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

// the app's mark beside the AI's answers
export function AssistantMark({ size = 28 }) {
  return (
    <span className="ai-mark" aria-hidden="true">
      <Logo size={size} />
    </span>
  );
}

// Choices: answers to pick from (quick replies, follow-up questions),
// one per row with an arrow
export function Choices({ choices, onPick, disabled, label = "Reply" }) {
  if (!choices?.length) return null;
  return (
    <div className="choices" role="group" aria-label={label}>
      {choices.map((x) => (
        <button key={x} className="choice" disabled={disabled} onClick={() => onPick(x)}>
          <span>{x}</span>
          <span className="choice-go" aria-hidden="true">
            →
          </span>
        </button>
      ))}
    </div>
  );
}
