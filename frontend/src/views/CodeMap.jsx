// Spec workflow › Code map: Discover's index of the code, read back (core
// codemap.go): the modules, every code unit with where it is, what it does,
// its requirements and tests, the glossary, what is not covered yet, and
// the links that lead nowhere, which can go back to Discover to fix.
import { useEffect } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon, EmptyState } from "../ui.jsx";
import { MdView } from "../Diagrams.jsx";
import { openPreview } from "../FileLinks.jsx";
import { confirmDialog } from "../Dialog.jsx";
import { ChatAboutWork, PendingRevisions } from "../components/WorkChat.jsx";

const cs = () =>
  (S.codeMap ||= { map: null, error: "", module: "", q: "", busy: false, allProblems: false, sort: "" });

export async function loadCodeMap() {
  const c = cs();
  try {
    c.map = await backend.CodeMap();
    c.error = "";
  } catch (e) {
    c.map = null;
    c.error = errMsg(e);
  }
  update();
}

async function fixWithDiscover(m) {
  const n = m.problems.length;
  if (
    !(await confirmDialog(
      `Discover runs again with the ${n} link${n === 1 ? "" : "s"} below to fix in the baseline. It changes no code.`,
      { title: "Fix the code map", ok: "Run Discover" },
    ))
  )
    return;
  const c = cs();
  c.busy = true;
  update();
  try {
    await backend.FixCodeMap();
    toast("Discover is fixing the code map", "ok");
    S.view = "workflow";
    const i = S.wf?.steps?.findIndex((x) => x.id === "discover") ?? -1;
    if (i >= 0) S.sel = i; // the Run tab selects steps by index
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    c.busy = false;
    update();
  }
}

// a unit's problems, by its id
const problemsOf = (m) => {
  const out = {};
  for (const p of m.problems) if (p.unit) (out[p.unit] ||= []).push(p);
  return out;
};

const match = (u, q) =>
  !q ||
  [u.id, u.kind, u.summary, u.file, ...(u.requirements || []), ...(u.tests || [])]
    .join(" ")
    .toLowerCase()
    .includes(q.toLowerCase());

function Tiles({ m }) {
  const untested = m.units.filter((u) => !u.tests?.length).length;
  return (
    <div className="dz-tiles">
      <div className="dz-tile">
        <span className="dz-tile-k">Modules</span>
        <b className="dz-tile-v">{m.modules.length}</b>
        <span className="dz-tile-s">
          commit <code>{m.commit || "?"}</code> {m.current ? "· up to date" : "· older than the code"}
        </span>
      </div>
      <div className="dz-tile">
        <span className="dz-tile-k">Code units</span>
        <b className="dz-tile-v">{m.units.length}</b>
        <span className="dz-tile-s">{untested ? `${untested} without a test` : "every unit has a test"}</span>
      </div>
      <div className="dz-tile">
        <span className="dz-tile-k">Glossary</span>
        <b className="dz-tile-v">{m.glossary.length}</b>
        <span className="dz-tile-s">{m.glossary.length ? "terms" : "no glossary.md yet"}</span>
      </div>
      <div className={"dz-tile" + (m.problems.length ? " dz-tile-alert" : "")}>
        <span className="dz-tile-k">Broken links</span>
        <b className="dz-tile-v">{m.problems.length}</b>
        <span className="dz-tile-s">
          {m.problems.length ? (
            <>
              <Icon.warn /> lead nowhere
            </>
          ) : (
            <>
              <Icon.check /> every link resolves
            </>
          )}
        </span>
      </div>
    </div>
  );
}

function Problems({ m }) {
  const c = cs();
  if (!m.problems.length) return null;
  const shown = c.allProblems ? m.problems : m.problems.slice(0, 6);
  return (
    <section className="dz-section">
      <div className="banner warn dz-banner cm-problems">
        <Icon.warn />
        <div>
          <b>
            {m.problems.length} link{m.problems.length === 1 ? "" : "s"} in the baseline lead nowhere.
          </b>{" "}
          The next steps would look for code that is not there. Send them back to Discover, or fix the files
          by hand.
          <ul>
            {shown.map((p, i) => (
              <li key={i}>
                <button className="link" onClick={() => openPreview(p.doc, p.line)}>
                  {p.doc.split("/").pop()}
                  {p.line ? ":" + p.line : ""}
                </button>{" "}
                {p.unit && <code>{p.unit}</code>} {p.link && p.link !== p.unit && <code>{p.link}</code>} —{" "}
                {p.why}
              </li>
            ))}
          </ul>
          {m.problems.length > shown.length && (
            <button className="link" onClick={() => ((c.allProblems = true), update())}>
              Show all {m.problems.length}
            </button>
          )}
        </div>
        <button className="btn" disabled={c.busy} onClick={() => fixWithDiscover(m)}>
          {c.busy ? "Starting…" : "Fix with Discover"}
        </button>
      </div>
    </section>
  );
}

function Units({ m }) {
  const c = cs();
  const bad = problemsOf(m);
  const units = m.units.filter(
    (u) => (!c.module || u.module.toLowerCase() === c.module.toLowerCase()) && match(u, c.q),
  );
  return (
    <section className="dz-section cm-units">
      <div className="cm-bar">
        <h2>Code units</h2>
        <input
          type="search"
          placeholder="Find a unit, file, requirement or test"
          aria-label="Find a code unit"
          value={c.q}
          onChange={(e) => ((c.q = e.target.value), update())}
        />
      </div>
      <div className="cm-body">
        <nav className="cm-modules" aria-label="Modules">
          <button className={!c.module ? "on" : ""} onClick={() => ((c.module = ""), update())}>
            <b>All modules</b>
            <span className="muted">{m.units.length}</span>
          </button>
          {m.modules.map((md) => (
            <button
              key={md.name}
              className={c.module === md.name ? "on" : ""}
              title={md.purpose}
              onClick={() => ((c.module = md.name), update())}
            >
              <b>{md.name}</b>
              <span className="muted">{md.units}</span>
              {md.purpose && <small className="muted">{md.purpose}</small>}
            </button>
          ))}
        </nav>
        <div className="cm-table" role="table" aria-label="Code units">
          <div className="cm-row cm-head" role="row">
            <span role="columnheader">Unit</span>
            <span role="columnheader">What it does</span>
            <span role="columnheader">Where</span>
            <span role="columnheader">Requirements</span>
            <span role="columnheader">Tests</span>
          </div>
          {units.map((u) => (
            <div key={u.id} className={"cm-row" + (bad[u.id] ? " cm-bad" : "")} role="row">
              <span role="cell" className="cm-id">
                {bad[u.id] && (
                  <span className="cm-warn" title={bad[u.id].map((p) => p.why).join("\n")}>
                    <Icon.warn />
                  </span>
                )}
                {u.doc ? (
                  <button
                    className="link"
                    title="Open its page in code-units/"
                    onClick={() => openPreview(u.doc, u.docLine)}
                  >
                    {u.id}
                  </button>
                ) : (
                  u.id
                )}
                {u.kind && <small className="muted">{u.kind}</small>}
              </span>
              <span role="cell">{u.summary}</span>
              <span role="cell">
                {u.file && (
                  <button className="link cm-where" onClick={() => openPreview(u.file, u.line)}>
                    {u.file.split("/").pop()}
                    {u.line ? ":" + u.line : ""}
                  </button>
                )}
              </span>
              <span role="cell">
                {(u.requirements || []).map((r) => (
                  <code key={r} className="cm-req">
                    {r}
                  </code>
                ))}
              </span>
              <span role="cell" title={(u.tests || []).join("\n")}>
                {u.tests?.length ? (
                  `${u.tests.length} test${u.tests.length === 1 ? "" : "s"}`
                ) : (
                  <span className="cm-untested">no test</span>
                )}
              </span>
            </div>
          ))}
          {!units.length && <p className="muted cm-none">No unit matches.</p>}
        </div>
      </div>
    </section>
  );
}

function Glossary({ m }) {
  const c = cs();
  if (!m.glossary.length) return null;
  return (
    <section className="dz-section">
      <h2>Glossary</h2>
      <div className="cm-table cm-glossary" role="table" aria-label="Glossary">
        <div className="cm-row cm-head" role="row">
          <span role="columnheader">Term</span>
          <span role="columnheader">Meaning</span>
          <span role="columnheader">Other names</span>
          <span role="columnheader">Code units</span>
        </div>
        {m.glossary.map((g) => (
          <div key={g.term} className="cm-row" role="row">
            <b role="cell">{g.term}</b>
            <span role="cell">{g.meaning}</span>
            <span role="cell" className="muted">
              {g.aliases}
            </span>
            <span role="cell">
              {(g.units || []).map((u) => (
                <button
                  key={u}
                  className="link cm-unit-link"
                  title="Show it in the code units"
                  onClick={() => ((c.q = u), (c.module = ""), update())}
                >
                  {u}
                </button>
              ))}
            </span>
          </div>
        ))}
      </div>
    </section>
  );
}

export function CodeMap() {
  const c = cs();
  useEffect(() => {
    loadCodeMap();
  }, [S.wf?.id, S.wf?.steps?.map((s) => s.status).join(), S.revisedAt]);
  if (c.error) return <div className="banner error">{c.error}</div>;
  const m = c.map;
  if (!m) return null;
  if (!m.exists)
    return (
      <EmptyState
        icon={<Icon.search />}
        title="No code map yet"
        actions={[["Go to Run", () => ((S.view = "workflow"), update()), true]]}
      >
        Discover writes it: a page for each module with every code unit's purpose and what is special about
        it, a global index ({m.path}/index.md) and a glossary. Pick <b>Change existing code</b>,{" "}
        <b>Refactor</b>, <b>Modernize</b> or <b>Migrate</b> under Work on the Run tab and run Discover.
      </EmptyState>
    );
  return (
    <div className="dz cm">
      <header className="dz-top">
        <div className="dz-title">
          <span className="dz-track">Baseline</span>
          <h1>Code map</h1>
          <code className="muted">{m.path}/index.md</code>
        </div>
        <div className="dz-acts">
          <ChatAboutWork
            w={{ ref: m.path, title: "The project as it is (baseline)", kind: "baseline" }}
            label="Chat about the code"
          />
          <button className="btn secondary" onClick={() => openPreview(m.path + "/index.md")}>
            Open index.md
          </button>
          {m.glossary.length > 0 && (
            <button className="btn secondary" onClick={() => openPreview(m.path + "/glossary.md")}>
              Open glossary.md
            </button>
          )}
          <button className="btn secondary" onClick={loadCodeMap} title="Read and check the files again">
            Check again
          </button>
        </div>
      </header>
      <Tiles m={m} />
      <PendingRevisions work={m.path} />
      <Problems m={m} />
      <Units m={m} />
      <Glossary m={m} />
      {m.coverage && (
        <section className="dz-section">
          <h2>Coverage</h2>
          <MdView text={m.coverage} />
        </section>
      )}
    </div>
  );
}
