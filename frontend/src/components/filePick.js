// The project's files and folders to pick from (the FilePicker dialog in
// views/Playground.jsx shows S.pgFiles): Ask AI, Flows › Start and the
// Knowledge screen use it.
import { S, update } from "../store.js";
import { backend } from "../api/backend.js";

// openFilePicker: the project's files and folders to pick from; by default
// a pick is added to the Ask AI question (o.onPick, o.only, o.title and
// o.message change that: the Flows start page adds sources with it)
export async function openFilePicker(o = {}) {
  S.pgFiles = { q: "", files: null, ...o };
  update();
  const files = (await backend.ListFiles().catch(() => [])) || [];
  if (S.pgFiles) {
    S.pgFiles.files = files;
    update();
  }
}
