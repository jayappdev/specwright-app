// The Knowledge Builder's Structure step (core kbstructure.go): the kept
// passages sorted into the template packs' entry types, partitioned into
// entries, written in their templates and checked as save_knowledge
// checks them. What the AI proposes (a grouping, a fix) is kept only when
// you accept it.
//   StructureStep   the kinds of knowledge, the passages' types, and the
//                   entries: an outline and the entry open
// The builder's state (b) is KnowledgeBuild.jsx's; setSt comes from there.
import { useEffect, useRef, useState } from "react";
import { backend } from "../api/backend.js";
import { update, toast, errMsg } from "../store.js";
import { Spinner, EmptyState, Chip } from "../ui.jsx";
import { Badge } from "../ui/parts.jsx";
import { askText, confirmDialog } from "../Dialog.jsx";
import { ago } from "../lib/time.js";

const UNSURE = 60;
const where = (it) =>
  it
    ? it.title + (it.heading && it.heading !== it.title ? " › " + it.heading : "")
    : "A passage no longer kept";
const typeName = (t) => String(t || "").replace(/-/g, " ");

// the Structure state of one builder: the pack shown, the passages chosen,
// the entry open, a proposal
const str$ = (b) => (b.struct ||= { pack: "", sel: [], open: "", prop: null, edit: "", fix: null });

// TypeSelect: the entry types, by pack
function TypeSelect({ types, value, onChange, label, empty }) {
  const packs = [...new Set(types.map((t) => t.label))];
  return (
    <select aria-label={label} value={value} onChange={(e) => onChange(e.target.value)}>
      {empty && <option value="">{empty}</option>}
      {packs.map((p) => (
        <optgroup key={p} label={p}>
          {types
            .filter((t) => t.label === p)
            .map((t) => (
              <option key={t.name} value={t.name} title={t.pick}>
                {typeName(t.name)}
              </option>
            ))}
        </optgroup>
      ))}
    </select>
  );
}

export function StructureStep({ kb, b, setSt }) {
  const g = b.st.gathered;
  const str = b.st.structure;
  const s = str$(b);
  const [busy, setBusy] = useState("");
  if (!g || !str)
    return (
      <EmptyState title="Nothing to structure yet">
        Index this knowledge base first: Structure works with the passages Gather and Shape kept.
      </EmptyState>
    );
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
  const at = Object.fromEntries(g.items.map((it) => [it.key, it]));
  const packLabel = Object.fromEntries(str.types.map((t) => [t.pack, t.label]));
  const todo = str.entries.filter((e) => !e.markdown || e.stale).length;
  // the plan as SaveKnowledgePlan takes it
  const plan = () =>
    str.entries.map((e) => ({
      title: e.title,
      type: e.type,
      items: [...e.items],
      part: e.part || 0,
      parts: e.parts || 0,
    }));
  const savePlan = (ps) => run("plan", () => backend.SaveKnowledgePlan(kb.id, ps));
  const open = str.entries.find((e) => e.id === s.open) || str.entries[0];
  const group = b.st.workspace.group || "";
  // plan without AI, grouped as chosen; written entries are asked about
  const replan = async (by) => {
    if (
      str.written &&
      !(await confirmDialog(
        "Plan the entries again? Entries whose passages and type stay the same keep what was written.",
        { ok: "Plan again" },
      ))
    )
      return;
    run("plan", () => backend.PlanKnowledgeEntries(kb.id, by));
  };
  return (
    <div className="kbv-settings">
      <Kinds kb={kb} str={str} s={s} at={at} packLabel={packLabel} run={run} busy={busy} />
      <section className="kbv-set kbb-wide" aria-label="Entries">
        <div className="kbb-row kbb-between">
          <h3>Entries</h3>
          <span className="muted">
            {str.entries.length} planned · {str.written} written
            {str.blocked ? ` · ${str.blocked} with problems that stop saving` : ""}
            {str.unplaced.length ? ` · ${str.unplaced.length} passages in no entry` : ""}
          </span>
        </div>
        <p className="muted">
          Passages of one topic and type become one entry, in that type's template: about 100 to 400 words,
          never over 600, so a big passage is split into parts that link to each other. The same checks as
          saving run here.
        </p>
        <div className="kbv-set-acts">
          <label className="kbb-group">
            Group passages
            <select
              value={group}
              disabled={!!busy}
              onChange={(ev) => replan(ev.target.value)}
              title="Within each document, or every passage of one type together, whatever document it came from"
            >
              <option value="">Within each document</option>
              <option value="type">Across documents</option>
            </select>
          </label>
          <button
            className={"btn btn-sm " + (str.entries.length ? "secondary" : "primary")}
            disabled={!!busy}
            onClick={() => replan(group)}
          >
            {busy === "plan" ? <Spinner /> : null} {str.entries.length ? "Plan again" : "Plan entries"}
          </button>
          <button
            className="btn secondary btn-sm"
            disabled={!!busy}
            onClick={async () => {
              const note = await askText("Group the passages with AI", {
                label: "How should they be grouped?",
                placeholder: "For example: one entry per fee type",
                ok: "Propose a grouping",
              });
              if (note === null) return;
              const r = await run("group", () => backend.RepartitionKnowledge(kb.id, note));
              if (r) (s.prop = { note, entries: r.entries }), update();
            }}
          >
            {busy === "group" ? <Spinner /> : null} Group with AI…
          </button>
          {str.entries.length > 0 && (
            <button
              className="btn primary btn-sm"
              disabled={!!busy || !todo}
              title={todo ? "" : "Every entry is written"}
              onClick={() => run("write", () => backend.WriteKnowledgeEntries(kb.id, []))}
            >
              {busy === "write" ? <Spinner /> : null} Write {todo || ""} with AI
            </button>
          )}
        </div>
        {s.prop && <Grouping s={s} at={at} savePlan={savePlan} busy={busy} />}
        {str.unplaced.length > 0 && str.entries.length > 0 && (
          <div className="banner warn">
            {str.unplaced.length} kept passage{str.unplaced.length === 1 ? " is" : "s are"} in no entry:{" "}
            {str.unplaced.slice(0, 3).map((k, i) => (
              <span key={k}>
                {i ? "; " : ""}
                {where(at[k])}{" "}
                <select
                  aria-label={"Put " + where(at[k]) + " in an entry"}
                  value=""
                  onChange={(e) => {
                    const ps = plan();
                    const to = e.target.value;
                    if (to === "new") {
                      const it = str.items.find((x) => x.key === k);
                      ps.push({
                        title: where(at[k]).split(" › ").pop(),
                        type: it?.type || "concept",
                        items: [k],
                        part: 0,
                        parts: 0,
                      });
                    } else ps[Number(to)].items.push(k);
                    savePlan(ps);
                  }}
                >
                  <option value="">Put in…</option>
                  {str.entries.map((x, j) =>
                    x.parts > 1 ? null : (
                      <option key={x.id} value={j}>
                        {x.title}
                      </option>
                    ),
                  )}
                  <option value="new">A new entry</option>
                </select>
              </span>
            ))}
            {str.unplaced.length > 3 ? ` and ${str.unplaced.length - 3} more.` : ""}
          </div>
        )}
        {str.entries.length > 0 && (
          <div className="kbb-struct">
            <Outline str={str} s={s} open={open} packLabel={packLabel} />
            {open && (
              <Entry
                key={open.id}
                kb={kb}
                e={open}
                str={str}
                s={s}
                at={at}
                plan={plan}
                savePlan={savePlan}
                run={run}
                busy={busy}
              />
            )}
          </div>
        )}
      </section>
    </div>
  );
}

// Kinds: the kept passages by pack, and each passage's type
function Kinds({ kb, str, s, at, packLabel, run, busy }) {
  const [type, setType] = useState("");
  const packs = Object.entries(str.packs).sort((a, b) => b[1] - a[1]);
  const unsure = (x) => x.by !== "you" && x.sure < UNSURE;
  const items = str.items
    .filter((x) => (s.pack === "unsure" ? unsure(x) : !s.pack || x.pack === s.pack))
    .sort((a, b) => (s.pack === "unsure" ? a.sure - b.sure : 0));
  const sel = s.sel.filter((k) => str.items.some((x) => x.key === k));
  const set = (k, v) => ((s[k] = v), update());
  return (
    <section className="kbv-set kbb-wide" aria-label="Kinds of knowledge">
      <div className="kbb-row kbb-between">
        <h3>Kinds of knowledge</h3>
        <button
          className="btn secondary btn-sm"
          disabled={!!busy || !str.items.length}
          onClick={() => run("sort", () => backend.SortKnowledgeItems(kb.id))}
        >
          {busy === "sort" ? <Spinner /> : null} Sort with AI
        </button>
      </div>
      <p className="muted">
        Each kept passage's type of entry, from the template packs. Until the AI sorts them, the types are
        guessed from the index. Types you choose stay.
      </p>
      <div className="kbb-row" role="group" aria-label="Show">
        <Chip on={!s.pack} onClick={() => set("pack", "")}>
          All · {str.items.length}
        </Chip>
        {packs.map(([p, n]) => (
          <Chip key={p} on={s.pack === p} onClick={() => set("pack", p)}>
            {packLabel[p] || p} · {n}
          </Chip>
        ))}
        {str.unsure > 0 && (
          <Chip on={s.pack === "unsure"} onClick={() => set("pack", "unsure")}>
            Unsure · {str.unsure}
          </Chip>
        )}
      </div>
      <details className="kconf-what" open={s.pack !== ""}>
        <summary>Passages and their types · {items.length}</summary>
        <div className="kbb-row kbb-selbar" role="group" aria-label="With the chosen passages">
          <label>
            <input
              type="checkbox"
              checked={items.length > 0 && items.every((x) => sel.includes(x.key))}
              onChange={(e) =>
                set(
                  "sel",
                  e.target.checked
                    ? [...new Set([...sel, ...items.map((x) => x.key)])]
                    : sel.filter((k) => !items.some((x) => x.key === k)),
                )
              }
            />{" "}
            Choose all shown
          </label>
          <span className="muted">{sel.length} chosen</span>
          <TypeSelect
            types={str.types}
            value={type}
            onChange={setType}
            label="Type for the chosen"
            empty="Type…"
          />
          <button
            className="btn secondary btn-sm"
            disabled={!sel.length || !type || !!busy}
            onClick={async () => {
              if (await run("types", () => backend.SetKnowledgeTypes(kb.id, sel, type))) set("sel", []);
            }}
          >
            Set the type
          </button>
        </div>
        <ul className="kbb-types">
          {items.slice(0, 200).map((x) => (
            <li key={x.key}>
              <input
                type="checkbox"
                checked={sel.includes(x.key)}
                aria-label={"Choose " + where(at[x.key])}
                onChange={(e) =>
                  set("sel", e.target.checked ? [...sel, x.key] : sel.filter((k) => k !== x.key))
                }
              />
              <span className="kbb-grow" title={at[x.key]?.preview}>
                {where(at[x.key])}
              </span>
              <TypeSelect
                types={str.types}
                value={x.type}
                label={"Type of " + where(at[x.key])}
                onChange={(t) => run("types", () => backend.SetKnowledgeTypes(kb.id, [x.key], t))}
              />
              {x.by === "you" ? (
                <Badge tone="ok">Chosen by you</Badge>
              ) : (
                <Badge tone={x.sure < UNSURE ? "warn" : undefined}>
                  {x.by === "ai" ? "AI" : "Guess"} · {x.sure}% sure
                </Badge>
              )}
            </li>
          ))}
        </ul>
        {items.length > 200 && (
          <p className="muted">… and {items.length - 200} more: filter by kind to see them.</p>
        )}
      </details>
    </section>
  );
}

// Outline: the entries by pack, each with how it stands
function Outline({ str, s, open, packLabel }) {
  const packs = [...new Set(str.entries.map((e) => e.pack))];
  return (
    <nav className="kbb-outline" aria-label="Entries by kind">
      {packs.map((p) => (
        <div key={p}>
          <h4>{packLabel[p] || p}</h4>
          <ul>
            {str.entries
              .filter((e) => e.pack === p)
              .map((e) => {
                const blocks = e.problems.filter((x) => x.block).length;
                return (
                  <li key={e.id}>
                    <button
                      type="button"
                      className={"kbb-out" + (open?.id === e.id ? " on" : "")}
                      aria-current={open?.id === e.id ? "true" : undefined}
                      onClick={() => ((s.open = e.id), (s.edit = ""), (s.fix = null), update())}
                    >
                      <span className="kbb-grow">{e.title}</span>
                      {!e.markdown ? (
                        <span className="muted" title="Not written yet">
                          ○
                        </span>
                      ) : e.stale ? (
                        <Badge tone="warn">Out of date</Badge>
                      ) : blocks ? (
                        <span title={`${blocks} problem${blocks === 1 ? "" : "s"} that stop saving`}>
                          <Badge tone="danger">{blocks}</Badge>
                        </span>
                      ) : e.problems.length ? (
                        <span
                          title={`${e.problems.length} thing${e.problems.length === 1 ? "" : "s"} to check`}
                        >
                          <Badge tone="warn">{e.problems.length}</Badge>
                        </span>
                      ) : (
                        <span title="It passes the checks">
                          <Badge tone="ok">✓</Badge>
                        </span>
                      )}
                    </button>
                  </li>
                );
              })}
          </ul>
        </div>
      ))}
    </nav>
  );
}

// Entry: one entry: its passages (move, split), merge, rename, type, and
// once written its words, checks, edit and fix
function Entry({ kb, e, str, s, at, plan, savePlan, run, busy }) {
  const [text, setText] = useState("");
  const i = str.entries.findIndex((x) => x.id === e.id);
  const part = e.parts > 1;
  const editing = s.edit === e.id;
  const change = (fn) => {
    const ps = plan();
    fn(ps);
    return savePlan(ps.filter((p) => p.items.length));
  };
  const others = str.entries.filter((x) => x.id !== e.id && !(x.parts > 1));
  const indexOf = (id) => str.entries.findIndex((x) => x.id === id);
  return (
    <article className="kbb-entry" aria-label={e.title}>
      <h3 className="kbv-sec-head">
        {e.title} <Badge tone="info">{typeName(e.type)}</Badge>
      </h3>
      <p className="muted">
        {e.words} words · from {e.items.length} passage{e.items.length === 1 ? "" : "s"}
        {e.sources.length ? " (" + e.sources.join(", ") + ")" : ""}
        {part ? ` · part ${e.part} of ${e.parts}` : ""}
        {e.markdown ? ` · ${e.by === "you" ? "edited by you" : "written with AI"}` : " · not written yet"}
      </p>
      {e.stale && (
        <div className="banner warn">
          Its passages changed since it was written{e.markdown ? ": write it again, or edit it" : ""}.
        </div>
      )}
      <div className="kbv-set-acts">
        <button
          className="btn secondary btn-sm"
          onClick={async () => {
            const t = await askText("Rename the entry", { value: e.title, ok: "Rename" });
            if (t?.trim()) change((ps) => (ps[i].title = t.trim()));
          }}
        >
          Rename…
        </button>
        <TypeSelect
          types={str.types}
          value={e.type}
          label="Its type"
          onChange={async (t) => {
            if (
              e.markdown &&
              !(await confirmDialog("Change its type? It is written again in the new type's template.", {
                ok: "Change it",
              }))
            )
              return;
            change((ps) => (ps[i].type = t));
          }}
        />
        {!part && others.length > 0 && (
          <select
            aria-label="Merge with"
            value=""
            onChange={(ev) =>
              change((ps) => {
                const j = indexOf(ev.target.value);
                ps[i].items.push(...ps[j].items);
                ps[j].items = [];
              })
            }
          >
            <option value="">Merge with…</option>
            {others.map((x) => (
              <option key={x.id} value={x.id}>
                {x.title}
              </option>
            ))}
          </select>
        )}
        <button
          className="btn secondary btn-sm danger"
          onClick={async () => {
            if (
              await confirmDialog(`Take "${e.title}" out? Its passages are then in no entry.`, {
                ok: "Take it out",
                danger: true,
              })
            )
              change((ps) => (ps[i].items = []));
          }}
        >
          Take out
        </button>
      </div>

      <details className="kconf-what" open={!e.markdown}>
        <summary>Its passages · {e.items.length}</summary>
        <ul className="kbb-types">
          {e.items.map((k, j) => (
            <li key={k}>
              <span className="kbb-grow" title={at[k]?.preview}>
                {where(at[k])}
              </span>
              {!part && (
                <select
                  aria-label={"Move " + where(at[k])}
                  value=""
                  onChange={(ev) =>
                    change((ps) => {
                      ps[i].items = ps[i].items.filter((x) => x !== k);
                      if (ev.target.value === "new")
                        ps.splice(i + 1, 0, {
                          title: where(at[k]).split(" › ").pop(),
                          type: e.type,
                          items: [k],
                          part: 0,
                          parts: 0,
                        });
                      else ps[indexOf(ev.target.value)].items.push(k);
                    })
                  }
                >
                  <option value="">Move to…</option>
                  {others.map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.title}
                    </option>
                  ))}
                  <option value="new">A new entry</option>
                </select>
              )}
              {!part && j > 0 && (
                <button
                  className="btn secondary btn-sm"
                  title="This passage and the ones after it become a new entry"
                  onClick={() =>
                    change((ps) => {
                      const rest = ps[i].items.slice(j);
                      ps[i].items = ps[i].items.slice(0, j);
                      ps.splice(i + 1, 0, {
                        title: where(at[rest[0]]).split(" › ").pop(),
                        type: e.type,
                        items: rest,
                        part: 0,
                        parts: 0,
                      });
                    })
                  }
                >
                  Split here
                </button>
              )}
            </li>
          ))}
        </ul>
      </details>

      {!e.markdown ? (
        <div className="kbv-set-acts">
          <button
            className="btn primary btn-sm"
            disabled={!!busy}
            onClick={() => run("write", () => backend.WriteKnowledgeEntries(kb.id, [e.id]))}
          >
            {busy === "write" ? <Spinner /> : null} Write it with AI
          </button>
        </div>
      ) : editing ? (
        <div className="kbb-form">
          <textarea
            className="kbb-md"
            rows={Math.min(30, Math.max(10, text.split("\n").length + 1))}
            value={text}
            aria-label={"The words of " + e.title}
            onChange={(ev) => setText(ev.target.value)}
          />
          <div className="kbv-set-acts">
            <button
              className="btn primary btn-sm"
              disabled={text === e.markdown || !!busy}
              onClick={async () => {
                if (await run("save", () => backend.SaveKnowledgeEntry(kb.id, e.id, text, "you")))
                  (s.edit = ""), update();
              }}
            >
              Save
            </button>
            <button className="btn secondary btn-sm" onClick={() => ((s.edit = ""), update())}>
              Cancel
            </button>
          </div>
        </div>
      ) : (
        <>
          <Problems e={e} />
          <div className="kbv-set-acts">
            <button
              className="btn secondary btn-sm"
              onClick={() => (setText(e.markdown), (s.edit = e.id), update())}
            >
              Edit
            </button>
            <button
              className={"btn btn-sm " + (e.problems.length ? "primary" : "secondary")}
              disabled={!!busy}
              onClick={async () => {
                let note = "";
                if (!e.problems.length) {
                  note = await askText("Change it with AI", { label: "What should change?", ok: "Propose" });
                  if (!note?.trim()) return;
                }
                const r = await run("fix", () => backend.FixKnowledgeEntry(kb.id, e.id, note));
                if (r) (s.fix = r), update();
              }}
            >
              {busy === "fix" ? <Spinner /> : null} {e.problems.length ? "Fix with AI" : "Change with AI…"}
            </button>
            <button
              className="btn secondary btn-sm"
              disabled={!!busy}
              onClick={() => run("write", () => backend.WriteKnowledgeEntries(kb.id, [e.id]))}
            >
              Write again
            </button>
          </div>
          {s.fix?.entry === e.id && <Fix kb={kb} s={s} run={run} busy={busy} />}
          <pre className="kbb-text kbb-md">{e.markdown}</pre>
          <Versions kb={kb} e={e} run={run} busy={busy} />
        </>
      )}
    </article>
  );
}

// Versions: the words an entry had before each rewrite (by the AI or by
// you), newest first; using one keeps the words it has as a version too
function Versions({ kb, e, run, busy }) {
  const vs = e.versions || [];
  if (!vs.length) return null;
  return (
    <details className="kconf-what">
      <summary>Earlier versions · {vs.length}</summary>
      <ul className="kbb-versions">
        {[...vs].reverse().map((v, j) => {
          const i = vs.length - 1 - j;
          return (
            <li key={i}>
              <span className="muted">
                {v.by === "you" ? "Edited by you" : "Written with AI"} · {ago(v.at)}
              </span>
              <pre className="kbb-text kbb-md">{v.text}</pre>
              <button
                className="btn secondary btn-sm"
                disabled={!!busy}
                onClick={() => run("save", () => backend.RestoreKnowledgeEntry(kb.id, e.id, i))}
              >
                Use this version
              </button>
            </li>
          );
        })}
      </ul>
    </details>
  );
}

function Problems({ e }) {
  if (!e.problems.length) return <p className="muted">It passes the template's checks.</p>;
  return (
    <ul className="kbb-problems" aria-label="Its problems">
      {e.problems.map((p, i) => (
        <li key={i}>
          <Badge tone={p.block ? "danger" : "warn"}>{p.block ? "Stops saving" : "Check"}</Badge> {p.text}
        </li>
      ))}
    </ul>
  );
}

// Fix: an entry before and after the AI's fix
function Fix({ kb, s, run, busy }) {
  const f = s.fix;
  const ref = useRef(null);
  useEffect(() => {
    ref.current?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }, [f]);
  return (
    <section ref={ref} className="kbv-sec kbb-prop" aria-label="The fix proposed">
      <h3 className="kbv-sec-head">The fix proposed</h3>
      <p className="muted">
        {f.problems.length
          ? `${f.problems.length} problem${f.problems.length === 1 ? "" : "s"} left after it.`
          : "It passes the checks after it."}{" "}
        Nothing is kept until you keep it.
      </p>
      <div className="kbb-sides">
        <div>
          <span className="muted">Before</span>
          <pre className="kbb-text kbb-md">{f.before}</pre>
        </div>
        <div>
          <span className="muted">After</span>
          <pre className="kbb-text kbb-md">{f.after}</pre>
        </div>
      </div>
      <div className="kbv-set-acts">
        <button
          className="btn primary btn-sm"
          disabled={!!busy}
          onClick={async () => {
            if (await run("save", () => backend.SaveKnowledgeEntry(kb.id, f.entry, f.after, "ai")))
              (s.fix = null), update();
          }}
        >
          Keep the fix
        </button>
        <button className="btn secondary btn-sm" onClick={() => ((s.fix = null), update())}>
          Discard
        </button>
      </div>
    </section>
  );
}

// Grouping: the entries the AI proposes
function Grouping({ s, at, savePlan, busy }) {
  const p = s.prop;
  const ref = useRef(null);
  useEffect(() => {
    ref.current?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }, [p]);
  return (
    <section ref={ref} className="kbv-sec kbb-prop" aria-label="The grouping proposed">
      <h3 className="kbv-sec-head">The grouping proposed</h3>
      <p className="muted">
        {p.note ? <>“{p.note}”. </> : null}
        {p.entries.length} entries. Nothing has changed yet; entries whose passages and type stay the same
        keep what was written.
      </p>
      <ol className="kbb-order">
        {p.entries.map((e) => (
          <li key={e.id}>
            <b>{e.title}</b> <span className="muted">· {typeName(e.type)} · </span>
            <span className="muted">{e.items.map((k) => where(at[k])).join("; ")}</span>
          </li>
        ))}
      </ol>
      <div className="kbv-set-acts">
        <button
          className="btn primary btn-sm"
          disabled={!!busy}
          onClick={async () => {
            if (
              await savePlan(
                p.entries.map((e) => ({ title: e.title, type: e.type, items: e.items, part: 0, parts: 0 })),
              )
            )
              (s.prop = null), update();
          }}
        >
          Use this grouping
        </button>
        <button className="btn secondary btn-sm" onClick={() => ((s.prop = null), update())}>
          Discard
        </button>
      </div>
    </section>
  );
}
