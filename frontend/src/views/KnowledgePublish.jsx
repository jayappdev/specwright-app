// The Knowledge Builder's Publish step (core kbpublish.go): the written
// entries go to the targets you tick: drafts in a knowledge base, a folder
// or zip, Confluence (with what to do when a page of that title is there)
// and a connector, its parameters filled from a field map. Preview is a
// dry run that changes nothing; Publish asks first, and replaces someone
// else's Confluence page only when you ticked it in the preview.
//   PublishStep  the step: targets, preview and publish, the report
// The builder's state (b) is KnowledgeBuild.jsx's; setSt comes from there.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Spinner, EmptyState } from "../ui.jsx";
import { Badge } from "../ui/parts.jsx";
import { confirmDialog } from "../Dialog.jsx";
import { ago } from "../lib/time.js";

const EXISTS = [
  [
    "update",
    "Update pages this made, leave others",
    "Pages an earlier publish made are brought up to date; any other page is left.",
  ],
  ["overwrite", "Overwrite", "Any page of that title is replaced, once you tick it in the preview."],
  ["append", "Append", "The entry goes below the page's own content, in a section with today's date."],
  ["skip", "Skip", "Every page that is there is left as it is."],
];

const ACTIONS = {
  create: ["Create", "ok"],
  save: ["Save", "ok"],
  write: ["Write", "ok"],
  update: ["Update", "info"],
  append: ["Append", "info"],
  overwrite: ["Overwrite", "warn"],
  skip: ["Skip", ""],
  fail: ["Failed", "danger"],
};

const TARGETS = {
  drafts: "Knowledge base",
  files: "Folder or zip",
  confluence: "Confluence",
  connector: "Connector",
};

// a parameter's likely value, so the field map starts filled
const guessMap = (p) => {
  const n = p.name.toLowerCase();
  if (/title|name|subject|heading/.test(n)) return "{{title}}";
  if (/body|content|text|markdown|page|html/.test(n)) return "{{markdown}}";
  if (/type|kind|category/.test(n)) return "{{type}}";
  if (/summary|desc/.test(n)) return "{{summary}}";
  if (/^id$|key|slug/.test(n)) return "{{id}}";
  return "";
};

const pub$ = (b) => (b.pub ||= { set: null, rep: null, ok: [], busy: "" });

export function PublishStep({ kb, b, setSt }) {
  const p = pub$(b);
  const ws = b.st.workspace;
  const s = b.st.structure;
  const [secrets, setSecrets] = useState([]);
  p.set ||= structuredClone({
    drafts: false,
    ...ws.publish,
    confluence: { exists: "update", ...(ws.publish?.confluence || {}) },
    connector: { map: {}, ...(ws.publish?.connector || {}) },
  });
  const set = p.set;
  useEffect(() => {
    if (set.confluence.on && !secrets.length)
      backend
        .ProjectSecrets()
        .then((l) => setSecrets((l || []).map((x) => x.name)))
        .catch(() => {});
  }, [set.confluence.on]);
  if (!s?.entries?.length)
    return (
      <EmptyState title="Nothing to publish yet">
        Plan and write the entries in Structure first: Publish sends the written ones.
      </EmptyState>
    );
  const ready = s.entries.filter((e) => e.markdown && !e.block);
  const notReady = s.entries.length - ready.length;
  const change = (fn) => {
    fn(set);
    p.rep = null; // a preview is for the settings it was made with
    p.ok = [];
    update();
  };
  const tools = (S.ws?.extensions || []).filter((t) => t.approved || /managed/.test(t.scope || ""));
  const tool = tools.find((t) => t.name === set.connector.tool);
  const kbs = (S.kn?.list || []).filter((k) => k.id !== kb.id);
  const chosen = set.drafts || !!set.path || set.confluence.on || set.connector.on;
  const run = async (dry) => {
    p.busy = dry ? "preview" : "publish";
    update();
    try {
      const r = await backend.PublishKnowledge(kb.id, set, dry, p.ok);
      if (dry) p.rep = r;
      else {
        p.last = r;
        p.rep = null;
        p.ok = [];
        p.set = null; // read again: a new knowledge base made is now where drafts go
        const fails = r.counts?.fail || 0;
        toast(
          fails ? `Published, with ${fails} failed: see the report.` : "Published.",
          fails ? "error" : "ok",
        );
      }
      setSt(await backend.KnowledgeBuild(kb.id));
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      p.busy = "";
      update();
    }
  };
  const publish = async () => {
    // what goes out of this computer, said before it goes
    const out = [];
    if (set.confluence.on) {
      let host = set.confluence.link;
      try {
        host = new URL(set.confluence.link).host;
      } catch {
        /* the link is checked when it is sent */
      }
      out.push(`write up to ${ready.length + 1} pages in Confluence at ${host}`);
    }
    if (set.connector.on)
      out.push(`run ${set.connector.tool} ${ready.length} time${ready.length === 1 ? "" : "s"}`);
    const msg =
      `Publish ${ready.length} entr${ready.length === 1 ? "y" : "ies"}?` +
      (out.length ? ` This will ${out.join(" and ")}.` : "") +
      (p.ok.length
        ? ` You chose to replace ${p.ok.length} page${p.ok.length === 1 ? "" : "s"} not made by this.`
        : "");
    if (await confirmDialog(msg, { ok: "Publish", title: "Publish the entries", danger: out.length > 0 }))
      run(false);
  };
  return (
    <div className="kbv-settings">
      <section className="kbv-set kbb-wide" aria-label="What is published">
        <h3>What is published</h3>
        <p>
          <b>{ready.length}</b> entr{ready.length === 1 ? "y is" : "ies are"} ready.{" "}
          {notReady > 0 && (
            <span className="muted">
              {notReady} not yet: not written, or a problem stops saving. Finish them in Structure, or publish
              without them.
            </span>
          )}
        </p>
        {ws.published?.last && (
          <p className="muted">
            Last published {ago(ws.published.last.at)}
            {ws.published.kb
              ? ", with the drafts in " +
                (S.kn?.list?.find((k) => k.id === ws.published.kb)?.name || ws.published.kb)
              : ""}
            . Publishing again replaces what it made.
          </p>
        )}
      </section>

      <section className="kbv-set kbb-pub" aria-label="Knowledge base, as drafts">
        <label className="kbb-pub-head">
          <input
            type="checkbox"
            checked={!!set.drafts}
            onChange={(e) => change((x) => (x.drafts = e.target.checked))}
          />
          <b>Knowledge base, as drafts</b>
        </label>
        <p className="muted">
          Saved as draft entries, indexed and searchable: the AI finds them. Set them active once checked.
        </p>
        {set.drafts && (
          <div className="kbb-pub-body">
            <label>
              Into{" "}
              <select value={set.into || ""} onChange={(e) => change((x) => (x.into = e.target.value))}>
                <option value="">This knowledge base</option>
                <option value="new">A new knowledge base…</option>
                {kbs.map((k) => (
                  <option key={k.id} value={k.id}>
                    {k.name}
                  </option>
                ))}
              </select>
            </label>
            {set.into === "new" && (
              <label>
                Name{" "}
                <input
                  value={set.intoName ?? ""}
                  placeholder={kb.name + " entries"}
                  onChange={(e) => change((x) => (x.intoName = e.target.value))}
                />
              </label>
            )}
          </div>
        )}
      </section>

      <section className="kbv-set kbb-pub" aria-label="Folder or zip">
        <label className="kbb-pub-head">
          <input
            type="checkbox"
            checked={!!set.path}
            onChange={async (e) => {
              if (!e.target.checked) return change((x) => (x.path = ""));
              const path = await backend.ChooseKnowledgePublishPath(kb.name, "zip").catch(() => "");
              if (path) change((x) => (x.path = path));
            }}
          />
          <b>Folder or zip</b>
        </label>
        <p className="muted">
          One Markdown file for each entry, by pack and type, with an index, the sources and a manifest.
        </p>
        <div className="kbb-pub-body">
          {set.path && <code className="inline-code kbb-path">{set.path}</code>}
          <span className="kbv-set-acts">
            {["folder", "zip"].map((k) => (
              <button
                key={k}
                className="btn secondary btn-sm"
                onClick={async () => {
                  const path = await backend.ChooseKnowledgePublishPath(kb.name, k).catch(() => "");
                  if (path) change((x) => (x.path = path));
                }}
              >
                {k === "folder" ? "Choose a folder…" : "Choose a zip…"}
              </button>
            ))}
          </span>
          {set.path && (
            <label>
              <input
                type="checkbox"
                checked={!!set.storage}
                onChange={(e) => change((x) => (x.storage = e.target.checked))}
              />{" "}
              With each page in Confluence's format too
            </label>
          )}
        </div>
      </section>

      <section className="kbv-set kbb-pub" aria-label="Confluence">
        <label className="kbb-pub-head">
          <input
            type="checkbox"
            checked={!!set.confluence.on}
            onChange={(e) => change((x) => (x.confluence.on = e.target.checked))}
          />
          <b>Confluence</b>
        </label>
        <p className="muted">
          An index page named after this knowledge base, with each entry as a page under it, under the page
          you link to (or at the top of a space).
        </p>
        {set.confluence.on && (
          <div className="kbb-pub-body">
            <label className="kbb-grow">
              Space or page{" "}
              <input
                value={set.confluence.link || ""}
                placeholder="https://acme.atlassian.net/wiki/spaces/FEES/pages/123"
                onChange={(e) => change((x) => (x.confluence.link = e.target.value))}
              />
            </label>
            <label>
              How you sign in{" "}
              <select
                value={set.confluence.auth || ""}
                onChange={(e) => change((x) => (x.confluence.auth = e.target.value))}
              >
                <option value="">By the site (Cloud for atlassian.net)</option>
                <option value="cloud">Email and API token (Confluence Cloud)</option>
                <option value="pat">Personal access token (Data Center or Server)</option>
              </select>
            </label>
            <label>
              Secret{" "}
              <input
                list="kbb-pub-secrets"
                value={set.confluence.secret || ""}
                placeholder="CONFLUENCE_AUTH"
                onChange={(e) => change((x) => (x.confluence.secret = e.target.value))}
              />
              <datalist id="kbb-pub-secrets">
                {secrets.map((n) => (
                  <option key={n} value={n} />
                ))}
              </datalist>
            </label>
            <fieldset className="kbb-exists">
              <legend>When a page of that title is there</legend>
              {EXISTS.map(([v, label, help]) => (
                <label key={v} title={help}>
                  <input
                    type="radio"
                    name={"kbb-exists-" + kb.id}
                    checked={(set.confluence.exists || "update") === v}
                    onChange={() => change((x) => (x.confluence.exists = v))}
                  />{" "}
                  {label}
                </label>
              ))}
              <small className="muted">
                {EXISTS.find(([v]) => v === (set.confluence.exists || "update"))[2]}
              </small>
            </fieldset>
          </div>
        )}
      </section>

      <section className="kbv-set kbb-pub" aria-label="Connector">
        <label className="kbb-pub-head">
          <input
            type="checkbox"
            checked={!!set.connector.on}
            disabled={!tools.length}
            onChange={(e) => change((x) => (x.connector.on = e.target.checked))}
          />
          <b>Connector</b>
        </label>
        <p className="muted">
          {tools.length
            ? "An approved connector that writes (a wiki, a CMS, SharePoint through an MCP server) runs once for each entry."
            : "No approved connectors yet: make one on the Tools screen."}
        </p>
        {set.connector.on && (
          <div className="kbb-pub-body">
            <label>
              Connector{" "}
              <select
                value={set.connector.tool || ""}
                onChange={(e) =>
                  change((x) => {
                    x.connector.tool = e.target.value;
                    const t = tools.find((y) => y.name === e.target.value);
                    x.connector.map = Object.fromEntries((t?.params || []).map((q) => [q.name, guessMap(q)]));
                  })
                }
              >
                <option value="">Choose…</option>
                {tools.map((t) => (
                  <option key={t.name} value={t.name}>
                    {t.name}
                  </option>
                ))}
              </select>
            </label>
            {tool && (
              <div className="kbb-map">
                {(tool.params || []).map((q) => (
                  <label key={q.name}>
                    <span>
                      {q.name}
                      {q.required ? " *" : ""}
                    </span>
                    <input
                      value={set.connector.map?.[q.name] || ""}
                      placeholder={q.desc || ""}
                      onChange={(e) => change((x) => ((x.connector.map ||= {})[q.name] = e.target.value))}
                    />
                  </label>
                ))}
                <small className="muted">
                  Each value can use{" "}
                  {"{{title}}, {{body}}, {{markdown}}, {{type}}, {{pack}}, {{id}}, {{summary}}, {{source}}"}{" "}
                  and {"{{date}}"}.
                </small>
              </div>
            )}
          </div>
        )}
      </section>

      <section className="kbv-set kbb-wide" aria-label="Preview and publish">
        <div className="kbv-set-acts">
          <button
            className="btn secondary"
            disabled={!chosen || !!p.busy || !ready.length}
            onClick={() => run(true)}
          >
            {p.busy === "preview" ? <Spinner /> : null} Preview (dry run)
          </button>
          <button className="btn primary" disabled={!chosen || !!p.busy || !ready.length} onClick={publish}>
            {p.busy === "publish" ? <Spinner /> : null} Publish
          </button>
          {!chosen && <span className="muted">Tick where to publish.</span>}
        </div>
        {p.rep && <Report rep={p.rep} p={p} />}
        {!p.rep && (p.last || ws.published?.last) && <Report rep={p.last || ws.published.last} p={p} />}
      </section>
    </div>
  );
}

// Report: what was done with each entry at each target, or (a preview)
// what would be; a page to overwrite is ticked here to be replaced.
function Report({ rep, p }) {
  const by = {};
  for (const o of rep.outcomes || []) (by[o.target] ||= []).push(o);
  const counts = Object.entries(rep.counts || {}).filter(([, n]) => n > 0);
  return (
    <div className="kbb-report" role="status">
      <p>
        <b>{rep.dry ? "Preview: nothing has changed yet." : "Published " + ago(rep.at) + "."}</b>{" "}
        {counts.map(([a, n]) => (
          <Badge key={a} tone={ACTIONS[a]?.[1] || ""}>
            {n} {(ACTIONS[a]?.[0] || a).toLowerCase()}
          </Badge>
        ))}
      </p>
      {Object.entries(by).map(([target, os]) => (
        <details key={target} open={rep.dry || os.some((o) => o.action === "fail")}>
          <summary>
            {TARGETS[target] || target} · {os.length}
          </summary>
          <ul className="kbb-outcomes">
            {os.map((o, i) => (
              <li key={target + i}>
                <Badge tone={ACTIONS[o.action]?.[1] || ""}>{ACTIONS[o.action]?.[0] || o.action}</Badge>{" "}
                {o.link && /^https?:/.test(o.link) ? (
                  <a href={o.link} target="_blank" rel="noreferrer">
                    {o.title}
                  </a>
                ) : (
                  <span>{o.title}</span>
                )}
                {o.note && <span className="muted"> · {o.note}</span>}
                {rep.dry && o.action === "overwrite" && o.page && (
                  <label className="kbb-replace">
                    <input
                      type="checkbox"
                      checked={p.ok.includes(o.page)}
                      onChange={(e) => {
                        p.ok = e.target.checked ? [...p.ok, o.page] : p.ok.filter((x) => x !== o.page);
                        update();
                      }}
                    />{" "}
                    Replace this page
                  </label>
                )}
              </li>
            ))}
          </ul>
        </details>
      ))}
      {rep.left?.length > 0 && (
        <details>
          <summary>Not published · {rep.left.length}</summary>
          <ul className="kbb-outcomes">
            {rep.left.map((o) => (
              <li key={o.entry}>
                {o.title} <span className="muted">· {o.note}</span>
              </li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}
