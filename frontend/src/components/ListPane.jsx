// A screen's list on the left (Chats, Ask AI, Runs) can step aside while
// you work in a conversation or a run: "Hide the list" leaves a slim strip
// with a button to bring it back. Each screen remembers its choice.
import { S, update } from "../store.js";
import { Icon } from "../ui.jsx";

const KEY = "fw.listHidden.";

export function listHidden(id) {
  S.listHidden ||= {};
  if (S.listHidden[id] === undefined) {
    try {
      S.listHidden[id] = localStorage.getItem(KEY + id) === "1";
    } catch {
      S.listHidden[id] = false;
    }
  }
  return S.listHidden[id];
}

export function setListHidden(id, on) {
  (S.listHidden ||= {})[id] = on;
  try {
    localStorage.setItem(KEY + id, on ? "1" : "0");
  } catch {
    /* per-browser convenience only */
  }
  update();
}

// HideListButton: in the list's header
export function HideListButton({ id }) {
  return (
    <button
      className="icon-btn list-hide"
      title="Hide the list (more room for the conversation)"
      aria-label="Hide the list"
      onClick={() => setListHidden(id, true)}
    >
      <Icon.panelL />
    </button>
  );
}

// ListRail: what is left of a hidden list, to bring it back
export function ListRail({ id, label, count, onShow }) {
  return (
    <nav className="ftree list-rail" aria-label={label}>
      <button
        className="icon-btn"
        title={`Show the list of ${label.toLowerCase()}`}
        aria-label={`Show the list of ${label.toLowerCase()}`}
        onClick={() => (onShow ? onShow() : setListHidden(id, false))}
      >
        <Icon.panelL />
      </button>
      <span className="list-rail-label">
        {label}
        {count != null ? ` · ${count}` : ""}
      </span>
    </nav>
  );
}
