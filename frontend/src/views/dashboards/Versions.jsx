// A dashboard's versions (internal/dashboard versions.go): every save
// kept, with a line saying what changed. Restore saves the old design
// again as a new version, so the one it replaces is kept too.
import { useEffect, useState } from "react";
import { backend } from "../../api/backend.js";
import { toast, errMsg } from "../../store.js";
import { Modal } from "../../ui.jsx";
import { confirmDialog } from "../../Dialog.jsx";

const when = (t) =>
  new Date(t).toLocaleString([], {
    weekday: "short",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });

export function VersionsDialog({ id, onClose, onRestored }) {
  const [list, setList] = useState(null);
  useEffect(() => {
    backend
      .DashboardVersions(id)
      .then((l) => setList(l || []))
      .catch((e) => (toast(errMsg(e), "error"), setList([])));
  }, [id]);
  const restore = async (v) => {
    if (
      !(await confirmDialog(
        `Make the version of ${when(v.at)} the dashboard again? The one you have now is kept as a version.`,
        {
          ok: "Restore",
        },
      ))
    )
      return;
    try {
      await backend.RestoreDashboardVersion(id, v.id);
      toast("Restored the version of " + when(v.at) + ".", "ok");
      onRestored();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <Modal
      title="Versions"
      sub="Each save is kept, the last 20. Notes are not part of a version."
      onClose={onClose}
      closeButton
      className="db-versions-dlg"
    >
      {list == null ? (
        <p className="muted">Reading…</p>
      ) : !list.length ? (
        <p className="muted">No versions kept yet. Each save keeps one from now on.</p>
      ) : (
        <ol className="db-versions">
          {list.map((v, i) => (
            <li key={v.id}>
              <div>
                <b>{when(v.at)}</b>
                {v.author ? <span className="muted"> · {v.author}</span> : null}
                {i === 0 ? <span className="muted"> · now</span> : null}
              </div>
              <div className="db-version-change">{v.change}</div>
              {i > 0 && (
                <button className="btn secondary" onClick={() => restore(v)}>
                  Restore
                </button>
              )}
            </li>
          ))}
        </ol>
      )}
    </Modal>
  );
}
