// Settings › Signed-in sites: the domains browse_page may read, and the
// Chrome window to sign in to them (core/browser.go). The AI reads pages of
// these sites only, read-only; it never sees the cookies or the password,
// and no tool can change this list.
import { useEffect, useRef, useState } from "react";
import { ago } from "../lib/time.js";
import { backend } from "../api/backend.js";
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

// an address as typed: "wiki.example.com/x" → "https://wiki.example.com/x"
export function addressOf(s) {
  const t = String(s || "").trim();
  if (!t) return "";
  return /^https?:\/\//i.test(t) ? t : "https://" + t;
}

const secs = (ms) => (!(ms >= 1000) ? ms + " ms" : (ms / 1000).toFixed(1) + " s");

// Test read: one page read as browse_page would, or why it stopped, with
// the fix next to it
function TestResult({ r, onSignIn, onAddHost, onAllow, busy }) {
  const dom = domainOf(r.url || "");
  if (r.ok)
    return (
      <div className="bs-result ok" role="status">
        <p className="bs-result-head">
          <Icon.check /> <b>Read {r.title ? "“" + r.title + "”" : "the page"}</b>
          <small className="muted">
            {(r.chars || 0).toLocaleString()} characters · {secs(r.ms || 0)}
          </small>
        </p>
        <p className="bs-result-url muted">Ended on {r.url}</p>
        {r.preview ? (
          <pre className="bs-preview">{r.preview}</pre>
        ) : (
          <p className="muted">
            The page has no text, even after waiting a few seconds for it. If it shows text in the sign-in
            window, it may be a page the AI cannot read; try a page further in.
          </p>
        )}
        <small className="muted">This is what the AI and flows get from this page.</small>
      </div>
    );
  const why = {
    signin: "The sign-in provider asks you to sign in again, so the read stopped there.",
    provider: `${dom || "The site"} sent the browser to ${r.host}, which is neither an allowed site nor a sign-in host. It is most likely the sign-in page of your provider.`,
    notallowed: `${dom || "This address"} is not one of the allowed sites.`,
  }[r.problem];
  return (
    <div className="bs-result fail" role="alert">
      <p className="bs-result-head">
        <Icon.warn /> <b>Could not read the page</b>
        <small className="muted">{secs(r.ms || 0)}</small>
      </p>
      {why && <p>{why}</p>}
      {!why && <p className="bs-result-err muted">{r.error}</p>}
      <div className="bs-acts">
        {(r.problem === "signin" || r.problem === "provider") && dom && (
          <button className="btn secondary btn-sm" disabled={busy} onClick={() => onSignIn(dom)}>
            Sign in to {dom}…
          </button>
        )}
        {r.problem === "provider" && r.host && (
          <button className="btn secondary btn-sm" disabled={busy} onClick={() => onAddHost(r.host)}>
            <Icon.plus /> Add {r.host} as a sign-in host
          </button>
        )}
        {r.problem === "notallowed" && dom && (
          <button className="btn secondary btn-sm" disabled={busy} onClick={() => onAllow(dom)}>
            <Icon.plus /> Allow {dom}
          </button>
        )}
      </div>
    </div>
  );
}

// why a sign-in did not work, in a few words
function signInWhy(r) {
  return (
    {
      signin: "the provider asks you to sign in again",
      provider: "the site sends the browser to a host not listed under Sign-in provider",
    }[r.problem] ||
    r.error ||
    "the read failed"
  );
}

// a site's sign-in, at a glance
function SignInBadge({ r, checking }) {
  if (checking) return <span className="bs-badge">Checking…</span>;
  if (!r) return null;
  return r.ok ? (
    <span className="bs-badge ok" title={"Read " + ago(r.at)}>
      <Icon.check /> Signed in
    </span>
  ) : (
    <span className="bs-badge warn" title={signInWhy(r)}>
      <Icon.warn /> Sign-in needed
    </span>
  );
}

export function BrowserSettings() {
  const [st, setSt] = useState(null);
  const [add, setAdd] = useState("");
  const [host, setHost] = useState("");
  const [busy, setBusy] = useState(false);
  const [testUrl, setTestUrl] = useState("");
  const [testing, setTesting] = useState(false);
  const [result, setResult] = useState(null);
  const load = () =>
    backend
      .BrowserState()
      .then(setSt)
      .catch((e) => setSt({ domains: [], chrome: "", error: errMsg(e) }));
  useEffect(() => {
    load();
  }, []);
  // while the sign-in window is open, and while the app then checks the
  // sign-in, keep this page current
  const waiting = !!(st?.signInOpen || st?.checking);
  useEffect(() => {
    if (!waiting) return undefined;
    const t = setInterval(load, 1500);
    return () => clearInterval(t);
  }, [waiting]);
  // when the check ends, say how it went
  const checked = useRef("");
  useEffect(() => {
    if (!st) return;
    if (st.checking) {
      checked.current = st.checking;
      return;
    }
    const site = checked.current;
    if (!site) return;
    checked.current = "";
    const r = (st.signIns || []).find((x) => x.domain === site);
    if (r?.ok) toast("Signed in to " + site);
    else if (r) toast("The sign-in to " + site + " did not work: " + signInWhy(r), "error");
  }, [st]);
  // back from the Chrome window: refresh
  useEffect(() => {
    const f = () => load();
    window.addEventListener("focus", f);
    return () => window.removeEventListener("focus", f);
  }, []);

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
  // the sign-in provider's hosts: reads pass through them, never end there
  const saveHosts = async (hosts) => {
    setBusy(true);
    try {
      setSt(await backend.SetBrowserSignInHosts(hosts));
      return true;
    } catch (e) {
      toast(errMsg(e), "error");
      return false;
    } finally {
      setBusy(false);
    }
  };
  const hosts = st?.signInHosts || [];
  const h = domainOf(host);
  const usedBy = (p) => p.hosts.every((x) => hosts.includes(x));
  const toggleProvider = (p) =>
    saveHosts(usedBy(p) ? hosts.filter((x) => !p.hosts.includes(x)) : [...new Set([...hosts, ...p.hosts])]);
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

  const testRead = async (raw) => {
    const u = addressOf(raw);
    if (!u) return;
    setTestUrl(u);
    setTesting(true);
    setResult(null);
    try {
      setResult(await backend.BrowserTestRead(u));
      load(); // the read updates the site's sign-in
    } catch (e) {
      setResult({ ok: false, url: u, problem: "other", error: errMsg(e), ms: 0 });
    } finally {
      setTesting(false);
    }
  };

  if (!st) return <p className="muted">Loading…</p>;
  const domains = st.domains || [];
  const canTest = !!st.chrome && !st.signInOpen && !st.checking && !testing;
  const signIns = st.signIns || [];
  const signInOf = (d) => signIns.find((r) => r.domain === d);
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
          Only these domains and their subdomains can be opened. A page that sends the browser anywhere else
          stops with an error, except through the sign-in provider below. No tool can change this list.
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
            <Icon.info /> The sign-in window is open. Sign in there, then close it: the app then checks the
            sign-in and shows it here.
          </p>
        )}
        {!st.signInOpen && st.checking && (
          <p className="bs-open" role="status">
            <span className="spinner" aria-hidden="true" /> Checking the sign-in to {st.checking}: reading it
            once, as the AI would…
          </p>
        )}
        {domains.length ? (
          <ul className="bs-list">
            {domains.map((x) => (
              <li key={x}>
                <span className="bs-domain">
                  <Icon.link /> {x}
                  <small className="muted">and subdomains</small>
                  <SignInBadge r={signInOf(x)} checking={st.checking === x} />
                </span>
                <span className="bs-acts">
                  <button
                    className="btn secondary btn-sm"
                    disabled={!canTest}
                    onClick={() => testRead("https://" + x + "/")}
                    title={"Read https://" + x + "/ as the AI would, to check the sign-in"}
                  >
                    Test read
                  </button>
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
      <div className="card bs-card">
        <h3>Test read</h3>
        <p className="wf-desc">
          Read one page now, as <code className="inline-code">browse_page</code> would, to check that your
          sign-in works, single sign-on included. Nothing is sent to the AI.
        </p>
        <form
          className="bs-add"
          onSubmit={(e) => {
            e.preventDefault();
            testRead(testUrl || (domains[0] ? "https://" + domains[0] + "/" : ""));
          }}
        >
          <input
            value={testUrl}
            onChange={(e) => setTestUrl(e.target.value)}
            placeholder={domains[0] ? "https://" + domains[0] + "/" : "https://intranet.example.com/page"}
            aria-label="Address of a page to read"
            spellCheck={false}
          />
          <button className="btn primary btn-sm" disabled={!canTest || (!testUrl.trim() && !domains.length)}>
            {testing ? "Reading…" : "Test read"}
          </button>
          {testing && (
            <small className="muted">
              Opening the page in the app's Chrome; this can take a few seconds.
            </small>
          )}
        </form>
        {result && !testing && (
          <TestResult
            r={result}
            busy={busy}
            onSignIn={signIn}
            onAddHost={(x) =>
              saveHosts([...new Set([...hosts, x])]).then((ok) => ok && toast("Added " + x + ": test again"))
            }
            onAllow={(x) =>
              save([...new Set([...domains, x])]).then((ok) => ok && toast("Allowed " + x + ": test again"))
            }
          />
        )}
      </div>
      <div className="card bs-card">
        <h3>Sign-in provider</h3>
        <p className="wf-desc">
          With single sign-on, a site sends the browser to its sign-in provider (Microsoft Entra ID, Okta…)
          when its session ends, and the provider sends it back signed in. Reads may pass through these hosts,
          but never open or end on them: if the provider asks you to sign in, the read stops and asks you to
          sign in again here.
        </p>
        <div className="bs-providers" role="group" aria-label="Sign-in providers">
          {(st.providers || []).map((p) => (
            <label key={p.id} className="check bs-provider">
              <input type="checkbox" checked={usedBy(p)} disabled={busy} onChange={() => toggleProvider(p)} />{" "}
              <span>
                <b>{p.name}</b>
                {usedBy(p) && p.hint && <small className="muted bs-hint">{p.hint}</small>}
              </span>
            </label>
          ))}
        </div>
        {hosts.length > 0 && (
          <ul className="bs-list">
            {hosts.map((x) => (
              <li key={x}>
                <span className="bs-domain">
                  <Icon.lock /> {x}
                </span>
                <button
                  className="btn secondary btn-sm"
                  disabled={busy}
                  onClick={() => saveHosts(hosts.filter((y) => y !== x))}
                  aria-label={"Remove " + x}
                  title="Remove this sign-in host"
                >
                  <Icon.x />
                </button>
              </li>
            ))}
          </ul>
        )}
        <form
          className="bs-add"
          onSubmit={async (e) => {
            e.preventDefault();
            if (h && (await saveHosts([...hosts, h]))) setHost("");
          }}
        >
          <input
            value={host}
            onChange={(e) => setHost(e.target.value)}
            placeholder="adfs.example.com"
            aria-label="Sign-in host to add"
            spellCheck={false}
          />
          <button className="btn secondary btn-sm" disabled={!h || busy || hosts.includes(h)}>
            <Icon.plus /> Add host
          </button>
          <small className="muted">Your own sign-in server, such as AD FS or PingFederate.</small>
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
        <div className="bs-head">
          <h3>Sign-ins</h3>
          <button className="btn secondary btn-sm" onClick={load} title="Refresh this page">
            <Icon.refresh /> Refresh
          </button>
        </div>
        <p className="wf-desc">
          {st.session
            ? "Each site's sign-in, as the last read of it found it. The app's Chrome profile keeps them until the sites end them, at least 12 hours after you sign in. Forget them to sign out of every site."
            : "Not signed in to any site yet."}
        </p>
        {signIns.length > 0 && (
          <ul className="bs-list">
            {signIns.map((r) => (
              <li key={r.domain}>
                <span className="bs-signin">
                  <span className="bs-domain">
                    <Icon.link /> {r.domain}
                    <SignInBadge r={r} checking={st.checking === r.domain} />
                  </span>
                  <small className="muted">
                    {r.ok ? "Read " : "Tried "}
                    {ago(r.at)}
                    {!r.ok && " · " + signInWhy(r)}
                  </small>
                </span>
                <span className="bs-acts">
                  <button
                    className="btn secondary btn-sm"
                    disabled={!canTest}
                    onClick={() => testRead("https://" + r.domain + "/")}
                    title="Read the site again to check the sign-in"
                  >
                    Check again
                  </button>
                  {!r.ok && (
                    <button
                      className="btn secondary btn-sm"
                      disabled={!st.chrome || st.signInOpen}
                      onClick={() => signIn(r.domain)}
                    >
                      Sign in…
                    </button>
                  )}
                </span>
              </li>
            ))}
          </ul>
        )}
        <button className="btn secondary" disabled={!st.session || st.signInOpen} onClick={signOut}>
          <Icon.trash /> Forget sign-ins
        </button>
      </div>
    </>
  );
}
