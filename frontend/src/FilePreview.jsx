// Quick preview: a side panel that shows any file the user clicks in the app.
// The body is the shared FileView (text, Markdown, images, PDFs, folders,
// with zoom). Esc or the × closes it; "Open in Files" jumps to Utils ›
// Project files, which shows the file the same way.
import { useEffect } from "react";
import { S, update, toast, errMsg } from "./store.js";
import { backend } from "./backend.js";
import { Icon } from "./ui.jsx";
import { fmtSize } from "./Attachments.jsx";
import { Linkify, openPreview } from "./FileLinks.jsx";
import { FileView, loadFileInto, releaseFile } from "./FileView.jsx";
import { DiffView } from "./views/CodeChanges.jsx";

const close = () => {
  releaseFile(S.preview);
  S.preview = null;
  update();
};

function back() {
  const p = S.preview,
    prev = p?.history?.[p.history.length - 1];
  if (!prev) return;
  releaseFile(p);
  S.preview = { ...prev, history: p.history.slice(0, -1) };
  update();
}

// loadChanges: the Changes tab's diff, against git's last commit, or the
// commit the open piece of work started from (filechanges.go)
function loadChanges(p) {
  const path = p.data.path;
  p.diff = { loading: true };
  backend.FileChanges(path).then(
    (d) => S.preview === p && ((p.diff = d), update()),
    (e) => S.preview === p && ((p.diff = { path, note: errMsg(e) }), update()),
  );
}

export function FilePreview() {
  const p = S.preview;
  // load whenever the panel opens on a (new) path
  useEffect(() => {
    if (p && !p.data && !p.loading && !p.err) return loadFileInto(p, p.path);
  }, [p]);
  useEffect(() => {
    if (!p) return;
    const onKey = (e) => {
      if (e.key === "Escape" && !document.querySelector(".modal-backdrop")) close();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [!!p]);
  const d = p?.data,
    inWs = d?.rel && S.ws,
    canDiff = !!(inWs && !p.inline && d.kind === "text"),
    tab = canDiff && p.tab === "changes" ? "changes" : "file";
  useEffect(() => {
    if (tab === "changes" && !p.diff) loadChanges(p);
  }, [tab, d]);
  if (!p) return null;
  const show = (t) => {
    p.tab = t;
    update();
  };
  const openInFiles = () => {
    S.files.sel = d.rel;
    S.files.line = p.line || 0;
    const parts = d.rel.split("/");
    for (let k = 1; k < parts.length; k++) S.files.open[parts.slice(0, k).join("/")] = true;
    S.view = "files";
    close();
  };
  return (
    <aside className="file-preview" role="dialog" aria-label={"Preview of " + p.path}>
      <header className="fp-head">
        {p.history?.length > 0 && (
          <button className="icon-btn" title="Back" aria-label="Back" onClick={back}>
            ‹
          </button>
        )}
        <Icon.file />
        <div className="fp-title">
          <b title={d?.path || p.path}>{d?.name || p.path.split("/").pop()}</b>
          <small>
            {p.inline ? (
              "result shown from memory"
            ) : d ? (
              <>
                {d.rel || d.path}
                {p.line ? ":" + p.line : ""}
                {d.mod ? " · " + new Date(d.mod).toLocaleString() : ""}
              </>
            ) : (
              p.path
            )}
          </small>
        </div>
        {d && !p.inline && (
          <button
            className="btn secondary"
            title="Copy the full path"
            onClick={() =>
              navigator.clipboard?.writeText(d.path).then(
                () => toast("Path copied."),
                () => {},
              )
            }
          >
            Copy path
          </button>
        )}
        {inWs && d.kind !== "dir" && (
          <button className="btn secondary" onClick={openInFiles}>
            Open in Files
          </button>
        )}
        <button className="icon-btn" aria-label="Close preview" title="Close (Esc)" onClick={close}>
          <Icon.x />
        </button>
      </header>
      {canDiff && (
        <div className="fp-tabs">
          <div className="seg" role="tablist" aria-label="Show">
            {[
              ["file", "File"],
              ["changes", "Changes"],
            ].map(([t, l]) => (
              <button key={t} role="tab" aria-selected={tab === t} onClick={() => tab !== t && show(t)}>
                {l}
              </button>
            ))}
          </div>
          {tab === "changes" && <small className="muted">Since {p.diff?.since || "the last commit"}</small>}
        </div>
      )}
      <div className="fp-body">
        {tab === "changes" ? (
          <DiffView diff={p.diff?.loading ? null : p.diff} />
        ) : (
          <FileView slot={p} line={p.line} label={"Preview of " + p.path} />
        )}
      </div>
    </aside>
  );
}

export { Linkify, openPreview, fmtSize };
