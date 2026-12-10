// Export knowledge bases, connectors and skills as one zip, and import such
// a zip into the project (core libraryzip.go). The zip carries a knowledge
// base's files and condensed copies, a connector's settings and the tool it
// runs, a skill's folder; never credentials or indexes.
//   openLibraryExport({ kbs: [id], connectors: [id], skills: [name] }) — ticked
//   openLibraryImport(onDone) — onDone: reload what was imported
import { useEffect, useState } from "react";
import { backend } from "../backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";

export function openLibraryExport(pick = null) {
  S.libZip = { mode: "export", pick, key: Date.now() };
  update();
}

export async function openLibraryImport(onDone) {
  try {
    const pv = await backend.PickLibraryZip();
    if (!pv?.path) return; // cancelled
    S.libZip = { mode: "import", preview: pv, onDone, key: Date.now() };
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

const KIND = {
  kb: ["Knowledge bases", Icon.book],
  connector: ["Connectors", Icon.tool],
  skill: ["Skills", Icon.spark],
  tool: ["Tools they use", Icon.tool],
};
const keyOf = (x) => x.kind + ":" + x.id;

// what can be exported: the project's knowledge bases, connectors and its
// own skills (the organisation's are published, not exported)
function exportable() {
  return [
    ...(S.kn?.list || []).map((k) => ({ kind: "kb", id: k.id, name: k.name, desc: k.desc })),
    ...(S.connectors || []).map((c) => ({ kind: "connector", id: c.id, name: c.name, desc: c.desc })),
    ...(S.knSkills || [])
      .filter((x) => x.scope !== "global")
      .map((x) => ({ kind: "skill", id: x.name, name: x.name, desc: x.note })),
  ];
}

export function LibraryZipDialog() {
  const k = S.libZip;
  const [chosen, setChosen] = useState(new Set());
  const [replace, setReplace] = useState(false);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!k) return;
    setReplace(false);
    setBusy(false);
    if (k.mode === "export") {
      const p = k.pick;
      setChosen(
        new Set(
          exportable()
            .filter(
              (x) =>
                !p ||
                (x.kind === "kb" && p.kbs?.includes(x.id)) ||
                (x.kind === "connector" && p.connectors?.includes(x.id)) ||
                (x.kind === "skill" && p.skills?.includes(x.id)),
            )
            .map(keyOf),
        ),
      );
    }
  }, [k?.key]);
  useEffect(() => {
    if (!k) return;
    const key = (e) => {
      if (e.key === "Escape" && !busy) {
        e.preventDefault();
        e.stopPropagation();
        close();
      }
    };
    window.addEventListener("keydown", key, true);
    return () => window.removeEventListener("keydown", key, true);
  }, [k?.key, busy]);
  if (!k) return null;
  const close = () => {
    S.libZip = null;
    update();
  };
  const exporting = k.mode === "export";
  const items = exporting ? exportable() : k.preview.items || [];
  const picked = items.filter((x) => chosen.has(keyOf(x)));
  const clash = items.filter((x) => x.exists);
  const toggle = (x) => {
    const n = new Set(chosen);
    n.has(keyOf(x)) ? n.delete(keyOf(x)) : n.add(keyOf(x));
    setChosen(n);
  };
  const doExport = async () => {
    const of = (kind) => picked.filter((x) => x.kind === kind).map((x) => x.id);
    setBusy(true);
    try {
      const r = await backend.ExportLibraryZip({
        kbs: of("kb"),
        connectors: of("connector"),
        skills: of("skill"),
      });
      if (!r?.path) return setBusy(false); // cancelled
      toast(
        [
          `Saved ${picked.length === 1 ? picked[0].name : picked.length + " items"} to ${r.path}.`,
          ...(r.notes || []),
        ].join(" "),
        r.notes?.length ? "warn" : "info",
      );
      close();
    } catch (e) {
      toast(errMsg(e), "error");
      setBusy(false);
    }
  };
  const doImport = async () => {
    setBusy(true);
    try {
      const r = await backend.ImportLibraryZip(k.preview.path, replace);
      await k.onDone?.();
      toast(
        [
          r.imported.length
            ? `Imported ${r.imported.join(", ")}.`
            : "Nothing imported: the project has all of it. Tick Replace to replace it.",
          r.imported.length && r.skipped.length ? `Kept the project's ${r.skipped.join(", ")}.` : "",
          ...(r.notes || []),
        ]
          .filter(Boolean)
          .join(" "),
        r.notes?.length ? "warn" : "info",
      );
      close();
    } catch (e) {
      toast(errMsg(e), "error");
      setBusy(false);
    }
  };
  const groups = Object.keys(KIND)
    .map((kind) => [kind, items.filter((x) => x.kind === kind)])
    .filter(([, l]) => l.length);
  const all = items.length > 0 && items.every((x) => chosen.has(keyOf(x)));
  return (
    <div
      className="modal-backdrop dlg-backdrop"
      onMouseDown={(x) => x.target === x.currentTarget && !busy && close()}
    >
      <div
        className="dlg ct-dlg ghi-dlg"
        role="dialog"
        aria-modal="true"
        aria-label={exporting ? "Export as a zip" : "Import a zip"}
      >
        <header className="ct-head">
          <span className="ct-icon" aria-hidden="true">
            {exporting ? <Icon.upload /> : <Icon.download />}
          </span>
          <div>
            <h3>{exporting ? "Export as a zip" : "Import a zip"}</h3>
            <p className="muted">
              {exporting
                ? "One zip to take to another project or share with a colleague: a knowledge base's files and condensed copies, a connector's settings and the tool it runs, a skill's folder. Credentials never go in it, and indexes are rebuilt on import."
                : `Exported ${k.preview.exported ? new Date(k.preview.exported).toLocaleString() : ""}. Knowledge bases are indexed as they come in; tools need your approval on the Tools screen, and connectors their credentials.`}
            </p>
          </div>
        </header>

        <section className="ct-sec">
          {exporting && items.length > 1 && (
            <div className="ct-sec-head">
              <h4>Choose what goes in it</h4>
              <label className="ghi-all">
                <input
                  type="checkbox"
                  checked={all}
                  onChange={() => setChosen(all ? new Set() : new Set(items.map(keyOf)))}
                />
                All
              </label>
            </div>
          )}
          {!items.length && <p className="muted">Nothing to export yet.</p>}
          {groups.map(([kind, list]) => {
            const [title, I] = KIND[kind];
            return (
              <div key={kind} className="lz-group">
                <h5 className="lz-group-head">
                  <I /> {title}
                </h5>
                <ul className="ghi-list">
                  {list.map((x) => (
                    <li key={keyOf(x)}>
                      <label>
                        {exporting && (
                          <input
                            type="checkbox"
                            disabled={busy}
                            checked={chosen.has(keyOf(x))}
                            onChange={() => toggle(x)}
                          />
                        )}
                        <span className="ghi-main">
                          <span className="ghi-name">
                            <b>{x.name}</b>
                            {x.exists && (
                              <span className="badge badge-warn" title="The project has one by this name">
                                in the project
                              </span>
                            )}
                          </span>
                          {x.desc && <span className="ghi-desc">{x.desc}</span>}
                        </span>
                      </label>
                    </li>
                  ))}
                </ul>
              </div>
            );
          })}
          {!exporting && clash.length > 0 && (
            <label className="ghi-replace">
              <input type="checkbox" checked={replace} onChange={(e) => setReplace(e.target.checked)} />
              <span>
                Replace what the project has ({clash.map((x) => x.name).join(", ")}). Without it, the
                project's are kept. A project file that differs is never overwritten.
              </span>
            </label>
          )}
        </section>

        <div className="row-actions dlg-actions">
          <button className="btn secondary" onClick={close} disabled={busy}>
            Cancel
          </button>
          {exporting ? (
            <button className="btn primary" onClick={doExport} disabled={busy || !picked.length}>
              {busy ? <span className="spinner" aria-hidden="true" /> : <Icon.upload />} Export
              {picked.length ? ` ${picked.length}` : ""}…
            </button>
          ) : (
            <button className="btn primary" onClick={doImport} disabled={busy || !items.length}>
              {busy ? (
                <>
                  <span className="spinner" aria-hidden="true" /> Importing…
                </>
              ) : (
                <>
                  <Icon.download /> Import
                </>
              )}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
