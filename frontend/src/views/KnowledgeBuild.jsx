// The Knowledge Builder, a knowledge base's Build tab (core kbbuild.go):
// five steps over its indexed passages: Sources, Gather, Shape
// (KnowledgeShape.jsx), Structure (KnowledgeStructure.jsx) and Publish
// (KnowledgePublish.jsx) (docs/design/2026-12-19-knowledge-builder.md).
//   BuildPanel   the steps (the segmented tabs the Documents tab uses) and
//                the step open, in the Settings tab's cards
//   loadBuild    reads the builder again (after indexing, say)
//   BuildHint    a line on the older screens (Condense, Review,
//                Confluence) that opens the builder's matching step
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Spinner, EmptyState, Tabs, TabPanel, Chip } from "../ui.jsx";
import { Badge } from "../ui/parts.jsx";
import { kindLabel, KINDS } from "./kbview.js";
import { SourceList } from "./KnowledgeSources.jsx";
import { DiagramsCard } from "./KnowledgeDiagrams.jsx";
import { ShapeStep } from "./KnowledgeShape.jsx";
import { StructureStep } from "./KnowledgeStructure.jsx";
import { PublishStep } from "./KnowledgePublish.jsx";
import { ago } from "../lib/time.js";

const knowledge = () => import("./Knowledge.jsx");

export const BUILD_STEPS = [
  [
    "sources",
    "Sources",
    "What it reads: folders, files, websites, Confluence and connectors, and which words to leave out.",
  ],
  ["gather", "Gather", "Which passages fit what the AI can read."],
  ["shape", "Shape", "Edit and correct the passages, put them in order and settle what disagrees."],
  ["structure", "Structure", "Sort them into the template packs and write them as entries, checked."],
  ["publish", "Publish", "Save them as drafts, in a folder or zip, to Confluence or through a connector."],
];
const READY = new Set(["sources", "gather", "shape", "structure", "publish"]);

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

// buildStep: the builder at one step, its settings as they are
export async function buildStep(id, step) {
  try {
    const st = await backend.KnowledgeBuild(id);
    await save(id, step, st.workspace.settings);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// BuildHint: where the builder does what this screen does. The older
// screens stay as they were; this only shows the way to the step.
export function BuildHint({ kb, step, onOpen, children }) {
  const label = BUILD_STEPS.find(([s]) => s === step)?.[1] || "";
  return (
    <p className="muted kbb-hint">
      {children}{" "}
      <button
        className="link"
        onClick={async () => {
          await buildStep(kb.id, step);
          onOpen();
        }}
      >
        Open Build › {label}
      </button>
    </p>
  );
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
    <section className="kbb" aria-label="Build">
      <div className="kbb-top">
        <Tabs
          className="seg kc-tabs"
          tabClass=""
          onClass="on"
          label="Build step"
          idBase="kbb"
          items={BUILD_STEPS.map(([s, l, sub], i) => ({
            id: s,
            label: `${i + 1}. ${l}`,
            title: sub,
            disabled: !READY.has(s) || (s !== "sources" && !b.st.indexed),
          }))}
          value={step}
          onChange={go}
        />
        <span className="muted">{BUILD_STEPS.find(([s]) => s === step)?.[2]}</span>
      </div>
      <TabPanel idBase="kbb" value={step}>
        {step === "gather" ? (
          <Gather kb={kb} b={b} />
        ) : step === "shape" ? (
          <ShapeStep
            kb={kb}
            b={b}
            setSt={(st) => ((b.st = st), update())}
            pin={pin}
            fmtTokens={fmtTokens}
            next={() => save(id, "structure", b.st.workspace.settings)}
            back={() => save(id, "sources", b.st.workspace.settings)}
          />
        ) : step === "structure" ? (
          <StructureStep kb={kb} b={b} setSt={(st) => ((b.st = st), update())} />
        ) : step === "publish" ? (
          <PublishStep kb={kb} b={b} setSt={(st) => ((b.st = st), update())} />
        ) : (
          <Sources kb={kb} b={b} />
        )}
      </TabPanel>
    </section>
  );
}

const isExcel = (x) => x.kind === "file" && /\.xlsx$|\.xlsm$/i.test(x.value);
const plural = (n, w) => `${n} ${w}${n === 1 ? "" : "s"}`;

function Sources({ kb, b }) {
  const g = b.st.gathered;
  const sums = Object.fromEntries((g?.sources || []).map((s) => [s.key, s]));
  return (
    <div className="kbv-settings">
      <section className="kbv-set kbb-wide">
        <h3>Sources</h3>
        <SourceList
          kb={kb}
          labels={kb.sources.map((x, i) => b.st.sources[i]?.label || x.value)}
          note={(x) => {
            const sum = sums[x.kind + ":" + x.value];
            return sum ? ` · Gather: ${plural(sum.items, "passage")}, ${fmtTokens(sum.tokens)} tokens` : "";
          }}
          extra={(x, i) => isExcel(x) && <ExcelChoice kb={kb} at={i} />}
          hide={
            b.st.workspace.published?.kb === kb.id
              ? new Set((b.st.workspace.published.files || []).map((f) => "file:" + f))
              : null
          }
        />
        <div className="kbv-set-acts">
          <button
            className="btn secondary btn-sm"
            onClick={() =>
              knowledge().then((m) => import("./KBView.jsx").then((v) => (v.closeKBView(), m.editKB(kb))))
            }
          >
            Change sources and name…
          </button>
          <button
            className="btn secondary btn-sm"
            disabled={!!S.kn?.busy}
            onClick={() => knowledge().then((m) => m.index(kb.id))}
          >
            {S.kn?.busy === kb.id ? <Spinner /> : null} Index again
          </button>
        </div>
        <p className="muted">
          {b.st.indexed
            ? `Indexed ${ago(b.st.indexed)}.`
            : "Not indexed yet: index it, so Gather has passages to work with."}{" "}
          For an Excel workbook, choose its sheets and cells, then index it again.
        </p>
      </section>
      <DiagramsCard kb={kb} b={b} />
      <section className="kbv-set">
        <h3>Next: Gather</h3>
        {g ? (
          <p className="muted">
            {plural(g.items.length, "passage")}, {fmtTokens(g.total)} tokens in all. Gather chooses the ones
            that fit what the AI can read, best first.
          </p>
        ) : (
          <p className="muted">Index it first.</p>
        )}
        <div className="kbv-set-acts">
          <button
            className="btn primary btn-sm"
            disabled={!b.st.indexed}
            onClick={() => save(kb.id, "gather", b.st.workspace.settings)}
          >
            Gather ›
          </button>
        </div>
      </section>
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
    <div className="kbb-row kbb-excel">
      <label>
        Sheets <input value={sheets} placeholder="All sheets" onChange={(e) => setSheets(e.target.value)} />
      </label>
      <label>
        Cells <input value={cells} placeholder="All, or A1:F200" onChange={(e) => setCells(e.target.value)} />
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
  const pct = Math.min(100, (g.used / Math.max(g.cap, 1)) * 100);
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
    <div className="kbv-settings">
      <form
        className="kbv-set"
        onSubmit={(e) => {
          e.preventDefault();
          apply();
        }}
      >
        <h3>What it is for</h3>
        <textarea
          rows={2}
          value={d.goal}
          aria-label="What it is for"
          placeholder="For example: how refunds are handled, for the support team"
          onChange={(e) => set("goal", e.target.value)}
        />
        <p className="muted">Passages that say nothing about this are left out first.</p>
        <div className="kbb-row">
          <label>
            Tokens for one AI call{" "}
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
            AI calls at most{" "}
            <input
              type="number"
              min={1}
              max={50}
              value={d.batches}
              onChange={(e) => set("batches", e.target.value)}
            />
          </label>
        </div>
        <div className="kbv-set-acts">
          <button type="submit" className="btn primary btn-sm" disabled={!dirty || b.busy}>
            {b.busy ? <Spinner /> : null} Gather again
          </button>
          {dirty && <span className="muted">Not applied yet.</span>}
        </div>
      </form>

      <section className="kbv-set" aria-label="How much fits">
        <h3>How much fits</h3>
        <div
          className={"kbb-track" + (g.used > g.cap ? " over" : "")}
          role="meter"
          aria-valuemin={0}
          aria-valuemax={g.cap}
          aria-valuenow={g.used}
          aria-label="Tokens kept"
        >
          <div className="kbb-fill" style={{ width: pct + "%" }} />
          {Array.from({ length: Math.max(saved.batches - 1, 0) }, (_, i) => (
            <i key={i} style={{ left: ((i + 1) / saved.batches) * 100 + "%" }} />
          ))}
        </div>
        <p>
          <b>
            {fmtTokens(g.used)} of {fmtTokens(g.cap)} tokens kept
          </b>{" "}
          <span className="muted">
            · {fmtTokens(g.total)} in all · {plural(g.planned || 0, "AI call")} of {fmtTokens(saved.budget)}
          </span>
        </p>
        {g.used > g.cap && <div className="banner warn">What you kept by hand is more than the budget.</div>}
        {g.focus?.length > 0 && <p className="muted">Ranked by: {g.focus.join(", ")}.</p>}
        {g.sources.length > 1 && (
          <p className="muted">Each source's priority sets its share of the budget.</p>
        )}
        {g.sources.length > 1 && (
          <ul className="kbv-srcs kbb-prio">
            {g.sources.map((s) => (
              <li key={s.key}>
                <code className="inline-code">{s.label}</code>{" "}
                {s.kind !== "other" && (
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
                )}{" "}
                <span className="muted">
                  {s.kept} of {s.items} kept · {fmtTokens(s.keptTokens)} of {fmtTokens(s.tokens)} tokens
                </span>
              </li>
            ))}
          </ul>
        )}
        <div className="kbv-set-acts">
          <button
            className="btn primary btn-sm"
            disabled={b.busy || dirty}
            title={dirty ? "Gather again first" : "Edit and correct what is kept"}
            onClick={() => save(kb.id, "shape", saved)}
          >
            Next: Shape
          </button>
        </div>
      </section>

      <section className="kbv-set kbb-wide" aria-label="Passages">
        <div className="kbb-row kbb-between">
          <h3>Passages</h3>
          <input
            type="search"
            className="hk-search"
            value={b.q}
            placeholder="Filter passages"
            aria-label="Filter passages"
            onChange={(e) => ((b.q = e.target.value), (b.shown = PAGE), update())}
          />
        </div>
        <div className="kbb-row" role="group" aria-label="Show">
          {REASONS.map(([r, l]) => {
            const n = r ? counts[r] : g.items.length;
            if (r && !n) return null;
            return (
              <Chip key={r} on={b.reason === r} onClick={() => ((b.reason = r), (b.shown = PAGE), update())}>
                {l} · {n}
              </Chip>
            );
          })}
        </div>
        {!items.length ? (
          <p className="muted">No passages here.</p>
        ) : (
          items.slice(0, b.shown).map((it) => (
            <article key={it.key} className={"kbv-sec kbb-item" + (it.kept ? "" : " out")}>
              <h3 className="kbv-sec-head">
                {it.title}
                {it.heading ? " › " + it.heading : ""}
                {KINDS[it.kind] ? (
                  <span className={"kb-kind k-" + it.kind}>{kindLabel(it.kind, it.type)}</span>
                ) : it.kind === "table" ? (
                  <span className="kb-kind">Table</span>
                ) : null}
              </h3>
              <p>{it.preview}</p>
              <div className="kbv-set-acts">
                <Badge tone={it.kept ? "ok" : undefined}>
                  {it.reason === "repeat" && byKey[it.repeatOf]
                    ? "Repeats " + byKey[it.repeatOf].title
                    : it.reason.charAt(0).toUpperCase() + it.reason.slice(1)}
                </Badge>
                <span className="muted">
                  {fmtTokens(it.tokens)} tokens{it.batch ? ` · AI call ${it.batch}` : ""}
                  {g.sources.length > 1 ? " · " + (srcLabel[it.source] || "Other documents") : ""}
                </span>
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
            </article>
          ))
        )}
        {items.length > b.shown && (
          <div className="kbv-set-acts">
            <button className="btn secondary btn-sm" onClick={() => ((b.shown += PAGE), update())}>
              Show {Math.min(PAGE, items.length - b.shown)} more of {items.length - b.shown}
            </button>
          </div>
        )}
      </section>
    </div>
  );
}
