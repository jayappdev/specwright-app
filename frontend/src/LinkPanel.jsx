// Links never take over the app's window: a web page the app shows would
// replace it, with no way back. guardLinks catches every link to another
// site; it opens in the panel on the right (a reader view: the page's title
// and text, read through the person's sign-in for a signed-in site), or
// with ⌘ / Ctrl / Shift, or Open in browser, in the person's own browser.
import { useEffect } from "react";
import { backend } from "./backend.js";
import { S, update, toast, errMsg } from "./store.js";
import { Icon } from "./ui.jsx";
import { writeText } from "./CopyButton.jsx";
import { outsideLink } from "./links.js";

export { outsideLink };

const hostOf = (u) => {
  try {
    return new URL(u).hostname;
  } catch {
    return u;
  }
};

// openInBrowser: the person's own browser (a new window or tab there)
export async function openInBrowser(url) {
  try {
    await backend.OpenURL(url);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// openLink: the panel on the right, reading the page
export async function openLink(url) {
  if (url.startsWith("mailto:")) return openInBrowser(url);
  const at = Date.now();
  S.link = { url, at, loading: true };
  update();
  let page;
  try {
    page = await backend.ReadLinkPage(url);
  } catch (e) {
    page = { url, problem: "other", error: errMsg(e) };
  }
  if (S.link?.at !== at) return; // another link was opened meanwhile
  S.link = { url, at, page };
  update();
}

const closeLink = () => {
  S.link = null;
  update();
};

// guardLinks: once, at start (main.jsx)
export function guardLinks() {
  const onClick = (e) => {
    if (e.defaultPrevented || (e.type === "click" && e.button !== 0)) return;
    const a = e.target?.closest?.("a[href]");
    if (!a) return;
    const url = outsideLink(a.getAttribute("href"));
    if (!url) return;
    e.preventDefault();
    if (e.type === "auxclick" || e.metaKey || e.ctrlKey || e.shiftKey) openInBrowser(url);
    else openLink(url);
  };
  document.addEventListener("click", onClick, true);
  document.addEventListener("auxclick", onClick, true);
  // window.open of another site, from any code: the same; the app's own
  // addresses (a flow's window in the browser preview) open as before
  const open = window.open.bind(window);
  window.open = (u, ...rest) => {
    const url = outsideLink(String(u || ""));
    if (!url) return open(u, ...rest);
    openLink(url);
    return null;
  };
}

const WHY = {
  signin: "Your sign-in to this site has expired.",
  provider: "The site sent the browser to a sign-in page the app does not pass through.",
};

export function LinkPanel() {
  const l = S.link;
  useEffect(() => {
    if (!l) return undefined;
    const k = (e) => e.key === "Escape" && closeLink();
    window.addEventListener("keydown", k);
    return () => window.removeEventListener("keydown", k);
  }, [!!l]);
  if (!l) return null;
  const p = l.page;
  const url = p?.url || l.url;
  const host = hostOf(url);
  return (
    <div className="drawer-scrim" onMouseDown={(e) => e.target === e.currentTarget && closeLink()}>
      <aside className="drawer link-drawer" role="dialog" aria-modal="true" aria-labelledby="lk-title">
        <header className="drawer-head">
          <Icon.link />
          <h2 id="lk-title" className="lk-title">
            {p?.title || host}
          </h2>
          <button className="link" style={{ marginLeft: "auto" }} onClick={closeLink} aria-label="Close">
            Close
          </button>
        </header>
        <div className="lk-bar">
          <span className="lk-url" title={url}>
            {url}
          </span>
          <button className="btn primary btn-sm" onClick={() => openInBrowser(url)}>
            Open in browser
          </button>
          <button
            className="btn secondary btn-sm"
            onClick={() =>
              writeText(url).then(
                () => toast("Link copied"),
                (e) => toast(errMsg(e), "error"),
              )
            }
            aria-label="Copy link"
            title="Copy link"
          >
            <Icon.copy />
          </button>
        </div>
        {p?.signedIn && !p.problem && (
          <p className="lk-note muted">
            <Icon.lock /> Read through your sign-in to {host}: its text only. Open it in your browser for the
            full page.
          </p>
        )}
        <div className="lk-body">
          {l.loading ? (
            <p className="muted" role="status">
              <span className="spinner" aria-hidden="true" /> Reading the page…
            </p>
          ) : p?.problem ? (
            <div className="bs-result fail" role="alert">
              <p className="bs-result-head">
                <Icon.warn /> <b>This page could not be shown here</b>
              </p>
              <p>{WHY[p.problem] || p.error}</p>
              <div className="bs-acts">
                <button className="btn primary btn-sm" onClick={() => openInBrowser(url)}>
                  Open in browser
                </button>
                {p.signedIn && (
                  <button
                    className="btn secondary btn-sm"
                    onClick={async () => {
                      try {
                        await backend.BrowserSignIn("https://" + host);
                        toast("Sign in in the Chrome window, close it, then open the link again");
                      } catch (e) {
                        toast(errMsg(e), "error");
                      }
                    }}
                  >
                    Sign in to {host}…
                  </button>
                )}
              </div>
            </div>
          ) : p?.text ? (
            <article className="lk-text">{p.text}</article>
          ) : (
            <p className="muted">
              The page has no text the app can show: it may build itself with scripts. Open it in your
              browser.
            </p>
          )}
        </div>
      </aside>
    </div>
  );
}
