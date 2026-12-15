// TimeSaved: under a finished Ask AI answer, the person who asked can say
// how much time it saved. Metrics counts it as self-reported hours saved;
// nothing is counted until they do.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { toast, errMsg } from "../store.js";

export const TIME_CHOICES = [5, 15, 30, 60];

export function TimeSaved({ runId, initial, onChange }) {
  const [h, setH] = useState(initial || null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (initial) return setH(initial);
    let live = true,
      timer;
    const load = (again) =>
      backend
        .RunHoursSaved?.(runId)
        .then((r) => {
          if (!live) return;
          setH(r);
          // the answer's usage is recorded just after it ends: look once more
          if (!r?.found && again) timer = setTimeout(() => load(false), 1500);
        })
        .catch(() => {});
    load(true);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [runId, initial]);
  if (h && h.found && !h.ask) return null;
  const minutes = h?.from === "self" ? Math.round(h.hours * 60) : 0;
  const report = async (m) => {
    setBusy(true);
    try {
      const r = await backend.ReportTimeSaved(runId, m);
      setH(r);
      onChange?.(r);
      if (m) toast(`Counted: about ${m} min saved. It shows in Metrics as self-reported.`);
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="time-saved" role="group" aria-label="Time this answer saved">
      {minutes ? (
        <>
          <span>
            You said this saved about <b>{minutes} min</b>.
          </span>
          <button className="link" disabled={busy} onClick={() => report(0)}>
            Take it back
          </button>
        </>
      ) : (
        <>
          <span className="muted">Did this save you time?</span>
          {TIME_CHOICES.map((m) => (
            <button
              key={m}
              className="chip"
              disabled={busy}
              onClick={() => report(m)}
              title={`Count about ${m} minutes saved in Metrics, as self-reported`}
            >
              {m < 60 ? m + " min" : "1 h"}
            </button>
          ))}
        </>
      )}
    </div>
  );
}
