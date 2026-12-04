// A Spec workflow step that runs as a queue (core queue.go; design
// 2026-12-03 §4): Implement runs one task per run, each given only the
// task and what it links to. Each task's state (queued, running, review,
// done, failed, waived) is kept in the feature's trace.json; the phase is
// approved here once every task is done or waived.
import { useEffect, useState } from "react";
import { backend } from "../backend.js";
import { S, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { askText } from "../Dialog.jsx";
import { ago } from "../time.js";

const STATE = {
  queued: ["Queued", ""],
  running: ["Running", "badge-info"],
  review: ["Review", "badge-warn"],
  done: ["Done", "badge-ok"],
  failed: ["Failed", "badge-warn"],
  waived: ["Waived", ""],
};
const MODES = [
  [
    "item",
    "Each task",
    "Every task's run waits for your approval: approve it, or request changes to redo it.",
  ],
  ["batch", "Batch", "Tasks run one after another; you accept or redo them afterwards."],
  ["auto", "Auto", "A task is done when its run ticks it in tasks.md; otherwise it waits for you."],
];

export function StepQueue({ step }) {
  const [v, setV] = useState(null);
  const [busy, setBusy] = useState(false);
  const load = () =>
    backend
      .StepQueue?.(step.id)
      .then(setV)
      .catch(() => setV(null));
  useEffect(() => {
    load();
  }, [step.id, step.status, step.lastRun, S.ws?.root]);
  // while it runs, the tasks' states change between step events
  useEffect(() => {
    if (!v?.running) return;
    const t = setInterval(load, 1500);
    return () => clearInterval(t);
  }, [v?.running, step.id]);
  if (!v?.supported) return null;
  const act = async (fn, ok) => {
    setBusy(true);
    try {
      const r = await fn();
      if (r && r.step) setV(r);
      else await load();
      if (ok) toast(ok);
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      setBusy(false);
    }
  };
  const setQueue = (on, mode) => act(() => backend.SetStepQueue(step.id, on, mode || v.mode));
  const item = async (id, action) => {
    let note = "";
    if (action === "redo") {
      note = await askText(`Redo ${id}: what should change?`, {
        placeholder: "e.g. use a ticker, not a loop",
        ok: "Queue it again",
      });
      if (note == null) return;
    }
    if (action === "waive") {
      note = await askText(`Waive ${id}: why is it left out?`, {
        placeholder: "e.g. moved to the next release",
        ok: "Waive",
      });
      if (!note?.trim()) return;
    }
    act(() => backend.QueueItemAction(step.id, id, action, note));
  };
  const counts = {};
  for (const x of v.items) counts[x.state] = (counts[x.state] || 0) + 1;
  return (
    <div className={"card sq" + (v.on ? " is-on" : "")}>
      <div className="card-head">
        <span className="card-index">
          <Icon.workflow />
        </span>
        <h3>One task per run</h3>
        <label className="sq-switch">
          <input
            type="checkbox"
            checked={v.on}
            disabled={busy || v.running}
            onChange={(e) => setQueue(e.target.checked)}
          />{" "}
          {v.on ? "On" : "Off"}
        </label>
      </div>
      <p className="muted sq-intro">
        Instead of one run over all of tasks.md, each task runs on its own and is given only the task, its
        requirements and its design elements (from the feature's index). The phase is approved only when every
        task is done or waived.
      </p>
      {v.error && <p className="muted">{v.error}</p>}
      {v.on && (
        <>
          <div className="sq-modes" role="radiogroup" aria-label="Review">
            {MODES.map(([k, l, d]) => (
              <label key={k} className={"sq-mode" + (v.mode === k ? " on" : "")} title={d}>
                <input
                  type="radio"
                  name="sq-mode"
                  checked={v.mode === k}
                  disabled={busy || v.running}
                  onChange={() => setQueue(true, k)}
                />{" "}
                {l}
              </label>
            ))}
            <small className="muted">{MODES.find(([k]) => k === v.mode)?.[2]}</small>
          </div>
          <div className="sq-bar">
            <span className="muted">
              {v.items.length} tasks · {counts.done || 0} done · {counts.review || 0} to review
              {counts.failed ? ` · ${counts.failed} failed` : ""}
              {counts.waived ? ` · ${counts.waived} waived` : ""} · {v.open} open
            </span>
            <span className="grow" />
            {v.running ? (
              <button
                className="btn secondary btn-sm"
                disabled={busy || v.stopping}
                onClick={() => act(() => backend.StopQueue(step.id), "The queue stops after this task.")}
              >
                {v.stopping ? "Stopping after this task…" : "Stop after this task"}
              </button>
            ) : (
              <>
                <button
                  className="btn primary btn-sm"
                  disabled={busy || !v.items.some((x) => x.state === "queued") || v.approved}
                  onClick={() => act(() => backend.RunQueue(step.id), "The queue is running.")}
                >
                  <Icon.run /> Run the queue
                </button>
                <button
                  className="btn secondary btn-sm"
                  disabled={busy || !v.complete || v.approved}
                  title={v.complete ? "Every task is done or waived" : `${v.open} still open`}
                  onClick={() => act(() => backend.ApproveQueue(step.id), "Implement approved.")}
                >
                  <Icon.check /> {v.approved ? "Approved" : "Approve the phase"}
                </button>
              </>
            )}
          </div>
          <ul className="sq-list">
            {v.items.map((x) => {
              const [l, cls] = STATE[x.state] || [x.state, ""];
              const open = !["done", "waived"].includes(x.state);
              return (
                <li
                  key={x.id}
                  className={"sq-item sq-" + x.state + (v.current === x.id ? " is-current" : "")}
                >
                  <code className="req-id">{x.id}</code>
                  <span className={"badge " + cls}>
                    {x.state === "running" && <span className="spinner" />} {l}
                  </span>
                  <span className="sq-text" title={x.text}>
                    {x.text}
                    {x.links?.length > 0 && <span className="muted"> · {x.links.join(" ")}</span>}
                    {x.note && <small className="sq-note"> {x.note}</small>}
                  </span>
                  <span className="sq-meta muted">
                    {x.runs > 1 ? `${x.runs} runs · ` : ""}
                    {x.at && x.state !== "queued" ? ago(x.at) : ""}
                  </span>
                  <span className="sq-acts">
                    {x.state === "review" && !x.note?.startsWith("waiting") && (
                      <button
                        className="btn secondary btn-sm"
                        disabled={busy}
                        onClick={() => item(x.id, "accept")}
                      >
                        Accept
                      </button>
                    )}
                    {["review", "failed", "done"].includes(x.state) && (
                      <button
                        className="btn secondary btn-sm"
                        disabled={busy || v.running}
                        onClick={() => item(x.id, "redo")}
                      >
                        Redo…
                      </button>
                    )}
                    {open && x.state !== "running" && (
                      <button
                        className="btn secondary btn-sm"
                        disabled={busy}
                        onClick={() => item(x.id, "waive")}
                      >
                        Waive…
                      </button>
                    )}
                    {x.state === "waived" && (
                      <button
                        className="btn secondary btn-sm"
                        disabled={busy}
                        onClick={() => item(x.id, "reopen")}
                      >
                        Reopen
                      </button>
                    )}
                  </span>
                </li>
              );
            })}
          </ul>
          {!v.items.length && <p className="muted">No tasks yet: run Tasks first.</p>}
        </>
      )}
    </div>
  );
}
