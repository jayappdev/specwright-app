import { describe, expect, it, vi } from "vitest";
import { S, afterUpdate, queueHubEvent } from "./store.js";

describe("backend events", () => {
  it("are handled together: a burst makes one update, not one per event", async () => {
    vi.useFakeTimers();
    let updates = 0;
    const count = () => updates++;
    afterUpdate.add(count);
    try {
      for (let i = 1; i <= 50; i++) queueHubEvent({ run_id: "r1", seq: i, type: "model.text", summary: "x" });
      expect(S.events.r1).toBeUndefined(); // not yet: waits for the frame
      await vi.advanceTimersByTimeAsync(120);
      expect(S.events.r1).toHaveLength(50);
      expect(updates).toBe(1);
    } finally {
      afterUpdate.delete(count);
      vi.useRealTimers();
    }
  });
});
