import { describe, expect, it } from "vitest";
import { createPoller } from "./poller.js";

// A fake clock: timers run when the test moves time on.
function fake() {
  let t = 0,
    hidden = false;
  /** @type {{ at: number, fn: () => void } | null} */
  let timer = null;
  const p = createPoller({
    now: () => t,
    hidden: () => hidden,
    setTimer: (fn, ms) => (timer = { at: t + ms, fn }),
    clearTimer: () => (timer = null),
  });
  const advance = (ms) => {
    const end = t + ms;
    while (timer && timer.at <= end) {
      t = timer.at;
      const f = timer.fn;
      timer = null;
      f();
    }
    t = end;
  };
  return { p, advance, hide: (h) => (hidden = h), timer: () => timer };
}

describe("the poller", () => {
  it("runs each job on its period and stops it", () => {
    const { p, advance } = fake();
    let a = 0,
      b = 0;
    const stopA = p.every(1000, () => a++);
    p.every(3000, () => b++);
    advance(6000);
    expect([a, b]).toEqual([6, 2]);
    stopA();
    advance(3000);
    expect([a, b]).toEqual([6, 3]);
  });

  it("uses one timer, and none once every job has stopped", () => {
    const { p, timer } = fake();
    const s1 = p.every(1000, () => {});
    const s2 = p.every(1500, () => {});
    expect(p.size()).toBe(2);
    expect(timer()).not.toBeNull();
    s1();
    s2();
    expect(timer()).toBeNull();
  });

  it("lines clocks up on whole seconds, so they tick together", () => {
    const { p, advance } = fake();
    const seen = [];
    advance(300);
    p.every(1000, () => seen.push("a"));
    advance(400);
    p.every(1000, () => seen.push("b"));
    advance(300);
    expect(seen).toEqual(["a", "b"]);
  });

  it("skips a turn while the last load is still out", async () => {
    const { p, advance } = fake();
    let calls = 0,
      done;
    p.every(1000, () => {
      calls++;
      return new Promise((r) => (done = r));
    });
    advance(3000);
    expect(calls).toBe(1);
    done();
    await Promise.resolve();
    await Promise.resolve();
    advance(1000);
    expect(calls).toBe(2);
  });

  it("rests in the background and wakes the jobs that ask to", () => {
    const { p, advance, hide } = fake();
    let list = 0,
      clock = 0,
      music = 0;
    p.every(1000, () => list++, { wake: true });
    p.every(1000, () => clock++);
    p.every(1000, () => music++, { whileHidden: true });
    hide(true);
    advance(5000);
    expect([list, clock, music]).toEqual([0, 0, 5]);
    hide(false);
    p.wake();
    expect([list, clock]).toEqual([1, 0]);
  });

  it("keeps going after a job throws", () => {
    const { p, advance } = fake();
    let ok = 0;
    p.every(1000, () => {
      throw new Error("no");
    });
    p.every(1000, () => ok++);
    advance(2000);
    expect(ok).toBe(2);
  });
});
