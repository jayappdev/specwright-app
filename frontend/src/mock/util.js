// Small helpers the browser mock's modules share.
export const KEY = "codegen.mock.v1";
export const wait = (ms) => new Promise((r) => setTimeout(r, ms));
export const clone = (x) => JSON.parse(JSON.stringify(x));
export const now = () => new Date().toISOString();
