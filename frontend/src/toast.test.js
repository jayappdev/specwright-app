import { describe, expect, it } from "vitest";
import { S, toast, toastAct, hideToast } from "./store.js";

describe("a toast with an action", () => {
  it("keeps the action, runs it once and closes", () => {
    let ran = 0;
    toast("Archived 2 runs.", "info", { label: "Undo", run: () => ran++ });
    expect(S.toast).toBe("Archived 2 runs.");
    expect(S.toastAction?.label).toBe("Undo");
    toastAct();
    expect(ran).toBe(1);
    expect(S.toast).toBe("");
    expect(S.toastAction).toBe(null);
  });

  it("drops an action without a label or a function, and a plain toast has none", () => {
    toast("Saved.", "info", { label: "Open" });
    expect(S.toastAction).toBe(null);
    toast("x", "info", { label: "Open", run: () => {} });
    toast("Saved again.");
    expect(S.toastAction).toBe(null);
    hideToast();
  });

  it("reports a failed action as an error", async () => {
    toast("Saved.", "info", { label: "Show", run: () => Promise.reject(new Error("no such folder")) });
    toastAct();
    await Promise.resolve();
    await Promise.resolve();
    expect(S.toast).toBe("no such folder");
    expect(S.toastKind).toBe("error");
    hideToast();
  });
});
