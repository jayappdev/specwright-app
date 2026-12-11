// Where FlowWright keeps the open folder's working files (internal/storage):
// always on this computer, in ~/.flowwright/projects, never in the project.
// The project has only a .codegen link to them, which git ignores; Spec
// Kit's files, the specs, the code and the agent's instructions and skills
// stay in the project. Settings › This folder shows where they are.
import { S } from "../store.js";

// what stays where, said the same way everywhere
export const ABOUT =
  "Your code, the specs, Spec Kit's files and the agent's instructions and skills stay in your project folder. " +
  "FlowWright's own working files for it (workflow progress, run results, tools, knowledge, caches and the archive) " +
  "are kept on this computer in ~/.flowwright, never in the project: the project has only a .codegen link to them, which git ignores.";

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
      <h3>FlowWright&apos;s working files for this project</h3>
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
            This copy of FlowWright keeps them in the project, in{" "}
            <code className="inline-code">{ws.root.replace(/[\\/]+$/, "") + "/.codegen"}</code>.
          </p>
        )
      )}
    </div>
  );
}
