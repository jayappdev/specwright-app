import { describe, expect, it } from "vitest";
import { METHODS } from "./methods.generated.js";
import { createMockBackend } from "./mockBackend.js";

// Methods the browser preview's mock does not implement: they answer with
// "not available in the browser preview". A new backend method needs a mock
// (or a place on this list, on purpose).
const NOT_MOCKED = [
  "ArchiveChatSession",
  "CancelHomeMove",
  "CleanUpNow",
  "ExportChatSession",
  "FlowWrightHome",
  "OpenRunnerWindow",
  "RequestHomeMove",
  "WorkAreaSpace",
];

describe("the mock backend", () => {
  const api = createMockBackend(METHODS);
  it("implements every backend method but the known few", () => {
    expect(api.missing).toEqual(NOT_MOCKED);
  });
  it("has no method the backend does not", () => {
    const extra = Object.keys(api).filter((k) => !METHODS.includes(k) && k !== "kind" && k !== "on");
    expect(extra).toEqual([]);
  });
});
