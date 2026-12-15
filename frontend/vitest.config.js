// Vitest: JSX the way build.mjs compiles it (the automatic runtime), so tests
// can render components (src/views/render.test.js).
import { defineConfig } from "vitest/config";

export default defineConfig({ esbuild: { jsx: "automatic" } });
