// Spec workflow › Requirements: a feature's requirements in EARS, each with
// what Flow Studio's EARS check found (core specindex.go, internal/trace),
// and the feature's documents as the AI reads them: by section, through
// spec_index, with what the last step runs read against the whole.
// docs/design/2026-12-03-spec-traceability.md (M1).
import { useEffect } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon, EmptyState, Skeleton, Badge } from "../ui.jsx";
import { FilterChips } from "../Pager.jsx";
import { NeedWorkspace } from "./Wizard.jsx";
import { ago } from "../lib/time.js";
import { openPreview } from "../FileLinks.jsx";
import { Proposals, MarkObsolete, ItemStatus, Record } from "../components/Harness.jsx";
import { loadHarness } from "../store.js";
import { ChatAboutWork, PendingRevisions } from "../components/WorkChat.jsx";
import { TrackRequirements } from "./TrackRequirements.jsx";
import { trackOf } from "./workflow/tracks.jsx";

const rq = () =>
  (S.req ||= { feature: "", report: null, error: "", filter: "", mode: "requirements", gapFilter: "" });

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
    loadHarness();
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

async function exportPreset() {
  try {
    const p = await backend.ExportPreset();
    toast(`Saved the Spec Kit preset to ${p}/ (its README says how to install it).`);
    openPreview(p + "/README.md");
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

async function prepare() {
  const r = rq();
  try {
    await backend.PrepareTracking(r.report.feature.name);
    toast("Preparing it in Ask AI: Refresh here when the run is done.");
  } catch (e) {
    toast(errMsg(e), "error");
  }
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

const STATUS = {
  specified: "Specified",
  designed: "Designed",
  planned: "Planned",
  building: "Building",
  built: "Built",
  verified: "Verified",
  superseded: "Superseded",
  obsolete: "Obsolete",
};

async function exportTrace(format) {
  const r = rq();
  try {
    const p = await backend.ExportTrace(r.report.feature.name, format);
    toast(`Saved the matrix to ${p}.`);
    openPreview(p);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

const Ids = ({ ids, empty = "—" }) =>
  ids?.length ? (
    <span className="tr-ids">
      {ids.map((id) => (
        <code key={id}>{id}</code>
      ))}
    </span>
  ) : (
    <span className="muted">{empty}</span>
  );

// Traceability: each requirement's design elements, tasks and tests, and
// the gaps (trace.Trace)
function Traceability({ rep }) {
  const r = rq();
  const m = rep.matrix || { rows: [], gaps: [] };
  const gaps = m.gaps || [];
  const byReq = {};
  for (const g of gaps) if (g.id) (byReq[g.id] ||= []).push(g);
  const rows = m.rows.filter(
    (x) => !r.gapFilter || (r.gapFilter === "gaps" ? byReq[x.id] : x.status === r.gapFilter),
  );
  const opts = [
    ["gaps", "With gaps", m.rows.filter((x) => byReq[x.id]).length],
    ...Object.entries(STATUS).map(([k, l]) => [k, l, m.rows.filter((x) => x.status === k).length]),
  ];
  return (
    <div className="tr">
      <p className="muted tr-sum">
        {m.requirements} requirement{m.requirements === 1 ? "" : "s"} · {m.designs} design element
        {m.designs === 1 ? "" : "s"} · {m.tasks} task{m.tasks === 1 ? "" : "s"} ({m.tasksDone} done)
        {!m.hasPlan ? " · no plan yet" : ""}
        {m.hasPlan && !m.hasTasks ? " · no tasks yet" : ""}
      </p>
      {gaps.length > 0 && (
        <details className="tr-gaps" open={gaps.length <= 6}>
          <summary>
            <Icon.warn /> {gaps.length} gap{gaps.length === 1 ? "" : "s"}: Analyze is given these to report
          </summary>
          <ul>
            {gaps.map((g, i) => (
              <li key={i} className={"req-f req-f-" + g.level}>
                {g.level === "error" ? <Icon.warn /> : <Icon.info />}
                <span>{g.message}</span>
              </li>
            ))}
          </ul>
        </details>
      )}
      <FilterChips
        label="Show"
        value={r.gapFilter}
        total={m.rows.length}
        options={opts}
        onChange={(v) => ((r.gapFilter = v), update())}
      />
      {m.rows.length ? (
        <div className="tr-wrap">
          <table className="tr-table">
            <thead>
              <tr>
                <th>Requirement</th>
                <th>Status</th>
                <th>Design</th>
                <th>Tasks</th>
                <th>Tests</th>
                <th>Code</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((x) => (
                <tr
                  key={x.id}
                  className={
                    (byReq[x.id] ? "has-gap" : "") +
                    (x.supersededBy || x.status === "obsolete" ? " is-obsolete" : "")
                  }
                >
                  <td>
                    <code className="req-id">{x.id}</code>
                    <div className="tr-text" title={x.text}>
                      <EarsText text={x.text} />
                    </div>
                    {x.clarified?.length > 0 && (
                      <small className="muted">clarified by {x.clarified.join(", ")}</small>
                    )}
                  </td>
                  <td>
                    <Badge className={"tr-st tr-st-" + x.status}>
                      {STATUS[x.status] || x.status}
                      {x.supersededBy ? ` by ${x.supersededBy}` : ""}
                    </Badge>
                  </td>
                  <td>
                    <Ids ids={x.design} empty={m.hasPlan ? "missing" : "—"} />
                  </td>
                  <td>
                    <Ids ids={x.tasks} empty={m.hasTasks ? "missing" : "—"} />
                    {x.tasks.length > 0 && (
                      <small className="muted">
                        {" "}
                        {x.tasksDone}/{x.tasks.length} done
                      </small>
                    )}
                  </td>
                  <td>
                    <Ids ids={x.tests} empty={m.hasTasks ? "missing" : "—"} />
                    {x.tests.length > 0 && (
                      <small className="muted">
                        {" "}
                        {x.verified || 0}/{x.tests.length} verified
                      </small>
                    )}
                  </td>
                  <td className="tr-code">
                    {x.code?.length ? (
                      x.code.map((f) => (
                        <code key={f} className="inline-code" data-file={f} title={f}>
                          {f.split("/").pop()}
                        </code>
                      ))
                    ) : (
                      <span className="muted">—</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <p className="muted">The spec has no FR-### requirements yet.</p>
      )}
    </div>
  );
}

function Item({ it, active }) {
  const fs = it.status ? [] : it.ears?.findings || [];
  const gone = !!it.removed;
  return (
    <li
      className={
        "req" +
        (gone ? " is-gone" : "") +
        (it.status ? " is-obsolete" : "") +
        (fs.some((f) => f.level === "error") ? " has-error" : "")
      }
    >
      <div className="req-head">
        <code className="req-id">{it.id}</code>
        {it.kind === "requirement" && !gone && !it.status && (
          <Badge tone={it.pattern ? undefined : "warn"}>{PATTERNS[it.pattern] || "No EARS pattern"}</Badge>
        )}
        {gone && <Badge>removed {ago(it.removed)}</Badge>}
        {!gone && it.changed && (
          <span className="muted req-when" title={new Date(it.changed).toLocaleString()}>
            changed {ago(it.changed)}
          </span>
        )}
        {!gone && !it.status && active && (
          <span className="req-mark">
            <MarkObsolete it={it} active={active} onDone={() => loadRequirements()} />
          </span>
        )}
      </div>
      <p className="req-text">{it.kind === "requirement" ? <EarsText text={it.text} /> : it.text}</p>
      <ItemStatus it={it} />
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

// Spatial style: the requirements as a table of short rows; the one you pick
// opens in the side panel as the full item (its problems, Mark obsolete,
// Capitalise), so nothing the list does is lost (docs/design/spatial-canvas.md).
function ReqTable({ items, sel, onPick, detail }) {
  return (
    <div className="req-table-wrap">
      <table className="req-table">
        <thead>
          <tr>
            <th scope="col">Id</th>
            <th scope="col">Requirement</th>
            <th scope="col">Kind</th>
            <th scope="col">Problems</th>
          </tr>
        </thead>
        <tbody>
          {items.map((it) => {
            const fs = it.status ? [] : it.ears?.findings || [];
            const err = fs.some((f) => f.level === "error");
            return [
              <tr
                key={it.id}
                className={(it.id === sel ? "on" : "") + (it.removed || it.status ? " is-gone" : "")}
                aria-selected={it.id === sel}
                onClick={() => onPick(it.id)}
              >
                <td>
                  <button className="req-pick" onClick={() => onPick(it.id)} aria-label={"Open " + it.id}>
                    <code className="req-id">{it.id}</code>
                  </button>
                </td>
                <td className="req-cell-text">{it.text}</td>
                <td>
                  {it.removed ? (
                    <Badge>removed</Badge>
                  ) : it.status ? (
                    <Badge>{it.status}</Badge>
                  ) : it.kind === "requirement" ? (
                    <Badge tone={it.pattern ? undefined : "warn"}>
                      {PATTERNS[it.pattern] || "No pattern"}
                    </Badge>
                  ) : (
                    <Badge>Criterion</Badge>
                  )}
                </td>
                <td>
                  {fs.length ? (
                    <span className={"req-probs" + (err ? " err" : "")}>
                      {err ? <Icon.warn /> : <Icon.info />} {fs.length}
                    </span>
                  ) : (
                    <span className="muted">None</span>
                  )}
                </td>
              </tr>,
              // narrow screens stack the side panel under the table, so the
              // picked item also opens here, under its row (spatial-spec.css)
              it.id === sel && detail && (
                <tr key={it.id + "-d"} className="req-row-detail">
                  <td colSpan={4}>{detail}</td>
                </tr>
              ),
            ];
          })}
        </tbody>
      </table>
    </div>
  );
}

// Requirements: a feature's (Spec Kit) on the Feature track; on the
// others, the baseline's with what the piece of work does to them
export function Requirements() {
  if (!S.ws) return <NeedWorkspace what="requirements" />;
  if (S.wf && trackOf(S.wf).id !== "feature") return <TrackRequirements />;
  return <FeatureRequirements />;
}

function FeatureRequirements() {
  const r = rq();
  useEffect(() => {
    if (S.ws) loadRequirements();
  }, [S.ws?.root, S.revisedAt]);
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
          <Skeleton rows={4} />
        )}
      </section>
    );
  }
  const reqs = rep.items.filter((x) => x.kind === "requirement");
  const crit = rep.items.filter((x) => x.kind === "criterion");
  const clar = rep.items.filter((x) => x.kind === "clarification" && !x.removed);
  const live = reqs.filter((x) => !x.removed && !x.status);
  const struck = reqs.filter((x) => !x.removed && x.status);
  const activeItems = [...live, ...crit.filter((x) => !x.removed && !x.status)];
  const bad = live.filter((x) => x.ears?.findings?.length);
  const caseIds = live.filter((x) => x.ears?.findings?.some((f) => f.code === "case")).map((x) => x.id);
  const count = (fn) => live.filter(fn).length;
  const opts = [
    ["problems", "With problems", bad.length],
    ...Object.entries(PATTERNS).map(([k, l]) => [k, l, count((x) => x.pattern === k)]),
    ["none", "No pattern", count((x) => !x.pattern)],
    ["obsolete", "Superseded or obsolete", struck.length],
    ["removed", "Removed", reqs.filter((x) => x.removed).length],
  ];
  const shown = reqs.filter((x) =>
    !r.filter
      ? !x.removed
      : r.filter === "removed"
        ? x.removed
        : r.filter === "obsolete"
          ? !x.removed && x.status
          : !x.removed &&
            !x.status &&
            (r.filter === "problems"
              ? x.ears?.findings?.length
              : r.filter === "none"
                ? !x.pattern
                : x.pattern === r.filter),
  );
  // the spatial table holds the success criteria too, under the requirements
  const table = S.appearance.skin === "spatial" && (r.mode || "requirements") === "requirements";
  const tableItems = table ? [...shown, ...(r.filter ? [] : crit)] : [];
  const picked = table ? tableItems.find((x) => x.id === r.sel) || tableItems[0] : null;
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
          <ChatAboutWork w={{ ref: rep.feature.dir, title: rep.feature.name, kind: "feature" }} />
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
          {r.mode === "trace" && (
            <>
              <button
                className="btn secondary"
                onClick={() => exportTrace("md")}
                title="Save it as traceability.md next to the spec"
              >
                Export Markdown
              </button>
              <button
                className="btn secondary"
                onClick={() => exportTrace("csv")}
                title="Save it as traceability.csv next to the spec"
              >
                Export CSV
              </button>
              <button
                className="btn secondary"
                onClick={() => exportTrace("reqif")}
                title="Save it as traceability.reqif next to the spec, for requirements tools (DOORS, Polarion, Jama…)"
              >
                Export ReqIF
              </button>
              <button
                className="btn secondary"
                onClick={exportPreset}
                title="Flow Studio's EARS, design-element and tagged-task templates as a Spec Kit preset, for teams that use Spec Kit without Flow Studio"
              >
                Spec Kit preset
              </button>
            </>
          )}
          {r.mode !== "trace" && caseIds.length > 0 && (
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
      <PendingRevisions work={rep.feature.dir} />

      {rep.compat && (
        <div className="banner warn">
          <Icon.warn /> {rep.compat}.
        </div>
      )}
      {rep.needsPrep && (
        <div className="banner req-prep">
          <Icon.info />
          <span>
            This feature was planned before traceability: its plan has no numbered design elements, or its
            tasks name no requirement. One AI run can add them without changing what the plan and tasks say.
          </span>
          <button className="btn primary btn-sm" onClick={prepare}>
            Prepare for tracking
          </button>
        </div>
      )}
      {!rep.template && (
        <div className="banner">
          <Icon.info /> This feature was specified before the EARS template. The next Specify run writes EARS
          requirements; Clarify is given the problems below to fix these.
        </div>
      )}

      <Proposals onDone={() => loadRequirements()} />
      <div className="seg req-mode" role="group" aria-label="View">
        {[
          ["requirements", "Requirements"],
          ["trace", "Traceability" + (rep.matrix?.gaps?.length ? ` · ${rep.matrix.gaps.length} gaps` : "")],
          ["record", "Record"],
        ].map(([k, l]) => (
          <button
            key={k}
            aria-pressed={(r.mode || "requirements") === k}
            onClick={() => ((r.mode = k), update())}
          >
            {l}
          </button>
        ))}
      </div>

      <div className="req-grid">
        <div className="req-main">
          {r.mode === "record" ? (
            <Record />
          ) : r.mode === "trace" ? (
            <Traceability rep={rep} />
          ) : (
            <>
              <FilterChips
                label="Show"
                value={r.filter}
                total={live.length}
                options={opts}
                onChange={(v) => ((r.filter = v), update())}
              />
              {table && tableItems.length ? (
                <ReqTable
                  items={tableItems}
                  sel={picked?.id}
                  onPick={(id) => ((r.sel = id), update())}
                  detail={
                    picked && (
                      <ul className="req-list">
                        <Item it={picked} active={activeItems} />
                      </ul>
                    )
                  }
                />
              ) : shown.length ? (
                <ul className="req-list">
                  {shown.map((it) => (
                    <Item key={it.id} it={it} active={activeItems} />
                  ))}
                </ul>
              ) : (
                <p className="muted">
                  {reqs.length ? "None match." : "The spec has no FR-### requirements yet."}
                </p>
              )}
              {clar.length > 0 && !r.filter && (
                <>
                  <h2 className="req-h2">Clarifications</h2>
                  <ul className="req-list">
                    {clar.map((it) => (
                      <li key={it.id} className="req">
                        <div className="req-head">
                          <code className="req-id">{it.id}</code>
                          {it.links?.length > 0 ? (
                            <span className="muted">{it.links.join(", ")}</span>
                          ) : (
                            <Badge tone="warn" title="Name the requirements it changes, e.g. (FR-004)">
                              no requirement named
                            </Badge>
                          )}
                        </div>
                        <p className="req-text">{it.text}</p>
                      </li>
                    ))}
                  </ul>
                </>
              )}
              {crit.length > 0 && !r.filter && !table && (
                <>
                  <h2 className="req-h2">Success criteria</h2>
                  <ul className="req-list">
                    {crit.map((it) => (
                      <Item key={it.id} it={it} active={activeItems} />
                    ))}
                  </ul>
                </>
              )}
            </>
          )}
        </div>

        <aside className="req-side">
          {picked && (
            <div className="req-detail" aria-live="polite">
              <ul className="req-list">
                <Item it={picked} active={activeItems} />
              </ul>
            </div>
          )}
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
