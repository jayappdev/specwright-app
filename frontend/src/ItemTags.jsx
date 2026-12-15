// Tags on knowledge bases and skills (core tags.go): kept in the project,
// keyed "kb:<id>" or "skill:<scope>/<name>". TagRow shows and edits one
// item's tags; TagFilter picks a tag to show only the items that have it.

import { useState } from "react";
import { backend } from "./api/backend.js";
import { Icon } from "./ui.jsx";
import { S, update, toast, errMsg } from "./store.js";

export const kbTagKey = (id) => "kb:" + id;
export const skillTagKey = (l) => `skill:${l.scope}/${l.name}`;

export async function loadItemTags(force) {
  if (S.itemTags && !force) return;
  S.itemTags = (await backend.Tags?.().catch(() => null)) || {};
  update();
}
export const itemTags = (key) => (S.itemTags || {})[key] || [];
export const allItemTags = (prefix = "") =>
  [
    ...new Set(
      Object.entries(S.itemTags || {})
        .filter(([k]) => k.startsWith(prefix))
        .flatMap(([, t]) => t),
    ),
  ].sort();
// what a search matches a tag by: "orders" and "#orders"
export const tagTexts = (key) => itemTags(key).flatMap((t) => [t, "#" + t]);

async function saveTags(key, tags) {
  try {
    S.itemTags = await backend.SetTags(key, tags);
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// TagRow: an item's tags, each with ×, and a small box to add more
// (Enter, comma or leaving the box adds them)
export function TagRow({ tagKey, label }) {
  const tags = itemTags(tagKey),
    [text, setText] = useState(""),
    listId = "item-tags-" + tagKey.replace(/[^\w-]/g, "_");
  const add = () => {
    const t = text
      .split(",")
      .map((x) => x.trim().replace(/^#/, ""))
      .filter(Boolean);
    setText("");
    if (t.length) saveTags(tagKey, [...tags, ...t]);
  };
  return (
    <div className="it-tags">
      {tags.map((t) => (
        <span key={t} className="tt-tag">
          #{t}
          <button
            className="link"
            aria-label={`Remove tag ${t} from ${label}`}
            onClick={() =>
              saveTags(
                tagKey,
                tags.filter((x) => x !== t),
              )
            }
          >
            <Icon.x />
          </button>
        </span>
      ))}
      <input
        className="it-add"
        value={text}
        list={listId}
        placeholder={tags.length ? "+ tag" : "+ add tags"}
        aria-label={"Add a tag to " + label}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === ",") {
            e.preventDefault();
            add();
          } else if (e.key === "Escape") {
            e.preventDefault();
            setText("");
          }
        }}
        onBlur={add}
      />
      <datalist id={listId}>
        {allItemTags()
          .filter((t) => !tags.includes(t))
          .map((t) => (
            <option key={t} value={t} />
          ))}
      </datalist>
    </div>
  );
}

// TagFilter: every tag in use (of the keys starting with prefix), one to
// pick; picking it again shows everything
export function TagFilter({ value, onChange, prefix = "" }) {
  const tags = allItemTags(prefix);
  if (!tags.length) return null;
  return (
    <div className="tf-tags it-filter" role="group" aria-label="Show only items with a tag">
      <span className="muted">Tags</span>
      {tags.map((t) => (
        <button
          key={t}
          type="button"
          className={"tt-tag tf-tag" + (value === t ? " on" : "")}
          aria-pressed={value === t}
          onClick={() => onChange(value === t ? "" : t)}
        >
          #{t}
        </button>
      ))}
    </div>
  );
}
