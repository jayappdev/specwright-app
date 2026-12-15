import { useEffect, useRef } from "react";

// Prompt history for a composer, like a shell's: Up brings the prompt sent
// before, Down the one after, and past the newest the draft comes back.
// nav: { at: index into list, or -1 while editing the draft; draft }.

export const freshNav = () => ({ at: -1, draft: "" });

// remember: add a sent prompt, skipping a repeat of the last one
export function remember(list, text) {
  const t = (text || "").trim();
  if (t && list[list.length - 1] !== t) list.push(t);
  return list;
}

// step: move through list by dir (-1 up, +1 down) from nav; returns the
// text to show, or null when there is nowhere to go
export function step(list, nav, text, dir) {
  if (!list.length) return null;
  if (dir < 0) {
    if (nav.at === 0) return null;
    if (nav.at < 0) {
      nav.draft = text;
      nav.at = list.length - 1;
    } else nav.at--;
    return list[nav.at];
  }
  if (nav.at < 0) return null;
  if (nav.at < list.length - 1) {
    nav.at++;
    return list[nav.at];
  }
  nav.at = -1;
  return nav.draft;
}

// atEdge: Up only from the first line, Down only from the last, so the
// arrows still move the caret inside a prompt of several lines
export function atEdge(value, start, end, dir) {
  if (start !== end) return false;
  return dir < 0 ? !value.slice(0, start).includes("\n") : !value.slice(end).includes("\n");
}

// usePromptHistory: Up and Down in a prompt box bring back this
// conversation's earlier prompts. history: the prompts sent, oldest first;
// set(text) puts a prompt in the box. Returns onKeyDown (true when it
// handled the key) and onEdit, for the box's onChange.
export function usePromptHistory(history, value, set, box) {
  const nav = useRef(freshNav());
  // a new prompt sent starts from the draft again
  useEffect(() => {
    nav.current = freshNav();
  }, [history.length]);
  const onKeyDown = (e) => {
    const dir = e.key === "ArrowUp" ? -1 : e.key === "ArrowDown" ? 1 : 0;
    if (!dir || e.shiftKey || e.altKey || e.metaKey || e.ctrlKey || e.nativeEvent?.isComposing) return false;
    const t = e.currentTarget;
    if (!atEdge(value, t.selectionStart, t.selectionEnd, dir)) return false;
    const next = step(history, nav.current, value, dir);
    if (next == null) return false;
    e.preventDefault();
    set(next);
    requestAnimationFrame(() => {
      const n = box?.current || t;
      if (n) n.selectionStart = n.selectionEnd = dir < 0 ? 0 : n.value.length;
    });
    return true;
  };
  return { onKeyDown, onEdit: () => (nav.current.at = -1) };
}
