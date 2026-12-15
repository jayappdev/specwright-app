// WizardSessions: the flow wizard's previous sessions, to continue or
// delete. A search, phase filters with counts, a row per session (its
// title, how far it got, what is open, when it changed), and pages.
// Delete asks in the row; flows already applied stay.
import { useState } from "react";
import { S, update } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { ago } from "../../lib/time.js";
import { paginate, Pager, FilterChips } from "../../Pager.jsx";
import { WIZ_PHASES, filterSessions, phaseStep, phaseCounts } from "./wizardSessions.js";

export function WizardSessions({ list, onOpen, onDelete }) {
  const f = (S.wizSessFilter ||= { q: "", phase: "" });
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState("");
  if (!list?.length) return null;
  const shown = filterSessions(list, f.q, f.phase);
  const pg = paginate("wizard-sessions", shown, f.q + "|" + f.phase, 10);
  const set = (k, v) => {
    f[k] = v;
    update();
  };
  return (
    <section className="wzs" aria-labelledby="wzs-title">
      <header className="wzs-head">
        <h4 id="wzs-title">
          Previous sessions <span className="wzs-count">{list.length}</span>
        </h4>
        <label className="wzs-search">
          <Icon.search aria-hidden="true" />
          <input
            type="search"
            value={f.q}
            placeholder="Search sessions"
            aria-label="Search sessions"
            onChange={(e) => set("q", e.target.value)}
          />
        </label>
      </header>
      <FilterChips
        label="Phase"
        value={f.phase}
        options={phaseCounts(list)}
        total={list.length}
        onChange={(v) => set("phase", v)}
      />
      {!shown.length ? (
        <p className="wzs-empty muted">No session matches. Clear the search or the phase filter.</p>
      ) : (
        <ul className="wzs-list">
          {pg.items.map((x) => {
            const step = phaseStep(x.phase);
            const label = WIZ_PHASES[step - 1]?.[1] || x.phase;
            return (
              <li key={x.id} className={"wzs-row" + (confirm === x.id ? " is-confirm" : "")}>
                <button
                  className="wzs-main"
                  onClick={() => onOpen(x.id)}
                  title={"Continue “" + x.title + "”"}
                >
                  <span className="wzs-title">{x.title || "Untitled session"}</span>
                  <span className="wzs-meta">
                    <span className="wzs-steps" aria-label={`Step ${step} of ${WIZ_PHASES.length}: ${label}`}>
                      {WIZ_PHASES.map(([k], i) => (
                        <i key={k} className={i < step ? "on" : ""} />
                      ))}
                    </span>
                    <span className={"wzs-phase" + (x.phase === "applied" ? " is-done" : "")}>{label}</span>
                    {x.unclear > 0 && <span className="badge badge-warn">{x.unclear} not clear</span>}
                    {x.drafts > 0 && (
                      <span className="muted">
                        {x.drafts} draft{x.drafts === 1 ? "" : "s"}
                      </span>
                    )}
                    <time className="muted" dateTime={x.updated} title={new Date(x.updated).toLocaleString()}>
                      {ago(x.updated)}
                    </time>
                  </span>
                </button>
                {confirm === x.id ? (
                  <span className="wzs-confirm" role="group" aria-label={"Delete " + x.title + "?"}>
                    <span>Delete? Applied flows stay.</span>
                    <button
                      className="btn danger btn-sm"
                      disabled={busy === x.id}
                      onClick={async () => {
                        setBusy(x.id);
                        await onDelete(x.id);
                        setBusy("");
                        setConfirm("");
                      }}
                    >
                      Delete
                    </button>
                    <button className="btn ghost btn-sm" onClick={() => setConfirm("")}>
                      Cancel
                    </button>
                  </span>
                ) : (
                  <span className="wzs-acts">
                    <button className="btn secondary btn-sm" onClick={() => onOpen(x.id)}>
                      Continue
                    </button>
                    <button
                      className="btn ghost btn-sm wzs-del"
                      aria-label={"Delete the session " + x.title}
                      title="Delete this session"
                      onClick={() => setConfirm(x.id)}
                    >
                      <Icon.trash />
                    </button>
                  </span>
                )}
              </li>
            );
          })}
        </ul>
      )}
      <Pager pg={pg} compact noun="sessions" />
    </section>
  );
}
