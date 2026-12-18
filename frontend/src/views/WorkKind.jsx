// What kind of work: a chip on the Spec workflow's tab bar names it on
// every tab, and a quick wizard under the tabs picks it, from a sentence
// (core/suggesttrack.go suggests by its words, no AI) or from six cards,
// each saying when it fits, with an example and its steps. The wizard
// opens by itself while nothing has run yet.
import { S, update, toast, errMsg, saveWorkflow } from "../store.js";
import { backend } from "../api/backend.js";
import { Icon, Badge } from "../ui.jsx";
import { TRACKS, trackOf, switchTrack, firstAsk } from "./workflow/tracks.jsx";

const ICON = {
  feature: Icon.plus,
  bugfix: Icon.warn,
  change: Icon.flow,
  refactor: Icon.tool,
  modernize: Icon.refresh,
  migrate: Icon.forward,
};

const kw = () => (S.workKind ||= { open: null, seen: {}, text: "", out: null });

// nothing has run yet in this workflow: the moment to pick
const fresh = (wf) => wf?.steps?.every((s) => s.status === "pending" && !s.lastRun);
const busy = () => S.wf?.steps?.some((s) => s.status === "running" || s.status === "paused");

export function workKindOpen() {
  const k = kw();
  if (k.open !== null) return k.open;
  // By itself it opens where the work starts: on every Spec tab, or in
  // Spatial canvas on Run only, so Setup, Input and what the work made keep
  // their own screen (the chip opens it anywhere).
  if (S.appearance.skin === "spatial" && S.view !== "workflow") return false;
  return fresh(S.wf) && !k.seen[S.wf.id];
}

function close() {
  const k = kw();
  k.open = false;
  if (S.wf) k.seen[S.wf.id] = true;
  k.out = null;
  update();
}

const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const calm = () => typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;

// once a kind is chosen the other cards fade away, then the wizard folds
// up into the chip on the tab bar, which flashes (none of it when the
// system asks for less motion)
async function settle(id, work) {
  const k = kw();
  if (k.leaving) return;
  k.leaving = id;
  update();
  const switching = work();
  if (!calm()) await wait(380);
  k.closing = true;
  update();
  await switching;
  if (!calm()) await wait(260);
  k.open = false;
  k.leaving = k.closing = null;
  if (S.wf) k.seen[S.wf.id] = true;
  k.flash = Date.now();
  S.view = "workflow";
  update();
  setTimeout(() => ((k.flash = 0), update()), 900);
}

function pick(id) {
  return settle(id, async () => {
    if (trackOf(S.wf).id !== id) await switchTrack(id);
  });
}

// the chip on the tab bar
export function WorkKindChip() {
  if (!S.wf) return null;
  const t = trackOf(S.wf);
  const I = ICON[t.id] || Icon.flow;
  const open = workKindOpen();
  return (
    <button
      className={"wk-chip" + (open ? " on" : "") + (kw().flash ? " flash" : "")}
      aria-expanded={open}
      aria-controls="wk-wizard"
      title={`${t.name}: ${t.when}. Click to change the kind of work.`}
      onClick={() => ((kw().open = !open), update())}
    >
      <I />
      <span className="wk-chip-k">Kind of work</span>
      <b>{t.name}</b>
      <Icon.expand />
    </button>
  );
}

async function suggest() {
  const k = kw();
  if (!k.text.trim()) return;
  k.out = await backend.SuggestTrack(k.text).catch((e) => (toast(errMsg(e), "error"), null));
  update();
}

// use the suggestion: switch, and put the sentence into the step that asks
function applySuggestion(track) {
  const k = kw();
  const text = k.text.trim();
  const step = track === k.out?.track ? k.out.step : null;
  return settle(track, () => putSentence(track, text, step));
}

async function putSentence(track, text, step) {
  const k = kw();
  if (trackOf(S.wf).id !== track) await switchTrack(track);
  const id = step || firstAsk(S.wf);
  const i = S.wf?.steps?.findIndex((x) => x.id === id) ?? -1;
  if (i >= 0 && text) {
    S.wf.steps[i].input = text;
    S.sel = i; // an index
    saveWorkflow();
  }
  k.text = "";
  k.out = null;
  toast(`${trackOf(S.wf).name}: your sentence is in ${S.wf.steps[i]?.title || "the first step"}`, "ok");
}

export function WorkKindWizard() {
  if (!S.wf || !workKindOpen()) return null;
  const k = kw();
  const cur = trackOf(S.wf).id;
  const locked = busy();
  const hit = k.out?.track;
  return (
    <section
      id="wk-wizard"
      className={"wk" + (k.leaving ? " leaving" : "") + (k.closing ? " closing" : "")}
      aria-label="What kind of work"
      aria-busy={!!k.leaving}
    >
      <div className="wk-head">
        <div>
          <h2>What are you working on?</h2>
          <p className="muted">
            Describe it in a sentence and the app suggests the kind of work, or pick one below. Each kind has
            its own steps; switching keeps the progress of the one you leave.
          </p>
        </div>
        <button className="icon-btn" title="Close" aria-label="Close" onClick={close}>
          <Icon.x />
        </button>
      </div>
      <div className="wk-ask">
        <input
          aria-label="Describe the work in a sentence"
          value={k.text}
          placeholder="e.g. Orders fail with HTTP 500 on a 100% discount · Upgrade to Java 21 · Move reports to PostgreSQL"
          onChange={(e) => ((k.text = e.target.value), (k.out = null), update())}
          onKeyDown={(e) => e.key === "Enter" && suggest()}
        />
        <button className="btn secondary" disabled={!k.text.trim()} onClick={suggest}>
          <Icon.spark /> Suggest
        </button>
      </div>
      {k.out && (
        <div className="wk-out" role="status">
          <Icon.spark />
          <span>
            This looks like <b>{k.out.name}</b>: {k.out.why}.
          </span>
          <button className="btn primary" disabled={locked} onClick={() => applySuggestion(k.out.track)}>
            {k.out.track === cur ? `Use it in ${k.out.name}` : `Start ${k.out.name}`}
          </button>
        </div>
      )}
      {locked && (
        <p className="wk-locked">
          <Icon.info /> A step is running or waiting for approval: finish it before changing the kind of work.
        </p>
      )}
      <div className="wk-cards" role="list">
        {TRACKS.map((t) => {
          const I = ICON[t.id] || Icon.flow;
          const on = t.id === cur;
          return (
            <div role="listitem" key={t.id}>
              <button
                className={
                  "wk-card" +
                  (on ? " on" : "") +
                  (hit === t.id ? " hit" : "") +
                  (k.leaving === t.id ? " picked" : k.leaving ? " out" : "")
                }
                aria-pressed={on}
                disabled={locked && !on}
                title={t.hint}
                onClick={() => (k.text.trim() && hit === t.id ? applySuggestion(t.id) : pick(t.id))}
              >
                <span className="wk-card-top">
                  <span className="wk-icon">
                    <I />
                  </span>
                  <b>{t.name}</b>
                  {on && <Badge tone="info">current</Badge>}
                  {hit === t.id && !on && <Badge tone="ok">suggested</Badge>}
                </span>
                <span className="wk-when">{t.when}</span>
                <span className="wk-example">e.g. {t.example}</span>
                <span className="wk-steps">
                  {t.steps.map((s, n) => (
                    <span key={s}>
                      {n > 0 && <span className="wk-arrow">›</span>}
                      {s}
                    </span>
                  ))}
                </span>
              </button>
            </div>
          );
        })}
      </div>
    </section>
  );
}
