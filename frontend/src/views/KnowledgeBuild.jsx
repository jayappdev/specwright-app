// The Knowledge Builder, a knowledge base's Build tab (core kbbuild.go):
// five steps over its indexed passages. Sources and Gather work now; Shape,
// Structure and Publish come next (docs/design/2026-12-19-knowledge-builder.md).
//   BuildPanel   the stepper and the step open
//   loadBuild    reads the builder again (after indexing, say)
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon, Spinner, EmptyState } from "../ui.jsx";
import { ago } from "../lib/time.js";

const knowledge = () => import("./Knowledge.jsx");

export const BUILD_STEPS = [
  ["sources", "Sources", "What it reads"],
  ["gather", "Gather", "What fits"],
  ["shape", "Shape", "Edit and correct"],
  ["structure", "Structure", "Sort into templates"],
  ["publish", "Publish", "Save or upload"],
];
const READY = new Set(["sources", "gather"]);

// Why an item was kept or left out (kbbuild/ctxfit reasons), as filters
export const REASONS = [
  ["", "All"],
  ["kept", "Kept"],
  ["kept by you", "Kept by you"],
  ["repeat", "Repeats"],
  ["not about the goal", "Not about the goal"],
  ["did not fit the budget", "Did not fit"],
  ["left out by you", "Left out by you"],
];
const PAGE = 150;

// knowledge base id → { st, err, busy, reason, q, shown, draft }
const kb$ = (id) => ((S.knBuild ||= {})[id] ||= { reason: "", q: "", shown: PAGE });

export async function loadBuild(id) {
  const b = kb$(id);
  try {
    b.st = await backend.KnowledgeBuild(id);
    b.draft = draftOf(b.st);
    b.err = "";
  } catch (e) {
    b.err = errMsg(e);
  }
  update();
}

const draftOf = (st) => {
  const s = st?.workspace?.settings || {};
  return {
    goal: s.goal || "",
    budget: s.budget || 24000,
    batches: s.batches || 4,
    priority: { ...(s.priority || {}) },
  };
};

async function save(id, step, settings) {
  const b = kb$(id);
  b.busy = true;
  update();
  try {
    b.st = await backend.SaveKnowledgeBuild(id, step, settings);
    b.draft = draftOf(b.st);
    b.err = "";
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    b.busy = false;
    update();
  }
}

async function pin(id, keys, how) {
  const b = kb$(id);
  try {
    b.st = await backend.PinKnowledgeItems(id, keys, how);
  } catch (e) {
    toast(errMsg(e), "error");
  }
  update();
}

export const fmtTokens = (n) =>
  n >= 10000
    ? Math.round(n / 1000) + "k"
    : n >= 1000
      ? (n / 1000).toFixed(1).replace(/\.0$/, "") + "k"
      : String(n);

export function BuildPanel({ kb }) {
  const id = kb.id;
  const b = kb$(id);
  // read again when it was indexed meanwhile
  useEffect(() => {
    loadBuild(id);
  }, [id, kb.indexed]);
  if (b.err) return <div className="banner error">{b.err}</div>;
  if (!b.st)
    return (
      <p className="muted">
        <Spinner /> Loading…
      </p>
    );
  const step = b.st.workspace.step || "sources";
  const go = (s) => save(id, s, b.st.workspace.settings);
  return (
    <div className="kbb">
      <ol className="kbb-steps" aria-label="Builder steps">
        {BUILD_STEPS.map(([s, l, sub], i) => (
          <li key={s}>
            <button
              type="button"
              className={"kbb-step" + (s === step ? " on" : "")}
              aria-current={s === step ? "step" : undefined}
              disabled={!READY.has(s)}
              title={READY.has(s) ? sub : "Coming next"}
              onClick={() => go(s)}
            >
              <span className="kbb-step-n">{i + 1}</span>
              <span className="kbb-step-l">
                {l}
                <small>{READY.has(s) ? sub : "Coming next"}</small>
              </span>
            </button>
          </li>
        ))}
      </ol>
      {step === "gather" ? <Gather kb={kb} b={b} /> : <Sources kb={kb} b={b} />}
    </div>
  );
}

const isExcel = (x) => x.kind === "file" && /\.xlsx$|\.xlsm$/i.test(x.value);

function Sources({ kb, b }) {
  const sums = Object.fromEntries((b.st.gathered?.sources || []).map((s) => [s.key, s]));
  return (
    <div className="kbb-body">
      <p className="muted">
        What this knowledge base reads. Change the list in its settings; for an Excel workbook, choose its
        sheets and cells here.
      </p>
      <ul className="kbb-srcs">
        {kb.sources.map((x, i) => {
          const key = x.kind + ":" + x.value;
          const label = b.st.sources[i]?.label || x.value;
          const sum = sums[key];
          return (
            <li key={key} className="kbb-src">
              <div className="kbb-src-head">
                {x.kind === "folder" ? <Icon.folder /> : x.kind === "url" ? <Icon.link /> : <Icon.file />}
                <code className="inline-code">{label}</code>
                <span className="muted">{x.kind}</span>
                {sum && (
                  <span className="muted kbb-src-n">
                    {sum.items} passage{sum.items === 1 ? "" : "s"} · {fmtTokens(sum.tokens)} tokens
                  </span>
                )}
              </div>
              {isExcel(x) && <ExcelChoice kb={kb} at={i} />}
            </li>
          );
        })}
      </ul>
      <div className="row-actions">
        <button
          className="btn secondary btn-sm"
          onClick={() =>
            knowledge().then((m) => import("./KBView.jsx").then((v) => (v.closeKBView(), m.editKB(kb))))
          }
        >
          Change sources…
        </button>
        <button
          className="btn secondary btn-sm"
          disabled={!!S.kn?.busy}
          onClick={() => knowledge().then((m) => m.index(kb.id))}
        >
          {S.kn?.busy === kb.id ? <Spinner /> : null} Index again
        </button>
        <button
          className="btn primary btn-sm"
          disabled={!b.st.indexed}
          onClick={() => save(kb.id, "gather", b.st.workspace.settings)}
        >
          Next: Gather ›
        </button>
      </div>
      {b.st.indexed ? (
        <p className="muted">Indexed {ago(b.st.indexed)}.</p>
      ) : (
        <p className="muted">Index it first, so Gather has passages to work with.</p>
      )}
    </div>
  );
}

// ExcelChoice: the sheets (comma-separated) and cells (A1:F200) a
// workbook source reads; saving it asks for a new indexing
function ExcelChoice({ kb, at }) {
  const x = kb.sources[at];
  const [sheets, setSheets] = useState(x.args?.sheets || "");
  const [cells, setCells] = useState(x.args?.cells || "");
  const [busy, setBusy] = useState(false);
  const changed = sheets !== (x.args?.sheets || "") || cells !== (x.args?.cells || "");
  const apply = async () => {
    setBusy(true);
    try {
      const sources = kb.sources.map((s, i) => {
        if (i !== at) return s;
        const args = { ...(s.args || {}), sheets: sheets.trim(), cells: cells.trim() };
        for (const k of ["sheets", "cells"]) if (!args[k]) delete args[k];
        return { ...s, args };
      });
      await backend.SaveKnowledgeBase({ ...kb, sources });
      const m = await knowledge();
      await m.loadKnowledge();
      toast("Saved. Index it again to read the new choice.");
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="kbb-excel">
      <label>
        <span>Sheets</span>
        <input value={sheets} placeholder="All sheets" onChange={(e) => setSheets(e.target.value)} />
      </label>
      <label>
        <span>Cells</span>
        <input
          value={cells}
          placeholder="All cells, or e.g. A1:F200"
          onChange={(e) => setCells(e.target.value)}
        />
      </label>
      <button className="btn secondary btn-sm" disabled={!changed || busy} onClick={apply}>
        {busy ? <Spinner /> : null} Save choice
      </button>
    </div>
  );
}

function Gather({ kb, b }) {
  const g = b.st.gathered;
  const d = b.draft;
  if (!g)
    return (
      <EmptyState
        title="Nothing to gather yet"
        actions={[["Index it", () => knowledge().then((m) => m.index(kb.id)), true]]}
      >
        Index this knowledge base first: Gather works with its indexed passages.
      </EmptyState>
    );
  const saved = g.settings;
  const dirty =
    d.goal !== (saved.goal || "") ||
    Number(d.budget) !== saved.budget ||
    Number(d.batches) !== saved.batches ||
    JSON.stringify(d.priority) !== JSON.stringify(saved.priority || {});
  const set = (k, v) => ((d[k] = v), update());
  const apply = () =>
    save(kb.id, "gather", { ...d, budget: Number(d.budget) || 0, batches: Number(d.batches) || 0 });
  const q = b.q.trim().toLowerCase();
  const items = g.items.filter(
    (it) =>
      (!b.reason || it.reason === b.reason) &&
      (!q || (it.title + " " + (it.heading || "") + " " + it.preview).toLowerCase().includes(q)),
  );
  const pct = (n) => Math.min(100, (n / Math.max(g.cap, 1)) * 100);
  const byKey = Object.fromEntries(g.items.map((it) => [it.key, it]));
  const srcLabel = Object.fromEntries(g.sources.map((s) => [s.key, s.label]));
  const counts = {
    kept: g.counts.kept,
    "kept by you": g.counts.keptByYou,
    repeat: g.counts.repeat,
    "not about the goal": g.counts.offTopic,
    "did not fit the budget": g.counts.overBudget,
    "left out by you": g.counts.leftByYou,
  };
  return (
    <div className="kbb-body">
      <form
        className="kbb-form"
        onSubmit={(e) => {
          e.preventDefault();
          apply();
        }}
      >
        <label className="kbb-goal">
          <span>What is it for?</span>
          <textarea
            rows={2}
            value={d.goal}
            placeholder="For example: how refunds are handled, for the support team"
            onChange={(e) => set("goal", e.target.value)}
          />
          <small className="muted">Passages that say nothing about this are left out first.</small>
        </label>
        <label>
          <span>Tokens for one AI call</span>
          <input
            type="number"
            min={1000}
            max={400000}
            step={1000}
            value={d.budget}
            onChange={(e) => set("budget", e.target.value)}
          />
        </label>
        <label>
          <span>AI calls at most</span>
          <input
            type="number"
            min={1}
            max={50}
            value={d.batches}
            onChange={(e) => set("batches", e.target.value)}
          />
        </label>
        <button type="submit" className="btn primary btn-sm" disabled={!dirty || b.busy}>
          {b.busy ? <Spinner /> : null} Gather again
        </button>
      </form>

      <div className="kbb-meter" role="group" aria-label="How much fits">
        <div className="kbb-meter-head">
          <b>
            {fmtTokens(g.used)} of {fmtTokens(g.cap)} tokens kept
          </b>
          <span className="muted">
            {" "}
            · {fmtTokens(g.total)} in all · {g.planned || 0} AI call{g.planned === 1 ? "" : "s"} of{" "}
            {fmtTokens(saved.budget)}
          </span>
        </div>
        <div
          className={"kbb-bar" + (g.used > g.cap ? " over" : "")}
          role="meter"
          aria-valuemin={0}
          aria-valuemax={g.cap}
          aria-valuenow={g.used}
          aria-label="Tokens kept"
        >
          <span style={{ width: pct(g.used) + "%" }} />
          {Array.from({ length: Math.max(saved.batches - 1, 0) }, (_, i) => (
            <i key={i} style={{ left: ((i + 1) / saved.batches) * 100 + "%" }} />
          ))}
        </div>
        {g.used > g.cap && <p className="kbb-warn">What you kept by hand is more than the budget.</p>}
        {g.focus?.length > 0 && <p className="muted kbb-focus">Ranked by: {g.focus.join(", ")}</p>}
      </div>

      {g.sources.length > 1 && (
        <table className="kbb-table kbb-prio">
          <thead>
            <tr>
              <th>Source</th>
              <th>Kept</th>
              <th>Priority</th>
            </tr>
          </thead>
          <tbody>
            {g.sources.map((s) => (
              <tr key={s.key}>
                <td>
                  <code className="inline-code">{s.label}</code>
                </td>
                <td className="muted">
                  {s.kept} of {s.items} · {fmtTokens(s.keptTokens)} of {fmtTokens(s.tokens)}
                </td>
                <td>
                  {s.kind === "other" ? (
                    <span className="muted">Normal</span>
                  ) : (
                    <select
                      aria-label={"Priority of " + s.label}
                      value={d.priority[s.key] || "normal"}
                      onChange={(e) => {
                        const p = { ...d.priority };
                        if (e.target.value === "normal") delete p[s.key];
                        else p[s.key] = e.target.value;
                        set("priority", p);
                      }}
                    >
                      <option value="high">High</option>
                      <option value="normal">Normal</option>
                      <option value="low">Low</option>
                    </select>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      <div className="kbb-filters">
        <div className="kbb-chips" role="group" aria-label="Show">
          {REASONS.map(([r, l]) => {
            const n = r ? counts[r] : g.items.length;
            if (r && !n) return null;
            return (
              <button
                key={r}
                type="button"
                className="chip"
                aria-pressed={b.reason === r}
                onClick={() => ((b.reason = r), (b.shown = PAGE), update())}
              >
                {l} <span className="muted">{n}</span>
              </button>
            );
          })}
        </div>
        <input
          type="search"
          className="hk-search"
          value={b.q}
          placeholder="Filter passages"
          aria-label="Filter passages"
          onChange={(e) => ((b.q = e.target.value), (b.shown = PAGE), update())}
        />
      </div>

      {!items.length ? (
        <p className="muted">No passages here.</p>
      ) : (
        <ul className="kbb-items">
          {items.slice(0, b.shown).map((it) => (
            <li key={it.key} className={"kbb-item" + (it.kept ? " kept" : "")}>
              <div className="kbb-item-head">
                <b>{it.title}</b>
                {it.heading && <span className="muted"> › {it.heading}</span>}
                <span className={"kbb-why " + (it.kept ? "ok" : "out")}>
                  {it.reason === "repeat" && byKey[it.repeatOf]
                    ? "Repeats " + byKey[it.repeatOf].title
                    : it.reason.charAt(0).toUpperCase() + it.reason.slice(1)}
                </span>
                <span className="muted kbb-item-n">
                  {fmtTokens(it.tokens)} tokens{it.batch ? ` · call ${it.batch}` : ""}
                </span>
              </div>
              <p className="kbb-preview">{it.preview}</p>
              <div className="kbb-item-foot">
                {g.sources.length > 1 && (
                  <span className="muted">{srcLabel[it.source] || "Other documents"}</span>
                )}
                <span className="kbb-acts">
                  {it.pin !== "keep" && (
                    <button
                      className="btn secondary btn-sm"
                      title="Keep it whatever the budget says"
                      onClick={() => pin(kb.id, [it.key], "keep")}
                    >
                      {it.kept ? "Always keep" : "Keep"}
                    </button>
                  )}
                  {it.pin !== "drop" && (
                    <button className="btn secondary btn-sm" onClick={() => pin(kb.id, [it.key], "drop")}>
                      Leave out
                    </button>
                  )}
                  {it.pin && (
                    <button className="btn secondary btn-sm" onClick={() => pin(kb.id, [it.key], "")}>
                      Let Gather choose
                    </button>
                  )}
                </span>
              </div>
            </li>
          ))}
        </ul>
      )}
      {items.length > b.shown && (
        <button className="btn secondary btn-sm" onClick={() => ((b.shown += PAGE), update())}>
          Show {Math.min(PAGE, items.length - b.shown)} more of {items.length - b.shown}
        </button>
      )}
    </div>
  );
}
