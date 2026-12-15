import { useEffect } from "react";
import { backend } from "../../api/backend.js";
import { S, update, toast, errMsg, loadSlices } from "../../store.js";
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
      <button className="link u-ml-auto" onClick={() => ((S.view = "codemap"), update())}>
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
      <button className="link u-ml-auto" onClick={() => ((S.view = "report"), update())}>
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
      {fix && (
        <button
          className={cls}
          title={`Set S${fix.n} aside to revisit later and go on to the next slice`}
          onClick={() =>
            backend
              .SetSliceAside(fix.n, true)
              .then(() => backend.NextSlice())
              .then(loadSlices)
              .catch((e) => toast(errMsg(e), "error"))
          }
        >
          {p.next ? `Skip to S${p.next.n}, revisit S${fix.n} later` : `Set S${fix.n} aside`}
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
    aside = p.aside || [],
    unchecked = p.done - p.passed - aside.filter((s) => s.done).length,
    fix = p.why === "fix" ? p.work : null;
  return (
    <div className={"banner slice-count" + (p.left === 0 && !fix && !aside.length ? " all-done" : "")}>
      <div className="slice-count-text">
        {fix && (
          <>
            <b className="u-text-warn">
              S{fix.n} {fix.name} failed its check ({fix.check}).
            </b>{" "}
            Next slice fixes it before going on, or{" "}
            <button className="link" onClick={() => setAside(fix.n, true)}>
              set it aside to revisit later
            </button>
            .{" "}
          </>
        )}
        {p.left === 0 && !fix ? (
          aside.length ? (
            <>
              <b>Every slice is done; {aside.length} set aside to revisit.</b>
            </>
          ) : (
            <>
              <b>All {n} slices done.</b> Start the next change when you are ready.
            </>
          )
        ) : (
          <>
            <b>
              Slices: {p.done} of {n} done · {p.left} left
            </b>
            {unchecked > 0 && <span className="muted"> ({unchecked} not verified yet)</span>}
            {aside.length > 0 && <span className="u-text-warn"> · {aside.length} set aside</span>}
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
      {aside.length > 0 && <SlicesAside aside={aside} />}
      <SliceLoopControl p={p} />
      <div
        className="dz-bar"
        style={{ flex: "none", width: "100%", height: 8 }}
        aria-label={`${p.done} of ${n} slices done`}
      >
        <span className="dz-bar-ok" style={{ width: `${(100 * p.passed) / n}%` }} />
        <span className="dz-bar-wait" style={{ width: `${(100 * unchecked) / n}%` }} />
        <span style={{ width: `${(100 * aside.length) / n}%`, background: "var(--warn)" }} />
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
    <div className="row-actions u-mt4">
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
      <label
        className="muted"
        title="Off unless you turn it on. While Run all slices runs, its steps run the build check's own commands and read-only git commands (status, log, diff, show…) without asking you. Any other command still asks."
      >
        <input
          type="checkbox"
          checked={!!wf.sliceCommands}
          onChange={(e) => set(() => backend.SetSliceCommands(e.target.checked))}
        />{" "}
        Run the build check's commands and read-only git without asking
      </label>
    </div>
  );
}

// setAside sets slice n's failed check aside to revisit later, or takes it
// back (n 0: every slice set aside) so Next slice fixes it next
function setAside(n, aside) {
  backend
    .SetSliceAside(n, aside)
    .then((p) => {
      S.slices = p?.slices?.length ? p : null;
      update();
    })
    .catch((e) => toast(errMsg(e), "error"));
}

// SlicesAside: the failed slices set aside to revisit (core/slices.go)
function SlicesAside({ aside }) {
  return (
    <div className="slices-aside">
      <b>Set aside to revisit</b>{" "}
      <span className="muted">(their check failed; the slices after them went on)</span>
      <ul style={{ margin: "4px 0", paddingLeft: 18 }}>
        {aside.map((s) => (
          <li key={s.n}>
            <b>S{s.n}</b> {s.name} <span className="muted">· {s.check}</span>{" "}
            <button className="link" title="Next slice fixes it next" onClick={() => setAside(s.n, false)}>
              Revisit
            </button>
          </li>
        ))}
      </ul>
      {aside.length > 1 && (
        <button
          className="btn secondary"
          title="Next slice (or Run all slices) fixes them one by one, first to last"
          onClick={() => setAside(0, false)}
        >
          Revisit all {aside.length}
        </button>
      )}
    </div>
  );
}
