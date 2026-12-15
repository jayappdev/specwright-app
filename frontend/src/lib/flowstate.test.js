import { describe, it, expect } from "vitest";
import { keepNewer } from "./flowstate.js";

describe("keepNewer", () => {
  const running = { id: "r", status: "running" },
    done = { id: "r", status: "done" },
    failed = { id: "r", status: "failed" },
    review = { id: "r", status: "review" };
  it("keeps a finished state over a late 'running' reply", () => {
    expect(keepNewer(done, running)).toBe(done);
    expect(keepNewer(failed, review)).toBe(failed);
  });
  it("takes newer states otherwise", () => {
    expect(keepNewer(undefined, running)).toBe(running);
    expect(keepNewer(running, done)).toBe(done);
    expect(keepNewer(running, review)).toBe(review);
    expect(keepNewer(done, failed)).toBe(failed); // a finished one can still be corrected
    expect(keepNewer(done, undefined)).toBe(done);
  });
});
