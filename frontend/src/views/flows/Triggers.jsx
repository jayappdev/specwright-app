// Flow Designer › Inputs › Triggers: ways the flow starts by itself.
//   - a schedule: once, every N minutes / hours / days, daily or weekly,
//     until a time or for a number of runs;
//   - after another flow: when its run completes (fails, is stopped);
//   - when files change: files matching patterns are created, modified or
//     deleted (one run per burst of changes);
//   - a watch: every few minutes a read-only tool is asked, and the flow
//     starts on new items in its answer or when a value in it changes;
//   - when a knowledge base changes: it is indexed again, or the Knowledge
//     Builder publishes it.
// Each gives the values of the flow's inputs, which can use what started
// the run ({{trigger.files}}, {{trigger.output}}, …). Secret values are saved encrypted on this computer (never
// in the flow file). The trigger's state (next and last run) comes from the
// backend, which runs the schedules while the project is open, and picks
// them up again when the app starts.
import { useEffect, useState } from "react";
import { backend } from "../../api/backend.js";
import { toast, errMsg, featureOn } from "../../store.js";
import { Icon, Badge, useEvery } from "../../ui.jsx";
import { DateTimeField } from "../../DateTimeField.jsx";
import { fl, changed, ToolOptions } from "./model.jsx";

const flowChanged = changed;

const MODES = [
  ["once", "Once"],
  ["every", "Every…"],
  ["daily", "Daily"],
  ["weekly", "Weekly"],
];
const DAYS = [
  ["mon", "Mon"],
  ["tue", "Tue"],
  ["wed", "Wed"],
  ["thu", "Thu"],
  ["fri", "Fri"],
  ["sat", "Sat"],
  ["sun", "Sun"],
];
const when = (t) =>
  t
    ? new Date(t).toLocaleString([], {
        weekday: "short",
        month: "short",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      })
    : "";

export function TriggersEditor() {
  const f = fl(),
    flow = f.flow;
  const [views, setViews] = useState([]);
  // dashboard alerts that start this flow (set on the dashboard, listed here)
  const [alerts, setAlerts] = useState([]);
  const load = () => {
    if (featureOn("dashboards"))
      backend
        .FlowAlertTriggers(flow.id)
        .then((a) => setAlerts(a || []))
        .catch(() => {});
    return backend
      .FlowTriggers(flow.id)
      .then((v) => setViews(v || []))
      .catch(() => {});
  };
  useEffect(() => {
    load();
  }, [flow.id, flow.rev]);
  useEvery(20000, load, [flow.id, flow.rev]);
  const list = (flow.triggers ||= []);
  const add = (kind) => {
    const ids = new Set(list.map((t) => t.id));
    const base = {
      schedule: "schedule",
      flow: "after-flow",
      files: "files",
      watch: "watch",
      knowledge: "knowledge",
    }[kind];
    let n = 1;
    while (ids.has(base + "-" + n)) n++;
    const t = { id: base + "-" + n, kind, enabled: true, inputs: {} };
    if (kind === "schedule")
      Object.assign(t, { name: "Schedule " + n, schedule: { mode: "daily", time: "09:00" } });
    if (kind === "flow") Object.assign(t, { name: "After another flow", after: { flow: "", on: ["done"] } });
    if (kind === "files")
      Object.assign(t, { name: "When files change", files: { paths: ["src/**"], ops: [], wait: 5 } });
    if (kind === "watch")
      Object.assign(t, { name: "Watch " + n, watch: { tool: "", every: 15, mode: "items", key: "id" } });
    if (kind === "knowledge")
      Object.assign(t, { name: "When a knowledge base changes", knowledge: { kb: "", on: ["published"] } });
    list.push(t);
    changed();
  };
  return (
    <div className="fl-triggers">
      <h4>
        Triggers <span className="muted u-fw-normal u-case-none">· start this flow by itself</span>
      </h4>
      {!list.length && !alerts.length && (
        <p className="muted fl-help">
          None: the flow runs when you press Run. A trigger runs it by itself: at a time or every so often,
          after another flow, when files change, when a tool you choose shows something new, or when a
          knowledge base is indexed or published. Triggers work while this project is open in Flow Studio;
          schedules pick up again after the app was closed or the computer asleep.
        </p>
      )}
      {views.some((v) => v.notHere) && <NotHereBanner flowId={flow.id} reload={load} />}
      {list.map((t, i) => (
        <TriggerCard
          key={t.id}
          t={t}
          v={views.find((x) => x.trigger.id === t.id)}
          remove={() => {
            list.splice(i, 1);
            changed();
          }}
          reload={load}
        />
      ))}
      {alerts.length > 0 && (
        <div className="fl-trigger-alerts">
          <p className="muted fl-help">Dashboard alerts also start this flow when they fire:</p>
          <ul>
            {alerts.map((a) => (
              <li key={a.dashboard + "/" + a.alert}>
                <b>{a.name}</b> <span className="muted">({a.severity})</span> on{" "}
                <button
                  className="link"
                  onClick={() => import("../Dashboards.jsx").then((m) => m.showDashboard(a.dashboard))}
                >
                  {a.dashboardName}
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
      <div className="row-actions">
        <button className="btn secondary" onClick={() => add("schedule")}>
          <Icon.plus /> Add a schedule
        </button>
        <button className="btn secondary" onClick={() => add("flow")}>
          <Icon.plus /> After another flow
        </button>
        <button className="btn secondary" onClick={() => add("files")}>
          <Icon.plus /> When files change
        </button>
        <button className="btn secondary" onClick={() => add("watch")}>
          <Icon.plus /> Watch for something new
        </button>
        {featureOn("knowledge") && (
          <button className="btn secondary" onClick={() => add("knowledge")}>
            <Icon.plus /> When a knowledge base changes
          </button>
        )}
      </div>
    </div>
  );
}

// NotHereBanner: the flow's file changed outside Flow Studio (a cloned
// repository, a git pull, an AI's file edits), so its triggers do not start
// by themselves on this computer until the person has looked at them.
function NotHereBanner({ flowId, reload }) {
  const [busy, setBusy] = useState(false);
  return (
    <div className="banner fl-conflict" role="status">
      <span>
        This flow was changed outside Flow Studio, for example by a cloned repository, a git pull or an AI's
        file edits. Its triggers don't start by themselves on this computer until you check them and turn them
        on.
      </span>
      <button
        className="btn"
        disabled={busy}
        onClick={() => {
          setBusy(true);
          backend
            .AllowFlowTriggers(flowId)
            .then(() => {
              toast("Triggers turned on for this computer");
              return reload();
            })
            .catch((e) => toast(errMsg(e), "error"))
            .finally(() => setBusy(false));
        }}
      >
        Turn on triggers
      </button>
    </div>
  );
}

function TriggerCard({ t, v, remove, reload }) {
  const f = fl(),
    flow = f.flow;
  const [secretVals, setSecretVals] = useState({});
  const [busy, setBusy] = useState(false);
  const vars = TRIGGER_VARS[t.kind] || [];
  const inputs = (flow.inputs || []).filter((i) => i.type !== "secret");
  const needed =
    v?.secretsNeeded || (flow.inputs || []).filter((i) => i.type === "secret").map((i) => i.name);
  const saved = new Set(v?.secretsSaved || []);
  const st = v?.state || {};
  const what = KIND_WORD[t.kind] || "trigger";
  const KindIcon =
    { schedule: Icon.history, flow: Icon.flow, files: Icon.files, watch: Icon.search, knowledge: Icon.book }[
      t.kind
    ] || Icon.history;
  return (
    <div className={"fl-trigger" + (t.enabled ? "" : " off")}>
      <div className="fl-trigger-head">
        <KindIcon />
        <input
          className="fl-trigger-name"
          value={t.name || ""}
          aria-label={`Name of the ${what}`}
          onChange={(e) => {
            t.name = e.target.value;
            changed();
          }}
        />
        <label className="check">
          <input
            type="checkbox"
            checked={!!t.enabled}
            onChange={(e) => {
              t.enabled = e.target.checked;
              changed();
            }}
          />{" "}
          On
        </label>
        {v?.notHere && <Badge tone="warn">Off on this computer</Badge>}
        <button
          className="link danger-text"
          aria-label={`Delete the ${what} ${t.name || t.id}`}
          onClick={remove}
        >
          Delete
        </button>
      </div>
      {t.kind === "schedule" && <ScheduleFields t={t} />}
      {t.kind === "flow" && <AfterFields t={t} />}
      {t.kind === "files" && <FilesFields t={t} />}
      {t.kind === "watch" && <WatchFields t={t} />}
      {t.kind === "knowledge" && <KnowledgeFields t={t} />}
      <BusyFields t={t} />
      {inputs.length > 0 && (
        <details open={inputs.some((i) => i.required && !i.default && !(t.inputs || {})[i.name])}>
          <summary className="muted">Inputs for its runs</summary>
          {vars.length > 1 && (
            <p className="muted fl-help">
              A value can use what started the run:{" "}
              {vars.map((x, k) => (
                <span key={x}>
                  {k ? ", " : ""}
                  <code className="inline-code" data-nofile>{`{{trigger.${x}}}`}</code>
                </span>
              ))}
              .
            </p>
          )}
          {inputs.map((i) => (
            <label key={i.name} className="field">
              <span className="muted">
                {i.label || i.name}
                {i.required ? " *" : ""}
              </span>
              <input
                value={(t.inputs || {})[i.name] || ""}
                placeholder={i.default ? `default: ${i.default}` : ""}
                onChange={(e) => {
                  (t.inputs ||= {})[i.name] = e.target.value;
                  if (!e.target.value) delete t.inputs[i.name];
                  changed();
                }}
              />
            </label>
          ))}
        </details>
      )}
      {needed.length > 0 && (
        <details open={needed.some((n) => !saved.has(n))}>
          <summary className="muted">
            Secrets for its runs ({needed.filter((n) => saved.has(n)).length} of {needed.length} saved)
          </summary>
          <p className="muted fl-help">
            Saved encrypted on this computer (
            {v?.keyIn === "file" ? "the key in a private file" : "the key in the Keychain"}
            ), never in the flow file. Leave one empty to use the usual source (Keychain, environment).
          </p>
          {needed.map((n) => (
            <label key={n} className="field">
              <span className="muted">
                <code className="inline-code" data-nofile>
                  {n}
                </code>{" "}
                {saved.has(n) && <Badge tone="ok">saved</Badge>}
              </span>
              <span className="fl-trigger-every">
                <input
                  type="password"
                  autoComplete="off"
                  value={secretVals[n] || ""}
                  placeholder={saved.has(n) ? "•••••• (type to replace)" : ""}
                  aria-label={n}
                  onChange={(e) => setSecretVals({ ...secretVals, [n]: e.target.value })}
                />
                {saved.has(n) && (
                  <button
                    className="link"
                    onClick={async () => {
                      await backend
                        .SaveTriggerSecrets(flow.id, t.id, { [n]: "" })
                        .catch((e) => toast(errMsg(e), "error"));
                      reload();
                    }}
                  >
                    Forget
                  </button>
                )}
              </span>
            </label>
          ))}
          <button
            className="btn secondary"
            disabled={!Object.values(secretVals).some(Boolean)}
            onClick={async () => {
              try {
                await backend.SaveTriggerSecrets(
                  flow.id,
                  t.id,
                  Object.fromEntries(Object.entries(secretVals).filter(([, x]) => x)),
                );
                setSecretVals({});
                toast("Saved, encrypted.");
                reload();
              } catch (e) {
                toast(errMsg(e), "error");
              }
            }}
          >
            <Icon.lock /> Save the secrets
          </button>
        </details>
      )}
      <div className="fl-trigger-state muted">
        {t.kind !== "schedule" && v?.describe ? `Starts ${v.describe} · ` : ""}
        {st.runs ? `${st.runs} run${st.runs === 1 ? "" : "s"}` : "No runs yet"}
        {st.lastRun ? ` · last ${when(st.lastRun)} (${st.lastStatus || "…"})` : ""}
        {st.missed ? ` · ${st.missed} missed` : ""}
        {st.queued ? ` · ${st.queued} waiting for their turn` : ""}
        {st.done
          ? " · finished"
          : v?.notHere
            ? " · waits until you turn triggers on"
            : st.nextRun && t.enabled
              ? ` · next ${when(st.nextRun)}`
              : ""}
        {st.watching?.length > 0 && <div>Watching {st.watching.join(", ")} (outside the project)</div>}
        {st.watchError && <div className="ai-trial-err">Not watched: {st.watchError}</div>}
        {st.checked ? ` · checked ${when(st.checked)}` : ""}
        {st.lastError && <div className="ai-trial-err">{st.lastError}</div>}
      </div>
      <div className="row-actions">
        <button
          className="btn secondary"
          disabled={busy || f.dirty}
          title={f.dirty ? "Saving the flow first…" : `Start a run now, as the ${what} would`}
          onClick={async () => {
            setBusy(true);
            try {
              const r = await backend.RunTriggerNow(flow.id, t.id);
              toast(
                `Started a run (${r.id.slice(0, 15)}…), tagged “${TAG[t.kind] || t.kind}”. See it in Flows › Runs.`,
              );
              reload();
            } catch (e) {
              toast(errMsg(e), "error");
            }
            setBusy(false);
          }}
        >
          <Icon.run /> Run now
        </button>
      </div>
    </div>
  );
}

// a schedule: when it runs, when it ends, and its next run times. t has
// schedule and catchUp (a flow trigger, or a dashboard's schedule);
// onChange is called after each change (default: the flow designer's).
export function ScheduleFields({ t, onChange }) {
  const changed = onChange || flowChanged;
  const s = (t.schedule ||= { mode: "daily", time: "09:00" });
  const [preview, setPreview] = useState({ times: [], error: "" });
  const set = (k, val) => {
    s[k] = val;
    changed();
  };
  const key = JSON.stringify(s);
  useEffect(() => {
    const h = setTimeout(
      () =>
        backend
          .PreviewSchedule(s)
          .then((times) => setPreview({ times: times || [], error: "" }))
          .catch((e) => setPreview({ times: [], error: errMsg(e) })),
      250,
    );
    return () => clearTimeout(h);
  }, [key]);
  const end = s.count > 0 ? "count" : s.until ? "until" : "never";
  return (
    <>
      <div className="seg" role="group" aria-label="When it runs">
        {MODES.map(([m, l]) => (
          <button key={m} type="button" aria-pressed={s.mode === m} onClick={() => set("mode", m)}>
            {l}
          </button>
        ))}
      </div>
      {s.mode === "once" && (
        <label className="field">
          <span className="muted">At</span>
          <DateTimeField value={s.at || ""} label="Runs at" onChange={(x) => set("at", x)} />
        </label>
      )}
      {s.mode === "every" && (
        <div className="fl-row">
          <label className="field">
            <span className="muted">Every</span>
            <span className="fl-trigger-every">
              <input
                type="number"
                min={1}
                value={s.every || ""}
                aria-label="Every how many"
                onChange={(e) => set("every", Math.max(1, +e.target.value || 1))}
              />
              <select
                value={s.unit || "hours"}
                aria-label="Unit"
                onChange={(e) => set("unit", e.target.value)}
              >
                <option value="minutes">minutes</option>
                <option value="hours">hours</option>
                <option value="days">days</option>
              </select>
            </span>
          </label>
          <label className="field">
            <span className="muted">Starting (empty: from now)</span>
            <DateTimeField value={s.at || ""} label="Starting" onChange={(x) => set("at", x)} />
          </label>
        </div>
      )}
      {(s.mode === "daily" || s.mode === "weekly") && (
        <label className="field">
          <span className="muted">At</span>
          <input
            type="time"
            value={s.time || ""}
            aria-label="Time of day"
            onChange={(e) => set("time", e.target.value)}
          />
        </label>
      )}
      {s.mode === "weekly" && (
        <div className="chips" role="group" aria-label="Days of the week">
          {DAYS.map(([d, l]) => {
            const on = (s.days || []).includes(d);
            return (
              <button
                key={d}
                type="button"
                className="chip"
                aria-pressed={on}
                onClick={() => set("days", on ? s.days.filter((x) => x !== d) : [...(s.days || []), d])}
              >
                {l}
              </button>
            );
          })}
        </div>
      )}
      {s.mode !== "once" && (
        <div className="field">
          <span className="muted">Ends</span>
          <div className="seg" role="group" aria-label="When it ends">
            {[
              ["never", "Never"],
              ["until", "On a date"],
              ["count", "After a number of runs"],
            ].map(([k, l]) => (
              <button
                key={k}
                type="button"
                aria-pressed={end === k}
                onClick={() => {
                  s.until = k === "until" ? s.until || "" : "";
                  s.count = k === "count" ? s.count || 10 : 0;
                  if (k === "until" && !s.until) {
                    const d = new Date(Date.now() + 7 * 864e5);
                    s.until = d.toISOString().slice(0, 10) + "T23:59";
                  }
                  changed();
                }}
              >
                {l}
              </button>
            ))}
          </div>
          {end === "until" && (
            <DateTimeField value={s.until || ""} label="Until" onChange={(x) => set("until", x)} />
          )}
          {end === "count" && (
            <span className="fl-trigger-every">
              <input
                type="number"
                min={1}
                value={s.count || ""}
                aria-label="How many runs"
                onChange={(e) => set("count", Math.max(1, +e.target.value || 1))}
              />{" "}
              runs
            </span>
          )}
        </div>
      )}
      <label className="check">
        <input
          type="checkbox"
          checked={!!t.catchUp}
          onChange={(e) => {
            t.catchUp = e.target.checked;
            changed();
          }}
        />{" "}
        If a run was missed (the app closed, the computer asleep), run it once when back
      </label>
      {preview.error ? (
        <div className="banner error">{preview.error}</div>
      ) : (
        <div className="muted fl-help">
          Next: {preview.times.length ? preview.times.slice(0, 3).map(when).join(" · ") : "no more runs"}
        </div>
      )}
    </>
  );
}

// when a run cannot start yet (the flow is still running, or 2 triggered
// runs are going), and when one fails (core/trigger_queue.go)
function BusyFields({ t }) {
  const retries = t.retries || 0;
  return (
    <details className="fl-trigger-busy" open={t.ifBusy === "skip" || retries > 0}>
      <summary className="muted">
        When busy: {t.ifBusy === "skip" ? "skip" : "wait"} · on failure:{" "}
        {retries ? `retry ${retries}×` : "no retry"}
      </summary>
      <div className="field">
        <span className="muted">If a run is due while this flow is still running</span>
        <div className="seg" role="group" aria-label="If the flow is still running">
          {[
            ["wait", "Wait for its turn"],
            ["skip", "Skip that time"],
          ].map(([k, l]) => (
            <button
              key={k}
              type="button"
              aria-pressed={(t.ifBusy || "wait") === k}
              onClick={() => {
                t.ifBusy = k === "wait" ? undefined : k;
                changed();
              }}
            >
              {l}
            </button>
          ))}
        </div>
        <small className="muted">
          Waiting runs start in order when the flow is free (at most 2 triggered runs go at once, 3 wait per
          trigger); they carry on after the app starts again.
        </small>
      </div>
      <div className="field">
        <span className="muted">If a run fails</span>
        <span className="fl-trigger-every">
          try again
          <select
            value={retries}
            aria-label="Retries"
            onChange={(e) => {
              t.retries = +e.target.value || undefined;
              changed();
            }}
          >
            {[0, 1, 2, 3].map((x) => (
              <option key={x} value={x}>
                {x === 0 ? "no" : x}
              </option>
            ))}
          </select>
          {retries > 0 && (
            <>
              time{retries === 1 ? "" : "s"},
              <input
                type="number"
                min={1}
                max={1440}
                value={t.retryWait || 5}
                aria-label="Minutes between retries"
                onChange={(e) => {
                  t.retryWait = Math.max(1, Math.min(1440, +e.target.value || 5));
                  changed();
                }}
              />
              minutes apart
            </>
          )}
        </span>
      </div>
    </details>
  );
}

const OUTCOMES = [
  ["done", "completes"],
  ["failed", "fails"],
  ["stopped", "is stopped"],
];

// after another flow: which flow, and how its run ends
function AfterFields({ t }) {
  const a = (t.after ||= { flow: "", on: ["done"] }),
    self = fl().flow.id;
  const [flows, setFlows] = useState([]);
  useEffect(() => {
    backend
      .Flows()
      .then((l) => setFlows((l || []).filter((x) => x.id !== self)))
      .catch(() => {});
  }, [self]);
  const on = a.on?.length ? a.on : ["done"];
  return (
    <>
      <label className="field">
        <span className="muted">Starts after a run of</span>
        <select
          value={a.flow || ""}
          aria-label="The flow it starts after"
          onChange={(e) => {
            a.flow = e.target.value;
            changed();
          }}
        >
          <option value="">Choose a flow…</option>
          {flows.map((x) => (
            <option key={x.id} value={x.id}>
              {x.name}
            </option>
          ))}
          {a.flow && !flows.some((x) => x.id === a.flow) && (
            <option value={a.flow}>{a.flow} (not found)</option>
          )}
        </select>
      </label>
      <div className="field">
        <span className="muted">When that run</span>
        <div className="chips" role="group" aria-label="How that run ends">
          {OUTCOMES.map(([k, l]) => {
            const pressed = on.includes(k);
            return (
              <button
                key={k}
                type="button"
                className="chip"
                aria-pressed={pressed}
                onClick={() => {
                  const next = pressed ? on.filter((x) => x !== k) : [...on, k];
                  a.on = next.length ? next : ["done"];
                  changed();
                }}
              >
                {l}
              </button>
            );
          })}
        </div>
      </div>
      <p className="muted fl-help">
        Chains stop by themselves: a flow does not start again inside its own chain (A → B → A), and a chain
        runs at most 5 flows. Trial runs do not start it.
      </p>
    </>
  );
}

const KB_EVENTS = [
  ["published", "is published"],
  ["indexed", "is indexed"],
];

// when a knowledge base changes: which one, and what happens to it
function KnowledgeFields({ t }) {
  const k = (t.knowledge ||= { kb: "", on: ["published"] });
  const [kbs, setKbs] = useState([]);
  useEffect(() => {
    backend
      .KnowledgeBases()
      .then((l) => setKbs(l || []))
      .catch(() => {});
  }, []);
  const on = k.on?.length ? k.on : ["published"];
  return (
    <>
      <label className="field">
        <span className="muted">Knowledge base</span>
        <select
          value={k.kb || ""}
          aria-label="The knowledge base it watches"
          onChange={(e) => {
            k.kb = e.target.value;
            changed();
          }}
        >
          <option value="">Choose a knowledge base…</option>
          {kbs.map((x) => (
            <option key={x.id} value={x.id}>
              {x.name}
            </option>
          ))}
          {k.kb && !kbs.some((x) => x.id === k.kb) && <option value={k.kb}>{k.kb} (not found)</option>}
        </select>
      </label>
      <div className="field">
        <span className="muted">When it</span>
        <div className="chips" role="group" aria-label="What happens to the knowledge base">
          {KB_EVENTS.map(([e, l]) => {
            const pressed = on.includes(e);
            return (
              <button
                key={e}
                type="button"
                className="chip"
                aria-pressed={pressed}
                onClick={() => {
                  const next = pressed ? on.filter((x) => x !== e) : [...on, e];
                  k.on = next.length ? next : ["published"];
                  changed();
                }}
              >
                {l}
              </button>
            );
          })}
        </div>
      </div>
      <p className="muted fl-help">
        Published: the Knowledge Builder&apos;s Publish ran for real, by you or by a flow (not a preview).
        Indexed: its sources were read again. The run gets the knowledge base&apos;s name, how many entries
        went out and the publish report. A run this started does not start the flow again while it is still
        going.
      </p>
    </>
  );
}

const OPS = [
  ["created", "created"],
  ["modified", "modified"],
  ["deleted", "deleted"],
];
const lines = (x) =>
  String(x || "")
    .split("\n")
    .map((l) => l.trim())
    .filter(Boolean);

// when files change: which files, which changes, how long to wait
function FilesFields({ t }) {
  const w = (t.files ||= { paths: [], ops: [], wait: 5 });
  // the text as typed (a line being written is not dropped)
  const [paths, setPaths] = useState((w.paths || []).join("\n"));
  const [ignore, setIgnore] = useState((w.ignore || []).join("\n"));
  const ops = w.ops?.length ? w.ops : OPS.map(([k]) => k);
  return (
    <>
      <label className="field">
        <span className="muted">Files to watch (one pattern a line)</span>
        <textarea
          rows={2}
          value={paths}
          placeholder={"src/**/*.java\napi/openapi.yaml\n~/Downloads/inbox/**"}
          aria-label="Files to watch"
          onChange={(e) => {
            setPaths(e.target.value);
            w.paths = lines(e.target.value);
            changed();
          }}
        />
      </label>
      <label className="field">
        <span className="muted">But not (optional)</span>
        <textarea
          rows={1}
          value={ignore}
          placeholder="*.log"
          aria-label="Files to leave out"
          onChange={(e) => {
            setIgnore(e.target.value);
            w.ignore = lines(e.target.value);
            if (!w.ignore.length) delete w.ignore;
            changed();
          }}
        />
      </label>
      <p className="muted fl-help">
        <code className="inline-code" data-nofile>
          *
        </code>{" "}
        is any name,{" "}
        <code className="inline-code" data-nofile>
          **
        </code>{" "}
        any folders; a pattern without / matches a file name in any folder. Patterns are relative to the
        project, or a full path (
        <code className="inline-code" data-nofile>
          /Users/me/Downloads/in/**
        </code>
        ,{" "}
        <code className="inline-code" data-nofile>
          ~/Downloads/in
        </code>
        ) to watch a folder outside it. Flow Studio&apos;s .codegen folder never counts, nor changes made
        while this flow runs.
      </p>
      <div className="field">
        <span className="muted">When a file is</span>
        <div className="chips" role="group" aria-label="Which changes count">
          {OPS.map(([k, l]) => {
            const pressed = ops.includes(k);
            return (
              <button
                key={k}
                type="button"
                className="chip"
                aria-pressed={pressed}
                onClick={() => {
                  const next = pressed ? ops.filter((x) => x !== k) : [...ops, k];
                  w.ops = next.length === OPS.length || !next.length ? [] : next;
                  changed();
                }}
              >
                {l}
              </button>
            );
          })}
        </div>
      </div>
      <label className="check">
        <input
          type="checkbox"
          checked={!!w.whileClosed}
          onChange={(e) => {
            w.whileClosed = e.target.checked || undefined;
            changed();
          }}
        />{" "}
        Also count changes made while Flow Studio was closed (they start a run when the project opens again)
      </label>
      <label className="field">
        <span className="muted">Wait for quiet (seconds), so a burst of saves runs it once</span>
        <input
          type="number"
          min={0}
          max={3600}
          value={w.wait ?? 5}
          aria-label="Seconds of quiet before it runs"
          onChange={(e) => {
            w.wait = Math.max(0, Math.min(3600, +e.target.value || 0));
            changed();
          }}
        />
      </label>
    </>
  );
}

// a watch: which tool to ask, how often, and what counts as new
function WatchFields({ t }) {
  const w = (t.watch ||= { tool: "", every: 15, mode: "items" });
  // the arguments as typed, one name=value a line
  const [args, setArgs] = useState(
    Object.entries(w.args || {})
      .map(([k, x]) => k + "=" + x)
      .join("\n"),
  );
  const set = (k, x) => {
    if (x === "" || x === false || x == null) delete w[k];
    else w[k] = x;
    changed();
  };
  const items = w.mode !== "value";
  return (
    <>
      <label className="field">
        <span className="muted">Ask this tool</span>
        <select
          value={w.tool || ""}
          aria-label="The tool the watch asks"
          onChange={(e) => set("tool", e.target.value)}
        >
          <option value="">Choose a tool…</option>
          <ToolOptions />
        </select>
      </label>
      <label className="field">
        <span className="muted">With (one name=value a line)</span>
        <textarea
          rows={2}
          value={args}
          placeholder={"url=https://api.example.com/issues?state=open\nmethod=GET"}
          aria-label="The tool's arguments"
          onChange={(e) => {
            setArgs(e.target.value);
            const a = {};
            for (const l of lines(e.target.value)) {
              const i = l.indexOf("=");
              if (i > 0) a[l.slice(0, i).trim()] = l.slice(i + 1).trim();
            }
            set("args", Object.keys(a).length ? a : "");
          }}
        />
      </label>
      <label className="field">
        <span className="muted">Every (minutes)</span>
        <input
          type="number"
          min={1}
          max={1440}
          value={w.every ?? 15}
          aria-label="Minutes between checks"
          onChange={(e) => set("every", Math.max(1, Math.min(1440, +e.target.value || 1)))}
        />
      </label>
      <div className="field">
        <span className="muted">Start the flow on</span>
        <div className="chips" role="group" aria-label="What starts the flow">
          {[
            ["items", "New items in a list"],
            ["value", "A changed value"],
          ].map(([k, l]) => (
            <button
              key={k}
              type="button"
              className="chip"
              aria-pressed={(w.mode || "items") === k}
              onClick={() => set("mode", k)}
            >
              {l}
            </button>
          ))}
        </div>
      </div>
      <label className="field">
        <span className="muted">
          {items ? "Where the list is in the answer" : "Where the value is in the answer"}
        </span>
        <input
          value={w.path || ""}
          placeholder={items ? "issues (empty: the whole answer)" : "build.status (empty: the whole answer)"}
          aria-label={items ? "Where the list is" : "Where the value is"}
          onChange={(e) => set("path", e.target.value.trim())}
        />
      </label>
      {items && (
        <>
          <label className="field">
            <span className="muted">The field that tells items apart</span>
            <input
              value={w.key || ""}
              placeholder="id (empty: the whole item)"
              aria-label="The field that tells items apart"
              onChange={(e) => set("key", e.target.value.trim())}
            />
          </label>
          <label className="check">
            <input type="checkbox" checked={!!w.each} onChange={(e) => set("each", e.target.checked)} /> One
            run for each new item (at most 10 a check); otherwise one run with all of them
          </label>
        </>
      )}
      <p className="muted fl-help">
        The tool must only read: a built-in that reads, a web request that only asks (GET), or one of your
        approved tools. Its answer should be JSON. The first check only remembers what is there; the flow
        starts when a later check finds something new. Nothing has to reach this computer from outside.
      </p>
    </>
  );
}

const KIND_WORD = {
  schedule: "schedule",
  flow: "after-flow trigger",
  files: "file trigger",
  watch: "watch",
  knowledge: "knowledge trigger",
};

// the {{trigger.x}} values each kind gives its runs (flow/trigger.go TriggerVars)
const TRIGGER_VARS = {
  schedule: ["name"],
  flow: ["flow", "run", "status", "output", "error", "name"],
  files: ["files", "file", "name"],
  watch: ["item", "key", "items", "count", "value", "previous", "name"],
  knowledge: ["kbname", "kb", "event", "entries", "report", "name"],
};

// TAG: the tag of a run a trigger started (Run flows, Run History)
export const TAG = {
  schedule: "scheduled",
  flow: "after flow",
  files: "file change",
  watch: "watch",
  knowledge: "knowledge",
  agent: "by an agent",
};

// the chip on the Inputs step's card: what starts the flow by itself
export function triggerChip(flow) {
  const on = [...new Set((flow?.triggers || []).filter((t) => t.enabled).map((t) => t.kind))];
  if (!on.length) return "";
  return on.length > 1 ? "triggers" : TAG[on[0]] || on[0];
}
