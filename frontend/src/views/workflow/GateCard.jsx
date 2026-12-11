import { confirmDialog } from "../../Dialog.jsx";
import { S, update, saveWorkflow, approverName } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { openCount } from "../OpenQuestions.jsx";
import { ApproveAs, GateEvidence } from "../../components/Harness.jsx";
import { decide } from "./actions.js";
import { trackOf } from "./tracks.jsx";

// a run waiting at its gate: the evidence, the person approving, Approve / Request changes / Reject
export function GateCard({ blocking, gate, i, st, wf }) {
  return (
    <div className={"gate-banner" + (gate === "loop" ? " loop" : "")}>
      <div className="gate-text">
        <Icon.warn />
        <div>
          {gate === "loop" ? (
            <>
              <b>The agent seems stuck in a loop</b>
              <p>
                The run was stopped. Accept what it produced, send feedback and rerun, or reject the step.
              </p>
            </>
          ) : (
            <>
              <b>Human approval needed</b>
              <p>
                Review the {st.title.toLowerCase()} output below. Approving{" "}
                {i < wf.steps.length - 1 ? (
                  <>
                    unlocks <b>{wf.steps[i + 1].title}</b>
                  </>
                ) : (
                  "finishes the workflow"
                )}
                .
              </p>
            </>
          )}
        </div>
      </div>
      {gate !== "loop" && S.harness && wf.id?.startsWith("speckit") && (
        <GateEvidence
          stepId={st.id}
          runId={st.lastRun}
          onRequestChanges={(text) => {
            st.feedback = text;
            S.wfChanges = true;
            update();
            setTimeout(() => document.getElementById("wf-feedback")?.focus(), 30);
          }}
        />
      )}
      {!S.wfChanges && gate !== "loop" && S.harness && (
        <ApproveAs
          value={S.wfApproveAs ?? approverName(st.id)}
          onChange={(v) => ((S.wfApproveAs = v), update())}
          comment={S.wfComment || ""}
          onComment={(v) => ((S.wfComment = v), update())}
        />
      )}
      {!S.wfChanges ? (
        <div className="gate-actions">
          <button
            className="btn primary"
            disabled={gate !== "loop" && blocking.length > 0}
            title={
              gate !== "loop" && blocking.length
                ? "Cannot be approved yet: " + blocking.join("; ")
                : undefined
            }
            onClick={async () => {
              const n = gate !== "loop" && trackOf(wf).id !== "feature" ? openCount(st) : 0;
              if (
                n &&
                !(await confirmDialog(
                  `${n === 1 ? "1 question is" : n + " questions are"} still open. ${i < wf.steps.length - 1 ? wf.steps[i + 1].title + " will have to work around " + (n === 1 ? "it" : "them") : "They stay open"}; answering ${n === 1 ? "it" : "them"} first is safer.`,
                  { title: "Approve with open questions?", ok: "Approve anyway" },
                ))
              )
                return;
              decide(st, "approve");
            }}
          >
            {gate === "loop"
              ? "Accept output"
              : S.harness
                ? `Approve as ${(S.wfApproveAs ?? approverName(st.id)) || "…"}`
                : "Approve and continue"}
          </button>
          <button
            className="btn secondary"
            aria-expanded="false"
            onClick={() => {
              S.wfChanges = true;
              update();
              setTimeout(() => document.getElementById("wf-feedback")?.focus(), 30);
            }}
          >
            {gate === "loop" ? "Send feedback and rerun…" : "Request changes…"}
          </button>
          <button
            className="btn secondary danger-quiet"
            onClick={async () => {
              if (
                await confirmDialog(
                  `The ${st.title} step is marked as rejected; you can run it again later.`,
                  { title: "Reject this output?", ok: "Reject", danger: true },
                )
              )
                decide(st, "reject");
            }}
          >
            Reject
          </button>
        </div>
      ) : (
        <div className="gate-changes">
          <label className="field">
            <span className="muted">What should change? The agent reruns the step with this feedback.</span>
            <textarea
              id="wf-feedback"
              rows={3}
              value={st.feedback || ""}
              placeholder="e.g. Add a principle about accessibility; keep it under one page."
              onChange={(e) => {
                st.feedback = e.target.value;
                update();
                saveWorkflow();
              }}
              onKeyDown={(e) => {
                if ((e.metaKey || e.ctrlKey) && e.key === "Enter" && st.feedback?.trim()) {
                  e.preventDefault();
                  S.wfChanges = false;
                  decide(st, "changes");
                }
              }}
            />
          </label>
          <div className="gate-actions">
            <button
              className="btn primary"
              disabled={!st.feedback?.trim()}
              title="⌘Enter / Ctrl+Enter"
              onClick={() => {
                S.wfChanges = false;
                decide(st, "changes");
              }}
            >
              Send and rerun
            </button>
            <button
              className="btn secondary"
              onClick={() => {
                S.wfChanges = false;
                update();
              }}
            >
              Cancel
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
