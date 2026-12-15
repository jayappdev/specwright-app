// The UI talks to core.Hub through app.go (Wails bindings) when running in
// the desktop shell, and to mockBackend.js in a plain browser.
// METHODS is generated from App (`make api`); api.generated.d.ts declares
// what each one takes and returns.
import { METHODS } from "./methods.generated.js";

function wailsBackend() {
  const app = window.go.main.App;
  const api = { kind: "desktop" };
  for (const m of METHODS) api[m] = (...a) => app[m](...a);
  api.on = (cb) => window.runtime.EventsOn("hub:event", cb);
  api.onMenu = (cb) => window.runtime.EventsOn("menu", cb); // File menu (main.go appMenu)
  return api;
}

// The real Go backend over HTTP, for the browser preview (`WorkflowStudio devserver`
// prints the URL to open: #devbackend=http://127.0.0.1:5174&token=…, a
// fragment, so the token never reaches a server). The address and token are
// kept for the browser tab's session.
function devConfig() {
  if (typeof window === "undefined") return null;
  try {
    const q = new URLSearchParams(window.location.hash.slice(1) || window.location.search);
    if (q.get("devbackend") && q.get("token")) {
      sessionStorage.setItem(
        "devbackend",
        JSON.stringify({ url: q.get("devbackend"), token: q.get("token") }),
      );
      // the token does not stay in the address bar
      window.history.replaceState(null, "", window.location.pathname);
    }
    return JSON.parse(sessionStorage.getItem("devbackend") || "null");
  } catch {
    return null;
  }
}

function devBackend({ url, token }) {
  const api = { kind: "dev" };
  for (const m of METHODS)
    api[m] = async (...args) => {
      const r = await fetch(url + "/api/call", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Dev-Token": token },
        body: JSON.stringify({ method: m, args }),
      });
      if (!r.ok) throw new Error(`dev server: ${r.status} ${await r.text()}`);
      const j = await r.json();
      if (j.error) throw new Error(j.error);
      return j.result;
    };
  // the event stream, read with fetch so the token goes in a header (an
  // EventSource can only put it in the URL); reconnects after a drop
  api.on = (cb) => {
    const ctl = new AbortController();
    const listen = async () => {
      while (!ctl.signal.aborted) {
        try {
          const r = await fetch(url + "/api/events", {
            headers: { "X-Dev-Token": token },
            signal: ctl.signal,
          });
          if (!r.ok || !r.body) throw new Error(`dev server events: ${r.status}`);
          const reader = r.body.pipeThrough(new TextDecoderStream()).getReader();
          let buf = "";
          for (;;) {
            const { value, done } = await reader.read();
            if (done) break;
            buf += value;
            let i;
            while ((i = buf.indexOf("\n\n")) >= 0) {
              const block = buf.slice(0, i);
              buf = buf.slice(i + 2);
              const data = block
                .split("\n")
                .filter((l) => l.startsWith("data: "))
                .map((l) => l.slice(6))
                .join("\n");
              if (data) cb(JSON.parse(data));
            }
          }
        } catch {
          if (ctl.signal.aborted) return;
        }
        await new Promise((res) => setTimeout(res, 1000));
      }
    };
    listen();
    return () => ctl.abort();
  };
  return api;
}

export const isDesktop = typeof window !== "undefined" && !!window.go?.main?.App;
const dev = !isDesktop && devConfig();
// desktop app: Wails bindings; browser preview: the dev server if given, else
// the mock. The mock (10k lines) is its own chunk, loaded only in a plain
// browser, so the desktop app does not parse it at start (P3).
/**
 * The generated methods (api.generated.d.ts), plus which backend this is and
 * how to hear its events.
 * @typedef {import("./api.generated").Backend & {
 *   kind: string,
 *   on: (cb: (e: any) => void) => () => void,
 *   onMenu?: (cb: (item: string) => void) => () => void,
 * }} Api
 */
/** @type {Api} */
export const backend = /** @type {Api} */ (
  isDesktop
    ? wailsBackend()
    : dev
      ? devBackend(dev)
      : (await import("./mockBackend.js")).createMockBackend(METHODS)
);
