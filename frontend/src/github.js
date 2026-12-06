// GitHub links, read the way the app does (internal/core/github.go
// ParseGitHubURL): https://github.com/owner/repo, a folder in it
// (…/tree/<branch>/<path>), a file (…/blob/<branch>/<file>) or owner/repo.
// Returns { owner, repo, ref, path, file, link, label } or null.
const PART = /^[A-Za-z0-9_.-]+$/;

export function parseGitHub(s) {
  s = String(s || "").trim();
  if (!s) return null;
  let rest = s;
  if (s.includes("://")) {
    let u;
    try {
      u = new URL(s);
    } catch {
      return null;
    }
    if (u.hostname.toLowerCase().replace(/^www\./, "") !== "github.com") return null;
    rest = u.pathname;
  } else if (/^github\.com\//i.test(s)) rest = s.slice("github.com/".length);
  const parts = rest.replace(/^\/+|\/+$/g, "").split("/");
  const repo = (parts[1] || "").replace(/\.git$/, "");
  if (parts.length < 2 || !PART.test(parts[0]) || !PART.test(repo)) return null;
  const g = { owner: parts[0], repo, ref: "", path: "", file: false };
  if (parts.length >= 4 && (parts[2] === "tree" || parts[2] === "blob")) {
    g.ref = parts[3] === "HEAD" ? "" : parts[3];
    g.file = parts[2] === "blob";
    g.path = parts.slice(4).join("/");
    if (g.path.split("/").some((p) => p === ".." || p === "." || (p === "" && g.path))) return null;
    if (g.file && !g.path) return null;
  } else if (parts.length > 2) return null;
  let link = `https://github.com/${g.owner}/${g.repo}`;
  if (g.ref || g.path) link += `/${g.file ? "blob" : "tree"}/${g.ref || "HEAD"}${g.path ? "/" + g.path : ""}`;
  return { ...g, link, label: `${g.owner}/${g.repo}${g.path ? "/" + g.path : ""}` };
}

export const GITHUB_HINT =
  "https://github.com/owner/repo, a folder in it (…/tree/main/docs) or a file (…/blob/main/README.md)";
