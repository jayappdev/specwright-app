// Build check (core buildcheck.go): before a track step changes code, the
// project must build. The card shows the stacks found in the build files,
// the tools they need and whether they are installed (with how to install
// them on this computer), and the commands that install the dependencies,
// build and test; it runs them, keeps the result, and lets a person go
// ahead without a working build, saying why.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { askText } from "../Dialog.jsx";
import { CopyButton } from "../CopyButton.jsx";

// the track steps that wait for a passing check (core needsBuild)
// the build check's commands, in the order they run (core/buildcheck.go);
// format runs only on a slice's files (core/formatslice.go)
const CHECK_IDS = ["deps", "build", "test", "format"];
const CHECK_LABELS = {
  deps: "Install dependencies",
  build: "Build",
  test: "Test",
  format: "Format a slice's files",
};

export const NEEDS_BUILD = new Set([
  "/flowwright.reproduce",
  "/flowwright.characterize",
  "/flowwright.fix",
  "/flowwright.implement-change",
  "/flowwright.slice",
]);

export async function loadBuildCheck() {
  if (!S.ws || !backend.BuildCheck) return;
  try {
    S.buildCheck = await backend.BuildCheck();
  } catch (e) {
    S.buildCheck = { error: errMsg(e) };
  }
  update();
}

if (typeof window !== "undefined") window.addEventListener("specwright:buildcheck", () => loadBuildCheck());

// buildState: none (nothing to build) | running | ok | failed | skipped | todo
export function buildState(c) {
  if (!c || c.error) return "";
  if (c.running) return "running";
  if (c.last?.ok) return "ok";
  if (c.skip) return "skipped";
  if (!c.stacks?.length && !c.edited) return "none";
  return c.last ? "failed" : "todo";
}

const STATE = {
  running: ["Running…", "run"],
  ok: ["Builds", "ok"],
  failed: ["Fails", "bad"],
  skipped: ["Going ahead without a build", "warn"],
  todo: ["Not checked yet", "warn"],
  none: ["Nothing to build", ""],
};

const secs = (s) =>
  s >= 60 ? `${Math.floor(s / 60)}m ${Math.round(s % 60)}s` : `${s.toFixed(s < 10 ? 1 : 0)}s`;

// call: a backend method by name (so it keeps its object)
async function call(name, ...args) {
  try {
    S.buildCheck = await backend[name](...args);
    update();
    return true;
  } catch (e) {
    toast(errMsg(e), "error");
    return false;
  }
}

async function askAI(c) {
  const failed = c.last?.results?.find((r) => !r.ok);
  const missing = (c.tools || []).filter((t) => !t.ok);
  const lines = [
    "Help me get this project building and its tests running, before we change any code.",
    `Build files found: ${(c.stacks || []).map((s) => `${s.name} (${s.file})`).join(", ") || "none"}.`,
  ];
  if (missing.length)
    lines.push(
      "Tools missing or too old: " +
        missing.map((t) => `${t.name}${t.need ? " " + t.need + "+" : ""}: ${t.problem}`).join("; ") +
        ".",
    );
  if (failed)
    lines.push(
      `This command failed (exit ${failed.exit}): \`${failed.command}\`\nIts last lines:\n\`\`\`\n${failed.output}\n\`\`\``,
    );
  lines.push(
    "Explain the cause, and what to install or change (in order, with the commands for this computer). Do not change the project's code; ask before running anything that installs software.",
  );
  const { openToolChat } = await import("./Playground.jsx");
  openToolChat(lines.join("\n\n"), "");
}

// BuildCheckCard: on Discover (to know early) and on the steps that wait
// for it.
export function BuildCheckCard({ st }) {
  const [edit, setEdit] = useState(null); // the commands being edited
  useEffect(() => {
    loadBuildCheck();
  }, [S.ws?.root, st?.id]);
  const c = S.buildCheck;
  const state = buildState(c);
  if (!c || c.error || state === "none") return null;
  const gated = NEEDS_BUILD.has(st?.cmd);
  const [label, tone] = STATE[state];
  const missing = (c.tools || []).filter((t) => !t.ok);
  const failed = c.last?.results?.find((r) => !r.ok);
  return (
    <section className={"card bc-card bc-" + state} aria-label="Build check">
      <header className="bc-head">
        <Icon.tool />
        <b>Build check</b>
        <span className={"bc-chip " + tone}>{label}</span>
        <span className="muted bc-stacks">
          {(c.stacks || []).map((s) => `${s.name} (${s.file})`).join(" · ")}
        </span>
      </header>
      {gated && state !== "ok" && state !== "skipped" && (
        <p className="bc-why">
          <Icon.warn /> <b>{st.title}</b> changes or tests code, so it waits until the project builds: install
          what is missing, run the check, or go ahead without a working build.
        </p>
      )}
      {!gated && state === "todo" && (
        <p className="muted">
          Steps that change code (Fix, Implement, slices) wait until the project builds. Check it now to find
          missing tools early.
        </p>
      )}

      <table className="bc-tools">
        <thead>
          <tr>
            <th>Tool</th>
            <th>Needs</th>
            <th>Installed</th>
          </tr>
        </thead>
        <tbody>
          {(c.tools || []).map((t) => (
            <tr key={t.id} className={t.ok ? "" : "bad"}>
              <td>
                {t.name} {t.for !== t.name && <small className="muted">for {t.for}</small>}
              </td>
              <td>
                {t.need ? (
                  <span title={"from " + t.needWhy}>{t.need} or newer</span>
                ) : (
                  <span className="muted">any</span>
                )}
              </td>
              <td>
                {t.ok ? (
                  <span className="bc-ok">✓ {t.version || "found"}</span>
                ) : (
                  <div className="bc-install">
                    <span className="bc-bad">✗ {t.problem}</span>
                    {(t.install || []).map((s) => (
                      <div key={s.label} className="bc-cmd">
                        <small className="muted">{s.label}</small>
                        <code>{s.command}</code>
                        <CopyButton text={s.command} />
                      </div>
                    ))}
                    {t.link && (
                      <a href={t.link} target="_blank" rel="noreferrer">
                        Download page
                      </a>
                    )}
                  </div>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {missing.length > 0 && (
        <p className="muted">
          Install these in a terminal, then <b>Check again</b>. Workflow Studio does not install software
          itself. A new terminal or a restart of Workflow Studio may be needed before it sees a newly
          installed tool.
        </p>
      )}

      <div className="bc-cmds">
        <div className="bc-cmds-head">
          <b>Commands</b>{" "}
          <small className="muted">
            {c.edited ? "yours" : "from the build files"} · run in {c.project || "the project folder"}
          </small>
          {!edit && (
            <button className="link" onClick={() => setEdit(JSON.parse(JSON.stringify(c.commands || [])))}>
              Change
            </button>
          )}
        </div>
        {edit ? (
          <>
            {CHECK_IDS.map((id) => {
              const x = edit.find((e) => e.id === id);
              return (
                <label
                  key={id}
                  className="bc-edit"
                  title={
                    id === "format"
                      ? "Run by Next slice on the files the slice changed, before the build; never by the build check. {files:.java} names those files, {regex:.java} lists them as regexes (Spotless)."
                      : undefined
                  }
                >
                  <span>{CHECK_LABELS[id]}</span>
                  <input
                    value={x?.command || ""}
                    placeholder={id === "format" ? "(none) e.g. gofmt -w {files:.go}" : "(none)"}
                    onChange={(e) => {
                      const v = e.target.value;
                      if (x) x.command = v;
                      else edit.push({ id, label: CHECK_LABELS[id], command: v });
                      edit.sort((a, b) => CHECK_IDS.indexOf(a.id) - CHECK_IDS.indexOf(b.id));
                      setEdit([...edit]);
                    }}
                  />
                </label>
              );
            })}
            <div className="row-actions">
              <button
                className="btn small"
                onClick={async () => (await call("SaveBuildCommands", edit)) && setEdit(null)}
              >
                Save
              </button>
              <button className="btn secondary small" onClick={() => setEdit(null)}>
                Cancel
              </button>
              {c.edited && (
                <button
                  className="link"
                  onClick={async () => (await call("SaveBuildCommands", [])) && setEdit(null)}
                >
                  Use the detected commands
                </button>
              )}
            </div>
          </>
        ) : (
          <ol className="bc-list">
            {(c.commands || []).map((x) => {
              const r = c.last?.results?.find((y) => y.id === x.id && y.command === x.command);
              return (
                <li key={x.id}>
                  <span className="bc-label">{x.label}</span> <code>{x.command}</code>
                  {x.id === "format" && (
                    <small className="muted">
                      {" "}
                      · run by Next slice on the files it changed, not by this check
                    </small>
                  )}
                  {c.running === x.label && <span className="bc-chip run">running…</span>}
                  {!c.running && r && (
                    <span className={"bc-chip " + (r.ok ? "ok" : "bad")}>
                      {r.ok ? "✓" : `✗ exit ${r.exit}`} · {secs(r.seconds)}
                    </span>
                  )}
                </li>
              );
            })}
          </ol>
        )}
      </div>

      {failed && !c.running && (
        <details className="bc-out" open>
          <summary>
            What <code>{failed.command}</code> printed (last lines)
          </summary>
          <pre>{failed.output || "(nothing)"}</pre>
        </details>
      )}
      {c.skip && (
        <p className="muted">
          <Icon.warn /> {c.skip.by === "you" ? "You" : c.skip.by} went ahead without a working build on{" "}
          {new Date(c.skip.at).toLocaleString()}: “{c.skip.why}”. The agent is told; a passing check clears
          this.
        </p>
      )}
      {c.last && (
        <p className="muted bc-when">
          Last checked {new Date(c.last.at).toLocaleString()}
          {c.last.by ? ` by ${c.last.by}` : ""}.
        </p>
      )}

      <div className="row-actions">
        <button
          className="btn"
          disabled={!!c.running || !(c.commands || []).length}
          title="Runs the commands above in the project folder, one after another; the first that fails stops it"
          onClick={() => call("RunBuildCheck")}
        >
          {c.running ? "Running…" : c.last ? "Run the check again" : "Run the build check"}
        </button>
        <button className="btn secondary" disabled={!!c.running} onClick={() => loadBuildCheck()}>
          Check the tools again
        </button>
        {(failed || missing.length > 0) && (
          <button className="btn secondary" onClick={() => askAI(c)}>
            <Icon.chat /> Ask AI for help
          </button>
        )}
        {gated && state !== "ok" && state !== "skipped" && (
          <button
            className="link"
            onClick={async () => {
              const why = await askText("Go ahead without a working build", {
                label: "Why? (the agent is told, and it is kept with the check)",
                placeholder: "e.g. the tests need a database we do not have here",
                ok: "Go ahead",
              });
              if (why?.trim()) call("SkipBuildCheck", why);
            }}
          >
            Go ahead without a working build…
          </button>
        )}
      </div>
    </section>
  );
}
