// Settings › Runs › Notifications: which waits send a notification from the
// operating system while Workflow Studio is not the window in front
// (internal/core/attention.go). Each change is saved at once.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { toast, errMsg } from "../store.js";

const KINDS = [
  ["reviews", "A flow run waits for your review or a choice"],
  ["gates", "A Spec workflow step waits for your approval"],
  ["permissions", "A tool asks before it runs"],
  ["costLimits", "A flow run nears or reaches its cost limit"],
  ["longRuns", "A long run finishes or fails"],
];

export function NotificationsCard() {
  const [s, setS] = useState(null);
  const [mins, setMins] = useState("");
  useEffect(() => {
    backend
      .NotifySettings()
      .then((v) => {
        setS(v);
        setMins(String(v.longRunMinutes));
      })
      .catch(() => {});
  }, []);
  if (!s) return null;
  const save = async (next) => {
    const was = s;
    setS(next);
    try {
      const v = await backend.SaveNotifySettings(next);
      setS(v);
      setMins(String(v.longRunMinutes));
    } catch (e) {
      setS(was);
      setMins(String(was.longRunMinutes));
      toast(errMsg(e), "error");
    }
  };
  return (
    <div className="card" id="notifications">
      <h3>Notifications</h3>
      <p className="wf-desc">
        A notification from your computer when something waits for you while you work in another app. Nothing
        is sent while Workflow Studio is the window in front: it shows them itself.
      </p>
      <div className="notify-kinds" role="group" aria-label="Notify me when">
        {KINDS.map(([k, label]) => (
          <label key={k} className="check">
            <input type="checkbox" checked={!!s[k]} onChange={(e) => save({ ...s, [k]: e.target.checked })} />{" "}
            {label}
            {k === "longRuns" && (
              <>
                {" "}
                (longer than{" "}
                <input
                  type="number"
                  className="notify-mins"
                  min="1"
                  max="240"
                  aria-label="A long run takes more than this many minutes"
                  value={mins}
                  disabled={!s.longRuns}
                  onChange={(e) => setMins(e.target.value)}
                  onBlur={() => +mins !== s.longRunMinutes && save({ ...s, longRunMinutes: +mins || 0 })}
                />{" "}
                min)
              </>
            )}
          </label>
        ))}
        <label className="check muted">
          <input
            type="checkbox"
            checked={!!s.whenFocusedToo}
            onChange={(e) => save({ ...s, whenFocusedToo: e.target.checked })}
          />{" "}
          Also while Workflow Studio is in front
        </label>
      </div>
    </div>
  );
}
