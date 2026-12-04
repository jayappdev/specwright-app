// Spec workflow › Requirements: a feature's requirements in EARS, each with
// what FlowWright's EARS check found (core specindex.go, internal/trace),
// and the feature's documents as the AI reads them: by section, through
// spec_index, with what the last step runs read against the whole.
// docs/design/2026-12-03-spec-traceability.md (M1).
import { useEffect } from "react";
import { backend } from "../backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon, EmptyState } from "../ui.jsx";
import { FilterChips } from "../Pager.jsx";
import { NeedWorkspace } from "./Wizard.jsx";
import { ago } from "../time.js";

const rq = () => (S.req ||= { feature: "", report: null, error: "", filter: "" });

const PATTERNS = {
  ubiquitous: "Ubiquitous",
  event: "Event",
  state: "State",
  optional: "Optional",
  unwanted: "Unwanted",
  complex: "Complex",
};

export async function loadRequirements(feature) {
  const r = rq();
  if (feature !== undefined) r.feature = feature;
  try {
    r.report = await backend.SpecRequirements(r.feature || "");
    r.error = "";
  } catch (e) {
    r.report = null;
    r.error = errMsg(e);
  }
  update();
}

const kFmt = (n) => (n >= 1000 ? (n / 1000).toFixed(1) + "k" : String(n || 0));

// the EARS keywords stand out
const KW = /\b(WHERE|WHILE|WHEN|IF|THEN|WITHIN|THE [A-Z][A-Z0-9 -]*? SHALL(?: NOT)?)\b/g;
function EarsText({ text }) {
  const parts = [];
  let last = 0;
  for (const m of text.matchAll(KW)) {
    if (m.index > last) parts.push(text.slice(last, m.index));
    parts.push(
      <b key={m.index} className="ears-kw">
        {m[0]}
      </b>,
    );
    last = m.index + m[0].length;
  }
  parts.push(text.slice(last));
  return <span className="ears-text">{parts}</span>;
}

async function fixCase(ids) {
  const r = rq();
  try {
    r.report = await backend.FixRequirementCase(r.report.feature.name, ids);
    toast(ids.length === 1 ? `Capitalised ${ids[0]}'s keywords.` : "Capitalised the keywords.");
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

function Item({ it }) {
  const fs = it.ears?.findings || [];
  const gone = !!it.removed;
  return (
    <li
      className={"req" + (gone ? " is-gone" : "") + (fs.some((f) => f.level === "error") ? " has-error" : "")}
    >
      <div className="req-head">
        <code className="req-id">{it.id}</code>
        {it.kind === "requirement" && !gone && (
          <span className={"badge" + (it.pattern ? "" : " badge-warn")}>
            {PATTERNS[it.pattern] || "No EARS pattern"}
          </span>
        )}
        {gone && <span className="badge">removed {ago(it.removed)}</span>}
        {!gone && it.changed && (
          <span className="muted req-when" title={new Date(it.changed).toLocaleString()}>
            changed {ago(it.changed)}
          </span>
        )}
      </div>
      <p className="req-text">{it.kind === "requirement" ? <EarsText text={it.text} /> : it.text}</p>
      {fs.length > 0 && (
        <ul className="req-findings">
          {fs.map((f, i) => (
            <li key={i} className={"req-f req-f-" + f.level}>
              {f.level === "error" ? <Icon.warn /> : <Icon.info />}
              <span>{f.message}</span>
              {f.code === "case" && (
                <button className="btn secondary btn-sm" onClick={() => fixCase([it.id])} title={f.fix}>
                  Capitalise
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
    </li>
  );
}

export function Requirements() {
  const r = rq();
  useEffect(() => {
    if (S.ws) loadRequirements();
  }, [S.ws?.root]);
  if (!S.ws) return <NeedWorkspace what="requirements" />;
  const rep = r.report;
  if (!rep) {
    return (
      <section className="view req-view">
        <header className="view-head">
          <h1>Requirements</h1>
        </header>
        {r.error ? (
          <EmptyState
            icon={<Icon.workflow />}
            title="No feature yet"
            actions={[["Run the Spec workflow", () => ((S.view = "workflow"), update()), true]]}
          >
            {r.error} Specify writes the feature's requirements in EARS; they show here, each with what the
            EARS check found.
          </EmptyState>
        ) : (
          <p className="muted">Loading…</p>
        )}
      </section>
    );
  }
  const reqs = rep.items.filter((x) => x.kind === "requirement");
  const crit = rep.items.filter((x) => x.kind === "criterion");
  const live = reqs.filter((x) => !x.removed);
  const bad = live.filter((x) => x.ears?.findings?.length);
  const caseIds = live.filter((x) => x.ears?.findings?.some((f) => f.code === "case")).map((x) => x.id);
  const count = (fn) => live.filter(fn).length;
  const opts = [
    ["problems", "With problems", bad.length],
    ...Object.entries(PATTERNS).map(([k, l]) => [k, l, count((x) => x.pattern === k)]),
    ["none", "No pattern", count((x) => !x.pattern)],
    ["removed", "Removed", reqs.length - live.length],
  ];
  const shown = reqs.filter((x) =>
    !r.filter
      ? !x.removed
      : r.filter === "removed"
        ? x.removed
        : !x.removed &&
          (r.filter === "problems"
            ? x.ears?.findings?.length
            : r.filter === "none"
              ? !x.pattern
              : x.pattern === r.filter),
  );
  return (
    <section className="view req-view">
      <header className="view-head req-top">
        <div>
          <h1>Requirements</h1>
          <p className="muted">
            {rep.feature.dir} · {live.length} requirement{live.length === 1 ? "" : "s"} in EARS
            {rep.system ? ` · THE ${rep.system}` : ""} ·{" "}
            {bad.length ? `${bad.length} with problems` : "no problems"}
          </p>
        </div>
        <div className="req-acts">
          {rep.features.length > 1 && (
            <select
              aria-label="Feature"
              value={rep.feature.name}
              onChange={(e) => loadRequirements(e.target.value)}
            >
              {rep.features.map((f) => (
                <option key={f.name} value={f.name}>
                  {f.name}
                  {f.current ? " (current)" : ""}
                </option>
              ))}
            </select>
          )}
          {caseIds.length > 0 && (
            <button
              className="btn primary"
              onClick={() => fixCase(caseIds)}
              title="Put the EARS keywords in capitals (WHEN … THE SYSTEM SHALL …); nothing else changes"
            >
              Capitalise {caseIds.length} requirement{caseIds.length === 1 ? "" : "s"}
            </button>
          )}
          <button
            className="btn secondary"
            onClick={() => loadRequirements()}
            title="Read the documents again"
          >
            <Icon.refresh /> Refresh
          </button>
        </div>
      </header>

      {!rep.template && (
        <div className="banner">
          <Icon.info /> This feature was specified before the EARS template. The next Specify run writes EARS
          requirements; Clarify is given the problems below to fix these.
        </div>
      )}

      <div className="req-grid">
        <div className="req-main">
          <FilterChips
            label="Show"
            value={r.filter}
            total={live.length}
            options={opts}
            onChange={(v) => ((r.filter = v), update())}
          />
          {shown.length ? (
            <ul className="req-list">
              {shown.map((it) => (
                <Item key={it.id} it={it} />
              ))}
            </ul>
          ) : (
            <p className="muted">
              {reqs.length ? "None match." : "The spec has no FR-### requirements yet."}
            </p>
          )}
          {crit.length > 0 && !r.filter && (
            <>
              <h2 className="req-h2">Success criteria</h2>
              <ul className="req-list">
                {crit.map((it) => (
                  <Item key={it.id} it={it} />
                ))}
              </ul>
            </>
          )}
        </div>

        <aside className="req-side">
          <h2 className="req-h2">Documents, by section</h2>
          <p className="muted">
            Steps read these through <code className="inline-code">spec_index</code>: the outline first, then
            only the sections they need, not whole files again and again.
          </p>
          <ul className="req-docs">
            {rep.docs.map((d) => (
              <li key={d.path}>
                <code className="inline-code" data-file={d.path}>
                  {d.name}
                </code>
                <span className="muted">
                  {d.sections} section{d.sections === 1 ? "" : "s"} · {kFmt(d.tokens)} tokens
                </span>
              </li>
            ))}
          </ul>
          <p className="muted req-total">{kFmt(rep.total)} tokens in all</p>
          {rep.reads?.length > 0 && (
            <>
              <h2 className="req-h2">What steps read</h2>
              <ul className="req-reads">
                {rep.reads.map((x) => (
                  <li key={x.run}>
                    <b>{x.step}</b> read {kFmt(x.read)} of {kFmt(x.total)} tokens
                    <span className="muted">
                      {" "}
                      · {x.calls} call{x.calls === 1 ? "" : "s"} · {ago(x.at)}
                    </span>
                  </li>
                ))}
              </ul>
            </>
          )}
        </aside>
      </div>
    </section>
  );
}
