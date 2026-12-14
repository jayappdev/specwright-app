// Connect a tool (a connector) to a conversation (Flows › Start) or a
// knowledge base (Knowledge): its parameters and credentials, kept for
// this session or saved for the project, so it runs behind the scenes —
// and, in a conversation, fetch its data now into the context.
// (core connections.go; credentials: secrets.go)
import { useEffect, useState } from "react";
import { backend } from "../backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";

// openConnectTool(name, { mode: "chat" | "kb" | "connector", args, connector, onDone })
//   connector: a connector (Knowledge › Connectors): its name, what it
//   reaches, each parameter fixed or decided by the AI per call, saved
export function openConnectTool(name, o = {}) {
  S.connectTool = {
    name,
    mode: o.mode || "chat",
    args: o.args || null,
    connector: o.connector || null,
    onDone: o.onDone,
  };
  update();
}

// the parameters the AI usually decides per call (core: SuggestDynamic)
const DYNAMIC =
  /(query|sql|statement|url|link|path|endpoint|search|filter|jql|expression|^q$|question|keyword)/i;

const VIA = {
  session: ["ok", "Set for this session"],
  project: ["ok", "Saved for the project"],
  env: ["ok", "From the environment"],
  keychain: ["ok", "From the keychain"],
  optional: ["", "Optional, not set"],
  ask: ["warn", "Not set: asked when it runs"],
  missing: ["bad", "Not set"],
};

function Field({ p, value, onChange }) {
  const id = "ct-" + p.name;
  const enumv = p.enum || [];
  const input =
    enumv.length > 0 ? (
      <select id={id} required={p.required} value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">{p.required ? "Choose…" : "(not set)"}</option>
        {enumv.map((v) => (
          <option key={v} value={v}>
            {v}
          </option>
        ))}
      </select>
    ) : p.type === "boolean" ? (
      <select id={id} required={p.required} value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">(not set)</option>
        <option value="true">Yes</option>
        <option value="false">No</option>
      </select>
    ) : ["json", "object", "array"].includes(p.type) ? (
      <textarea
        id={id}
        required={p.required}
        rows={3}
        value={value}
        placeholder={p.example || p.default || ""}
        onChange={(e) => onChange(e.target.value)}
      />
    ) : (
      <input
        id={id}
        required={p.required}
        value={value}
        placeholder={p.default || p.example || ""}
        onChange={(e) => onChange(e.target.value)}
      />
    );
  return (
    <label className="ct-field" htmlFor={id}>
      <span className="ct-label">
        {p.name}
        {p.required && <span className="ct-req"> *</span>}
        {p.type && p.type !== "string" && <span className="ct-type">{p.type}</span>}
      </span>
      {input}
      {p.desc && <small className="muted">{p.desc}</small>}
    </label>
  );
}

export function ConnectToolDialog() {
  const k = S.connectTool;
  const e = k && (S.ws?.extensions || []).find((x) => x.name === k.name);
  const [args, setArgs] = useState({});
  const [creds, setCreds] = useState({});
  const [argScope, setArgScope] = useState("session");
  const [credScope, setCredScope] = useState("project");
  const [fetch, setFetch] = useState(true);
  const [info, setInfo] = useState([]);
  const [busy, setBusy] = useState(false);
  const [dyn, setDyn] = useState([]); // connector: the parameters the AI decides
  const [cname, setCname] = useState("");
  const [cdesc, setCdesc] = useState("");
  useEffect(() => {
    if (!k || !e) return;
    setCreds({});
    setBusy(false);
    setFetch(true);
    const defaults = Object.fromEntries((e.params || []).map((p) => [p.name, p.default || ""]));
    if (k.mode === "connector") {
      const c = k.connector;
      setArgs({ ...defaults, ...(c?.fixed || {}) });
      setDyn(c ? c.dynamic || [] : (e.params || []).map((p) => p.name).filter((n) => DYNAMIC.test(n)));
      setCname(c?.name || "");
      setCdesc(c?.desc || "");
    }
    if (k.mode !== "connector")
      backend
        .ToolConnections?.()
        .then((all) => {
          const saved = all?.[k.name]?.args;
          setArgs({ ...defaults, ...(saved || {}), ...(k.args || {}) });
          setArgScope(saved ? "project" : "session");
        })
        .catch(() => setArgs({ ...defaults, ...(k.args || {}) }));
    const secrets = (e.secrets || []).filter((s) => !String(s.name).endsWith("*")); // a family: named by the call
    if (secrets.length && k.mode === "connector")
      // a connector keeps its own credentials (two connectors of one tool
      // reach different databases); without them the tool's are used
      backend
        .ConnectorCredentials(k.connector?.id || "", k.name)
        .then((x) => setInfo(x || []))
        .catch(() => setInfo([]));
    else if (secrets.length)
      backend
        .SecretInfo(secrets)
        .then((x) => setInfo(x || []))
        .catch(() => setInfo([]));
    else setInfo([]);
  }, [k?.name, k?.mode]);
  if (!k) return null;
  const close = () => {
    S.connectTool = null;
    update();
  };
  if (!e)
    return (
      <div
        className="modal-backdrop dlg-backdrop"
        onMouseDown={(x) => x.target === x.currentTarget && close()}
      >
        <div className="dlg" role="dialog" aria-modal="true">
          <h3>No tool {k.name}</h3>
          <div className="row-actions">
            <button className="btn secondary" onClick={close}>
              Close
            </button>
          </div>
        </div>
      </div>
    );
  const params = e.params || [];
  const conn = k.mode === "connector";
  const isDyn = (n) => conn && dyn.includes(n);
  const missingReq = params.filter((p) => p.required && !isDyn(p.name) && !String(args[p.name] ?? "").trim());
  const unset = info.filter(
    (s) => (s.via === "missing" || s.via === "ask") && !String(creds[s.name] || "").trim(),
  );
  const kb = k.mode === "kb";
  const submit = async () => {
    if (missingReq.length) return toast("Fill in " + missingReq.map((p) => p.name).join(", ") + ".", "error");
    setBusy(true);
    try {
      // credentials: this session, or saved for the project (encrypted); a
      // connector's are its own, saved once it is
      for (const [name, value] of Object.entries(creds)) {
        if (conn || !String(value).trim()) continue;
        if (credScope === "project")
          await backend.SetProjectSecret(name, value, "Used by the tool " + k.name);
        else await backend.SetSecret(name, value);
      }
      const clean = Object.fromEntries(
        Object.entries(args).filter(([n, v]) => String(v ?? "").trim() && !isDyn(n)),
      );
      if (conn) {
        if (!cname.trim()) {
          setBusy(false);
          return toast("Name the connector.", "error");
        }
        const c = await backend.SaveConnector({
          id: k.connector?.id || "",
          name: cname.trim(),
          desc: cdesc.trim(),
          tool: k.name,
          fixed: clean,
          dynamic: dyn,
        });
        for (const [name, value] of Object.entries(creds))
          if (String(value).trim()) await backend.SetConnectorSecret(c.id, name, value, credScope);
        k.onDone?.({ connector: c });
        toast(`Saved the connector ${c.name}.`);
        close();
        return;
      }
      if (!kb && argScope === "project") await backend.SaveToolConnection(k.name, clean);
      let data = null;
      if (!kb && fetch) data = await backend.RunConnector(k.name, clean);
      k.onDone?.({ args: clean, data });
      if (data)
        toast(`${k.name}: data added to the conversation (${Math.round(data.bytes / 102.4) / 10} KB).`);
      close();
    } catch (err) {
      toast(errMsg(err), "error");
      setBusy(false);
    }
  };
  return (
    <div
      className="modal-backdrop dlg-backdrop"
      onMouseDown={(x) => x.target === x.currentTarget && !busy && close()}
    >
      <div className="dlg ct-dlg" role="dialog" aria-modal="true" aria-label={"Connect " + k.name}>
        <header className="ct-head">
          <span className="ct-icon" aria-hidden="true">
            <Icon.tool />
          </span>
          <div>
            <h3>
              {conn
                ? k.connector
                  ? "Edit the connector " + k.connector.name
                  : "New connector"
                : "Connect " + k.name}
            </h3>
            {e.desc && (
              <p className="muted">
                {conn ? k.name + ": " : ""}
                {e.desc}
              </p>
            )}
          </div>
        </header>

        {conn && (
          <section className="ct-sec">
            <label className="ct-field">
              <span className="ct-label">Name</span>
              <input value={cname} placeholder="Sales database" onChange={(x) => setCname(x.target.value)} />
            </label>
            <label className="ct-field">
              <span className="ct-label">What it reaches</span>
              <input
                value={cdesc}
                placeholder="Orders, customers and invoices (Postgres, read-only)"
                onChange={(x) => setCdesc(x.target.value)}
              />
              <small className="muted">The AI reads this to decide when to use it.</small>
            </label>
          </section>
        )}

        {params.length > 0 && (
          <section className="ct-sec">
            <div className="ct-sec-head">
              <h4>{conn ? "Configuration and queries" : "Parameters"}</h4>
              {k.mode === "chat" && (
                <div className="seg" role="group" aria-label="Keep the parameters">
                  {[
                    ["session", "This conversation"],
                    ["project", "Save for the project"],
                  ].map(([v, l]) => (
                    <button
                      key={v}
                      type="button"
                      aria-pressed={argScope === v}
                      onClick={() => setArgScope(v)}
                    >
                      {l}
                    </button>
                  ))}
                </div>
              )}
            </div>
            <div className="ct-fields">
              {params.map((p) => (
                <div key={p.name} className={"ct-param" + (isDyn(p.name) ? " is-dyn" : "")}>
                  {conn && (
                    <label
                      className="ct-dyn"
                      title="Each call sets it: the AI decides (the query, the link…)"
                    >
                      <input
                        type="checkbox"
                        checked={isDyn(p.name)}
                        onChange={(x) =>
                          setDyn(x.target.checked ? [...dyn, p.name] : dyn.filter((n) => n !== p.name))
                        }
                      />{" "}
                      AI decides
                    </label>
                  )}
                  {isDyn(p.name) ? (
                    <div className="ct-field">
                      <span className="ct-label">
                        {p.name}
                        <span className="ct-state ok">Decided by the AI each call</span>
                      </span>
                      {p.desc && <small className="muted">{p.desc}</small>}
                    </div>
                  ) : (
                    <Field
                      p={p}
                      value={args[p.name] ?? ""}
                      onChange={(v) => setArgs({ ...args, [p.name]: v })}
                    />
                  )}
                </div>
              ))}
            </div>
            {conn && (
              <small className="muted">
                The configuration stays the same for every call; only what the AI decides changes. A call
                cannot change the configuration or the credentials.
              </small>
            )}
            {kb && (
              <small className="muted">Kept with the knowledge base; used each time it is indexed.</small>
            )}
          </section>
        )}

        {info.length > 0 && (
          <section className="ct-sec">
            <div className="ct-sec-head">
              <h4>Credentials</h4>
              <div className="seg" role="group" aria-label="Keep the credentials">
                {[
                  ["session", "This session"],
                  ["project", "Save for the project"],
                ].map(([v, l]) => (
                  <button
                    key={v}
                    type="button"
                    aria-pressed={credScope === v}
                    onClick={() => setCredScope(v)}
                  >
                    {l}
                  </button>
                ))}
              </div>
            </div>
            <div className="ct-fields">
              {info.map((s) => {
                const [tone, base] = VIA[s.via] || ["", s.via];
                // a connector's credential: its own, or its tool's (shared)
                const label = !conn
                  ? base
                  : s.own
                    ? base + " · this connector's own"
                    : tone === "ok"
                      ? base + " · the tool's, shared"
                      : base;
                return (
                  <label key={s.name} className="ct-field" htmlFor={"ct-s-" + s.name}>
                    <span className="ct-label">
                      {s.name}
                      <span className={"ct-state " + tone}>{label}</span>
                    </span>
                    <input
                      id={"ct-s-" + s.name}
                      type="password"
                      autoComplete="off"
                      value={creds[s.name] || ""}
                      placeholder={tone === "ok" ? "Leave empty to keep it" : "Enter a value"}
                      onChange={(x) => setCreds({ ...creds, [s.name]: x.target.value })}
                    />
                  </label>
                );
              })}
            </div>
            {conn && (
              <small className="muted">
                This connector's own: another connector of {k.name} can reach a different database with its
                own. Left empty, the tool's credential is used.
              </small>
            )}
            <small className="muted">
              {credScope === "project"
                ? "Saved encrypted in the project (Settings › Secrets), so it runs behind the scenes; never shown to the AI."
                : "Kept in memory until the app closes; never saved, never shown to the AI."}
            </small>
          </section>
        )}

        {k.mode === "chat" && (
          <label className="check ct-fetch">
            <input type="checkbox" checked={fetch} onChange={(x) => setFetch(x.target.checked)} /> Fetch its
            data now and add it to this conversation
          </label>
        )}
        {unset.length > 0 && (
          <p className="ct-warn">
            {unset.map((s) => s.name).join(", ")} {unset.length === 1 ? "is" : "are"} not set: it{" "}
            {kb ? "will not index" : conn ? "will ask when it is used" : "will ask when it runs"} unless you
            enter {unset.length === 1 ? "it" : "them"}.
          </p>
        )}
        <div className="row-actions dlg-actions">
          <button className="btn secondary" disabled={busy} onClick={close}>
            Cancel
          </button>
          <button
            className="btn primary"
            disabled={busy || missingReq.length > 0}
            title={
              missingReq.length
                ? "Fill in " + missingReq.map((p) => p.name).join(", ") + " first (marked *)"
                : undefined
            }
            onClick={submit}
          >
            {busy ? (
              <>
                <span className="spinner" /> {fetch && k.mode === "chat" ? "Fetching…" : "Saving…"}
              </>
            ) : conn ? (
              "Save connector"
            ) : kb ? (
              "Add as a source"
            ) : fetch ? (
              "Connect and fetch"
            ) : (
              "Connect"
            )}
          </button>
        </div>
      </div>
    </div>
  );
}
