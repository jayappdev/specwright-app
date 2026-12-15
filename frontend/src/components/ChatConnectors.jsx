// ChatConnectors: the connectors (Knowledge › Connectors) a chat session has
// imported. The AI runs them with only the values it decides (the query, the
// link); their configuration and credentials stay as saved. core
// SetChatConnectors; a connector added mid-conversation is announced to the
// AI with the next message.
import { useEffect, useRef, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";

export function ChatConnectors({ s, onChange }) {
  const [open, setOpen] = useState(false);
  const wrap = useRef(null);
  useEffect(() => {
    if (S.connectors === undefined)
      backend
        .Connectors?.()
        .then((l) => ((S.connectors = l || []), update()))
        .catch(() => {});
  }, []);
  useEffect(() => {
    if (!open) return;
    const off = (e) => !wrap.current?.contains(e.target) && setOpen(false);
    document.addEventListener("mousedown", off);
    return () => document.removeEventListener("mousedown", off);
  }, [open]);
  const on = s.connectors || [];
  const all = S.connectors || [];
  const set = async (ids) => {
    try {
      onChange(await backend.SetChatConnectors(s.flow, s.id, ids));
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  const names = on.map((id) => all.find((c) => c.id === id)?.name || id);
  return (
    <div className="chat-conn" ref={wrap}>
      <button
        className={"btn secondary btn-sm" + (on.length ? " is-on" : "")}
        aria-haspopup="menu"
        aria-expanded={open}
        title={
          on.length
            ? "Connectors the AI can query: " + names.join(", ")
            : "Import a connector: a live data source the AI can query"
        }
        onClick={() => setOpen(!open)}
      >
        <Icon.tool /> {on.length ? `Connectors · ${on.length}` : "Connectors"}
      </button>
      {open && (
        <div className="chat-conn-menu" role="menu" aria-label="Connectors">
          <small className="muted">
            The AI decides only the query or the link; the configuration and credentials stay as saved.
          </small>
          {all.map((c) => {
            const has = on.includes(c.id);
            return (
              <label key={c.id} className="chat-conn-item" title={c.desc}>
                <input
                  type="checkbox"
                  checked={has}
                  onChange={() => set(has ? on.filter((x) => x !== c.id) : [...on, c.id])}
                />
                <span>
                  <b>{c.name}</b>
                  {c.desc && <span className="muted"> · {c.desc}</span>}
                  {c.dynamic?.length > 0 && (
                    <small className="muted"> AI decides: {c.dynamic.join(", ")}</small>
                  )}
                </span>
              </label>
            );
          })}
          {!all.length && <p className="muted">No connectors yet.</p>}
          <button
            className="link"
            onClick={() => {
              setOpen(false);
              S.view = "knowledge";
              update();
            }}
          >
            Manage connectors…
          </button>
        </div>
      )}
    </div>
  );
}
