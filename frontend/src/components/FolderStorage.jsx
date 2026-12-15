// Where Workflow Studio keeps the open folder's working files (internal/storage):
// always on this computer, in ~/.flowwright/projects, never in the project.
// The project has only a .codegen link to them, which git ignores; Spec
// Kit's files, the specs, the code and the agent's instructions and skills
// stay in the project. Settings › This folder shows where they are.
import { useState } from "react";
import { backend } from "../api/backend.js";
import { S, toast, errMsg } from "../store.js";

// what stays where, said the same way everywhere
export const ABOUT =
  "Your code, the specs, Spec Kit's files and the agent's instructions and skills stay in your project folder. " +
  "Workflow Studio's own working files for it (workflow progress, run results, tools, knowledge, caches and the archive) " +
  "are kept on this computer in ~/.flowwright, never in the project: the project has only a hidden .codegen link to them, which git ignores. Elsewhere the app calls them Workflow Studio's files for this project.";

// Settings › This folder
export function FolderSettings() {
  const ws = S.ws;
  if (!ws)
    return (
      <div className="card">
        <h3>This folder</h3>
        <p className="muted">Open a folder first.</p>
      </div>
    );
  return (
    <div className="card fs-card">
      <h3>Workflow Studio&apos;s working files for this project</h3>
      <p className="wf-desc">
        Project folder:{" "}
        <span className="fs-path" title={ws.root}>
          {ws.root}
        </span>
      </p>
      <p className="muted">{ABOUT}</p>
      {ws.dataDir ? (
        <p className="muted fs-where">
          Kept in <code className="inline-code">{ws.dataDir}</code>
        </p>
      ) : (
        ws.storage === "project" && (
          <p className="muted fs-where">
            This copy of Workflow Studio keeps them in the project, in{" "}
            <code className="inline-code">{ws.root.replace(/[\\/]+$/, "") + "/.codegen"}</code>.
          </p>
        )
      )}
      <BringIn />
    </div>
  );
}

// BringIn: another folder's flows, knowledge bases, tools, connectors and
// skills into the shared library, for a project Workflow Studio did not find by
// itself (it brings in the folders of its runs and those this one is in)
function BringIn() {
  const [dir, setDir] = useState(""),
    [busy, setBusy] = useState(false);
  const go = async () => {
    setBusy(true);
    try {
      const r = (await backend.BringInFolder(dir.trim())) || {};
      const n = r.added || 0,
        same = r.same || 0;
      toast(
        n || r.renamed?.length
          ? `Brought in ${n} item${n === 1 ? "" : "s"}` +
              (r.renamed?.length ? `; renamed: ${r.renamed.join("; ")}` : "") +
              ". They are in the Library with any folder open."
          : same
            ? "Everything in that folder was already in the library."
            : "That folder had nothing to bring in.",
        r.renamed?.length ? "warn" : "info",
      );
      setDir("");
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
  };
  return (
    <div className="fs-bringin">
      <h4>Bring in another folder&apos;s flows, knowledge bases, tools and skills</h4>
      <p className="muted">
        Workflow Studio brings them in from the folders it has worked in by itself. For a project it has not
        seen, give its folder (the one that holds, or held, its .codegen): its files move to ~/.flowwright,
        nothing is lost, and what it has joins the shared library.
      </p>
      <div className="row">
        <input
          style={{ flex: 1, minWidth: 0 }}
          aria-label="Folder to bring in"
          placeholder="e.g. ~/Documents/project/m3"
          value={dir}
          onChange={(e) => setDir(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && dir.trim() && !busy && go()}
        />
        <button className="btn secondary" disabled={!dir.trim() || busy} onClick={go}>
          {busy ? "Bringing in…" : "Bring in"}
        </button>
      </div>
    </div>
  );
}
