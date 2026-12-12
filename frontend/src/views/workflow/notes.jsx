import { useEffect } from "react";
import { backend } from "../../backend.js";
import { S, update, toast, errMsg } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { loadChangeReport } from "../ChangeReport.jsx";
import { loadCodeMap } from "../CodeMap.jsx";
import { nextIteration, trackOf } from "./tracks.jsx";

// Autopilot (core/autopilot.go): the steps that only read the code and
// write documents run without stopping, and each approved step starts the
// next; it still stops for approval at every step that changes code
export function AutopilotSwitch({ wf }) {
  return (
    <label
      className="wf-autopilot"
      title="Discover, Root cause, Inventory and Map run without stopping, and the next step starts once one is approved. Every step that changes code or tests, and the last check, still waits for your approval."
    >
      <input
        type="checkbox"
        checked={!!wf.autopilot}
        onChange={async (e) => {
          try {
            S.wf = await backend.SetAutopilot(e.target.checked);
            update();
          } catch (err) {
            toast(errMsg(err), "error");
          }
        }}
      />
      Autopilot
    </label>
  );
}

// Discover's code map in short (the whole of it is on the Code map tab):
// how many units it indexed, and the links that lead nowhere
export function CodeMapNote({ wf }) {
  const statuses = wf.steps.map((x) => x.status).join();
  useEffect(() => {
    loadCodeMap();
  }, [wf.id, statuses]);
  const m = S.codeMap?.map;
  if (!m?.exists) return null;
  const bad = m.problems.length;
  return (
    <div className={"banner wf-impact" + (bad ? " warn" : "")}>
      {bad ? <Icon.warn /> : <Icon.info />}
      <span>
        <b>Code map:</b> {m.modules.length} modules, {m.units.length} code units, {m.glossary.length} glossary
        terms.
        {bad > 0 && (
          <>
            {" "}
            <b>
              {bad} link{bad === 1 ? "" : "s"} lead nowhere
            </b>
            : fix them before the next step.
          </>
        )}
      </span>
      <button
        className="link"
        style={{ marginLeft: "auto" }}
        onClick={() => ((S.view = "codemap"), update())}
      >
        Open the code map
      </button>
    </div>
  );
}

// the impact map, in short, on the steps after the plan (the whole of it
// is on the Change report tab)
const IMPACT_STEPS = ["implement", "verify", "plan"];
export function ImpactNote({ wf, st }) {
  const statuses = wf.steps.map((x) => x.status).join();
  useEffect(() => {
    loadChangeReport("");
  }, [wf.id, statuses]);
  const w = S.changeReport?.work;
  const im = w?.impact;
  if (!im || !IMPACT_STEPS.includes(st.id)) return null;
  const n = (k) => im.requirements?.filter((r) => r.kind === k).length || 0;
  return (
    <div className={"banner wf-impact" + (w.untested ? " warn" : "")}>
      {w.untested ? <Icon.warn /> : <Icon.info />}
      <span>
        <b>Impact:</b> {n("ADD")} added, {n("CHANGE")} changed, {n("REMOVE")} removed, {n("KEEP")} kept;{" "}
        {im.files?.length || 0} files.
        {w.untested > 0 && (
          <>
            {" "}
            <b>
              {w.untested} kept requirement{w.untested === 1 ? " has" : "s have"} no test
            </b>
            : write {w.untested === 1 ? "it" : "them"} first.
          </>
        )}
      </span>
      <button className="link" style={{ marginLeft: "auto" }} onClick={() => ((S.view = "report"), update())}>
        Open the impact map
      </button>
    </div>
  );
}

// what comes after the last step: the next slice (sliced tracks), or the
// next bug, change or iteration
export function NextActions({ wf, link }) {
  const t = trackOf(wf);
  const cls = link ? "link" : "btn secondary";
  const p = S.slices,
    fix = p?.why === "fix" ? p.work : null,
    allSliced = t.slices && p && p.left === 0 && !fix;
  return (
    <>
      {t.slices && (
        <button
          className={link ? "link" : "btn primary"}
          style={link ? { marginLeft: "auto" } : undefined}
          title={
            allSliced
              ? "Every slice in slices.md is done: start the next change"
              : fix
                ? `S${fix.n} failed its check: Next slice fixes it before going on`
                : "The next slice and its check go back to pending"
          }
          disabled={allSliced}
          onClick={() => backend.NextSlice().catch((e) => toast(errMsg(e), "error"))}
        >
          {allSliced
            ? "All slices done"
            : fix
              ? `Fix slice S${fix.n}`
              : p?.next
                ? `Next slice: S${p.next.n} (${p.left} left)`
                : "Next slice"}
        </button>
      )}
      <button
        className={cls}
        style={link && !t.slices ? { marginLeft: "auto" } : undefined}
        onClick={() => nextIteration(wf)}
      >
        {t.next === "iteration" ? "Start next iteration" : `Start the next ${t.next}`}
      </button>
    </>
  );
}

// SliceCount: how many slices of the change are done and left, and the
// next one (Modernize, Migrate; from Plan slices on)
export function SliceCount() {
  const p = S.slices;
  if (!p?.slices?.length) return null;
  const n = p.slices.length,
    unchecked = p.done - p.passed,
    fix = p.why === "fix" ? p.work : null;
  return (
    <div className={"banner slice-count" + (p.left === 0 ? " all-done" : "")}>
      <div className="slice-count-text">
        {fix && (
          <>
            <b style={{ color: "var(--warn)" }}>
              S{fix.n} {fix.name} failed its check ({fix.check}).
            </b>{" "}
            Next slice fixes it before going on.{" "}
          </>
        )}
        {p.left === 0 && !fix ? (
          <>
            <b>All {n} slices done.</b> Start the next change when you are ready.
          </>
        ) : (
          <>
            <b>
              Slices: {p.done} of {n} done · {p.left} left
            </b>
            {unchecked > 0 && <span className="muted"> ({unchecked} not verified yet)</span>}
            {p.next && (
              <>
                {" "}
                · next: <b>S{p.next.n}</b> {p.next.name}
              </>
            )}
          </>
        )}
        <span className="muted"> · {p.folder}/slices.md</span>
      </div>
      <SliceLoopControl p={p} />
      <div
        className="dz-bar"
        style={{ flex: "none", width: "100%", height: 8 }}
        aria-label={`${p.done} of ${n} slices done`}
      >
        <span className="dz-bar-ok" style={{ width: `${(100 * p.passed) / n}%` }} />
        <span className="dz-bar-wait" style={{ width: `${(100 * unchecked) / n}%` }} />
      </div>
    </div>
  );
}

// SliceLoopControl: Run all slices (core/sliceloop.go): Next slice and its
// check, slice after slice, without stopping for approval; a failed check
// is fixed (twice at most) before going on
function SliceLoopControl({ p }) {
  const wf = S.wf;
  if (!wf || (!p.work && !wf.sliceLoop)) return null;
  const set = (call) =>
    call()
      .then((w) => {
        if (w) S.wf = w;
        update();
      })
      .catch((e) => toast(errMsg(e), "error"));
  return (
    <div className="row-actions" style={{ marginTop: 4 }}>
      {wf.sliceLoop ? (
        <>
          <span className="muted">
            Running all slices: each slice and its check run without stopping for approval, until every slice
            passes.
          </span>
          <button
            className="btn secondary"
            title="The step under way finishes and waits for your approval; nothing starts after it"
            onClick={() => set(backend.StopSliceLoop)}
          >
            Stop after this step
          </button>
        </>
      ) : (
        <>
          <button
            className="btn primary"
            title="Run Next slice and its check, slice after slice, without stopping for approval. A failed check is fixed up to twice; it stops on a failure, open questions or the budget."
            onClick={() => set(backend.RunAllSlices)}
          >
            Run all slices ({p.left + (p.why === "fix" ? 1 : 0)} to go)
          </button>
          <span className="muted">without stopping for approval</span>
        </>
      )}
    </div>
  );
}
