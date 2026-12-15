// Settings › Your preferences (docs/design/2026-12-03-your-preferences.md):
// one freeform text about how the person likes answers, given to every AI
// the app runs for them (chats, Ask AI, flows' AI steps), a timezone, and a
// project's own preferences file shown under it.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, toast } from "../store.js";

const MAX = 2000;
const PLACEHOLDER = `e.g.
Currency: € (amounts like 1.234,50 €)
Charts over tables when there are more than 5 rows
Format: Markdown, short paragraphs
Tone: friendly, a bit funny`;

// the timezones this browser knows (else a short list)
const ZONES = (() => {
  try {
    return Intl.supportedValuesOf("timeZone");
  } catch {
    return [
      "UTC",
      "Europe/London",
      "Europe/Berlin",
      "America/New_York",
      "America/Los_Angeles",
      "Asia/Kolkata",
      "Asia/Tokyo",
    ];
  }
})();
const HERE = (() => {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "";
  } catch {
    return "";
  }
})();

export function YourPreferences() {
  const [p, setP] = useState(null); // what is stored
  const [draft, setDraft] = useState(null); // what is being edited
  const [proj, setProj] = useState(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    backend.UserPreferences?.().then(
      (x) => (setP(x), setDraft(x)),
      () => {},
    );
  }, []);
  useEffect(() => {
    if (S.ws) backend.ProjectPreferences?.().then(setProj, () => setProj(null));
  }, [S.ws?.root]);
  if (!draft) return <p className="muted">Loading…</p>;
  const dirty = JSON.stringify(draft) !== JSON.stringify(p);
  const n = [...(draft.text || "")].length;
  const save = async () => {
    setBusy(true);
    try {
      const x = await backend.SaveUserPreferences(draft);
      setP(x);
      setDraft(x);
      toast("Saved: every new chat, Ask AI question and flow run uses them.");
    } catch (e) {
      toast(String(e?.message || e), "error");
    } finally {
      setBusy(false);
    }
  };
  const set = (k, v) => setDraft({ ...draft, [k]: v });
  return (
    <>
      <p className="wf-desc">
        How you like answers, in your own words. Every AI the app runs for you reads it: chats, Ask AI and the
        AI steps of flows. A flow's or a step's own instructions, and what you say in a conversation, win over
        it.
      </p>
      <div className="card prefs-card">
        <h3>Your preferences</h3>
        <textarea
          aria-label="Your preferences"
          rows={8}
          value={draft.text}
          placeholder={PLACEHOLDER}
          onChange={(e) => set("text", e.target.value)}
        />
        <div className="prefs-row">
          <small className={n > MAX ? "err-text" : "muted"}>
            {n.toLocaleString()} / {MAX.toLocaleString()} characters · sent with every prompt, so keep it
            short
          </small>
        </div>
        <label className="field prefs-zone">
          <span>Timezone</span>
          <input
            list="prefs-zones"
            value={draft.timezone}
            placeholder={HERE ? HERE + " (this computer)" : "this computer's"}
            onChange={(e) => set("timezone", e.target.value.trim())}
          />
          <small className="muted">
            Also used for {"{{date}}"} and {"{{now}}"} in flows. Empty: this computer's.
          </small>
        </label>
        <datalist id="prefs-zones">
          {ZONES.map((z) => (
            <option key={z} value={z} />
          ))}
        </datalist>
        <label className="check">
          <input type="checkbox" checked={draft.chats} onChange={(e) => set("chats", e.target.checked)} /> Use
          in chats and Ask AI
        </label>
        <label className="check">
          <input type="checkbox" checked={draft.flows} onChange={(e) => set("flows", e.target.checked)} /> Use
          in flows' AI steps
        </label>
        <div className="row-actions">
          <button className="btn primary" disabled={!dirty || busy || n > MAX} onClick={save}>
            Save
          </button>
          {dirty && (
            <button className="btn secondary" onClick={() => setDraft(p)}>
              Undo changes
            </button>
          )}
        </div>
        <small className="muted">
          Kept on this computer with the app, for every project; never committed. A flow can leave them out
          (Flow settings › AI context).
        </small>
      </div>
      {S.ws && proj && (
        <div className="card">
          <h3>This project's preferences</h3>
          {proj.exists ? (
            <>
              <p className="muted">
                From <code className="inline-code">{proj.path}</code>, given after yours; they win where they
                differ.
              </p>
              <pre className="prefs-project">{proj.text || "(empty)"}</pre>
            </>
          ) : (
            <p className="muted">
              None. A team can add shared rules in <code className="inline-code">{proj.path}</code> (Markdown,
              in the project): they are given after yours and win where they differ.
            </p>
          )}
        </div>
      )}
    </>
  );
}
