// Spec workflow › Change report: a piece of work's record for an existing
// project (core/changereport.go): the baseline it started from, the impact map
// the plan wrote (requirements added, changed, removed or kept, with their
// files and tests; kept ones without a test flagged), the verdict, and
// every document in reading order. Export makes it one document to share
// (Word, PDF, a web page or Markdown) for a review, an audit or a change
// board.
import { useEffect } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon, EmptyState } from "../ui.jsx";
import { MdView } from "../Diagrams.jsx";
import { openPreview } from "../FileLinks.jsx";
import { askText } from "../Dialog.jsx";
import { CodeChanges, openWorkFile } from "./CodeChanges.jsx";
import { ChatAboutWork, PendingRevisions } from "../components/WorkChat.jsx";

const ds = () => (S.changeReport ||= { folder: "", work: null, error: "", doc: "", busy: "" });

export async function loadChangeReport(folder) {
  const d = ds();
  if (folder !== undefined) d.folder = folder;
  try {
    d.work = await backend.TrackWork(d.folder || "");
    d.error = "";
    if (!d.work?.docs?.some((x) => x.name === d.doc)) d.doc = d.work?.docs?.at(-1)?.name || "";
  } catch (e) {
    d.work = null;
    d.error = errMsg(e);
  }
  update();
}

const KINDS = [
  ["ADD", "Added", "dz-add"],
  ["CHANGE", "Changed", "dz-change"],
  ["REMOVE", "Removed", "dz-remove"],
  ["KEEP", "Kept", "dz-keep"],
];

// the verdict, as a label with an icon: never color alone
function Verdict({ w }) {
  if (!w.verdict)
    return (
      <span className="dz-verdict dz-pending">
        <Icon.history /> {w.closed ? "Closed, not checked" : "In progress"}
      </span>
    );
  return (
    <span className={"dz-verdict " + (w.passed ? "dz-pass" : "dz-fail")}>
      {w.passed ? <Icon.check /> : <Icon.x />} {w.verdict}
    </span>
  );
}

async function exportAs(to) {
  const d = ds();
  d.busy = to;
  update();
  try {
    const path = await backend.ExportChangeReport(d.work.folder.split("/").pop(), to);
    toast(`Saved ${path}`, "ok");
    if (to === "md" || to === "html") openPreview(path);
    else backend.RevealPath(path).catch(() => {});
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    d.busy = "";
    update();
  }
}

// a finished piece of work as a project skill (core/playbook.go)
async function savePlaybook(w) {
  const slug = (s) =>
    s
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-|-$/g, "");
  const name = await askText("Save as a playbook", {
    message:
      "The approach, slices, checks and lessons of this work become a project skill: attach it to the next piece of work like this one.",
    label: "Skill name",
    value: "playbook-" + slug(w.name),
    ok: "Save",
  });
  if (!name) return;
  try {
    const saved = await backend.SavePlaybook(w.folder.split("/").pop(), name);
    toast(`Saved the playbook as the skill ${saved} (Library › Skills)`, "ok");
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// KBAddons: what the work found missing in the knowledge bases it drew
// on, as an add-on page per knowledge base (core/worklessons.go). Nothing
// changes in a knowledge base until the person adds its page.
function KBAddons() {
  const d = (S.kbAddons ||= { list: null, busy: "" });
  useEffect(() => {
    backend.KBAddons?.().then(
      (l) => ((d.list = l || []), update()),
      () => ((d.list = []), update()),
    );
  }, []);
  const open = (d.list || []).filter((a) => !a.added);
  if (!open.length) return null;
  const add = async (a) => {
    d.busy = a.kb;
    update();
    try {
      await backend.AddKBAddon(a.kb);
      a.added = true;
      toast(`Added to the knowledge base ${a.name}`, "ok");
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      d.busy = "";
      update();
    }
  };
  return (
    <section className="dz-section kb-addons" aria-label="Knowledge base add-ons">
      <h2>
        Knowledge base add-ons <span className="badge">{open.length}</span>
      </h2>
      <p className="muted">
        The work needed steps these knowledge bases do not have. Each add-on is a page of its own: adding it
        makes it part of the knowledge base, and its own documents stay as they are.
      </p>
      {open.map((a) => (
        <div key={a.kb} className="kb-addon">
          <Icon.book />
          <div className="kb-addon-text">
            <b>{a.name}</b>
            <code className="muted">{a.path}</code>
          </div>
          <button className="btn secondary" onClick={() => openPreview(a.path)}>
            Review
          </button>
          <button className="btn" disabled={d.busy === a.kb} onClick={() => add(a)}>
            {d.busy === a.kb ? "Adding…" : "Add to knowledge base"}
          </button>
        </div>
      ))}
    </section>
  );
}

// the slice board: Modernize and Migrate go a slice at a time
function sliceState(s) {
  if (s.verdict)
    return s.passed ? ["ok", s.verdict, <Icon.check key="i" />] : ["bad", s.verdict, <Icon.x key="i" />];
  if (s.done) return ["wait", "Done, not checked", <Icon.history key="i" />];
  return ["todo", "To do", null];
}
function SliceBoard({ slices }) {
  const passed = slices.filter((s) => s.passed).length;
  const done = slices.filter((s) => s.done).length;
  const next = slices.find((s) => !s.done);
  return (
    <section className="dz-section">
      <h2>Slices</h2>
      <div className="dz-progress" aria-label={`${passed} of ${slices.length} slices verified`}>
        <div className="dz-bar">
          <span className="dz-bar-ok" style={{ width: `${(100 * passed) / slices.length}%` }} />
          <span className="dz-bar-wait" style={{ width: `${(100 * (done - passed)) / slices.length}%` }} />
        </div>
        <span className="dz-progress-label">
          <b>{passed}</b> of {slices.length} verified · {done} done
          {next ? ` · next: S${next.n} ${next.name}` : " · all slices done"}
        </span>
      </div>
      {groupByCapability(slices).map(([cap, group]) => (
        <div key={cap || "-"} className="dz-capability">
          {cap && <CapabilityHead cap={cap} group={group} />}
          <ol className="dz-slices">
            {group.map((s) => (
              <SliceCard key={s.n} s={s} next={s === next} />
            ))}
          </ol>
        </div>
      ))}
    </section>
  );
}

// slices.md groups the slices by capability ("## C1 Money type"); each is
// committed once its last slice passes. Without headings: one group.
function groupByCapability(slices) {
  const groups = [];
  for (const s of slices) {
    const last = groups[groups.length - 1];
    if (last && last[0] === (s.capability || "")) last[1].push(s);
    else groups.push([s.capability || "", [s]]);
  }
  return groups;
}

function CapabilityHead({ cap, group }) {
  const passed = group.filter((s) => s.passed).length;
  const commit = group.map((s) => s.commit).find(Boolean);
  const [id, ...name] = cap.split(" ");
  return (
    <div className="dz-capability-head">
      <code>{id}</code>
      <b>{name.join(" ") || id}</b>
      <span className="muted">
        {passed} of {group.length} verified
      </span>
      {commit ? (
        <span className="dz-commit" title="The capability's commit (local; pushing is yours)">
          <Icon.check /> committed <code>{commit.slice(0, 7)}</code>
        </span>
      ) : (
        <span className="muted dz-commit-wait">committed when its last slice passes</span>
      )}
    </div>
  );
}

function SliceCard({ s, next }) {
  const [cls, label, icon] = sliceState(s);
  return (
    <li className={"dz-slice dz-slice-" + cls + (next ? " dz-slice-next" : "")}>
      <div className="dz-slice-top">
        <code>S{s.n}</code>
        <span className="dz-slice-state">
          {icon} {next ? "Next" : label}
        </span>
      </div>
      <b className="dz-slice-name">{s.name}</b>
      {s.detail && <span className="dz-slice-detail">{s.detail}</span>}
      {s.check && (
        <button className="link dz-slice-check" onClick={() => ((ds().doc = s.check), update())}>
          {s.check}
        </button>
      )}
    </li>
  );
}

function Tiles({ w }) {
  const im = w.impact;
  const count = (k) => im?.requirements?.filter((r) => r.kind === k).length || 0;
  const b = w.baseline || {};
  return (
    <div className="dz-tiles">
      <div className="dz-tile">
        <span className="dz-tile-k">Baseline</span>
        {b.exists ? (
          <>
            <b className="dz-tile-v">{b.requirements}</b>
            <span className="dz-tile-s">
              requirements · commit <code>{b.commit || "?"}</code>{" "}
              {b.current ? "· up to date" : "· older than the code"}
            </span>
          </>
        ) : (
          <span className="dz-tile-s">Not written yet: Discover writes it</span>
        )}
      </div>
      <div className="dz-tile">
        <span className="dz-tile-k">Requirements touched</span>
        {im ? (
          <>
            <b className="dz-tile-v">{im.requirements?.length || 0}</b>
            <span className="dz-tile-s">
              {KINDS.map(([k, label]) => `${count(k)} ${label.toLowerCase()}`).join(" · ")}
            </span>
          </>
        ) : (
          <span className="dz-tile-s">The plan writes the impact map</span>
        )}
      </div>
      <div className="dz-tile">
        <span className="dz-tile-k">Files</span>
        <b className="dz-tile-v">{im?.files?.length ?? "–"}</b>
        <span className="dz-tile-s">{im?.files?.filter((f) => f.risk === "high").length || 0} high risk</span>
      </div>
      <div className={"dz-tile" + (w.untested ? " dz-tile-alert" : "")}>
        <span className="dz-tile-k">Kept without a test</span>
        <b className="dz-tile-v">{im ? w.untested : "–"}</b>
        <span className="dz-tile-s">
          {w.untested ? (
            <>
              <Icon.warn /> {w.verdict ? "still without a test" : "write these tests first"}
            </>
          ) : im ? (
            "every kept requirement is tested"
          ) : (
            ""
          )}
        </span>
      </div>
      <div className="dz-tile">
        <span className="dz-tile-k">Verdict</span>
        <span className="dz-tile-v dz-tile-verdict">
          <Verdict w={w} />
        </span>
        <span className="dz-tile-s">{w.docs?.length || 0} documents</span>
      </div>
    </div>
  );
}

function ImpactMap({ im }) {
  if (!im) return null;
  const reqs = im.requirements || [];
  const fileRisk = Object.fromEntries((im.files || []).map((f) => [f.path, f]));
  return (
    <section className="dz-section">
      <h2>Impact map</h2>
      <div className="dz-legend" aria-hidden="true">
        {KINDS.map(([k, label, cls]) => (
          <span key={k} className={"dz-kind " + cls}>
            {label}
          </span>
        ))}
      </div>
      <div className="dz-impact" role="table" aria-label="Requirements the work touches">
        <div className="dz-row dz-head" role="row">
          <span role="columnheader">Requirement</span>
          <span role="columnheader">Files</span>
          <span role="columnheader">Tests</span>
        </div>
        {KINDS.flatMap(([k, label, cls]) =>
          reqs
            .filter((r) => r.kind === k)
            .map((r) => (
              <div
                className={"dz-row" + (k === "KEEP" && !r.tests?.length ? " dz-row-alert" : "")}
                role="row"
                key={k + r.id}
              >
                <span role="cell" className="dz-req">
                  <span className={"dz-kind " + cls}>{label}</span>
                  <code className="dz-id">{r.id}</code>
                  <span className={k === "REMOVE" ? "dz-removed" : ""}>{r.text}</span>
                </span>
                <span role="cell" className="dz-list">
                  {(r.files || []).map((f) => (
                    <button
                      key={f}
                      className={"dz-file dz-risk-" + (fileRisk[f]?.risk || "none")}
                      title={fileRisk[f]?.why || f}
                      onClick={() => openWorkFile(f)}
                    >
                      {f.split("/").pop()}
                    </button>
                  ))}
                </span>
                <span role="cell" className="dz-list">
                  {r.tests?.length ? (
                    r.tests.map((t) => (
                      <code key={t} className="dz-test" title={t}>
                        {t.split(/::|\//).pop()}
                      </code>
                    ))
                  ) : k === "REMOVE" ? (
                    <span className="muted">–</span>
                  ) : k === "ADD" ? (
                    <span className="muted">new test to write</span>
                  ) : (
                    <span className="dz-notest">
                      <Icon.warn /> no test
                    </span>
                  )}
                </span>
              </div>
            )),
        )}
      </div>
      {im.files?.length > 0 && (
        <div className="dz-files">
          <h3 className="dz-sub">Files the plan changes</h3>
          {im.files.map((f) => (
            <div key={f.path} className="dz-file-row">
              <span className={"dz-risk dz-risk-" + (f.risk || "none")}>{f.risk || "–"}</span>
              <button className="link mono" onClick={() => openWorkFile(f.path)}>
                {f.path}
              </button>
              <span className="muted">{f.why}</span>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}

function Documents({ w }) {
  const d = ds();
  const doc = w.docs.find((x) => x.name === d.doc) || w.docs[0];
  return (
    <section className="dz-section">
      <h2>Documents</h2>
      <div className="dz-docs">
        <ol className="dz-doclist">
          {w.docs.map((x) => (
            <li key={x.name}>
              <button
                className={"dz-docbtn" + (x === doc ? " on" : "")}
                aria-current={x === doc}
                onClick={() => {
                  d.doc = x.name;
                  update();
                }}
              >
                <span>{x.title}</span>
                <code>{x.name}</code>
              </button>
            </li>
          ))}
        </ol>
        <article className="dz-doc">
          <div className="dz-doc-head">
            <b>{doc.title}</b>
            <button className="link" onClick={() => openPreview(doc.path)}>
              Open {doc.name}
            </button>
          </div>
          <MdView text={doc.markdown.replace(/^\s*# [^\n]*\n/, "")} />
        </article>
      </div>
    </section>
  );
}

export function ChangeReport() {
  const d = ds();
  const isTrack = !!S.wf?.id && !S.wf.id.startsWith("speckit");
  useEffect(() => {
    loadChangeReport();
  }, [S.wf?.id, S.wf?.steps?.map((s) => s.status).join(), S.revisedAt]);
  if (!isTrack)
    return (
      <EmptyState
        icon={<Icon.file />}
        title="A change report is kept for work on an existing project"
        actions={[["Go to Run", () => ((S.view = "workflow"), update()), true]]}
      >
        Pick <b>Fix a bug</b>, <b>Change existing code</b>, <b>Refactor</b>, <b>Modernize</b> or{" "}
        <b>Migrate</b> under Work on the Run tab. Each bug or change then gets its record here: the baseline,
        the impact map, the verdict and its documents, ready to export for a review.
      </EmptyState>
    );
  const w = d.work;
  if (d.error) return <div className="banner error">{d.error}</div>;
  if (!w) return null;
  if (!w.folder)
    return (
      <EmptyState icon={<Icon.file />} title="Nothing recorded yet">
        The first step that asks for input starts this work's folder; its documents, impact map and verdict
        show here as the steps write them.
      </EmptyState>
    );
  return (
    <div className="dz">
      <header className="dz-top">
        <div className="dz-title">
          <span className="dz-track">{S.wf?.name}</span>
          <h1>{w.name}</h1>
          <code className="muted">{w.folder}</code>
        </div>
        <div className="dz-acts">
          {w.all?.length > 1 && (
            <select
              aria-label="Which piece of work"
              value={w.folder.split("/").pop()}
              onChange={(e) => loadChangeReport(e.target.value)}
            >
              {w.all.map((f) => (
                <option key={f} value={f}>
                  {f}
                </option>
              ))}
            </select>
          )}
          <ChatAboutWork w={{ ref: w.folder, title: w.name, kind: "change" }} />
          <button
            className="btn secondary"
            title="Save this work's approach, slices, checks and lessons as a project skill, for the next piece of work like it"
            onClick={() => savePlaybook(w)}
          >
            Save as playbook
          </button>
          <span className="muted">Export</span>
          {[
            ["docx", "Word"],
            ["pdf", "PDF"],
            ["html", "Web page"],
            ["md", "Markdown"],
          ].map(([to, label]) => (
            <button key={to} className="btn secondary" disabled={!!d.busy} onClick={() => exportAs(to)}>
              {d.busy === to ? "Saving…" : label}
            </button>
          ))}
        </div>
      </header>
      <Tiles w={w} />
      <PendingRevisions work={w.folder} />
      <KBAddons />
      {w.untested > 0 && (
        <div className="banner warn dz-banner">
          <Icon.warn />{" "}
          <span>
            <b>
              {w.untested} kept requirement{w.untested === 1 ? " has" : "s have"} no test.
            </b>{" "}
            {w.verdict
              ? "The work is checked, but nothing would notice if a later change broke them: add their tests."
              : "They are what the change could break without anyone noticing: tasks.md should write their tests before the change."}
          </span>
        </div>
      )}
      {w.slices?.length > 0 && <SliceBoard slices={w.slices} />}
      <ImpactMap im={w.impact} />
      {w.folder && <CodeChanges w={w} />}
      {w.docs?.length > 0 ? (
        <Documents w={w} />
      ) : (
        <p className="muted">No documents yet: the steps write them in {w.folder}/.</p>
      )}
    </div>
  );
}
