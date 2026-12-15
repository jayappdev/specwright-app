// Spec workflow › Requirements for the tracks besides Feature: the
// project's baseline requirements (EX- ids, from Discover), each with what
// the open piece of work does to it and the tests that cover it
// (core/trackreqs.go). A feature's own requirements are Requirements.jsx.
import { useEffect } from "react";
import { backend } from "../api/backend.js";
import { S, update, errMsg } from "../store.js";
import { Icon, EmptyState, Skeleton } from "../ui.jsx";
import { FilterChips } from "../Pager.jsx";
import { openPreview } from "../FileLinks.jsx";

const tq = () => (S.treq ||= { folder: "", data: null, error: "", filter: "" });

export async function loadTrackRequirements(folder) {
  const t = tq();
  if (folder !== undefined) t.folder = folder;
  try {
    t.data = await backend.TrackRequirements(t.folder || "");
    t.error = "";
  } catch (e) {
    t.data = null;
    t.error = errMsg(e);
  }
  update();
}

// what the work does to a requirement
const KIND = {
  ADD: ["Added", "badge-ok"],
  CHANGE: ["Changed", "badge-info"],
  REMOVE: ["Removed", "badge-warn"],
  KEEP: ["Kept", ""],
};

const FILTERS = {
  // what the work adds, changes or removes (a requirement it keeps is not)
  touched: (r) => !!r.kind && r.kind !== "KEEP",
  ADD: (r) => r.kind === "ADD",
  CHANGE: (r) => r.kind === "CHANGE",
  REMOVE: (r) => r.kind === "REMOVE",
  KEEP: (r) => r.kind === "KEEP",
  untested: (r) => !r.tests?.length && r.kind !== "REMOVE",
};

function Row({ r }) {
  const [label, cls] = KIND[r.kind] || [];
  const untested = !r.tests?.length && r.kind !== "REMOVE";
  return (
    <li className={"req treq" + (r.kind === "REMOVE" ? " treq-removed" : "")}>
      <div className="req-head">
        <code className="req-id">{r.id}</code>
        {label && <span className={"badge " + cls}>{label}</span>}
        {untested && (
          <span
            className="badge badge-warn"
            title="No test covers it: a change could break it without anyone noticing"
          >
            No test
          </span>
        )}
        {!r.inBaseline && <span className="muted treq-new">new with this work</span>}
      </div>
      <p className="treq-text">{r.text || <span className="muted">No text in the baseline.</span>}</p>
      {(r.units?.length > 0 || r.tests?.length > 0) && (
        <dl className="treq-meta">
          {r.units?.length > 0 && (
            <>
              <dt>Code</dt>
              <dd>
                {r.units.map((u) => (
                  <code key={u}>{u}</code>
                ))}
              </dd>
            </>
          )}
          {r.tests?.length > 0 && (
            <>
              <dt>Tests</dt>
              <dd>
                {r.tests.map((u) => (
                  <code key={u}>{u}</code>
                ))}
              </dd>
            </>
          )}
        </dl>
      )}
    </li>
  );
}

export function TrackRequirements() {
  const t = tq();
  useEffect(() => {
    loadTrackRequirements();
  }, [S.ws?.root, S.wf?.id]);
  const d = t.data;
  if (!d)
    return (
      <section className="view req-view">
        <header className="view-head">
          <h1>Requirements</h1>
        </header>
        {t.error ? <div className="banner error">{t.error}</div> : <Skeleton rows={4} />}
      </section>
    );
  if (!d.baseline?.exists && !d.reqs.length)
    return (
      <section className="view req-view">
        <header className="view-head">
          <h1>Requirements</h1>
        </header>
        <EmptyState
          icon={<Icon.check />}
          title="No baseline yet"
          actions={[["Go to Discover", () => ((S.view = "workflow"), update()), true]]}
        >
          Discover documents what the project does today as requirements. They show here, each with its tests
          and what this piece of work adds, changes, removes or keeps.
        </EmptyState>
      </section>
    );
  const reqs = d.reqs;
  const touched = reqs.filter(FILTERS.touched).length;
  const untested = reqs.filter(FILTERS.untested).length;
  const opts = [
    ["touched", "Touched by this work", touched],
    ["ADD", "Added", reqs.filter(FILTERS.ADD).length],
    ["CHANGE", "Changed", reqs.filter(FILTERS.CHANGE).length],
    ["REMOVE", "Removed", reqs.filter(FILTERS.REMOVE).length],
    ["KEEP", "Kept", reqs.filter(FILTERS.KEEP).length],
    ["untested", "No test", untested],
  ].filter(([, , n]) => n > 0);
  const shown = t.filter && FILTERS[t.filter] ? reqs.filter(FILTERS[t.filter]) : reqs;
  const modules = [];
  for (const r of shown) {
    const m = r.inBaseline ? r.module || "" : "New with this work";
    let g = modules.find((x) => x.name === m);
    if (!g) modules.push((g = { name: m, reqs: [] }));
    g.reqs.push(r);
  }
  return (
    <section className="view req-view">
      <header className="view-head req-top">
        <div>
          <h1>Requirements</h1>
          <p className="muted">
            <button className="link" onClick={() => openPreview(d.source)}>
              {d.source}
            </button>{" "}
            · {reqs.length} requirement{reqs.length === 1 ? "" : "s"}
            {d.work ? ` · ${touched} touched by ${d.work}` : ""}
            {untested ? ` · ${untested} without a test` : ""}
          </p>
        </div>
        <div className="req-acts">
          {d.all?.length > 1 && (
            <select
              aria-label="Which piece of work"
              value={d.folder.split("/").pop()}
              onChange={(e) => loadTrackRequirements(e.target.value)}
            >
              {d.all.map((f) => (
                <option key={f} value={f}>
                  {f}
                </option>
              ))}
            </select>
          )}
          <button
            className="btn secondary"
            onClick={() => loadTrackRequirements()}
            title="Read the files again"
          >
            <Icon.refresh /> Refresh
          </button>
        </div>
      </header>
      <FilterChips
        label="Show"
        value={t.filter}
        total={reqs.length}
        options={opts}
        onChange={(v) => ((t.filter = v), update())}
      />
      {modules.length ? (
        modules.map((g) => (
          <div key={g.name} className="treq-module">
            {g.name && <h2 className="req-h2">{g.name}</h2>}
            <ul className="req-list">
              {g.reqs.map((r) => (
                <Row key={r.id} r={r} />
              ))}
            </ul>
          </div>
        ))
      ) : (
        <p className="muted">None match.</p>
      )}
    </section>
  );
}
