// A tracked Spec workflow step's items (core queue.go; design 2026-12-03
// §3.4, §9a): Clarify, Plan and Tasks track the requirements (a check on
// the documents decides each); Implement tracks the tasks (done when a run
// reports them verified and you accept them). The step runs as it always
// did; its approval waits until every item is done or waived. Open items
// can be run apart: together, per requirement, or one per item.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, toast, errMsg, approverName } from "../store.js";
import { Icon } from "../ui.jsx";
import { askText } from "../Dialog.jsx";
import { ago } from "../lib/time.js";

const STATE = {
  queued: ["Open", ""],
  running: ["Running", "badge-info"],
  review: ["Review", "badge-warn"],
  done: ["Done", "badge-ok"],
  failed: ["Failed", "badge-warn"],
  waived: ["Waived", ""],
};
const WHAT = {
  clarify: "Each requirement is done when its EARS check finds no error.",
  plan: "Each requirement is done when a design element (DES-###) satisfies it.",
  tasks: "Each requirement is done when it has a task and a test task.",
  implement:
    "Each task is done when a run reports it verified (its build and tests passed) and you accept it.",
  verify: "Each requirement is done when a run reports its tests ran and passed.",
};
const RUNS = [
  ["together", "Together", "One run for every open item"],
  ["requirement", "Per requirement", "One run per requirement and its tasks"],
  ["item", "One per item", "One run per item: the most careful, about 2.4× the cost"],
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
  // while its runs go on, the items change between step events
  useEffect(() => {
    if (!v?.running && step.status !== "running") return;
    const t = setInterval(load, 1500);
    return () => clearInterval(t);
  }, [v?.running, step.status, step.id]);
  if (!v?.tracked || !v.items.length) return null;
  const tasks = v.kind === "task";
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
  const settings = (runs, auto) => act(() => backend.SetStepQueue(step.id, runs, auto));
  const item = async (id, action) => {
    let note = "";
    if (action === "redo") {
      note = await askText(`Redo ${id}: what should change?`, {
        placeholder: "e.g. use a ticker, not a loop",
        ok: "Open it again",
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
  const open = (counts.queued || 0) + (counts.failed || 0);
  const runs = RUNS.filter(([k]) => tasks || k !== "requirement");
  return (
    <div className="card sq is-on">
      <div className="card-head">
        <span className="card-index">
          <Icon.check />
        </span>
        <h3>
          {tasks ? "Tasks" : "Requirements"} · {v.items.length - v.open} of {v.items.length} done
        </h3>
        {v.approved && <span className="badge badge-ok">approved</span>}
      </div>
      <p className="muted sq-intro">
        {WHAT[step.id]} The step is approved only when every {tasks ? "task" : "requirement"} is done or
        waived.
      </p>
      {v.error && <p className="muted">{v.error}</p>}
      <div className="sq-bar">
        <span className="muted">
          {counts.done || 0} done · {open} open
          {counts.review ? ` · ${counts.review} to review` : ""}
          {counts.waived ? ` · ${counts.waived} waived` : ""}
        </span>
        <span className="grow" />
        {v.running ? (
          <button
            className="btn secondary btn-sm"
            disabled={busy || v.stopping}
            onClick={() => act(() => backend.StopQueue(step.id), "They stop after this run.")}
          >
            {v.stopping ? "Stopping after this run…" : "Stop after this run"}
          </button>
        ) : (
          <>
            <label className="sq-runs" title="How open items run apart from the step's own run">
              Open items run{" "}
              <select
                value={v.runs}
                disabled={busy}
                onChange={(e) => settings(e.target.value, v.auto)}
                aria-label="How open items run"
              >
                {runs.map(([k, l, d]) => (
                  <option key={k} value={k} title={d}>
                    {l}
                  </option>
                ))}
              </select>
            </label>
            {tasks && (
              <label className="sq-auto" title="Tasks a run reports verified are done without your review">
                <input
                  type="checkbox"
                  checked={v.auto}
                  disabled={busy}
                  onChange={(e) => settings(v.runs, e.target.checked)}
                />{" "}
                Accept verified tasks
              </label>
            )}
            {tasks && v.runs !== "together" && (
              <label
                className="sq-runs"
                title="How many runs of open [P] tasks may go side by side; tasks not marked [P] always run alone"
              >
                At once{" "}
                <select
                  value={v.parallel || 1}
                  disabled={busy}
                  aria-label="Runs of [P] tasks at once"
                  onChange={(e) => act(() => backend.SetQueueParallel(step.id, +e.target.value))}
                >
                  {[1, 2, 3, 4].map((n) => (
                    <option key={n} value={n}>
                      {n}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <label
              className="sq-cap"
              title="What a run of open items may spend per item (a run of three gets three times); empty: the step's budget only"
            >
              Cap per item $
              <input
                type="number"
                min="0"
                step="0.05"
                defaultValue={v.itemUsd || ""}
                key={"cap" + (v.itemUsd || 0)}
                placeholder="none"
                disabled={busy}
                aria-label="Cost cap per item, in dollars"
                onBlur={(e) => {
                  const usd = +e.target.value || 0;
                  if (usd !== (v.itemUsd || 0))
                    act(() => backend.SetItemBudget(step.id, usd, v.itemTokens || 0));
                }}
              />
            </label>
            <button
              className="btn secondary btn-sm"
              disabled={
                busy || !v.items.some((x) => x.state === "queued") || v.approved || step.status === "running"
              }
              title="Run only the open items, with their context; the rest stays as it is"
              onClick={() => act(() => backend.RunQueue(step.id), "The open items are running.")}
            >
              <Icon.run /> Run open items
            </button>
            <button
              className="btn primary btn-sm"
              disabled={busy || !v.complete || v.approved || step.status === "running"}
              title={v.complete ? "Every item is done or waived" : `${v.open} still open`}
              onClick={() =>
                act(
                  () => backend.ApproveQueue(step.id, approverName(step.id)),
                  `${step.title} approved by ${approverName(step.id)}.`,
                )
              }
            >
              <Icon.check /> {v.approved ? "Approved" : "Approve the phase"}
            </button>
          </>
        )}
      </div>
      <ul className="sq-list">
        {v.items.map((x) => {
          const [l, cls] = STATE[x.state] || [x.state, ""];
          const closed = x.state === "done" || x.state === "waived";
          return (
            <li
              key={x.id}
              className={"sq-item sq-" + x.state + (v.current?.includes(x.id) ? " is-current" : "")}
            >
              <code className="req-id">{x.id}</code>
              {x.p && (
                <span className="badge" title="Marked [P]: may run alongside other [P] tasks">
                  P
                </span>
              )}
              <span className={"badge " + cls} title={x.by ? "by " + x.by : undefined}>
                {x.state === "running" && <span className="spinner" />} {l}
                {x.verified && " ✓"}
              </span>
              <span className="sq-text" title={[x.text, x.evidence].filter(Boolean).join("\n")}>
                {x.text}
                {tasks && x.links?.length > 0 && <span className="muted"> · {x.links.join(" ")}</span>}
                {(x.note || x.evidence) && (
                  <small className="sq-note"> {[x.note, x.evidence].filter(Boolean).join(" · ")}</small>
                )}
              </span>
              <span className="sq-meta muted">
                {x.runs > 1 ? `${x.runs} runs · ` : ""}
                {x.at && x.state !== "queued" ? ago(x.at) : ""}
              </span>
              <span className="sq-acts">
                {v.reports && x.state === "review" && (
                  <button
                    className="btn secondary btn-sm"
                    disabled={busy}
                    onClick={() => item(x.id, "accept")}
                  >
                    Accept
                  </button>
                )}
                {x.state !== "running" && x.state !== "waived" && (
                  <button
                    className="btn secondary btn-sm"
                    disabled={busy || v.running}
                    onClick={() => item(x.id, "redo")}
                  >
                    Redo…
                  </button>
                )}
                {!closed && x.state !== "running" && (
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
    </div>
  );
}
