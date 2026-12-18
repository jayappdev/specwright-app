// Run flows: execute a flow from the Flow designer.
//   left     flows and their recent runs
//   main     run setup (inputs, credentials, options) or the live run: steps,
//            the review panel (accept, stop, refine with AI, run a command,
//            edit, change settings and retry), outputs and activity
//   sidebar  progress and metrics: steps, elapsed time, tokens, credits, tools
import { HideListButton, ListRail, listHidden } from "../components/ListPane.jsx";
import { panelOpen } from "../components/ContextPanel.jsx";
import { Pager, FilterChips, countBy, pageGroups } from "../Pager.jsx";
import { TAG } from "./flows/Triggers.jsx";
import { registerPlace } from "../navigation.js";
import { FlowFilterBar, FlowGroup, FlowTagChips, flowFilter, groupFlows } from "../flowLists.jsx";
import { dragProps, loadLayout } from "../listLayout.jsx";
import { useEffect, useState } from "react";
import { FLOW_STATUS_LABEL as STATUS_LABEL } from "../lib/labels.js";
import { backend } from "../api/backend.js";
import { openFlowGuide } from "./FlowGuide.jsx";
import { EmptyState, RefreshButton, usePoll, ListHead, Skeleton, Badge, useClock } from "../ui.jsx";
import { Pane } from "../Pane.jsx";
import { S, update, toast, errMsg, usageOf, fmtK, fmtMs, isCopilot, refreshExtensions } from "../store.js";
import { Pill } from "../ui.jsx";
import { NeedWorkspace } from "./Wizard.jsx";
import { ago } from "../lib/time.js";
import { WHEN, inWhen, whenLabel } from "../lib/when.js";
import { Setup } from "./flowrun/Setup.jsx";
import { runProgress, workSteps } from "./flowrun/RunSimple.jsx";
import { RunView } from "./flowrun/RunView.jsx";
import { LIVE, frs, loadAll, FLOWRUN_POLL, loadFlow, openRun, pill } from "./flowrun/model.jsx";
// what other screens open through this view (some by a dynamic import)
export { openFlowRunner, showFlowRun } from "./flowrun/model.jsx";

// --- sidebar ------------------------------------------------------------------------

function Sidebar({ st }) {
  const evs = S.events[st.id] || [],
    u = st.usage || {},
    ev = usageOf(evs);
  const pct = Math.round(runProgress(st) * 100); // the same measure as the simple view
  useClock(LIVE.includes(st.status));
  const elapsed = (st.ended ? Date.parse(st.ended) : Date.now()) - Date.parse(st.started);
  const tokens = Math.max(u.input_tokens + u.output_tokens || 0, ev.in + ev.out);
  const M = ({ v, l }) => (
    <div className="fr-m">
      <b>{v}</b>
      <span>{l}</span>
    </div>
  );
  return (
    <aside className="fr-side" aria-label="Progress and metrics">
      <div className="fr-ring" style={{ "--p": pct }}>
        <span>
          <b>{["done"].includes(st.status) ? 100 : pct}%</b>
          <small>{STATUS_LABEL[st.status]}</small>
        </span>
      </div>
      {(st.items > 1 || st.passes > 1) && (
        <p className="muted fr-center">
          {st.passes > 1 && `Run ${st.pass} of ${st.passes}`}
          {st.passes > 1 && st.items > 1 && " · "}
          {st.items > 1 && `item ${st.item} of ${st.items}`}
        </p>
      )}
      <ul className="fr-mini">
        {workSteps(st).map((s) => (
          <li key={s.id} className={"s-" + s.status}>
            <span className="fr-dot" />
            {s.title}
            <span className="muted">{s.durationMs ? fmtMs(s.durationMs) : ""}</span>
          </li>
        ))}
      </ul>
      <h4>Metrics</h4>
      <div className="fr-metrics">
        <M v={fmtMs(Math.max(0, elapsed))} l="Elapsed" />
        <M v={fmtK(tokens)} l="Tokens" />
        <M
          v={
            isCopilot() ? u.premium_requests || ev.premium || 0 : "$" + (u.cost_usd || ev.usd || 0).toFixed(3)
          }
          l={isCopilot() ? "Premium requests" : "Cost"}
        />
        <M v={u.model_calls || ev.calls || 0} l="AI calls" />
        <M v={u.tool_calls || ev.tools || 0} l="Tool runs" />
        <M v={st.outputs?.length || 0} l="Outputs" />
      </div>
      <p className="muted fr-saves">
        Saves about <b>{st.minutesSaved * Math.max(1, (st.passes || 1) * (st.items || 1))} min</b> of manual
        work when it completes.
      </p>
    </aside>
  );
}

// --- screen ---------------------------------------------------------------------------

// WhenFilter: runs by when they started: the last hour, day, week or month,
// or the last N days you type. A longer period loads more runs (loadAll).
function WhenFilter({ ff, count }) {
  const [typing, setTyping] = useState(false);
  if (!ff.when && !count("") && !typing) return null; // no flow has run yet
  const known = WHEN.some(([v]) => v === ff.when);
  const custom = typing || (ff.when && !known);
  const pick = (v) => {
    const was = ff.when || "";
    ff.when = v;
    update();
    // the list holds the latest 100 runs; a period needs the ones before them
    if (!!v !== !!was) loadAll();
  };
  const n = (w) => count(w);
  return (
    <div className="fr-when">
      <label className="fr-when-pick">
        <span className="fchips-label">When</span>
        <select
          value={custom ? "custom" : ff.when || ""}
          aria-label="Show runs from"
          onChange={(e) => {
            const v = e.target.value;
            setTyping(v === "custom");
            if (v === "custom") pick(ff.when && !known ? ff.when : "3d");
            else pick(v);
          }}
        >
          <option value="">Any time ({n("")})</option>
          {WHEN.map(([v, l]) => (
            <option key={v} value={v}>
              {l} ({n(v)})
            </option>
          ))}
          <option value="custom">Last … days</option>
        </select>
      </label>
      {custom && (
        <label className="fr-when-days">
          <span className="muted">Last</span>
          <input
            type="number"
            min={1}
            max={3650}
            value={parseInt(ff.when, 10) || ""}
            aria-label="Runs from the last how many days"
            onChange={(e) => {
              const d = Math.min(3650, Math.max(0, parseInt(e.target.value, 10) || 0));
              if (d) pick(d + "d");
            }}
          />
          <span className="muted">
            days ({n(ff.when)} run{n(ff.when) === 1 ? "" : "s"})
          </span>
        </label>
      )}
    </div>
  );
}

export function FlowRun() {
  const r = frs();
  useEffect(() => {
    if (S.ws) {
      loadAll();
      refreshExtensions();
      loadLayout();
    }
  }, [S.ws?.root]);
  usePoll(() => S.ws && loadAll(), FLOWRUN_POLL * 1000, [S.ws?.root]);
  if (!S.ws) return <NeedWorkspace what="the flow runner" />;
  const st = r.runId ? S.flowRuns[r.runId] : null;
  // a flow's latest runs; with a time filter, its runs in that time (more of them)
  const when = flowFilter("runner").when || "";
  const runsOf = (id) =>
    r.runs.filter((x) => x.workflow === id && inWhen(x.started, when)).slice(0, when ? 20 : 6);
  return (
    <div
      className={
        "files frun" +
        (st && panelOpen() ? " with-side" : "") +
        (S.runner ? " frun-runner" : "") +
        (listHidden("runs") && !S.runner ? " list-hidden" : "")
      }
    >
      {!S.runner && !listHidden("runs") && (
        <Pane k="flowrun" v="--pane-l" pane=".ftree" min={200} max={480} label="Resize the flow list" />
      )}
      {!S.runner && listHidden("runs") && <ListRail id="runs" label="Flows" count={r.flows?.length} />}
      {st && panelOpen() && (
        <Pane
          k="flowrun-side"
          v="--pane-r"
          pane=".fr-side"
          edge="left"
          min={200}
          max={480}
          label="Resize the progress panel"
        />
      )}
      {!S.runner && !listHidden("runs") && (
        <nav className="ftree" aria-label="Flows and runs">
          <ListHead title="Runs" count={r.flows?.length}>
            <HideListButton id="runs" />
            <RefreshButton
              label="Refresh the flows, their runs and schedules"
              every={FLOWRUN_POLL}
              onRefresh={loadAll}
            />
          </ListHead>
          <FlowFilterBar area="runner" list={r.flows} />
          {(() => {
            const ff = flowFilter("runner");
            // how a flow runs now: waiting in the queue, scheduled, or by hand
            const runOf = (f) =>
              (r.queue || []).some((q) => q.flow === f.id)
                ? "waiting"
                : (r.triggers || []).some(
                      (t) => t.flowId === f.id && t.trigger.enabled && !t.notHere && t.upcoming?.length,
                    )
                  ? "scheduled"
                  : "manual";
            const kindOf = (f) => (f.chat ? "chat" : "flow");
            // ran in the chosen time (Flows › Runs › When)
            const ranIn = (f, w) => (r.runs || []).some((x) => x.workflow === f.id && inWhen(x.started, w));
            const flows = (r.flows || []).filter(
              (f) =>
                (!ff.run || runOf(f) === ff.run) &&
                (!ff.kind || kindOf(f) === ff.kind) &&
                (!ff.when || ranIn(f, ff.when)),
            );
            const all = groupFlows(flows, ff);
            const { groups: paged, pg } = pageGroups(
              "runner",
              all.map((g) => [g.key, g.items, g]),
              [ff.q, (ff.tags || []).join(","), ff.run, ff.kind, ff.when].join("|"),
            );
            const groups = paged.map(([, items, g]) => ({ ...g, items }));
            const chips = (
              <>
                <FilterChips
                  label="Runs"
                  value={ff.run}
                  total={(r.flows || []).length}
                  options={countBy(r.flows || [], runOf, {
                    waiting: "Waiting",
                    scheduled: "Scheduled",
                    manual: "By hand",
                  })}
                  onChange={(v) => ((ff.run = v), update())}
                />
                <FilterChips
                  label="Kind"
                  value={ff.kind}
                  total={(r.flows || []).length}
                  options={countBy(r.flows || [], kindOf, { flow: "Flows", chat: "Chatflows" })}
                  onChange={(v) => ((ff.kind = v), update())}
                />
                <WhenFilter
                  ff={ff}
                  count={(w) =>
                    (r.runs || []).filter(
                      (x) => inWhen(x.started, w) && (r.flows || []).some((f) => f.id === x.workflow),
                    ).length
                  }
                />
              </>
            );
            if ((r.flows || []).length && !groups.length)
              return (
                <>
                  {chips}
                  <p className="muted u-p-4-8">
                    {ff.when ? `No flow ran in the ${whenLabel(ff.when).toLowerCase()}.` : "No flow matches."}
                  </p>
                </>
              );
            return (
              <>
                {chips}
                {groups.map((g) => (
                  <FlowGroup
                    key={g.key}
                    area="runner"
                    name={g.name}
                    heading={g.heading}
                    count={all.find((a) => a.key === g.key)?.items.length || g.items.length}
                    groups={all.length}
                  >
                    {g.items.map((f) => (
                      <div key={f.id} className="fr-flow" {...dragProps("flows", f.id)}>
                        <button
                          className={"run-item" + (r.flowId === f.id && !r.runId ? " active" : "")}
                          onClick={() => {
                            r.runId = "";
                            loadFlow(f.id);
                          }}
                        >
                          <span className="run-item-top">
                            <b>{f.name}</b>
                          </span>
                          <small>
                            {f.steps} steps · {f.outputs} outputs
                          </small>
                          <FlowTagChips tags={f.tags} area="runner" />
                          {(() => {
                            const next = (r.triggers || [])
                              .filter(
                                (t) =>
                                  t.flowId === f.id && t.trigger.enabled && !t.notHere && t.upcoming?.length,
                              )
                              .map((t) => new Date(t.upcoming[0]))
                              .sort((a, b) => a - b)[0];
                            // changed outside Flow Studio: its triggers wait for you (Triggers panel)
                            if (!next && (r.triggers || []).some((t) => t.flowId === f.id && t.notHere))
                              return (
                                <small className="fr-next">
                                  <Badge tone="warn">triggers off on this computer</Badge>
                                </small>
                              );
                            return next ? (
                              <small className="fr-next">
                                <Badge className="badge-sched">scheduled</Badge> next{" "}
                                {next.toLocaleString([], {
                                  weekday: "short",
                                  hour: "2-digit",
                                  minute: "2-digit",
                                })}
                              </small>
                            ) : null;
                          })()}
                          {(r.queue || [])
                            .filter((q) => q.flow === f.id)
                            .map((q) => (
                              <small key={q.id} className="fr-queued">
                                <Badge>waiting</Badge>{" "}
                                <span title={q.why}>
                                  {q.triggerName}
                                  {q.attempt ? ` · retry ${q.attempt}` : ""}
                                  {q.notBefore && new Date(q.notBefore) > new Date()
                                    ? ` · at ${new Date(q.notBefore).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}`
                                    : " · when the flow is free"}
                                </span>{" "}
                                <button
                                  className="link"
                                  onClick={async (e) => {
                                    e.stopPropagation();
                                    await backend.CancelQueued(q.id).catch((x) => toast(errMsg(x), "error"));
                                    loadAll();
                                  }}
                                >
                                  Cancel
                                </button>
                              </small>
                            ))}
                        </button>
                        {runsOf(f.id).map((x) => {
                          const live = S.flowRuns[x.id]?.status || x.state;
                          return (
                            <button
                              key={x.id}
                              className={"run-item fr-run-item" + (r.runId === x.id ? " active" : "")}
                              onClick={() => openRun(x.id)}
                            >
                              <span className="run-item-top">
                                <span title={new Date(x.started).toLocaleString()}>
                                  {ago(x.started)}
                                  {(x.kind === "flow-trial" || S.flowRuns[x.id]?.trial) && (
                                    <Badge tone="info" className="u-ml6">
                                      trial
                                    </Badge>
                                  )}
                                  {(x.trigger || S.flowRuns[x.id]?.options?.trigger) && (
                                    <Badge
                                      className="badge-sched u-ml6"
                                      title={
                                        "Started by " +
                                        (x.triggerName ||
                                          S.flowRuns[x.id]?.options?.trigger?.name ||
                                          "a trigger")
                                      }
                                    >
                                      {x.trigger ||
                                        TAG[S.flowRuns[x.id]?.options?.trigger?.kind] ||
                                        "trigger"}
                                    </Badge>
                                  )}
                                </span>
                                <Pill s={pill(live)} label={STATUS_LABEL[live] || live} />
                              </span>
                            </button>
                          );
                        })}
                      </div>
                    ))}
                  </FlowGroup>
                ))}
                <Pager pg={pg} compact noun="flows" />
              </>
            );
          })()}
          {!r.flows && <Skeleton rows={4} />}
          {r.flows && !r.flows.length && (
            <EmptyState
              compact
              title="No flows yet"
              actions={[
                [
                  "Design a flow",
                  () => {
                    S.view = "flows";
                    update();
                  },
                  true,
                ],
                ["Try an example", () => openFlowGuide("")],
              ]}
            >
              A flow strings tools, AI steps and outputs together. Design one, or start from an example in the
              Flow step guide.
            </EmptyState>
          )}
        </nav>
      )}
      <div className="fview">
        {/* the form gives way to the run, which slides up into its place */}
        <div key={st ? "run:" + st.id : "setup"} className="fview-in">
          {st ? <RunView st={st} /> : r.flow ? <Setup /> : <p className="muted">Choose a flow.</p>}
        </div>
      </div>
      {st && panelOpen() && <Sidebar st={st} />}
    </div>
  );
}

// Back / Forward: the run open in Run flows, or the flow chosen there (navigation.js)
registerPlace("flowrun", {
  key: () => (S.frun?.runId ? "run:" + S.frun.runId : S.frun?.flowId ? "flow:" + S.frun.flowId : ""),
  restore: (k) => {
    const [kind, id] = [k.slice(0, k.indexOf(":")), k.slice(k.indexOf(":") + 1)];
    if (kind === "run") return openRun(id);
    frs().runId = "";
    return loadFlow(id);
  },
});
