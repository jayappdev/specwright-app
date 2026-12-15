// Which links leave the app (LinkPanel.jsx).

// a link to somewhere else than the app itself ("" when it stays in the app)
export function outsideLink(href, here = window.location.href) {
  let u;
  try {
    u = new URL(href, here);
  } catch {
    return "";
  }
  if (u.protocol === "mailto:") return u.href;
  if (u.protocol !== "http:" && u.protocol !== "https:") return "";
  return u.origin === new URL(here).origin ? "" : u.href;
}
