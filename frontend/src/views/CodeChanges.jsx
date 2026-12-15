// Change report › Code changes: the code as it was when a piece of work
// started next to the code now (core/codechanges.go): the files it changed,
// and each one side by side. Work done in slices can show one capability's
// commit instead.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { openPreview } from "../FileLinks.jsx";

const cs = () =>
  (S.codeChanges ||= { key: "", data: null, error: "", commit: "", file: "", diff: null, busy: false });

async function load(folder) {
  const c = cs();
  const key = folder + "|" + c.commit;
  c.key = key;
  c.folder = folder;
  c.busy = true;
  update();
  try {
    const data = await backend.CodeChanges(folder, c.commit);
    if (c.key !== key) return;
    c.data = data;
    c.error = "";
    if (c.file && !data.files?.some((f) => f.path === c.file)) (c.file = ""), (c.diff = null);
  } catch (e) {
    c.data = null;
    c.error = errMsg(e);
  }
  c.busy = false;
  update();
}

async function openFile(folder, path) {
  const c = cs();
  c.file = path;
  c.diff = null;
  update();
  try {
    c.diff = await backend.FileCompare(folder, path, c.commit);
  } catch (e) {
    c.diff = { path, note: errMsg(e) };
  }
  update();
}

const STATUS = {
  added: ["Added", "cc-added"],
  modified: ["Changed", "cc-modified"],
  deleted: ["Deleted", "cc-deleted"],
  renamed: ["Renamed", "cc-renamed"],
};

// openWorkFile: a file the Change report names. One the work changed
// opens here, before and after (a deleted one has nothing else to show);
// any other opens in the file preview.
export function openWorkFile(path) {
  const c = cs();
  const files = c.data?.files || [];
  const hit =
    files.find((f) => f.path === path) ||
    files.find((f) => ("/" + f.path).endsWith("/" + path) || ("/" + path).endsWith("/" + f.path));
  if (!hit) return openPreview(path);
  if (c.file !== hit.path) openFile(c.folder, hit.path);
  setTimeout(
    () => document.getElementById("cc-" + hit.path)?.scrollIntoView({ block: "start", behavior: "smooth" }),
    60,
  );
}

// the capabilities committed so far (slices.md), newest last
function capabilityCommits(slices) {
  const seen = new Map();
  for (const s of slices || [])
    if (s.commit && !seen.has(s.commit)) seen.set(s.commit, s.capability || "S" + s.n);
  return [...seen].map(([commit, cap]) => ({ commit, cap }));
}

export function CodeChanges({ w }) {
  const c = cs();
  const folder = w.folder.split("/").pop();
  useEffect(() => {
    load(folder);
  }, [folder, c.commit]);
  const caps = capabilityCommits(w.slices);
  const data = c.data;
  const files = data?.files || [];
  const added = files.reduce((n, f) => n + (f.added || 0), 0);
  const removed = files.reduce((n, f) => n + (f.removed || 0), 0);
  const since =
    data?.since === "commit"
      ? ["in commit", data.commit]
      : data?.since === "baseline"
        ? ["since the baseline's commit (the work started before the app noted where)", data?.from]
        : ["since the work started, at", data?.from];
  return (
    <section className="dz-section cc">
      <div className="cc-head">
        <h2>Code changes</h2>
        {caps.length > 0 && (
          <select
            aria-label="What to compare"
            value={c.commit}
            onChange={(e) => ((c.commit = e.target.value), (c.file = ""), (c.diff = null), update())}
          >
            <option value="">All of the work, since it started</option>
            {caps.map((x) => (
              <option key={x.commit} value={x.commit}>
                {x.cap} ({x.commit.slice(0, 7)})
              </option>
            ))}
          </select>
        )}
      </div>
      {c.error && <div className="banner error">{c.error}</div>}
      {data?.note && <p className="muted">{data.note}</p>}
      {data?.git && !data.note && (
        <>
          <p className="cc-summary">
            <b>{files.length}</b> file{files.length === 1 ? "" : "s"} · <b className="cc-plus">+{added}</b>{" "}
            <b className="cc-minus">−{removed}</b> · {since[0]} <code>{(since[1] || "").slice(0, 7)}</code>
          </p>
          {files.length === 0 ? (
            <p className="muted">No code has changed yet: only the work's documents.</p>
          ) : (
            <ul className="cc-files">
              {files.map((f) => {
                const [label, cls] = STATUS[f.status] || STATUS.modified;
                return (
                  <li key={f.path} id={"cc-" + f.path}>
                    <button
                      className={"cc-file" + (c.file === f.path ? " cc-file-open" : "")}
                      aria-expanded={c.file === f.path}
                      onClick={() =>
                        c.file === f.path
                          ? ((c.file = ""), (c.diff = null), update())
                          : openFile(folder, f.path)
                      }
                    >
                      <span className={"cc-status " + cls}>{label}</span>
                      <code className="cc-path">
                        {f.from && <span className="muted">{f.from} → </span>}
                        {f.path}
                      </code>
                      {f.before && (
                        <span
                          className="cc-before"
                          title="This file already had changes that were not committed when the work started: they show here too."
                        >
                          changed before the work
                        </span>
                      )}
                      <span className="cc-counts">
                        {f.binary ? (
                          <span className="muted">binary</span>
                        ) : (
                          <>
                            <b className="cc-plus">+{f.added}</b> <b className="cc-minus">−{f.removed}</b>
                          </>
                        )}
                      </span>
                    </button>
                    {c.file === f.path && <DiffView diff={c.diff} />}
                  </li>
                );
              })}
            </ul>
          )}
        </>
      )}
      {!data && !c.error && c.busy && <p className="muted">Comparing…</p>}
    </section>
  );
}

// unchanged stretches longer than this fold away, keeping CONTEXT lines
// next to each change
const FOLD = 8;
const CONTEXT = 3;

function chunks(rows) {
  const out = [];
  let i = 0;
  while (i < rows.length) {
    if (rows[i].op !== "same") {
      out.push({ rows: [rows[i]] });
      i++;
      continue;
    }
    let j = i;
    while (j < rows.length && rows[j].op === "same") j++;
    const run = rows.slice(i, j);
    const head = i === 0 ? 0 : CONTEXT;
    const tail = j === rows.length ? 0 : CONTEXT;
    if (run.length > FOLD + head + tail) {
      out.push({ rows: run.slice(0, head) });
      out.push({ fold: run.slice(head, run.length - tail) });
      out.push({ rows: run.slice(run.length - tail) });
    } else out.push({ rows: run });
    i = j;
  }
  return out;
}

const MARK = { add: "+", del: "−", chg: "~", same: "" };

function Row({ r }) {
  return (
    <div className={"cc-row cc-" + r.op} role="row">
      <span className="cc-ln" role="cell">
        {r.l || ""}
      </span>
      <span className="cc-code cc-left" role="cell">
        {r.op === "add" ? "" : r.left || " "}
      </span>
      <span className="cc-mark" role="cell" aria-label={r.op === "same" ? undefined : r.op}>
        {MARK[r.op]}
      </span>
      <span className="cc-ln" role="cell">
        {r.r || ""}
      </span>
      <span className="cc-code cc-right" role="cell">
        {r.op === "del" ? "" : r.right || " "}
      </span>
    </div>
  );
}

function Fold({ rows }) {
  const [open, setOpen] = useState(false);
  if (open) return rows.map((r, k) => <Row key={k} r={r} />);
  return (
    <button className="cc-fold" onClick={() => setOpen(true)}>
      <Icon.expand /> {rows.length} unchanged lines
    </button>
  );
}

// DiffView: one file before and after, side by side (also the file
// preview's Changes tab).
export function DiffView({ diff }) {
  if (!diff) return <p className="muted cc-loading">Comparing…</p>;
  if (!diff.rows?.length) return <p className="muted cc-loading">{diff.note || "Nothing to show."}</p>;
  return (
    <div className="cc-diff" role="table" aria-label={"Before and after: " + diff.path}>
      <div className="cc-row cc-cols" role="row">
        <span role="columnheader" className="cc-col-l">
          Before
        </span>
        <span role="columnheader" className="cc-col-r">
          After
        </span>
      </div>
      {chunks(diff.rows).map((ch, k) =>
        ch.fold ? <Fold key={k} rows={ch.fold} /> : ch.rows.map((r, n) => <Row key={k + "-" + n} r={r} />),
      )}
    </div>
  );
}
