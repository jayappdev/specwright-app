// Keyboard shortcuts: one keydown listener for the whole app.
//
// Views and features register handlers instead of adding their own window
// listeners, so the rules are the same everywhere:
// - while a modal dialog is open, only handlers with scope "dialog" run (the
//   dialog's own keys and Tab are handled by the dialog itself);
// - keys typed into a field are left alone unless the handler says
//   `inFields: true` (⌘S should still save while you type; arrows should not
//   move a flow step);
// - handlers of the current view run before global ones, newest first; the
//   first that handles the key (does not return false) wins;
// - an open dialog, drawer, panel or menu is a layer (openLayer, useLayer):
//   the newest layer sees keys first, and Esc closes it and nothing under it
//   (a field that handles Esc itself calls preventDefault and keeps it).
//
// register({ id, scope, keys, label, help, inFields, overDialogs, run }) returns
// an unregister function. `keys` is a list like ["mod+k"], ["mod+shift+z"], ["arrowleft"],
// [" "], or null to see every key (run(e) then returns false for keys it does
// not take). `scope` is "global", "dialog", or a view id ("flows"). `help`
// lists [keys, label] pairs for a handler that sees every key. `overDialogs`:
// a global handler that also runs while a modal dialog is open (the ? sheet).
import { useEffect, useRef } from "react";
import { S } from "./store.js";

const handlers = [];
// open layers, the newest last: { close, keys: handlers like register's }
const layers = [];
let installed = false;
const install = () => {
  if (!installed && typeof window !== "undefined") {
    window.addEventListener("keydown", onKeyDown);
    installed = true;
  }
};

const isMac =
  typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

export function keyName(e) {
  const k = e.key.length === 1 ? e.key.toLowerCase() : e.key.toLowerCase();
  return [e.metaKey || e.ctrlKey ? "mod" : "", e.altKey ? "alt" : "", e.shiftKey ? "shift" : "", k]
    .filter(Boolean)
    .join("+");
}

const typing = (t) =>
  !!t?.closest?.(
    "input:not([type=range]):not([type=checkbox]):not([type=radio]), textarea, select, [contenteditable=true]",
  );

function onKeyDown(e) {
  const inField = typing(e.target),
    name = keyName(e);
  // the top layer: its own keys, then Esc closes it (and only it)
  const top = layers[layers.length - 1];
  if (top) {
    for (const h of top.keys) {
      if (inField && !h.inFields) continue;
      if (!h.keys.includes(name)) continue;
      if (h.run(e) !== false) return;
    }
    if (name === "escape") {
      if (!e.defaultPrevented && top.close(e) !== false) e.preventDefault();
      return;
    }
  }
  const modal = !!document.querySelector('[aria-modal="true"]');
  const order = [...handlers].reverse().sort((a, b) => rank(a) - rank(b));
  for (const h of order) {
    if (modal ? h.scope !== "dialog" && !h.overDialogs : h.scope === "dialog") continue;
    if (h.scope !== "global" && h.scope !== "dialog" && h.scope !== S.view) continue;
    if (inField && !h.inFields) continue;
    if (h.keys && !h.keys.includes(name)) continue;
    if (h.run(e) !== false) return;
  }
}
// the current view first, then global
const rank = (h) => (h.scope === "global" ? 1 : 0);

export function register(h) {
  install();
  const entry = { scope: "global", inFields: false, keys: null, ...h };
  handlers.push(entry);
  return () => {
    const i = handlers.indexOf(entry);
    if (i >= 0) handlers.splice(i, 1);
  };
}

// openLayer: an open dialog, drawer, panel or menu. close() runs on Esc
// (return false to stay open, e.g. while busy); keys: [{ keys, label,
// inFields, run }] it takes while it is on top. Returns the function that
// removes it (call it when it closes).
export function openLayer(close, keys = []) {
  install();
  const l = { close, keys: keys.map((k) => ({ inFields: false, ...k })) };
  layers.push(l);
  return () => {
    const i = layers.indexOf(l);
    if (i >= 0) layers.splice(i, 1);
  };
}

// useLayer: a layer while `open` is true. close and keys may change on each
// render: the latest ones run.
export function useLayer(open, close, keys = []) {
  const cur = useRef({ close, keys });
  cur.current = { close, keys };
  useEffect(() => {
    if (!open) return undefined;
    return openLayer(
      (e) => cur.current.close(e),
      (cur.current.keys || []).map((k, i) => ({ ...k, run: (e) => cur.current.keys[i]?.run(e) })),
    );
  }, [!!open]);
}

// shortcut labels for help: [{ keys: "⌘K", label, scope }]
export function listShortcuts() {
  const pretty = (k) =>
    k
      .split("+")
      .map(
        (p) =>
          ({
            mod: isMac ? "⌘" : "Ctrl+",
            shift: isMac ? "⇧" : "Shift+",
            alt: isMac ? "⌥" : "Alt+",
            " ": "Space",
            arrowleft: "←",
            arrowright: "→",
            arrowup: "↑",
            arrowdown: "↓",
            escape: "Esc",
          })[p] ?? p.toUpperCase(),
      )
      .join("");
  const out = [];
  for (const h of [...handlers, ...layers.flatMap((l) => l.keys.map((k) => ({ ...k, scope: "layer" })))]) {
    if (h.label && h.keys) out.push({ keys: h.keys.map(pretty).join(" / "), label: h.label, scope: h.scope });
    for (const [k, label] of h.help || []) out.push({ keys: pretty(k), label, scope: h.scope });
  }
  return out;
}
