// The Knowledge Builder's Shape step (core kbshape.go): the gathered
// passages, filtered, edited, corrected with AI, found and fixed across
// passages, ordered, and their conflicts settled. What the AI proposes is
// shown before and after, and kept only when you accept it.
//   ShapeStep   the step: conflicts, find and fix, the proposal to check,
//               and the passages with their tools
// The builder's state (b) is KnowledgeBuild.jsx's; setSt and pin come from
// there, so this file does not import it back.
import { useEffect, useRef, useState } from "react";
import { backend } from "../api/backend.js";
import { update, toast, errMsg } from "../store.js";
import { Spinner, EmptyState, Chip, Menu } from "../ui.jsx";
import { Badge } from "../ui/parts.jsx";
import { askText, confirmDialog } from "../Dialog.jsx";
import { kindLabel, KINDS } from "./kbview.js";
import { ago } from "../lib/time.js";

const PAGE = 100;
const STATUSES = [
  ["kept", "Kept"],
  ["", "All"],
  ["out", "Left out"],
  ["edited", "Edited"],
  ["conflict", "In a conflict"],
];

// the Shape state of one builder: filters, the chosen keys, the passage
// open, the proposal to check
const shape$ = (b) => (b.shape ||= { q: "", src: "", kind: "", status: "kept", sel: [], shown: PAGE });

const where = (it) => it.title + (it.heading && it.heading !== it.title ? " › " + it.heading : "");

// back: to the Sources step, to add or take out what it reads
export function ShapeStep({ kb, b, setSt, pin, fmtTokens, next, back }) {
  const g = b.st.gathered;
  const s = shape$(b);
  const [busy, setBusy] = useState(""); // what is running
  if (!g)
    return (
      <EmptyState title="Nothing to shape yet">
        Index this knowledge base first: Shape works with its gathered passages.
      </EmptyState>
    );
  const set = (k, v) => ((s[k] = v), k !== "sel" && (s.shown = PAGE), update());
  // run a call; a state it gives back is the builder's new state
  const run = async (what, fn) => {
    setBusy(what);
    try {
      const r = await fn();
      if (r?.workspace) setSt(r);
      return r;
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      setBusy("");
    }
  };
  const srcLabel = Object.fromEntries(g.sources.map((x) => [x.key, x.label]));
  const q = s.q.trim().toLowerCase();
  const items = g.items.filter(
    (it) =>
      (!s.src || it.source === s.src) &&
      (!s.kind || it.kind === s.kind) &&
      (s.status === "" ||
        (s.status === "kept" && it.kept) ||
        (s.status === "out" && !it.kept) ||
        (s.status === "edited" && it.edited) ||
        (s.status === "conflict" && it.conflict)) &&
      (!q || (where(it) + " " + it.preview).toLowerCase().includes(q)),
  );
  const sel = s.sel.filter((k) => g.items.some((it) => it.key === k));
  const kinds = [...new Set(g.items.map((it) => it.kind).filter(Boolean))];
  const correct = async (keys) => {
    const note = await askText(
      `Correct ${keys.length === 1 ? "this passage" : keys.length + " passages"} with AI`,
      {
        label: "What should change?",
        placeholder: "For example: shorter; merge them; the waiver period is 30 days, not 14",
        ok: "Propose changes",
      },
    );
    if (!note?.trim()) return;
    const r = await run("correct", () => backend.CorrectKnowledgeItems(kb.id, keys, note));
    if (r) showChanges(s, r, "Corrections to check", note);
  };
  // drag a passage before another: the whole order is kept
  const drop = (from, to) => {
    if (from === to) return;
    const keys = g.items.map((it) => it.key).filter((k) => k !== from);
    keys.splice(keys.indexOf(to), 0, from);
    run("order", () => backend.SaveKnowledgeOrder(kb.id, keys));
  };
  const from = b.st.workspace.from;
  return (
    <div className="kbv-settings">
      {from && (
        <div className="banner info kbb-from kbb-wide" role="status">
          <span>
            Started from the conversation <b>{from.title}</b> ({from.turns} answer
            {from.turns === 1 ? "" : "s"}, {ago(from.at)}). Its passages are read first.
          </span>
          <span className="kbv-set-acts">
            {g.sources.some((x) => x.key === from.source) && (
              <button
                className="btn secondary btn-sm"
                aria-pressed={s.src === from.source}
                onClick={() => set("src", s.src === from.source ? "" : from.source)}
              >
                {s.src === from.source ? "Show every source" : "Show only its passages"}
              </button>
            )}
            {back && (
              <button className="btn secondary btn-sm" onClick={back}>
                Change sources
              </button>
            )}
          </span>
        </div>
      )}
      {s.prop && <Proposal kb={kb} s={s} run={run} busy={busy} items={g.items} />}
      {g.conflicts.length > 0 && <Conflicts kb={kb} g={g} run={run} />}
      <FindFix kb={kb} s={s} run={run} busy={busy} />
      <section className="kbv-set" aria-label="Order and conflicts">
        <h3>Order and conflicts</h3>
        <p className="muted">
          Drag a passage to move it, or have the AI propose an order. The AI calls follow this order.
          {b.st.workspace.order?.length ? " This is your order." : " This is the sources' order."}
        </p>
        <div className="kbv-set-acts">
          <button
            className="btn secondary btn-sm"
            disabled={!!busy}
            onClick={async () => {
              const how = await askText("Order the kept passages with AI", {
                label: "In what order?",
                placeholder: "By topic; the steps of a process in the order they happen",
                ok: "Propose an order",
              });
              if (how === null) return;
              const r = await run("order", () => backend.OrderKnowledgeItems(kb.id, how));
              if (r) (s.prop = { kind: "order", keys: r.keys, title: how || "By topic" }), update();
            }}
          >
            {busy === "order" ? <Spinner /> : null} Order with AI…
          </button>
          {b.st.workspace.order?.length > 0 && (
            <button
              className="btn secondary btn-sm"
              disabled={!!busy}
              onClick={() => run("order", () => backend.SaveKnowledgeOrder(kb.id, []))}
            >
              Back to the sources' order
            </button>
          )}
        </div>
        <p className="muted">
          The AI compares the kept passages, in the AI calls Gather planned, for facts that disagree.
        </p>
        <div className="kbv-set-acts">
          <button
            className="btn secondary btn-sm"
            disabled={!!busy}
            onClick={() => run("conflicts", () => backend.FindKnowledgeConflicts(kb.id))}
          >
            {busy === "conflicts" ? <Spinner /> : null} Find conflicts
          </button>
          {g.counts.conflicts > 0 && <Badge tone="warn">{g.counts.conflicts} to settle</Badge>}
        </div>
        <div className="kbv-set-acts">
          <button className="btn primary btn-sm" disabled={!!busy} onClick={next}>
            Next: Structure
          </button>
          {g.counts.conflicts > 0 && (
            <span className="muted">Settle the conflicts first, or come back to them.</span>
          )}
        </div>
      </section>

      {g.lost?.length > 0 && (
        <section className="kbv-set kbb-wide" aria-label="Edits that no longer apply">
          <h3>Edits that no longer apply</h3>
          <p className="muted">
            These passages changed in their source since you edited them, so your words are no longer used.
            Copy what you need into the new passage, then remove the old edit.
          </p>
          {g.lost.map((l) => (
            <article key={l.key} className="kbv-sec kbb-item">
              <h3 className="kbv-sec-head">{where(l)}</h3>
              <p className="kbb-text">{l.text}</p>
              <div className="kbv-set-acts">
                <button
                  className="btn secondary btn-sm"
                  onClick={() => navigator.clipboard?.writeText(l.text).then(() => toast("Copied."))}
                >
                  Copy
                </button>
                <button
                  className="btn secondary btn-sm"
                  onClick={() => run("lost", () => backend.ForgetKnowledgeEdit(kb.id, l.key))}
                >
                  Remove this edit
                </button>
              </div>
            </article>
          ))}
        </section>
      )}

      <section className="kbv-set kbb-wide" aria-label="Passages">
        <div className="kbb-row kbb-between">
          <h3>Passages</h3>
          <input
            type="search"
            className="hk-search"
            value={s.q}
            placeholder="Filter passages"
            aria-label="Filter passages"
            onChange={(e) => set("q", e.target.value)}
          />
        </div>
        <div className="kbb-row">
          {g.sources.length > 1 && (
            <label>
              Source{" "}
              <select value={s.src} onChange={(e) => set("src", e.target.value)}>
                <option value="">All</option>
                {g.sources.map((x) => (
                  <option key={x.key} value={x.key}>
                    {x.label}
                  </option>
                ))}
              </select>
            </label>
          )}
          {kinds.length > 1 && (
            <label>
              Kind{" "}
              <select value={s.kind} onChange={(e) => set("kind", e.target.value)}>
                <option value="">All</option>
                {kinds.map((k) => (
                  <option key={k} value={k}>
                    {k === "table" ? "Table" : KINDS[k] || k}
                  </option>
                ))}
              </select>
            </label>
          )}
          <span role="group" aria-label="Show" className="kbb-row">
            {STATUSES.map(([v, l]) => (
              <Chip key={v} on={s.status === v} onClick={() => set("status", v)}>
                {l}
              </Chip>
            ))}
          </span>
          <span className="muted">
            {items.length} of {g.items.length}
          </span>
        </div>
        <div className="kbb-row kbb-selbar" role="group" aria-label="With the chosen passages">
          <label>
            <input
              type="checkbox"
              checked={items.length > 0 && items.every((it) => sel.includes(it.key))}
              onChange={(e) =>
                set(
                  "sel",
                  e.target.checked
                    ? [...new Set([...sel, ...items.map((it) => it.key)])]
                    : sel.filter((k) => !items.some((it) => it.key === k)),
                )
              }
            />{" "}
            Choose all shown
          </label>
          <span className="muted">{sel.length} chosen</span>
          <button
            className="btn secondary btn-sm"
            disabled={!sel.length}
            onClick={() => (pin(kb.id, sel, "keep"), set("sel", []))}
          >
            Keep
          </button>
          <button
            className="btn secondary btn-sm"
            disabled={!sel.length}
            onClick={() => (pin(kb.id, sel, "drop"), set("sel", []))}
          >
            Leave out
          </button>
          <button
            className="btn secondary btn-sm"
            disabled={!sel.length || !!busy}
            onClick={() => correct(sel)}
          >
            {busy === "correct" ? <Spinner /> : null} Correct with AI…
          </button>
        </div>
        {!items.length ? (
          <p className="muted">No passages here.</p>
        ) : (
          items
            .slice(0, s.shown)
            .map((it) => (
              <Passage
                key={it.key}
                kb={kb}
                it={it}
                s={s}
                chosen={sel.includes(it.key)}
                src={g.sources.length > 1 ? srcLabel[it.source] || "Other documents" : ""}
                run={run}
                pin={pin}
                correct={correct}
                drop={drop}
                fmtTokens={fmtTokens}
              />
            ))
        )}
        {items.length > s.shown && (
          <div className="kbv-set-acts">
            <button className="btn secondary btn-sm" onClick={() => ((s.shown += PAGE), update())}>
              Show {Math.min(PAGE, items.length - s.shown)} more of {items.length - s.shown}
            </button>
          </div>
        )}
      </section>
    </div>
  );
}

function showChanges(s, r, title, note) {
  if (!r.changes.length) {
    toast(r.unchanged ? "Nothing to change: the passages already say it." : "No passages have that.");
    return;
  }
  s.prop = {
    kind: "changes",
    title,
    note,
    changes: r.changes,
    unchanged: r.unchanged,
    take: r.changes.map(() => true),
  };
  update();
}

// Passage: one item, with its tools; Edit opens its words in place
function Passage({ kb, it, s, chosen, src, run, pin, correct, drop, fmtTokens }) {
  const open = s.open === it.key;
  const choose = (on) => ((s.sel = on ? [...s.sel, it.key] : s.sel.filter((k) => k !== it.key)), update());
  return (
    <article
      className={"kbv-sec kbb-item" + (it.kept ? "" : " out") + (s.over === it.key ? " over" : "")}
      onDragOver={(e) => {
        if (!s.drag) return;
        e.preventDefault();
        if (s.over !== it.key) (s.over = it.key), update();
      }}
      onDragLeave={() => s.over === it.key && ((s.over = ""), update())}
      onDrop={(e) => {
        e.preventDefault();
        const from = s.drag;
        s.drag = s.over = "";
        if (from) drop(from, it.key);
      }}
    >
      <h3 className="kbv-sec-head">
        <span
          className="kbb-grip"
          draggable
          role="img"
          aria-label="Drag to move"
          title="Drag to move it before another passage"
          onDragStart={(e) => {
            s.drag = it.key;
            e.dataTransfer.effectAllowed = "move";
            e.dataTransfer.setData("text/plain", it.key);
          }}
          onDragEnd={() => ((s.drag = s.over = ""), update())}
        >
          ⠿
        </span>
        <input
          type="checkbox"
          checked={chosen}
          aria-label={"Choose " + where(it)}
          onChange={(e) => choose(e.target.checked)}
        />
        {where(it)}
        {KINDS[it.kind] ? (
          <span className={"kb-kind k-" + it.kind}>{kindLabel(it.kind, it.type)}</span>
        ) : it.kind === "table" ? (
          <span className="kb-kind">Table</span>
        ) : null}
      </h3>
      {open ? <ItemEditor kb={kb} it={it} s={s} run={run} /> : <p>{it.preview}</p>}
      {!open && (
        <div className="kbv-set-acts">
          {it.edited && (
            <Badge tone="info">{it.edited === "ai" ? "Corrected with AI" : "Edited by you"}</Badge>
          )}
          {it.conflict && <Badge tone="warn">In a conflict</Badge>}
          {!it.kept && <Badge>{it.reason.charAt(0).toUpperCase() + it.reason.slice(1)}</Badge>}
          <span className="muted">
            {fmtTokens(it.tokens)} tokens{it.batch ? ` · AI call ${it.batch}` : ""}
            {src ? " · " + src : ""}
          </span>
          <span className="kbb-acts">
            <button className="btn secondary btn-sm" onClick={() => ((s.open = it.key), update())}>
              Edit
            </button>
            <button className="btn secondary btn-sm" onClick={() => correct([it.key])}>
              Correct with AI…
            </button>
            <Menu
              label={"More for " + where(it)}
              items={[
                it.pin !== "keep" && ["Keep it", () => pin(kb.id, [it.key], "keep")],
                it.pin !== "drop" && ["Leave it out", () => pin(kb.id, [it.key], "drop")],
                it.pin && ["Let Gather choose", () => pin(kb.id, [it.key], "")],
              ]}
            />
          </span>
        </div>
      )}
    </article>
  );
}

// ItemEditor: a passage's words, its earlier versions, and the source's
function ItemEditor({ kb, it, s, run }) {
  const [x, setX] = useState(null);
  const [text, setText] = useState("");
  const [err, setErr] = useState("");
  useEffect(() => {
    let live = true;
    backend
      .KnowledgeItem(kb.id, it.key)
      .then((r) => live && (setX(r), setText(r.text)))
      .catch((e) => live && setErr(errMsg(e)));
    return () => {
      live = false;
    };
  }, [kb.id, it.key, it.edited, it.preview]);
  const close = () => ((s.open = ""), update());
  if (err) return <div className="banner error">{err}</div>;
  if (!x)
    return (
      <p className="muted">
        <Spinner /> Loading…
      </p>
    );
  return (
    <div className="kbb-form">
      <textarea
        rows={Math.min(18, Math.max(4, text.split("\n").length + 1))}
        value={text}
        aria-label={"The words of " + where(it)}
        onChange={(e) => setText(e.target.value)}
      />
      <div className="kbv-set-acts">
        <button
          className="btn primary btn-sm"
          disabled={text === x.text}
          onClick={async () => {
            if (await run("save", () => backend.SaveKnowledgeItem(kb.id, it.key, text, x.stamp))) close();
          }}
        >
          Save
        </button>
        <button className="btn secondary btn-sm" onClick={close}>
          Cancel
        </button>
        {x.text !== x.original && (
          <button
            className="btn secondary btn-sm"
            onClick={async () => {
              if (await run("save", () => backend.RestoreKnowledgeItem(kb.id, it.key, -1))) close();
            }}
          >
            Back to the source's words
          </button>
        )}
      </div>
      {x.versions.length > 0 && (
        <details className="kconf-what">
          <summary>Earlier versions · {x.versions.length}</summary>
          <ul className="kbb-versions">
            {[...x.versions].reverse().map((v, j) => {
              const i = x.versions.length - 1 - j;
              return (
                <li key={i}>
                  <span className="muted">
                    {v.by === "source"
                      ? "From the source"
                      : v.by === "ai"
                        ? "Corrected with AI"
                        : "Edited by you"}{" "}
                    · {ago(v.at)}
                  </span>
                  <p className="kbb-text">{v.text}</p>
                  <button
                    className="btn secondary btn-sm"
                    onClick={async () => {
                      if (await run("save", () => backend.RestoreKnowledgeItem(kb.id, it.key, i))) close();
                    }}
                  >
                    Use this version
                  </button>
                </li>
              );
            })}
          </ul>
        </details>
      )}
    </div>
  );
}

// FindFix: find words across passages and change them, by replacing them
// or with the AI; the changes are shown to check first
function FindFix({ kb, s, run, busy }) {
  const [find, setFind] = useState("");
  const [to, setTo] = useState("");
  const [note, setNote] = useState("");
  const [ai, setAI] = useState(false);
  return (
    <form
      className="kbv-set"
      aria-label="Find and fix across passages"
      onSubmit={async (e) => {
        e.preventDefault();
        const r = await run("find", () =>
          backend.FindKnowledgeChanges(kb.id, find, ai ? "" : to, ai ? note : ""),
        );
        if (r) showChanges(s, r, `Changes for “${find}”`, ai ? note : `${find} → ${to}`);
      }}
    >
      <h3>Find and fix across passages</h3>
      <div className="kbb-row">
        <label className="kbb-grow kbb-stack">
          Find
          <input value={find} required placeholder="FX12" onChange={(e) => setFind(e.target.value)} />
        </label>
        {!ai && (
          <label className="kbb-grow kbb-stack">
            Change it to
            <input value={to} placeholder="FX-12" onChange={(e) => setTo(e.target.value)} />
          </label>
        )}
      </div>
      <label>
        <input type="checkbox" checked={ai} onChange={(e) => setAI(e.target.checked)} /> Let the AI make the
        change (when the wording around it should change too)
      </label>
      {ai && (
        <label className="kbb-field">
          What should the AI do?
          <input
            value={note}
            required
            placeholder="The fee code is FX-12 everywhere: fix the sentences that use it"
            onChange={(e) => setNote(e.target.value)}
          />
        </label>
      )}
      <div className="kbv-set-acts">
        <button type="submit" className="btn secondary btn-sm" disabled={!find.trim() || !!busy}>
          {busy === "find" ? <Spinner /> : null} Find and propose changes
        </button>
      </div>
    </form>
  );
}

// Proposal: what the AI (or find and replace) would change, to check one by
// one; or an order of the passages
function Proposal({ kb, s, run, busy, items }) {
  const p = s.prop;
  const ref = useRef(null);
  // a new proposal comes into view: it opens above the passages
  useEffect(() => {
    ref.current?.scrollIntoView({ block: "start", behavior: "smooth" });
    ref.current?.focus({ preventScroll: true });
  }, [p]);
  const close = () => ((s.prop = null), update());
  if (p.kind === "order") {
    const at = Object.fromEntries(items.map((it) => [it.key, it]));
    return (
      <section ref={ref} tabIndex={-1} className="kbv-set kbb-wide kbb-prop" aria-label="The order proposed">
        <h3>The order proposed</h3>
        <p className="muted">{p.title}. Nothing has moved yet.</p>
        <ol className="kbb-order">
          {p.keys.slice(0, 200).map((k) => (
            <li key={k}>{at[k] ? where(at[k]) : k}</li>
          ))}
        </ol>
        {p.keys.length > 200 && <p className="muted">… and {p.keys.length - 200} more.</p>}
        <div className="kbv-set-acts">
          <button
            className="btn primary btn-sm"
            disabled={!!busy}
            onClick={async () => {
              if (await run("apply", () => backend.SaveKnowledgeOrder(kb.id, p.keys))) close();
            }}
          >
            Use this order
          </button>
          <button className="btn secondary btn-sm" onClick={close}>
            Discard
          </button>
        </div>
      </section>
    );
  }
  const n = p.take.filter(Boolean).length;
  return (
    <section ref={ref} tabIndex={-1} className="kbv-set kbb-wide kbb-prop" aria-label={p.title}>
      <h3>{p.title}</h3>
      <p className="muted">
        {p.note ? <>“{p.note}”. </> : null}
        {p.changes.length} to check{p.unchanged ? `, ${p.unchanged} left as they are` : ""}. Nothing is kept
        until you keep it.
      </p>
      {p.changes.map((c, i) => (
        <article key={c.key} className="kbv-sec kbb-change-card">
          <h3 className="kbv-sec-head">
            <input
              type="checkbox"
              checked={p.take[i]}
              aria-label={"Keep the change to " + where(c)}
              onChange={(e) => ((p.take[i] = e.target.checked), update())}
            />
            {where(c)}
            {c.remove && <Badge tone="warn">Left out: merged into another</Badge>}
          </h3>
          <div className="kbb-sides">
            <div>
              <span className="muted">Before</span>
              <p className="kbb-text">{c.before}</p>
            </div>
            <div>
              <span className="muted">After</span>
              <p className="kbb-text">{c.remove ? "Left out of the knowledge base." : c.after}</p>
            </div>
          </div>
        </article>
      ))}
      <div className="kbv-set-acts">
        <button
          className="btn primary btn-sm"
          disabled={!n || !!busy}
          onClick={async () => {
            const take = p.changes.filter((_, i) => p.take[i]);
            if (await run("apply", () => backend.ApplyKnowledgeChanges(kb.id, take))) {
              toast(`Kept ${take.length} change${take.length === 1 ? "" : "s"}.`);
              close();
            }
          }}
        >
          {busy === "apply" ? <Spinner /> : null} Keep {n} chosen
        </button>
        <button className="btn secondary btn-sm" onClick={() => ((p.take = p.take.map((t) => !t)), update())}>
          Turn the choice around
        </button>
        <button className="btn secondary btn-sm" onClick={close}>
          Discard
        </button>
      </div>
    </section>
  );
}

// Conflicts: passages that disagree, side by side, to settle
function Conflicts({ kb, g, run }) {
  const at = Object.fromEntries(g.items.map((it) => [it.key, it]));
  const open = g.conflicts.filter((c) => !c.choice);
  const done = g.conflicts.filter((c) => c.choice);
  const resolve = (c, choice, use = "", note = "") =>
    run("conflict", () => backend.ResolveKnowledgeConflict(kb.id, c.id, choice, use, note));
  return (
    <section className="kbv-set kbb-wide" aria-label="Conflicts">
      <h3>Conflicts</h3>
      {open.length === 0 && <p className="muted">All settled.</p>}
      {open.map((c) => (
        <article key={c.id} className="kbv-sec kbb-conflict">
          <h3 className="kbv-sec-head">
            {c.topic} <Badge tone="warn">Disagree</Badge>
          </h3>
          <div className="kbb-sides">
            {c.sides.map((sd) => (
              <div key={sd.key}>
                <span className="muted">{at[sd.key] ? where(at[sd.key]) : sd.key}</span>
                <p>{sd.says}</p>
                <button className="btn secondary btn-sm" onClick={() => resolve(c, "use", sd.key)}>
                  Use this one
                </button>
              </div>
            ))}
          </div>
          <div className="kbv-set-acts">
            <button className="btn secondary btn-sm" onClick={() => resolve(c, "both")}>
              Keep both, with their sources
            </button>
            <button
              className="btn secondary btn-sm"
              onClick={async () => {
                const note = await askText("Ask the owner", {
                  label: "The question, for the report",
                  value: `Which is right: ${c.sides.map((sd) => sd.says).join(", or ")}?`,
                  ok: "Note it",
                });
                if (note !== null) resolve(c, "ask", "", note);
              }}
            >
              Ask the owner…
            </button>
          </div>
        </article>
      ))}
      {done.length > 0 && (
        <details className="kconf-what">
          <summary>Settled · {done.length}</summary>
          <ul className="kbb-versions">
            {done.map((c) => (
              <li key={c.id}>
                <b>{c.topic}</b>{" "}
                <span className="muted">
                  {c.choice === "use"
                    ? "· using " + (at[c.use] ? where(at[c.use]) : "one") + "; the others are left out"
                    : c.choice === "both"
                      ? "· both kept, with their sources"
                      : "· asking the owner" + (c.note ? ": " + c.note : "")}
                </span>{" "}
                <button
                  className="btn secondary btn-sm"
                  onClick={async () => {
                    if (
                      c.choice !== "use" ||
                      (await confirmDialog("Open it again? What it left out comes back.", {
                        ok: "Open again",
                      }))
                    )
                      resolve(c, "");
                  }}
                >
                  Open again
                </button>
              </li>
            ))}
          </ul>
        </details>
      )}
    </section>
  );
}
