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

// Schemes a link may use and still be followed (by the app or, for
// http(s) and mailto, the browser). Anything else (search-ms:, ms-msdt:,
// smb:, a custom app's scheme) would hand the address to another program
// on Windows or macOS, so it is not followed at all.
const FOLLOWED = new Set(["http:", "https:", "mailto:", "file:", "blob:"]);

// blockedLink: a link the app must not follow. Also one to another host
// with the app's own scheme: on macOS "//evil.example/x" resolves to
// wails://evil.example/x, and the window would navigate away from the app.
export function blockedLink(href, here = window.location.href) {
  let u, h;
  try {
    h = new URL(here);
    u = new URL(href, here);
  } catch {
    return false; // not an address: the browser does nothing with it either
  }
  if (u.protocol === h.protocol) return u.host !== h.host && !FOLLOWED.has(u.protocol);
  return !FOLLOWED.has(u.protocol);
}
