// Dashboard alerts (internal/dashboard alert.go, core dashalerts.go): the
// badge on a tile whose alert is firing, the Alerts list with each alert's
// state and history, and the editor's alert rules. Snapshots: the dialog
// that saves a dashboard as a PDF, a picture or a page, or drafts a flow
// that sends it on a schedule.
import { useEffect, useState } from "react";
import { backend } from "../../api/backend.js";
import { update, toast, errMsg } from "../../store.js";
import { Modal } from "../../ui.jsx";

export const SEVERITY = { note: "Note", warning: "Warning", critical: "Critical" };
const MARK = { note: "●", warning: "▲", critical: "◆" };

// AlertBadge: a firing alert on a tile, in words as well as colour.
export function AlertBadge({ alert, onOpen }) {
  if (!alert) return null;
  const quiet = alert.acked ? " (seen)" : alert.snoozed ? " (snoozed)" : "";
  return (
    <button
      type="button"
      className={"db-alert-badge sev-" + alert.severity + (alert.acked || alert.snoozed ? " quiet" : "")}
      title={alert.text}
      onClick={(e) => {
        e.stopPropagation();
        onOpen?.();
      }}
    >
      <span aria-hidden="true">{MARK[alert.severity]}</span> {SEVERITY[alert.severity]}
      {quiet}
    </button>
  );
}

const when = (t) =>
  t ? new Date(t).toLocaleString([], { weekday: "short", hour: "2-digit", minute: "2-digit" }) : "";

const KIND_WORD = {
  fired: "Fired",
  cleared: "Cleared",
  snoozed: "Snooze",
  acknowledged: "Seen",
  held: "Held",
  flow: "Flow",
  failed: "Failed",
};

// AlertsList: every alert of a dashboard, firing ones first.
export function AlertsList({ id, onClose, onEdit }) {
  const [list, setList] = useState(null);
  const [open, setOpen] = useState("");
  const load = () =>
    backend
      .DashboardAlerts(id)
      .then((l) => setList(l))
      .catch((e) => (toast(errMsg(e), "error"), setList([])));
  useEffect(() => {
    load();
  }, [id]);
  const act = (fn) => async () => {
    try {
      await fn();
      await load();
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  const sorted = [...(list || [])].sort((a, b) => Number(b.state.firing) - Number(a.state.firing));
  return (
    <Modal
      title="Alerts"
      sub="Rules on the tiles’ data. They are checked after each run."
      onClose={onClose}
      closeButton
      className="db-alerts-dlg"
    >
      {list == null ? (
        <p className="muted">Reading…</p>
      ) : !list.length ? (
        <p className="muted">
          This dashboard has no alerts yet. In Edit, choose a tile with data and add one under Alerts.
        </p>
      ) : (
        <ul className="db-alerts">
          {sorted.map((v) => {
            const a = v.alert,
              s = v.state;
            const state = s.firing
              ? v.snoozed
                ? "Firing, snoozed until " + when(s.snoozed)
                : s.acked
                  ? "Firing, seen"
                  : "Firing since " + when(s.since)
              : v.snoozed
                ? "Snoozed until " + when(s.snoozed)
                : "Normal";
            return (
              <li key={a.id} className={"db-alert sev-" + a.severity + (s.firing ? " firing" : "")}>
                <div className="db-alert-top">
                  <span className={"db-alert-sev sev-" + a.severity}>
                    <span aria-hidden="true">{MARK[a.severity]}</span> {SEVERITY[a.severity]}
                  </span>
                  <b>{a.name}</b>
                  <span className="muted">on {v.tileTitle}</span>
                </div>
                <div className="db-alert-state">
                  <span>{state}</span>
                  {s.text && s.firing ? <span className="muted"> · {s.text}</span> : null}
                  {!s.firing && s.value ? <span className="muted"> · now {s.value}</span> : null}
                  {s.checked ? <span className="muted"> · checked {when(s.checked)}</span> : null}
                </div>
                <div className="row-actions">
                  {s.firing && !s.acked && (
                    <button
                      className="btn secondary"
                      onClick={act(() => backend.AckDashboardAlert(id, a.id))}
                    >
                      I have seen it
                    </button>
                  )}
                  {v.snoozed ? (
                    <button
                      className="btn secondary"
                      onClick={act(() => backend.SnoozeDashboardAlert(id, a.id, 0))}
                    >
                      End the snooze
                    </button>
                  ) : (
                    <>
                      <button
                        className="btn secondary"
                        onClick={act(() => backend.SnoozeDashboardAlert(id, a.id, 60))}
                      >
                        Snooze 1 hour
                      </button>
                      <button
                        className="btn secondary"
                        onClick={act(() => backend.SnoozeDashboardAlert(id, a.id, 24 * 60))}
                      >
                        Snooze 1 day
                      </button>
                    </>
                  )}
                  {(s.history || []).length > 0 && (
                    <button
                      className="link"
                      onClick={() => setOpen(open === a.id ? "" : a.id)}
                      aria-expanded={open === a.id}
                    >
                      {open === a.id ? "Hide history" : "History"}
                    </button>
                  )}
                </div>
                {open === a.id && (
                  <ol className="db-alert-history">
                    {s.history.map((h, i) => (
                      <li key={i}>
                        <span className="muted">{when(h.at)}</span> <b>{KIND_WORD[h.kind] || h.kind}</b>{" "}
                        {h.text}
                      </li>
                    ))}
                  </ol>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {onEdit && (
        <div className="row-actions dlg-actions">
          <button className="link" onClick={onEdit}>
            Change the alerts…
          </button>
        </div>
      )}
    </Modal>
  );
}

const WHEN = [
  ["above", "goes above"],
  ["below", "goes below"],
  ["changes", "changes by more than (%)"],
  ["matches", "has rows where"],
  ["older", "is older than (hours)"],
];

// newAlertID is the next free a1, a2… of a dashboard.
const newAlertID = (alerts) => {
  for (let i = 1; ; i++) if (!alerts.some((a) => a.id === "a" + i)) return "a" + i;
};

// AlertSettings: the alerts on one tile, in the editor's tile panel.
export function AlertSettings({ draft, tile, onChange }) {
  const [flows, setFlows] = useState([]);
  useEffect(() => {
    backend
      .Flows()
      .then((l) => setFlows(l || []))
      .catch(() => setFlows([]));
  }, []);
  draft.alerts ||= [];
  const mine = draft.alerts.filter((a) => a.tile === tile.id);
  const set = (a, patch) => {
    Object.assign(a, patch);
    onChange();
  };
  if (!tile.data) return null;
  return (
    <fieldset className="db-ed-alerts">
      <legend>Alerts</legend>
      {!mine.length && (
        <p className="muted">Tell you, or start a flow, when this tile’s data needs a look.</p>
      )}
      {mine.map((a) => (
        <div className="db-ed-alert" key={a.id}>
          <label>
            Name
            <input
              value={a.name || ""}
              placeholder="Said in the notification"
              onChange={(e) => set(a, { name: e.target.value })}
            />
          </label>
          <div className="db-ed-alert-rule">
            <span>When the data</span>
            <select aria-label="When" value={a.when} onChange={(e) => set(a, { when: e.target.value })}>
              {WHEN.map(([k, l]) => (
                <option key={k} value={k}>
                  {l}
                </option>
              ))}
            </select>
            {a.when === "matches" ? (
              <input
                aria-label="Condition"
                value={a.match || ""}
                placeholder="temp > 30"
                onChange={(e) => set(a, { match: e.target.value })}
              />
            ) : (
              <input
                aria-label="Value"
                type="number"
                value={a.value ?? ""}
                onChange={(e) => set(a, { value: e.target.value === "" ? 0 : Number(e.target.value) })}
              />
            )}
          </div>
          <div className="db-ed-alert-rule">
            <label>
              How serious
              <select value={a.severity} onChange={(e) => set(a, { severity: e.target.value })}>
                {Object.entries(SEVERITY).map(([k, l]) => (
                  <option key={k} value={k}>
                    {l}
                  </option>
                ))}
              </select>
            </label>
            <label>
              After
              <select value={a.for || 1} onChange={(e) => set(a, { for: Number(e.target.value) })}>
                <option value={1}>one run</option>
                <option value={2}>two runs in a row</option>
              </select>
            </label>
          </div>
          <label className="check">
            <input
              type="checkbox"
              checked={!!a.notify}
              onChange={(e) => set(a, { notify: e.target.checked })}
            />{" "}
            Tell me (a notification)
          </label>
          <label>
            Then start a flow
            <select value={a.flow || ""} onChange={(e) => set(a, { flow: e.target.value })}>
              <option value="">No flow</option>
              {flows.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.name}
                </option>
              ))}
            </select>
          </label>
          {a.flow && (
            <p className="muted db-ed-hint">
              Its inputs can use {"{{alert.text}}"}, {"{{alert.value}}"}, {"{{alert.tile}}"} and{" "}
              {"{{alert.dashboard}}"}.
            </p>
          )}
          <button
            className="link danger"
            onClick={() => {
              draft.alerts = draft.alerts.filter((x) => x !== a);
              onChange();
            }}
          >
            Remove this alert
          </button>
        </div>
      ))}
      <button
        className="btn secondary"
        onClick={() => {
          draft.alerts.push({
            id: newAlertID(draft.alerts),
            tile: tile.id,
            when: tile.type === "stat" ? "above" : "matches",
            value: 0,
            severity: "warning",
            notify: true,
          });
          onChange();
        }}
      >
        Add an alert
      </button>
    </fieldset>
  );
}

// QuietHoursSettings: when alerts hold their notifications (flows still start).
export function QuietHoursSettings({ draft, onChange }) {
  const q = draft.quietHours;
  return (
    <fieldset className="db-ed-quiet">
      <legend>Quiet hours</legend>
      <label className="check">
        <input
          type="checkbox"
          checked={!!q}
          onChange={(e) => {
            draft.quietHours = e.target.checked ? { from: "22:00", to: "07:00" } : undefined;
            onChange();
          }}
        />{" "}
        Hold alert notifications at night
      </label>
      {q && (
        <div className="db-ed-alert-rule">
          <label>
            From
            <input type="time" value={q.from} onChange={(e) => ((q.from = e.target.value), onChange())} />
          </label>
          <label>
            To
            <input type="time" value={q.to} onChange={(e) => ((q.to = e.target.value), onChange())} />
          </label>
        </div>
      )}
      {q && (
        <p className="muted db-ed-hint">
          Held notifications come when the quiet hours end. Flows still start.
        </p>
      )}
    </fieldset>
  );
}

const DAYS = [
  ["mon", "Monday"],
  ["tue", "Tuesday"],
  ["wed", "Wednesday"],
  ["thu", "Thursday"],
  ["fri", "Friday"],
  ["sat", "Saturday"],
  ["sun", "Sunday"],
];

// SnapshotDialog: save the dashboard as a file now, or draft a flow that
// sends it on a schedule.
export function SnapshotDialog({ dash, page, scope, onClose, onSaved, onDrafted }) {
  const pages = dash.pages.filter((p) => !p.hidden);
  const [format, setFormat] = useState("pdf");
  const [which, setWhich] = useState(pages.map((p) => p.id));
  const hasFilters = Object.keys(scope?.values || {}).length > 0;
  const [useFilters, setUseFilters] = useState(hasFilters);
  const [dark, setDark] = useState(false);
  const [busy, setBusy] = useState(false);
  const [send, setSend] = useState(false);
  const [channel, setChannel] = useState("slack");
  const [day, setDay] = useState("mon");
  const [time, setTime] = useState("08:00");
  const chosen = which.length === pages.length ? [] : which;
  const go = async () => {
    if (!which.length) return toast("Choose at least one page.", "error");
    setBusy(true);
    try {
      if (send) {
        const filters = useFilters && hasFilters ? JSON.stringify(scope.values) : "";
        const fid = await backend.DraftSendFlow(dash.id, {
          format,
          pages: chosen,
          channel,
          days: [day],
          time,
          filters,
        });
        onDrafted(fid);
      } else {
        const rel = await backend.DashboardSnapshot(dash.id, {
          format,
          pages: chosen,
          scope: useFilters ? { values: scope.values } : { values: {} },
          dark,
        });
        onSaved(rel);
      }
    } catch (e) {
      toast(errMsg(e), "error");
      setBusy(false);
    }
  };
  return (
    <Modal
      title="Snapshot"
      sub="The dashboard with its data now, as one file to keep or send."
      onClose={onClose}
      busy={busy}
      className="db-snap-dlg"
      footer={
        <>
          <button className="btn" onClick={go} disabled={busy}>
            {busy ? (send ? "Making the flow…" : "Saving…") : send ? "Make the flow" : "Save"}
          </button>
          <button className="btn secondary" onClick={onClose} disabled={busy}>
            Cancel
          </button>
        </>
      }
    >
      <fieldset className="db-snap-row">
        <legend>As</legend>
        {[
          ["pdf", "PDF"],
          ["png", "Picture (PNG)"],
          ["html", "Web page (HTML)"],
        ].map(([k, l]) => (
          <label key={k} className="check">
            <input type="radio" name="snap-format" checked={format === k} onChange={() => setFormat(k)} /> {l}
          </label>
        ))}
      </fieldset>
      {pages.length > 1 && (
        <fieldset className="db-snap-row">
          <legend>Pages</legend>
          {pages.map((p) => (
            <label key={p.id} className="check">
              <input
                type="checkbox"
                checked={which.includes(p.id)}
                onChange={(e) =>
                  setWhich(
                    e.target.checked
                      ? pages.map((x) => x.id).filter((x) => x === p.id || which.includes(x))
                      : which.filter((x) => x !== p.id),
                  )
                }
              />{" "}
              {p.title}
              {p.id === page ? " (this one)" : ""}
            </label>
          ))}
        </fieldset>
      )}
      {hasFilters && (
        <label className="check">
          <input type="checkbox" checked={useFilters} onChange={(e) => setUseFilters(e.target.checked)} />{" "}
          With the filters you have on now
        </label>
      )}
      {format !== "html" && !send && (
        <label className="check">
          <input type="checkbox" checked={dark} onChange={(e) => setDark(e.target.checked)} /> Dark colours
        </label>
      )}
      <label className="check db-snap-send">
        <input type="checkbox" checked={send} onChange={(e) => setSend(e.target.checked)} /> Send it every
        week instead
      </label>
      {send && (
        <div className="db-snap-plan">
          <div className="db-ed-alert-rule">
            <label>
              On
              <select value={day} onChange={(e) => setDay(e.target.value)}>
                {DAYS.map(([k, l]) => (
                  <option key={k} value={k}>
                    {l}
                  </option>
                ))}
              </select>
            </label>
            <label>
              At
              <input type="time" value={time} onChange={(e) => setTime(e.target.value)} />
            </label>
            <label>
              To
              <select value={channel} onChange={(e) => setChannel(e.target.value)}>
                <option value="slack">Slack</option>
                <option value="teams">Microsoft Teams</option>
                <option value="webhook">A webhook</option>
                <option value="desktop">This computer only</option>
              </select>
            </label>
          </div>
          <p className="muted db-ed-hint">
            This makes a flow for you to check in Flows: a schedule (off until you turn it on), the snapshot,
            then the message. Slack and Teams need their webhook address saved as a secret.
          </p>
        </div>
      )}
    </Modal>
  );
}
