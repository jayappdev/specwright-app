import { backend } from "../../api/backend.js";
import { LinkifyExisting } from "../../FileLinks.jsx";
import { S, update, toast, errMsg } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { agentLabel } from "../Setup.jsx";
import { useState } from "react";
import { OPTS, goSetUpSpecKit, runStep } from "./actions.js";

// the command preview, the checks before the step can run, and Run
export function ReadyCard({ canRun, checks, editable, opts, st, state }) {
  return (
    <div className={"card ready-card rs-card" + (canRun ? " is-ready done" : "")}>
      <div className="card-head">
        <span className="rs-num">3</span>
        <h3>
          {canRun
            ? "Ready to run"
            : state === "running"
              ? "Running"
              : state === "paused"
                ? "Ran — awaiting your approval"
                : "Not ready yet"}
        </h3>
      </div>
      <ul className="checklist rs-checks">
        {checks.map(([ok, l]) => (
          <li key={l} className={ok ? "ok" : ""}>
            {ok ? <Icon.check /> : <Icon.x />}
            <span>{l}</span>
            {!ok && l.startsWith("Spec Kit") && (
              <button className="link" onClick={goSetUpSpecKit}>
                Set up Spec Kit
              </button>
            )}
          </li>
        ))}
        <li className="ok">
          <Icon.check />
          <span>
            {st.gate ? "Pauses for approval when done" : "No approval gate (runs straight through)"}
          </span>
        </li>
      </ul>
      <pre className="code" aria-label="Command preview">
        {st.cmd} {st.input.trim().split("\n")[0].slice(0, 90) || "…"}
        {st.instructions.trim() && (
          <>
            {"\n"}
            <span className="syn-comment">
              # instructions: {st.instructions.trim().split("\n")[0].slice(0, 80)}
            </span>
          </>
        )}
        {"\n"}
        <span className="syn-comment">
          # context:{" "}
          {OPTS.filter(([k]) => opts[k])
            .map(([, l]) => l.toLowerCase())
            .join(", ") || "none"}
        </span>
      </pre>
      <div className="row-actions">
        <button
          className="btn primary"
          disabled={!canRun}
          aria-describedby={!canRun && editable ? "wf-why" : undefined}
          onClick={() => runStep(st)}
        >
          {["done", "failed", "error", "cancelled", "interrupted"].includes(state)
            ? "Run again"
            : "Run " + st.cmd}
        </button>
        {!canRun && editable && (
          <span id="wf-why" className="muted run-why">
            Needed first: {checks.find((c) => !c[0])?.[1]}
          </span>
        )}
        {state === "running" && (
          <button
            className="btn secondary"
            onClick={() => backend.CancelRun(st.lastRun).catch((e) => toast(errMsg(e), "error"))}
          >
            Cancel run
          </button>
        )}
        <button
          className="link"
          onClick={async () => {
            try {
              const p = await backend.Compose(st.id, "");
              S._prompt = S._prompt === p ? null : p;
              update();
            } catch (e) {
              toast(errMsg(e), "error");
            }
          }}
        >
          {S._prompt ? "Hide full prompt" : "Show full prompt"}
        </button>
        <span className="muted">
          Agent: {agentLabel()} · reads {S.ws.root}
        </span>
      </div>
      {state === "running" && st.lastRun && <SteerBox runId={st.lastRun} />}
      {S._prompt && (
        <pre className="code console-out">
          <LinkifyExisting text={S._prompt} />
        </pre>
      )}
    </div>
  );
}

// SteerBox: an instruction for the agent while the step runs. Its current
// turn stops and it goes on in the same conversation with the instruction,
// keeping what it has done; the run carries on (no gate, no restart).
export function SteerBox({ runId }) {
  const [text, setText] = useState(""),
    [busy, setBusy] = useState(false);
  const send = async () => {
    if (!text.trim() || busy) return;
    setBusy(true);
    try {
      await backend.SteerRun(runId, text.trim());
      setText("");
      toast("Sent. The agent takes it into account and carries on.", "info");
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
  };
  return (
    <div className="steer-box">
      <label className="field">
        <span>
          <b>Steer the agent</b>{" "}
          <span className="muted">
            while it works: a correction, a focus or something it should know. It stops what it is doing,
            reads this and carries on from where it was.
          </span>
        </span>
        <textarea
          id="wf-steer"
          rows={2}
          value={text}
          placeholder="e.g. Skip the generated code under target/; focus on the payment services first."
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
              e.preventDefault();
              send();
            }
          }}
        />
      </label>
      <div className="row-actions">
        <button className="btn secondary" disabled={!text.trim() || busy} onClick={send}>
          {busy ? "Sending…" : "Send to the agent"}
        </button>
        <span className="muted">⌘/Ctrl+Enter</span>
      </div>
    </div>
  );
}
