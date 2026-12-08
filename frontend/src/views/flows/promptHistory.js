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
