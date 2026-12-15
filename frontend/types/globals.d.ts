// Types for the type check (jsconfig.json) that no package gives.

// The Wails bindings in the desktop app (api/backend.js).
interface Window {
  go?: { main?: { App?: Record<string, (...args: unknown[]) => Promise<unknown>> } };
  runtime?: { EventsOn(name: string, cb: (...args: unknown[]) => void): () => void };
}

// The guide pages, which esbuild loads as text (build.mjs).
declare module "*.md" {
  const text: string;
  export default text;
}
