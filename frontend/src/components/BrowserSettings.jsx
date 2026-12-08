// Settings › Signed-in sites: the domains browse_page may read, and the
// Chrome window to sign in to them (core/browser.go). The AI reads pages of
// these sites only, read-only; it never sees the cookies or the password,
// and no tool can change this list.
import { useEffect, useState } from "react";
import { backend } from "../backend.js";
import { toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { confirmDialog } from "../Dialog.jsx";

// a domain as typed: "https://wiki.example.com/x" → "wiki.example.com"
export function domainOf(s) {
  let d = String(s || "")
    .trim()
    .toLowerCase();
  d = d.replace(/^[a-z]+:\/\//, "").replace(/^\*?\./, "");
  d = d.split(/[/?#]/)[0].replace(/:\d+$/, "").replace(/\.$/, "");
  if (!d || /[\s*@]/.test(d) || (!d.includes(".") && d !== "localhost")) return "";
  return d;
}

export function BrowserSettings() {
  const [st, setSt] = useState(null);
  const [add, setAdd] = useState("");
  const [busy, setBusy] = useState(false);
  const load = () =>
    backend
      .BrowserState()
      .then(setSt)
      .catch((e) => setSt({ domains: [], chrome: "", error: errMsg(e) }));
  useEffect(() => {
    load();
  }, []);
  // while the sign-in window is open, notice when it closes
  useEffect(() => {
    if (!st?.signInOpen) return undefined;
    const t = setInterval(load, 2000);
    return () => clearInterval(t);
  }, [st?.signInOpen]);

  const save = async (domains) => {
    setBusy(true);
    try {
      setSt(await backend.SetBrowserDomains(domains));
      return true;
    } catch (e) {
      toast(errMsg(e), "error");
      return false;
    } finally {
      setBusy(false);
    }
  };
  const d = domainOf(add);
  const addOne = async () => {
    if (!d) return;
    if (await save([...(st?.domains || []), d])) setAdd("");
  };
  const remove = (x) => save(st.domains.filter((y) => y !== x));
  const signIn = async (domain) => {
    try {
      await backend.BrowserSignIn("https://" + domain);
      toast("Sign in in the Chrome window, then close it");
      load();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  const signOut = async () => {
    if (
      !(await confirmDialog(
        "Forget every sign-in? The app's Chrome profile is deleted: you sign in to each site again before the AI or a flow can read it.",
        { ok: "Forget sign-ins", danger: true },
      ))
    )
      return;
    try {
      await backend.BrowserSignOut();
      toast("Signed out of every site");
      load();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };

  if (!st) return <p className="muted">Loading…</p>;
  const domains = st.domains || [];
  return (
    <>
      <p className="wf-desc">
        Let the AI and flows read pages of sites you sign in to, such as an intranet, a wiki or dashboards
        behind single sign-on. You sign in once in a Chrome window of the app's own; the{" "}
        <code className="inline-code">browse_page</code> tool then opens pages of the sites below as you.
      </p>
      <div className="card bs-card">
        <h3>Allowed sites</h3>
        <p className="wf-desc">
          Only these domains and their subdomains can be opened. A page that sends the browser anywhere else,
          such as a sign-in page, stops with an error. No tool can change this list.
        </p>
        {st.error && <p className="bs-error">{st.error}</p>}
        {!st.chrome && (
          <p className="bs-warn" role="status">
            <Icon.warn /> No Chrome, Chromium or Edge was found. Install Google Chrome to sign in and read
            pages.
          </p>
        )}
        {st.signInOpen && (
          <p className="bs-open" role="status">
            <Icon.info /> The sign-in window is open. Sign in there, then close it: pages can be read once it
            is closed.
          </p>
        )}
        {domains.length ? (
          <ul className="bs-list">
            {domains.map((x) => (
              <li key={x}>
                <span className="bs-domain">
                  <Icon.link /> {x}
                  <small className="muted">and subdomains</small>
                </span>
                <span className="bs-acts">
                  <button
                    className="btn secondary btn-sm"
                    disabled={!st.chrome || st.signInOpen}
                    onClick={() => signIn(x)}
                    title={"Open " + x + " in the app's Chrome window to sign in"}
                  >
                    Sign in…
                  </button>
                  <button
                    className="btn secondary btn-sm"
                    disabled={busy}
                    onClick={() => remove(x)}
                    aria-label={"Remove " + x}
                    title="Remove from the allowed sites"
                  >
                    <Icon.x />
                  </button>
                </span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted">No sites yet: the AI cannot read any signed-in page.</p>
        )}
        <form
          className="bs-add"
          onSubmit={(e) => {
            e.preventDefault();
            addOne();
          }}
        >
          <input
            value={add}
            onChange={(e) => setAdd(e.target.value)}
            placeholder="intranet.example.com"
            aria-label="Domain to allow"
            spellCheck={false}
          />
          <button className="btn primary btn-sm" disabled={!d || busy || domains.includes(d)}>
            <Icon.plus /> Allow
          </button>
          {add.trim() && !d && <small className="bs-error">Not a domain: e.g. wiki.example.com</small>}
          {d && d !== add.trim().toLowerCase() && <small className="muted">Adds {d}</small>}
        </form>
      </div>
      <div className="card">
        <h3>What the AI gets</h3>
        <ul className="bs-points">
          <li>
            The address, title and text of the pages it opens on the sites above, and nothing else. That text
            is sent to the AI model like any other tool result.
          </li>
          <li>
            Read-only: it only opens addresses. It never clicks, types, submits a form or downloads a file.
          </li>
          <li>
            Never your password, your MFA codes or the sign-in cookies: those stay in the app's Chrome
            profile, outside your projects, encrypted with this computer's keychain.
          </li>
          <li>
            A flow can read pages in a tool step with no AI at all, so a scheduled run can fetch pages without
            sending them to the model.
          </li>
        </ul>
      </div>
      <div className="card">
        <h3>Sign-ins</h3>
        <p className="wf-desc">
          {st.session
            ? "The app's Chrome profile keeps your sign-ins until the sites end them. Forget them to sign out of every site."
            : "Not signed in to any site yet."}
        </p>
        <button className="btn secondary" disabled={!st.session || st.signInOpen} onClick={signOut}>
          <Icon.trash /> Forget sign-ins
        </button>
      </div>
    </>
  );
}
