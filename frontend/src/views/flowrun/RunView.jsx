// Run flows: a run in progress or finished — the review pause, the steps and
// their timing, outputs.
import { PanelToggle } from "../../components/ContextPanel.jsx";
import { ContextReport } from "../flows/ContextStep.jsx";
import { useEffect, useState } from "react";
import { ContentView } from "../../ContentView.jsx";
import { backend } from "../../api/backend.js";
import { S, update, toast, errMsg, fmtMs } from "../../store.js";
import { Icon, Pill, Crumbs, Tabs, TabPanel, Badge, Spinner } from "../../ui.jsx";
import { StepIcon } from "../flows/model.jsx";
import { RunPanel } from "../../components/RunPanel.jsx";
import { continueInPlayground } from "../Playground.jsx";
import { ResultsLink } from "../../RunResults.jsx";
import { AiProgress } from "../../AiProgress.jsx";
import { FileLink } from "../../FileLinks.jsx";
import { CopyButton } from "../../CopyButton.jsx";
import { REVIEW_HINT } from "./Setup.jsx";
import { StepFixPanel, TrialBanner, canFix, openFix } from "./StepFix.jsx";
import { canRerun, openRerun, RerunPanel, openEdit, EditStepPanel } from "./Rerun.jsx";
import { FLOW_STATUS_LABEL as STATUS_LABEL } from "../../lib/labels.js";
import { LIVE, decide, frs, pill } from "./model.jsx";
import { RunSimple } from "./RunSimple.jsx";
import { RunGraph, RunStats, RunTimeline, pickStep, spatialRun } from "./RunGraph.jsx";
import { Closable } from "../../components/Closable.jsx";
import { openChatSession } from "../Chats.jsx";
import { confirmDialog } from "../../Dialog.jsx";

// Stop: asks first once the run has been going a while or has AI steps
// done, since that work is lost (a run stopped in its first seconds is
// usually a mistake caught at once, and goes without asking)
async function stopRun(st) {
  const ai = (st.steps || []).filter(
    (s) => (s.type === "ai" || s.type === "improve") && s.status === "done",
  ).length;
  const ms = st.started ? Date.now() - new Date(st.started).getTime() : 0;
  if (
    (ai > 0 || ms > 5000) &&
    !(await confirmDialog(
      (ai ? `${ai} AI step${ai === 1 ? " has" : "s have"} finished. ` : "") +
        "The steps still to come will not run. You can start it again afterwards, from the beginning or from a step.",
      { title: `Stop ${st.flowName || "this run"}?`, ok: "Stop the run", danger: true },
    ))
  )
    return;
  backend.StopFlowRun(st.id).catch((e) => toast(errMsg(e), "error"));
}

// the details (steps, outputs, the activity log) or the simple view; the
// choice is remembered (S.layout is saved with the preferences)
const DETAILS = "frun:details";
// the Spatial canvas style's Details: one panel with tabs, like the
// wireframe's bottom drawer (the tab is kept with the layout)
const TAB = "frun:tab";
const setDetails = (on) => {
  S.layout[DETAILS] = on;
  update();
};

// --- run view -----------------------------------------------------------------------

// Rounds lists an Improve step's rounds: the AI's verdicts and a person's
// feedback, each with what changed for the next round.
function Rounds({ rounds }) {
  return (
    <ol className="fr-rounds" aria-label="Rounds">
      {rounds.map((r, i) => (
        <li key={i} className={r.by === "person" ? "by-person" : r.done ? "is-done" : ""}>
          <b>
            {r.by === "person" ? `You, after round ${r.round}` : `Round ${r.round}`}
            {r.by === "ai" ? (r.done ? " · done" : " · not done yet") : ""}
          </b>{" "}
          <span>{r.reason}</span>
          {r.changes && <small className="muted"> Changed: {r.changes}.</small>}
          {r.file && (
            <small>
              {" "}
              <FileLink path={r.file}>result</FileLink>
            </small>
          )}
        </li>
      ))}
    </ol>
  );
}

// ImproveReview: an Improve step waits for a person to approve its result
// or send feedback for another round.
function ImproveReview({ st }) {
  const r = frs(),
    rv = st.review,
    d = r.decision;
  const [edit, setEdit] = useState(false);
  useEffect(() => {
    d.edit = rv.output;
    d.prompt = "";
    update();
  }, [rv.step, rv.round]);
  const setD = (k, v) => {
    d[k] = v;
    update();
  };
  const done = rv.verdict === "done";
  return (
    <div className="card fr-review" role="region" aria-label="Review">
      <div className="card-head">
        <span className="fr-review-dot" />
        <h3>
          Review: {rv.title} · round {rv.round} of {rv.rounds}
        </h3>
        <Badge tone={done ? "ok" : "warn"}>{done ? "the AI thinks it is done" : rv.verdict}</Badge>
      </div>
      {rv.reason && (
        <p className="wf-desc">
          <Icon.spark /> {rv.reason}
        </p>
      )}
      {rv.history?.length > 1 && (
        <details>
          <summary className="muted">Earlier rounds ({rv.history.length})</summary>
          <Rounds rounds={rv.history} />
        </details>
      )}
      <ContentView title={rv.title} text={rv.output} />
      <div className="row-actions">
        <button className="btn primary" onClick={() => decide("continue")}>
          <Icon.check /> Approve, continue the flow
        </button>
        <button className="btn secondary danger-text" onClick={() => decide("stop")}>
          <Icon.x /> Stop the flow
        </button>
        <button className="link" onClick={() => setEdit(!edit)}>
          {edit ? "Hide the editor" : "Edit the result by hand"}
        </button>
      </div>
      {edit && (
        <div className="fr-iter">
          <textarea rows={8} value={d.edit ?? ""} onChange={(e) => setD("edit", e.target.value)} />
          <div className="row-actions">
            <button className="btn primary" onClick={() => decide("edit", { output: d.edit })}>
              Use this result
            </button>
          </div>
        </div>
      )}
      <div className="fr-iter">
        <label className="field">
          <span className="muted">
            Not there yet? Say what to change; the AI takes it into the next round
            {done ? "" : " (or leave it empty to let it go on)"}.
          </span>
          <textarea
            rows={3}
            value={d.prompt || ""}
            placeholder="e.g. Also handle the empty case, and keep the column names"
            onChange={(e) => setD("prompt", e.target.value)}
          />
        </label>
        <div className="row-actions">
          <button
            className="btn secondary"
            disabled={done && !d.prompt?.trim()}
            onClick={() => decide("next", { prompt: d.prompt || "" })}
          >
            <Icon.spark /> Another round
          </button>
        </div>
      </div>
    </div>
  );
}

function Review({ st }) {
  if (st.review?.choices?.length) return <ChoiceReview st={st} />;
  if (st.review?.type === "improve") return <ImproveReview st={st} />;
  return <ReviewStep st={st} />;
}

// a Decision the AI decides was not sure enough: a person chooses the path
function ChoiceReview({ st }) {
  const rv = st.review;
  const data = String(rv.output || "");
  return (
    <div className="card fr-review" role="region" aria-label="Choose the path">
      <div className="card-head">
        <span className="fr-review-dot" />
        <h3>Choose the path: {rv.title}</h3>
        <Badge tone="warn">waiting for you</Badge>
      </div>
      <p className="wf-desc">
        <Icon.spark /> {rv.verdict}.{rv.reason ? " " + rv.reason : ""}
      </p>
      {data.trim() && (
        <details>
          <summary className="muted">The data it decided on</summary>
          <pre className="code fr-pre">{data.length > 4000 ? data.slice(0, 4000) + "\n…" : data}</pre>
        </details>
      )}
      <div className="fr-choices" role="group" aria-label="Paths">
        {rv.choices.map((c) => (
          <button
            key={c.id}
            className={"btn " + (c.id === rv.suggested ? "primary" : "secondary")}
            title={c.hint ? "Take it when " + c.hint : ""}
            onClick={() => decide("choose", { branch: c.id })}
          >
            {c.label}
            {c.id === rv.suggested ? " (the AI's choice)" : ""}
          </button>
        ))}
        <button className="btn secondary danger-text" onClick={() => decide("stop")}>
          Stop the flow
        </button>
      </div>
      <small className="muted">
        If you choose another path than the AI, it is kept as a lesson for this step.
      </small>
    </div>
  );
}

function ReviewStep({ st }) {
  const r = frs(),
    rv = st.review,
    d = r.decision,
    f = r.flow;
  const node = f?.nodes.find((n) => n.id === rv.step);
  const [tab, setTab] = useState(r.tab);
  useEffect(() => {
    d.edit = rv.output;
    d.node ||= node ? JSON.parse(JSON.stringify(node)) : null;
    update();
  }, [rv.step, rv.output]);
  const setD = (k, v) => {
    d[k] = v;
    update();
  };
  const go = (t) => {
    r.tab = t;
    setTab(t);
  };
  const saveBox = (what) => (
    <label className="check">
      <input type="checkbox" checked={!!d.save} onChange={(e) => setD("save", e.target.checked)} /> Save to
      the flow for next time <span className="muted">({what}); otherwise just this run</span>
    </label>
  );
  return (
    <div className="card fr-review" role="region" aria-label="Review">
      <div className="card-head">
        <span className="fr-review-dot" />
        <h3>Review: {rv.title}</h3>
        <Badge tone="warn">waiting for you</Badge>
      </div>
      <p className="wf-desc">
        Check the result. Continue, stop the flow, or improve it first: the improved result goes on to the
        next steps.
      </p>
      <ContentView
        title={rv.title}
        text={rv.output}
        files={(() => {
          const s = st.steps.find((x) => x.id === rv.step);
          return [
            s?.inputFile && { label: "input", path: s.inputFile },
            s?.outputFile && { label: "output", path: s.outputFile },
          ].filter(Boolean);
        })()}
      />
      <div className="row-actions">
        <button className="btn primary" onClick={() => decide("continue")}>
          <Icon.check /> Looks good, continue
        </button>
        <button className="btn secondary" onClick={() => decide("no-more-reviews")}>
          Continue without more reviews
        </button>
        <button className="btn secondary danger-text" onClick={() => decide("stop")}>
          <Icon.x /> Stop the flow
        </button>
      </div>
      <Tabs
        className="tabs u-mt12"
        label="What to do with the result"
        idBase="fr-iter"
        items={[
          { id: "refine", label: "Refine with AI" },
          { id: "command", label: "Run a command" },
          { id: "edit", label: "Edit the result" },
          { id: "retry", label: "Change settings and run again" },
        ]}
        value={tab}
        onChange={go}
      />
      <p className="muted fr-tab-hint">{REVIEW_HINT[tab]}</p>
      <div className="fr-iter" id="fr-iter-panel" role="tabpanel" aria-labelledby={"fr-iter-" + tab}>
        {tab === "refine" && (
          <>
            <textarea
              rows={3}
              value={d.prompt || ""}
              placeholder={
                rv.type === "ai"
                  ? "e.g. Shorter, and add a risks section"
                  : "e.g. Keep only the failing tests and group them by package"
              }
              onChange={(e) => setD("prompt", e.target.value)}
            />
            {saveBox(rv.type === "ai" ? "added to the step's prompt" : "as an AI step after this one")}
            <div className="row-actions">
              <button
                className="btn primary"
                disabled={!d.prompt?.trim()}
                onClick={() => decide("refine", { prompt: d.prompt, save: !!d.save })}
              >
                <Icon.spark /> Refine
              </button>
            </div>
          </>
        )}
        {tab === "command" && (
          <>
            <input
              value={d.command || ""}
              placeholder="e.g. jq '.items[] | .name'   or   sort -u   or   grep -v DEBUG"
              className="u-mono"
              onChange={(e) => setD("command", e.target.value)}
            />
            <small className="muted">
              Runs in the project with the result on stdin; its output replaces the result.
            </small>
            {saveBox("as a command step after this one")}
            <div className="row-actions">
              <button
                className="btn primary"
                disabled={!d.command?.trim()}
                onClick={() => decide("command", { command: d.command, save: !!d.save })}
              >
                Run command
              </button>
            </div>
          </>
        )}
        {tab === "edit" && (
          <>
            <textarea rows={8} value={d.edit ?? ""} onChange={(e) => setD("edit", e.target.value)} />
            <div className="row-actions">
              <button className="btn primary" onClick={() => decide("edit", { output: d.edit })}>
                Use this result
              </button>
              <span className="muted">For this run only.</span>
            </div>
          </>
        )}
        {tab === "retry" && d.node && (
          <>
            {d.node.type === "tool" && (
              <label className="field">
                <span className="muted">
                  What the step should do (AI builds the arguments; leave empty to use the values below)
                </span>
                <textarea
                  rows={3}
                  value={d.node.instruction || ""}
                  onChange={(e) => {
                    d.node.instruction = e.target.value;
                    update();
                  }}
                />
              </label>
            )}
            {d.node.type === "tool" &&
              Object.keys(d.node.args || {}).map((k) => (
                <label key={k} className="field">
                  <span className="muted">
                    {k}
                    {d.node.instruction ? " (empty: AI fills it)" : ""}
                  </span>
                  <textarea
                    rows={/sql|query|body|json/i.test(k) ? 3 : 1}
                    value={d.node.args[k]}
                    className="u-mono"
                    onChange={(e) => {
                      d.node.args[k] = e.target.value;
                      update();
                    }}
                  />
                </label>
              ))}
            {d.node.type === "ai" && (
              <label className="field">
                <span className="muted">Prompt</span>
                <textarea
                  rows={5}
                  value={d.node.prompt || ""}
                  onChange={(e) => {
                    d.node.prompt = e.target.value;
                    update();
                  }}
                />
              </label>
            )}
            {d.node.type === "transform" && (
              <>
                {d.node.expr != null && (
                  <label className="field">
                    <span className="muted">Expression</span>
                    <input
                      value={d.node.expr || ""}
                      onChange={(e) => {
                        d.node.expr = e.target.value;
                        update();
                      }}
                    />
                  </label>
                )}
                {d.node.template != null && (
                  <label className="field">
                    <span className="muted">Template / instruction</span>
                    <textarea
                      rows={4}
                      value={d.node.template || ""}
                      onChange={(e) => {
                        d.node.template = e.target.value;
                        update();
                      }}
                    />
                  </label>
                )}
              </>
            )}
            {d.node.type === "merge" && (
              <label className="field">
                <span className="muted">Template</span>
                <textarea
                  rows={4}
                  value={d.node.template || ""}
                  onChange={(e) => {
                    d.node.template = e.target.value;
                    update();
                  }}
                />
              </label>
            )}
            {d.node.type === "output" && (
              <label className="field">
                <span className="muted">Content</span>
                <textarea
                  rows={4}
                  value={d.node.template || ""}
                  onChange={(e) => {
                    d.node.template = e.target.value;
                    update();
                  }}
                />
              </label>
            )}
            {saveBox("these settings")}
            <div className="row-actions">
              <button
                className="btn primary"
                onClick={() => decide("retry", { node: d.node, save: !!d.save })}
              >
                Run the step again
              </button>
            </div>
          </>
        )}
      </div>
    </div>
  );
}

function Steps({ st }) {
  const [open, setOpen] = useState({});
  const f = frs().flow;
  return (
    <div className="card">
      <div className="card-head">
        <Icon.workflow />
        <h3>Steps</h3>
        {st.items > 1 || st.passes > 1 ? (
          <Badge>
            {st.passes > 1 ? `run ${st.pass}/${st.passes}` : ""}
            {st.passes > 1 && st.items > 1 ? " · " : ""}
            {st.items > 1 ? `item ${st.item}/${st.items}` : ""}
          </Badge>
        ) : null}
        {st.itemLabel && <span className="muted fr-item">{st.itemLabel}</span>}
      </div>
      <ol className="fr-steps">
        {st.steps.map((s) => {
          const n = f?.nodes.find((x) => x.id === s.id) || { type: s.type, tool: s.tool };
          const can = !!(s.output || s.error || s.args || s.rounds?.length || s.context || s.why);
          return (
            <li key={s.id} className={"fr-step s-" + s.status} data-step={s.id}>
              <button
                className="fr-step-head"
                disabled={!can}
                onClick={() => setOpen({ ...open, [s.id]: !open[s.id] })}
                aria-expanded={!!open[s.id]}
              >
                <StepIcon n={n} tools={S.ws?.extensions || []} size={28} />
                <span className="fr-step-title">
                  <b>{s.title}</b>
                  <small>
                    {s.type === "tool"
                      ? String(s.tool || "").replace(/^builtin:(.*)$/, "$1 · built-in") +
                        (s.why ? " · arguments by AI" : n.instruction ? " · AI builds the arguments" : "")
                      : s.type}
                    {s.iterations
                      ? s.type === "improve"
                        ? ` · round ${s.iteration || 1} of at most ${s.iterations}`
                        : s.type === "loop"
                          ? ` · ${s.status === "running" ? `item ${s.iteration || 0} of ${s.iterations}` : `${s.iterations} item${s.iterations === 1 ? "" : "s"}`}`
                          : ` · ↻ item ${s.iteration}/${s.iterations}`
                      : s.attempts > 1
                        ? ` · ${s.attempts} attempts`
                        : ""}
                    {s.failedItems ? ` · ${s.failedItems} failed` : ""}
                    {s.path ? ` · → ${s.path}` : ""}
                    {s.confidence ? ` · AI ${s.confidence}% sure` : ""}
                    {s.notes?.length ? " · " + s.notes[s.notes.length - 1] : ""}
                  </small>
                </span>
                {s.status === "running" ? (
                  <Spinner />
                ) : (
                  <Pill s={pill(s.status)} label={STATUS_LABEL[s.status] || s.status} />
                )}
                <span className="muted fr-dur">{s.durationMs ? fmtMs(s.durationMs) : ""}</span>
              </button>
              {open[s.id] && (
                <div className="fr-step-body">
                  {s.error && (
                    <div className={"banner " + (s.status === "skipped" ? "" : "error")}>{s.error}</div>
                  )}
                  {s.args && Object.keys(s.args).length > 0 && (
                    <div className="fr-args">
                      <div className="muted">
                        {s.why ? (
                          <>
                            <Icon.spark /> Arguments chosen by AI · {s.why}
                          </>
                        ) : (
                          "Arguments"
                        )}
                      </div>
                      {Object.entries(s.args).map(([k, v]) => (
                        <div key={k} className="fr-arg">
                          <code className="inline-code" data-nofile>
                            {k}
                          </code>
                          <pre className="code fr-pre">
                            {typeof v === "string" ? v : JSON.stringify(v, null, 2)}
                          </pre>
                        </div>
                      ))}
                    </div>
                  )}
                  {s.rounds?.length > 0 && <Rounds rounds={s.rounds} />}
                  {s.context && <ContextReport r={s.context} />}
                  {s.type === "decision" && s.why && (
                    <p className="fr-why">
                      <Icon.spark /> {s.why}
                      {s.confidence ? <span className="muted"> · {s.confidence}% sure</span> : ""}
                    </p>
                  )}
                  {(s.output || s.outputFile) && (
                    <ContentView
                      title={s.title}
                      text={s.output}
                      files={[
                        s.inputFile && { label: "input", path: s.inputFile },
                        s.outputFile &&
                          s.args && { label: "args.json", path: s.outputFile.replace(/[^/]+$/, "args.json") },
                        s.outputFile && { label: "output", path: s.outputFile },
                      ].filter(Boolean)}
                    />
                  )}
                  {s.truncated && (
                    <small className="muted">Shortened for display; the output file has all of it.</small>
                  )}
                </div>
              )}
              {canRerun(st, s) && (
                <div className="fr-step-actions">
                  {canFix(st, s) && (
                    <button className="link" onClick={() => openFix(st, s)}>
                      <Icon.spark /> {s.status === "failed" ? "Fix with AI" : "Improve"}
                    </button>
                  )}
                  {canFix(st, s) && (
                    <button
                      className="link"
                      onClick={() => openEdit(st, s)}
                      title="Change this step's prompt, template or arguments by hand, and try it"
                    >
                      <Icon.pencil /> Edit this step
                    </button>
                  )}
                  <button
                    className="link"
                    onClick={() => openRerun(st, s)}
                    title="Run this step and the ones after it again; the steps before keep their results. You can change what it receives first."
                  >
                    <Icon.refresh /> Run again from here
                  </button>
                  {st.trial?.steps?.some((x) => x.id === s.id) && (
                    <Badge tone="info" title={st.trial.steps.find((x) => x.id === s.id)?.why}>
                      changed in this trial
                    </Badge>
                  )}
                </div>
              )}
              {frs().fix?.runId === st.id && frs().fix?.stepId === s.id && <StepFixPanel st={st} s={s} />}
              {frs().rerun?.runId === st.id && frs().rerun?.stepId === s.id && <RerunPanel />}
              {frs().edit?.runId === st.id && frs().edit?.stepId === s.id && <EditStepPanel />}
            </li>
          );
        })}
      </ol>
    </div>
  );
}

export function Outputs({ st }) {
  if (!st.outputs?.length) return null;
  return (
    <div className="card">
      <div className="card-head">
        <Icon.files />
        <h3>Outputs</h3>
        <Badge>{st.outputs.length}</Badge>
      </div>
      {st.outputs.map((o, k) => (
        <details key={k} className="fr-out" open={o.show || k === st.outputs.length - 1}>
          <summary>
            <b>{o.title}</b> <Badge>{o.format.toUpperCase()}</Badge>
            {o.item && <span className="muted"> · {o.item}</span>}
            {o.saved?.map((p) => (
              <span key={p}>
                {" "}
                · <FileLink path={p}>{p}</FileLink>
              </span>
            ))}
            {o.copied && <Badge tone="ok">copied</Badge>}
            {o.tools?.map((t) => (
              <Badge key={t} tone="info">
                sent to {t}
              </Badge>
            ))}
            <CopyButton text={o.content} format={o.format === "txt" ? "" : o.format} />
          </summary>
          {o.errors?.map((e, j) => (
            <div key={j} className="banner error">
              {e}
            </div>
          ))}
          <ContentView
            title={o.title}
            text={o.content}
            format={o.format === "txt" ? undefined : o.format}
            files={(o.saved || []).map((p) => ({ label: p.split("/").pop(), path: p }))}
          />
        </details>
      ))}
    </div>
  );
}

// ChatRunNote: how a run belongs to a Chatflow (its setup for a chat, its
// setup alone, or a tool the chat ran), with the way to the chat
function ChatRunNote({ st }) {
  const c = st.options?.chat;
  if (!c) return null;
  const live = LIVE.includes(st.status);
  const open = c.session && (
    <button className="btn primary" onClick={() => openChatSession(st.flowId, c.session)}>
      <Icon.chat /> Open chat
    </button>
  );
  if (c.role === "tool")
    return (
      <div className="banner fr-chatnote">
        <span>
          <Icon.chat /> A tool the chat ran
          {c.tool ? (
            <>
              {" "}
              (<b>{c.tool}</b>)
            </>
          ) : null}
          , for a question in a chat session.
        </span>
        {c.session && (
          <button className="btn secondary" onClick={() => openChatSession(st.flowId, c.session)}>
            Open the chat
          </button>
        )}
      </div>
    );
  if (c.role === "setup-only")
    return (
      <div className="banner fr-chatnote">
        <span>
          <Icon.chat /> The chat's setup, run alone to try it: no chat session is made. <b>Start chat</b> runs
          it for a chat.
        </span>
      </div>
    );
  if (live)
    return (
      <div className="banner fr-chatnote">
        <span>
          <Icon.chat /> Setting up a chat: when these steps are done, the chat opens with what they gave. The
          Chat step and the tools after it are not run here.
        </span>
        {open}
      </div>
    );
  if (st.status === "done")
    return (
      <div className="banner ok fr-chatnote">
        <span>
          <Icon.check /> <b>Chat ready.</b> The session has what these steps gave; ask your questions there.
        </span>
        {open}
      </div>
    );
  return (
    <div className="banner error fr-chatnote">
      <span>
        <b>No chat session was made:</b> the setup did not finish. See the step that failed (Details), fix it
        here or in the playground, then <b>Start chat</b> again.
      </span>
    </div>
  );
}

// RunTabs: Details in the Spatial canvas style. The same parts as the other
// styles' Details (the steps, the outputs, the activity log), each on a tab,
// under the run's timeline.
function RunTabs({ st, evs, live }) {
  const tab = S.layout[TAB] || "activity";
  const set = (t) => {
    S.layout[TAB] = t;
    update();
  };
  return (
    <section className="rg-drawer" aria-label="Run details">
      <Tabs
        items={[
          { id: "activity", label: "Activity" },
          { id: "outputs", label: `Outputs${st.outputs?.length ? " · " + st.outputs.length : ""}` },
          { id: "debug", label: `Debug · ${evs.length}` },
        ]}
        value={tab}
        onChange={set}
        label="Run details"
        idBase="frun-tab"
        className="seg rg-tabs"
        tabClass=""
        onClass="on"
      />
      <RunTimeline st={st} />
      <TabPanel idBase="frun-tab" value={tab} className="rg-tab-body">
        {tab === "activity" && (
          <>
            {st.status === "running" && <AiProgress evs={evs} />}
            <Steps st={st} />
          </>
        )}
        {tab === "outputs" &&
          (st.outputs?.length ? <Outputs st={st} /> : <p className="muted">No outputs yet.</p>)}
        {tab === "debug" && (
          <RunPanel
            st={{ id: "flow", cmd: st.flowName, status: live ? "running" : st.status, lastRun: st.id }}
            evs={evs}
            running={live}
          />
        )}
      </TabPanel>
    </section>
  );
}

export function RunView({ st }) {
  const r = frs(),
    evs = S.events[st.id] || [],
    live = LIVE.includes(st.status),
    details = !!S.layout[DETAILS],
    spatial = spatialRun();
  return (
    <>
      {!S.runner && (
        <Crumbs
          items={[
            [
              "Flows",
              () => {
                S.view = "flows";
                update();
              },
            ],
            [
              "Runs",
              () => {
                r.runId = "";
                update();
              },
            ],
            [
              st.flowName,
              () => {
                r.runId = "";
                update();
              },
            ],
            [
              (st.options?.chat?.role === "setup"
                ? "Chat setup · "
                : st.options?.chat?.role === "tool"
                  ? "Chat tool · "
                  : "Run · ") +
                new Date(st.started).toLocaleString([], { dateStyle: "medium", timeStyle: "short" }),
              null,
            ],
          ]}
        />
      )}
      <header className="view-head">
        <h1>{st.flowName}</h1>
        <Pill s={pill(st.status)} label={STATUS_LABEL[st.status] || st.status} />
        <div className="head-controls">
          <PanelToggle label="Progress" />
          <div className="seg frs-switch" role="group" aria-label="How much to show">
            <button className={details ? "" : "on"} aria-pressed={!details} onClick={() => setDetails(false)}>
              Simple
            </button>
            <button className={details ? "on" : ""} aria-pressed={details} onClick={() => setDetails(true)}>
              Details
            </button>
          </div>
          {live && (
            <button className="btn secondary danger-text" onClick={() => stopRun(st)}>
              <Icon.x /> Stop
            </button>
          )}
          {!S.runner && (
            <button
              className="btn secondary"
              onClick={() => {
                // Ask AI fills in the rest of its state when it opens
                Object.assign((S.pg ||= {}), { loaded: false, sel: st.id });
                S.view = "playground";
                update();
              }}
            >
              Watch in the playground
            </button>
          )}
          {!live && !S.runner && (
            <button
              className="btn secondary"
              title="Ask follow-up questions about this run's results"
              onClick={() => continueInPlayground([st.id])}
            >
              <Icon.history /> Continue in the playground
            </button>
          )}
          {st.status === "done" && !st.trial && !S.runner && (
            <button
              className="btn secondary"
              title="Save this run's inputs, and what its tool and AI steps returned, as a test the flow must keep passing"
              onClick={async () => {
                try {
                  const res = await backend.KeepRunAsTest(st.id, "");
                  toast((res.notes || [])[0] || "Kept as a test of the flow.");
                } catch (e) {
                  toast(errMsg(e), "error");
                }
              }}
            >
              <Icon.check /> Keep as a test
            </button>
          )}
          {!live && (
            <button
              className="btn primary"
              onClick={() => {
                r.runId = "";
                update();
              }}
            >
              {st.options?.chat?.role === "setup" ? "Start another chat" : "Run again"}
            </button>
          )}
          {!live && !S.runner && (
            <button
              className="btn secondary fr-switch"
              onClick={() => {
                r.runId = "";
                update();
              }}
            >
              All flows
            </button>
          )}
        </div>
      </header>
      <ChatRunNote st={st} />
      {/* in this style a step waiting for you sits beside the graph, over
          the run's numbers (wireframe "Runs · Review"); under it when narrow */}
      {spatial && (
        <div className="rg-wrap">
          <RunGraph st={st} onPick={(id) => pickStep(id, setDetails)} />
          {st.status === "review" && st.review ? (
            <div className="rg-side">
              <Review st={st} />
              <RunStats st={st} />
            </div>
          ) : (
            <RunStats st={st} />
          )}
        </div>
      )}
      {!details && <RunSimple st={st} runs={r.runs} onDetails={() => setDetails(true)} />}
      {details && st.status === "scheduled" && (
        <div className="banner">
          Starts at {new Date(st.options.startAt).toLocaleString()}. Keep the app open; you can stop it before
          then.
        </div>
      )}
      {st.trial && (
        <Closable
          id={st.id + ":trial"}
          summary={st.trial.applied ? "The trial's change is saved." : "Trial of a change, not saved yet."}
        >
          <TrialBanner st={st} />
        </Closable>
      )}
      {details && st.error && st.status !== "done" && (
        <Closable id={st.id + ":error"} error={st.status !== "stopped"} summary={st.error}>
          <div className={"banner " + (st.status === "stopped" ? "" : "error")}>{st.error}</div>
        </Closable>
      )}
      {!live && <ResultsLink id={st.id} ended />}
      {st.changes?.length > 0 && (
        <div className="banner fr-saved">
          <Icon.check /> Saved to the flow: {st.changes.join("; ")}
        </div>
      )}
      {!spatial && st.status === "review" && st.review && <Review st={st} />}
      {details && spatial && <RunTabs st={st} evs={evs} live={live} />}
      {details && !spatial && st.status === "running" && <AiProgress evs={evs} />}
      {!live && st.outputs?.length > 0 && !(details && spatial) && <Outputs st={st} />}
      {details && !spatial && <Steps st={st} />}
      {details && !spatial && (live || !st.outputs?.length) && <Outputs st={st} />}
      {details && !spatial && (
        <details className="fr-activity">
          <summary className="muted">Activity and debug log · {evs.length} events</summary>
          <RunPanel
            st={{ id: "flow", cmd: st.flowName, status: live ? "running" : st.status, lastRun: st.id }}
            evs={evs}
            running={live}
          />
        </details>
      )}
    </>
  );
}
