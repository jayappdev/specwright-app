// Where FlowWright keeps the open folder's files (internal/storage):
// "project" — a .codegen folder in it, which can be committed and shared;
// "local" — FlowWright's own folder on this computer, so the project is
// left as it was (only a .codegen link that git is told to ignore).
// Settings › This folder shows and moves them; opening a folder that has
// none yet asks first (StorageAskHost).
import { useEffect, useRef, useState } from "react";
import { backend } from "../backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { confirmDialog } from "../Dialog.jsx";

export const PLACES = [
  [
    "local",
    "On this computer, in ~/.flowwright (recommended)",
    "Nothing of FlowWright's is added to your project but a .codegen link that git ignores. The default for every folder you open.",
  ],
  [
    "project",
    "In the project",
    "A .codegen folder in the project. Commit it to share flows, tools, rules and skills with your team.",
  ],
];

// what the choice is about, said the same way everywhere
const ABOUT =
  "Your code, the specs and Spec Kit's files always stay in your project folder. This only decides where FlowWright's own working files for it go: run results, tools, flows, rules and the archive.";

const placeName = (m) => PLACES.find(([id]) => id === m)?.[1] || "Not chosen yet";

// apply the backend's answer like openWorkspace does, keeping the screen
function applyState(ws) {
  if (!ws?.root) return;
  S.ws = {
    ...S.ws,
    ...ws,
    workflow: S.ws?.workflow,
    libraries: ws.libraries || [],
    extensions: ws.extensions || [],
  };
  if (ws.profile)
    for (const k of ["global", "project", "folders", "rules"]) S.ws.profile[k] = S.ws.profile[k] || [];
  update();
}

export async function moveStorage(mode) {
  const ws = await backend.SetStorage(mode);
  applyState(ws);
  return ws;
}

function PlaceOptions({ value, onChange, name }) {
  return (
    <div className="fs-places" role="radiogroup" aria-label="Where to keep FlowWright's files">
      {PLACES.map(([id, label, desc]) => (
        <label key={id} className={"fs-place" + (value === id ? " on" : "")}>
          <input type="radio" name={name} checked={value === id} onChange={() => onChange(id)} />
          <span>
            <b>{label}</b>
            <span className="muted">{desc}</span>
          </span>
        </label>
      ))}
    </div>
  );
}

// Settings › This folder
export function FolderSettings() {
  const ws = S.ws,
    [busy, setBusy] = useState(false);
  if (!ws)
    return (
      <div className="card">
        <h3>This folder</h3>
        <p className="muted">Open a folder first.</p>
      </div>
    );
  const cur = ws.storage || "project";
  const move = async (to) => {
    if (to === cur) return;
    const ok = await confirmDialog(
      to === "local"
        ? "FlowWright's files move out of " +
            ws.name +
            " into its own folder on this computer. The project keeps only a .codegen link, which git ignores. If .codegen was committed, the next commit shows it deleted."
        : "FlowWright's files move back into " + ws.name + " as a .codegen folder, which you can commit.",
      { title: "Move to “" + placeName(to) + "”?", ok: "Move the files" },
    );
    if (!ok) return;
    setBusy(true);
    try {
      await moveStorage(to);
      toast("FlowWright's files are now kept " + (to === "local" ? "on this computer" : "in the project"));
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="card fs-card">
      <h3>FlowWright&apos;s working files for this project</h3>
      <p className="wf-desc">
        Project folder:{" "}
        <span className="fs-path" title={ws.root}>
          {ws.root}
        </span>
        {" · "}
        working files: <b>{placeName(cur)}</b>
      </p>
      <p className="muted">{ABOUT}</p>
      <PlaceOptions value={cur} onChange={move} name="fs-place" />
      {cur === "local" && ws.dataDir && (
        <p className="muted fs-where">
          Kept in <code className="inline-code">{ws.dataDir}</code>
        </p>
      )}
      {cur === "project" && (
        <p className="muted fs-where">
          Kept in <code className="inline-code">{ws.root.replace(/[\\/]+$/, "") + "/.codegen"}</code>
        </p>
      )}
      {busy && (
        <p className="muted" role="status">
          Moving the files…
        </p>
      )}
      <p className="muted fs-note">
        Either way FlowWright works the same: flows, tools and the AI still find everything under{" "}
        <code className="inline-code">.codegen/</code>. Moving keeps every file.
      </p>
    </div>
  );
}

// Asked once, when a folder with no FlowWright files is opened
export function StorageAskHost() {
  const [pick, setPick] = useState("local"),
    [busy, setBusy] = useState(false),
    okBtn = useRef(null);
  const ws = S.ws,
    open = !!(S.askStorage && ws && ws.root === S.askStorage);
  useEffect(() => {
    if (open) setTimeout(() => okBtn.current?.focus(), 20);
  }, [open]);
  if (!open) return null;
  const done = () => {
    S.askStorage = "";
    update();
  };
  const choose = async () => {
    setBusy(true);
    try {
      if (pick !== (ws.storage === "none" ? "project" : ws.storage)) await moveStorage(pick);
      else if (pick === "project" && ws.storage === "none") applyState({ ...ws, storage: "project" });
      done();
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="modal-backdrop dlg-backdrop">
      <form
        className="dlg fs-ask"
        role="dialog"
        aria-modal="true"
        aria-labelledby="fs-ask-title"
        onSubmit={(e) => {
          e.preventDefault();
          choose();
        }}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            e.preventDefault();
            done(); // keeps the default: on this computer
          }
        }}
      >
        <h3 id="fs-ask-title">Where should FlowWright keep its working files for {ws.name}?</h3>
        <p className="dlg-msg">
          {ABOUT} They are kept on this computer unless you choose the project. You can change this later in
          Settings › This folder.
        </p>
        <PlaceOptions value={pick} onChange={setPick} name="fs-ask" />
        <div className="row-actions dlg-actions">
          <button type="button" className="btn secondary" onClick={done} disabled={busy}>
            Keep the default
          </button>
          <button ref={okBtn} type="submit" className="btn primary" disabled={busy}>
            {busy ? "Setting up…" : "Use this"}
          </button>
        </div>
      </form>
    </div>
  );
}
