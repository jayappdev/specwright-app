// The Knowledge Builder's Sources step (core kbsources.go): a knowledge
// base's sources, what each gave when it was last read, and adding or
// changing one: a website, a signed-in site (an intranet, SharePoint
// pages), SharePoint or OneDrive, Confluence, a connector; every source's
// include and leave-out words.
//   SourceList   the card with the list, Edit and Remove, and the Add buttons
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, toast, errMsg } from "../store.js";
import { Spinner } from "../ui.jsx";
import { confirmDialog } from "../Dialog.jsx";
import { openConnectTool } from "../components/ConnectTool.jsx";
import { SOURCE_KINDS } from "./kbview.js";

const knowledge = () => import("./Knowledge.jsx");

// save the sources, then read them again (indexing)
export async function saveSources(kb, sources, { read = true } = {}) {
  try {
    await backend.SaveKnowledgeBase({ ...kb, sources });
    const m = await knowledge();
    await m.loadKnowledge();
    if (read) await m.index(kb.id);
    return true;
  } catch (e) {
    toast(errMsg(e), "error");
    return false;
  }
}

// the Add form's heading, per kind
const ADD_TITLE = {
  website: "a website",
  signedin: "a signed-in site",
  confluence: "Confluence",
  connector: "a connector",
};

const isPage = (v) => /\/pages\/\d+|[?&]pageId=\d+/.test(v || "");
const isCloud = (v) => /^https?:\/\/[^/]*\.atlassian\.net/i.test(v || "");

// one source as the list shows it, with what it gave last time
function readText(r) {
  if (!r) return "not read yet";
  const bits = [`${r.documents} document${r.documents === 1 ? "" : "s"}`];
  if (r.filtered) bits.push(`${r.filtered} left out by its words`);
  if (r.skipped?.length) bits.push(`${r.skipped.length} skipped`);
  return bits.join(", ");
}

// note(x) adds to a source's line (what Gather took from it); extra(x, i)
// goes under it (the Excel sheet choice)
// hide: the source keys not listed (the drafts Publish saved here), said
// in one line under the list instead
export function SourceList({ kb, labels, note, extra, hide }) {
  const [open, setOpen] = useState(-1); // the source being changed
  const [adding, setAdding] = useState(""); // the kind being added
  const reads = Object.fromEntries((kb.stats?.sources || []).map((r) => [r.key, r]));
  const remove = async (i) => {
    const x = kb.sources[i];
    if (kb.sources.length === 1) return toast("A knowledge base needs at least one source.", "error");
    if (!(await confirmDialog(`Remove ${labels[i] || x.value}?`, { ok: "Remove", danger: true }))) return;
    setOpen(-1);
    await saveSources(
      kb,
      kb.sources.filter((_, j) => j !== i),
    );
  };
  return (
    <>
      <ul className="kbv-srcs kbb-srclist">
        {kb.sources.map((x, i) => {
          if (hide?.has(x.kind + ":" + x.value)) return null;
          if (x.args?.diagram) return null; // in Diagrams and pictures, with its picture
          const r = reads[x.kind + ":" + x.value];
          return (
            <li key={x.kind + ":" + x.value}>
              <code className="inline-code">{labels[i] || x.value}</code>{" "}
              <span className="muted">
                {SOURCE_KINDS[x.kind] || x.kind} · {readText(r)}
                {note?.(x) || ""}
              </span>{" "}
              <button
                className="btn secondary btn-sm kbb-change"
                aria-expanded={open === i}
                onClick={() => setOpen(open === i ? -1 : i)}
              >
                {open === i ? "Close" : "Change"}
              </button>
              {extra?.(x, i)}
              {r?.skipped?.length > 0 && open === i && (
                <ul className="muted kbb-skips">
                  {r.skipped.slice(0, 8).map((s) => (
                    <li key={s}>{s}</li>
                  ))}
                </ul>
              )}
              {open === i && (
                <SourceForm
                  kb={kb}
                  kind={x.kind}
                  at={i}
                  onDone={() => setOpen(-1)}
                  onRemove={() => remove(i)}
                />
              )}
            </li>
          );
        })}
      </ul>
      {kb.sources.some((x) => x.args?.diagram) && (
        <p className="muted">
          And {kb.sources.filter((x) => x.args?.diagram).length} read from pictures: see Diagrams and
          pictures.
        </p>
      )}
      {hide?.size > 0 && (
        <p className="muted">
          And the {hide.size} draft entr{hide.size === 1 ? "y" : "ies"} Publish saved here: searchable, not
          built from.
        </p>
      )}
      <div className="kbv-set-acts" role="group" aria-label="Add a source">
        <span className="muted">Add:</span>
        {[
          ["website", "Website…"],
          ["signedin", "Signed-in site…"],
          ["sharepoint", "SharePoint or OneDrive…"],
          ["confluence", "Confluence…"],
          ["connector", "Connector…"],
        ].map(([k, l]) => (
          <button
            key={k}
            className={"btn secondary btn-sm" + (adding === k ? " on" : "")}
            aria-expanded={adding === k}
            onClick={() => (setOpen(-1), setAdding(adding === k ? "" : k))}
          >
            {l}
          </button>
        ))}
      </div>
      {adding && <SourceForm kb={kb} kind={adding} at={-1} onDone={() => setAdding("")} />}
    </>
  );
}

// SourceForm adds a source (at -1) or changes one
function SourceForm({ kb, kind: kind0, at, onDone, onRemove }) {
  const old = at >= 0 ? kb.sources[at] : null;
  const [kind, setKind] = useState(kind0 === "sharepoint" ? "" : kind0);
  const [d, setD] = useState(() => ({ value: old?.value || "", ...(old?.args || {}) }));
  const [busy, setBusy] = useState(false);
  const [secrets, setSecrets] = useState([]);
  const set = (k, v) => setD((x) => ({ ...x, [k]: v }));
  useEffect(() => {
    if (kind === "confluence")
      backend
        .ProjectSecrets()
        .then((l) => setSecrets((l || []).map((s) => s.name)))
        .catch(() => {});
  }, [kind]);
  const apply = async () => {
    const { value, ...rest } = d;
    const args = Object.fromEntries(Object.entries(rest).filter(([, v]) => String(v ?? "").trim() !== ""));
    const src = { kind, value: String(value).trim(), ...(Object.keys(args).length ? { args } : {}) };
    const list = at >= 0 ? kb.sources.map((x, i) => (i === at ? src : x)) : [...kb.sources, src];
    setBusy(true);
    const ok = await saveSources(kb, list);
    setBusy(false);
    if (ok) onDone();
  };

  // SharePoint or OneDrive: a synced library is a folder; pages are read
  // through the signed-in browser
  if (!kind)
    return (
      <div className="kbv-set kbb-form">
        <h3>SharePoint or OneDrive</h3>
        <p className="muted">
          A library you sync with OneDrive is a folder on this computer: add it as a folder, and its files are
          read each time the knowledge base is indexed. SharePoint pages are read through the signed-in
          browser, as you.
        </p>
        <div className="kbv-set-acts">
          <button
            className="btn secondary btn-sm"
            onClick={async () => {
              try {
                const p = await backend.PickKnowledgeFolder();
                if (p && (await saveSources(kb, [...kb.sources, { kind: "folder", value: p }]))) onDone();
              } catch (e) {
                toast(errMsg(e), "error");
              }
            }}
          >
            A synced library (folder)…
          </button>
          <button
            className="btn secondary btn-sm"
            onClick={() => (setKind("signedin"), set("value", "https://"))}
          >
            SharePoint pages
          </button>
          <button className="btn secondary btn-sm" onClick={onDone}>
            Cancel
          </button>
        </div>
      </div>
    );

  if (kind === "connector" && !old) return <ConnectorPick kb={kb} onDone={onDone} />;

  const web = kind === "website" || kind === "signedin";
  const conf = kind === "confluence";
  const editsValue = web || conf;
  return (
    <form
      className="kbv-set kbb-form"
      onSubmit={(e) => {
        e.preventDefault();
        apply();
      }}
    >
      <h3>{old ? `Change this ${SOURCE_KINDS[kind] || kind} source` : `Add ${ADD_TITLE[kind] || kind}`}</h3>
      {kind === "signedin" && (
        <p className="muted">
          A site in Settings › Signed-in sites, read as you through the signed-in browser: an intranet,
          SharePoint pages. Sign in there first. It only reads pages; it never clicks or types.
        </p>
      )}
      {conf && (
        <p className="muted">
          Paste a link to a space, a page, or the site. Its token is a secret in Settings › Secrets, sent only
          to that site: for Confluence Cloud, your email, a colon and an API token; for Data Center or Server,
          a personal access token.
        </p>
      )}
      {editsValue && (
        <label className="kbb-field">
          {conf ? "Link" : "Address"}
          <input
            type="url"
            required
            value={d.value}
            placeholder={
              conf
                ? "https://yourcompany.atlassian.net/wiki/spaces/KEY"
                : kind === "signedin"
                  ? "https://yourcompany.sharepoint.com/sites/…"
                  : "https://…"
            }
            onChange={(e) => set("value", e.target.value)}
          />
        </label>
      )}
      {web && (
        <div className="kbb-row">
          <label>
            Follow its links{" "}
            <select
              value={d.follow || "0"}
              onChange={(e) => set("follow", e.target.value === "0" ? "" : e.target.value)}
            >
              <option value="0">No, this page only</option>
              <option value="1">1 step away</option>
              <option value="2">2 steps away</option>
              <option value="3">3 steps away</option>
            </select>
          </label>
          <label>
            Pages at most{" "}
            <input
              type="number"
              min={1}
              max={50}
              value={d.max || ""}
              placeholder="10"
              onChange={(e) => set("max", e.target.value)}
            />
          </label>
          {d.follow && (
            <label className="kbb-grow">
              Only links about{" "}
              <input
                value={d.about || ""}
                placeholder="Any link on the same site"
                onChange={(e) => set("about", e.target.value)}
              />
            </label>
          )}
        </div>
      )}
      {conf && (
        <>
          <div className="kbb-row">
            <label>
              How you sign in{" "}
              <select
                value={d.auth || (isCloud(d.value) ? "cloud" : "pat")}
                onChange={(e) => set("auth", e.target.value)}
              >
                <option value="cloud">Email and API token (Confluence Cloud)</option>
                <option value="pat">Personal access token (Data Center or Server)</option>
              </select>
            </label>
            <label>
              Secret{" "}
              <input
                list="kbb-secrets"
                required
                value={d.secret || ""}
                placeholder="CONFLUENCE_AUTH"
                onChange={(e) => set("secret", e.target.value)}
              />
              <datalist id="kbb-secrets">
                {secrets.map((n) => (
                  <option key={n} value={n} />
                ))}
              </datalist>
            </label>
          </div>
          <div className="kbb-row">
            {isPage(d.value) && (
              <label>
                <input
                  type="checkbox"
                  checked={d.children !== "no"}
                  onChange={(e) => set("children", e.target.checked ? "" : "no")}
                />{" "}
                And the pages under it
              </label>
            )}
            <label className="kbb-grow">
              Only pages with{" "}
              <input
                value={d.query || ""}
                placeholder="Any words"
                onChange={(e) => set("query", e.target.value)}
              />
            </label>
            <label>
              Pages at most{" "}
              <input
                type="number"
                min={1}
                max={500}
                value={d.max || ""}
                placeholder="50"
                onChange={(e) => set("max", e.target.value)}
              />
            </label>
          </div>
          <details className="kconf-what" open={!!d.cql}>
            <summary>Search with CQL instead</summary>
            <input
              className="kbb-wide-input"
              value={d.cql || ""}
              aria-label="CQL"
              placeholder='space = "FEES" and label = "policy"'
              onChange={(e) => set("cql", e.target.value)}
            />
          </details>
        </>
      )}
      <div className="kbb-row">
        <label className="kbb-grow kbb-stack">
          Only documents with{" "}
          <input
            value={d.include || ""}
            placeholder="Any words, separated by commas"
            onChange={(e) => set("include", e.target.value)}
          />
        </label>
        <label className="kbb-grow kbb-stack">
          Leave out documents named with{" "}
          <input
            value={d.exclude || ""}
            placeholder="draft, archive"
            onChange={(e) => set("exclude", e.target.value)}
          />
        </label>
      </div>
      <div className="kbv-set-acts">
        <button
          type="submit"
          className="btn primary btn-sm"
          disabled={busy || (editsValue && !String(d.value).trim())}
        >
          {busy || S.kn?.busy === kb.id ? <Spinner /> : null}{" "}
          {old ? "Save and read again" : "Add and read it"}
        </button>
        {old && kind === "connector" && (
          <button
            type="button"
            className="btn secondary btn-sm"
            onClick={() =>
              openConnectTool(old.value, {
                mode: "kb",
                args: old.args,
                onDone: ({ args }) =>
                  setD((x) => ({ ...args, include: x.include, exclude: x.exclude, value: x.value })),
              })
            }
          >
            Its values…
          </button>
        )}
        <button type="button" className="btn secondary btn-sm" onClick={onDone}>
          Cancel
        </button>
        {onRemove && (
          <button type="button" className="btn secondary btn-sm danger" onClick={onRemove}>
            Remove
          </button>
        )}
      </div>
    </form>
  );
}

// ConnectorPick: an approved connector, then its values (the Connect
// dialog), kept with the source
function ConnectorPick({ kb, onDone }) {
  // the project's approved tools (as Knowledge.jsx projectTools)
  const tools = (S.ws?.extensions || []).filter((t) => t.approved || /managed/.test(t.scope || ""));
  return (
    <div className="kbv-set kbb-form">
      <h3>Add a connector</h3>
      <p className="muted">
        An approved connector runs each time the knowledge base is indexed, with the values you give it, and
        what it gives is indexed: a database query, an export, an API.
      </p>
      {tools.length ? (
        <div className="kbv-set-acts">
          {tools.slice(0, 24).map((t) => (
            <button
              key={t.name}
              className="btn secondary btn-sm"
              title={t.desc}
              onClick={() =>
                openConnectTool(t.name, {
                  mode: "kb",
                  onDone: async ({ args }) => {
                    if (
                      await saveSources(kb, [
                        ...kb.sources,
                        { kind: "connector", value: t.name, ...(args ? { args } : {}) },
                      ])
                    )
                      onDone();
                  },
                })
              }
            >
              {t.name}
            </button>
          ))}
        </div>
      ) : (
        <p className="muted">No approved connectors yet: make one on the Tools screen.</p>
      )}
      <div className="kbv-set-acts">
        <button className="btn secondary btn-sm" onClick={onDone}>
          Cancel
        </button>
      </div>
    </div>
  );
}
