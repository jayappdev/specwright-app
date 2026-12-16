// In-app dialogs. The desktop app's web view does not show the browser's
// prompt() / confirm() boxes (they return nothing), so the app asks with
// its own dialog instead:
//   if (await confirmDialog("Delete x?", { ok: "Delete", danger: true })) …
//   const name = await askText("Name of the new flow", { value: "New flow" });  // null = cancelled
//   const vals = await askFields("Run it?", { fields: [{ name: "team", label: "Team", value: "Mobile" }] });
//   // {team: "…"}, or null = cancelled
import { useEffect, useRef } from "react";
import { S, update } from "./store.js";
import { Modal } from "./ui.jsx";

let resolver = null;
function open(d) {
  if (resolver) resolver(d.input ? null : false); // replace an open dialog
  return new Promise((res) => {
    resolver = res;
    S.dialog = d;
    update();
  });
}
function finish(v) {
  const r = resolver;
  resolver = null;
  S.dialog = null;
  update();
  r?.(v);
}

export const confirmDialog = (message, o = {}) =>
  open({ title: o.title || "Are you sure?", message, ok: o.ok || "OK", danger: !!o.danger });
export const askText = (title, o = {}) =>
  open({
    title,
    message: o.message,
    ok: o.ok || "OK",
    input: { value: o.value ?? "", placeholder: o.placeholder || "", label: o.label || "" },
  });

// fields: [{name, label, value, options (a list to pick from), required,
// locked (shown, not changed), hint, empty (the no-choice option's words),
// multiline (a text box), type (an input type such as date)}]
export const askFields = (title, o = {}) =>
  open({ title, message: o.message, ok: o.ok || "OK", fields: o.fields || [], input: null, form: true });

export function DialogHost() {
  const d = S.dialog,
    field = useRef(null),
    okBtn = useRef(null);
  useEffect(() => {
    if (!d) return;
    setTimeout(() => {
      if (field.current) {
        field.current.focus();
        field.current.select?.();
      } else okBtn.current?.focus();
    }, 20);
  }, [d]);
  if (!d) return null;
  const ok = (e) => {
    if (d.form) {
      const data = new FormData(e.currentTarget),
        out = {};
      for (const f of d.fields) out[f.name] = f.locked ? f.value : String(data.get(f.name) ?? "");
      return finish(out);
    }
    finish(d.input ? field.current.value : true);
  };
  const cancel = () => finish(d.input || d.form ? null : false);
  return (
    <Modal
      title={d.title}
      as="form"
      onClose={cancel}
      onSubmit={(e) => {
        e.preventDefault();
        ok(e);
      }}
    >
      {d.message && <p className="dlg-msg">{d.message}</p>}
      {d.input && (
        <label className="field">
          {d.input.label && <span className="muted">{d.input.label}</span>}
          <input ref={field} defaultValue={d.input.value} placeholder={d.input.placeholder} />
        </label>
      )}
      {d.form &&
        d.fields.map((f, i) => (
          <label key={f.name} className="field">
            <span className="muted">
              {f.label}
              {f.required ? " (needed)" : ""}
            </span>
            {f.options?.length && !f.locked ? (
              <select name={f.name} defaultValue={f.value} ref={i === 0 ? field : undefined}>
                {!f.required && <option value="">{f.empty || "(its default)"}</option>}
                {f.options.map((o) => (
                  <option key={o}>{o}</option>
                ))}
              </select>
            ) : f.multiline ? (
              <textarea
                name={f.name}
                rows={4}
                defaultValue={f.value}
                placeholder={f.placeholder}
                required={f.required}
                ref={i === 0 ? field : undefined}
              />
            ) : (
              <input
                name={f.name}
                type={f.type || "text"}
                defaultValue={f.value}
                placeholder={f.placeholder}
                disabled={f.locked}
                required={f.required && !f.locked}
                ref={i === 0 && !f.locked ? field : undefined}
              />
            )}
            {f.hint && <small className="muted">{f.hint}</small>}
          </label>
        ))}
      <div className="row-actions dlg-actions">
        <button type="button" className="btn secondary" onClick={cancel}>
          Cancel
        </button>
        <button ref={okBtn} type="submit" className={"btn primary" + (d.danger ? " danger" : "")}>
          {d.ok}
        </button>
      </div>
    </Modal>
  );
}
