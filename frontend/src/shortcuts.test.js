import { beforeAll, describe, expect, it } from "vitest";

// shortcuts.js listens on window: a stand-in that keeps the listener
let fire, openLayer, register;
beforeAll(async () => {
  globalThis.window = { addEventListener: (t, f) => t === "keydown" && (fire = f) };
  globalThis.document = { querySelector: () => null };
  ({ openLayer, register } = await import("./shortcuts.js"));
});
const press = (key, o = {}) => {
  const e = {
    key,
    target: { closest: () => (o.inField ? {} : null) },
    defaultPrevented: !!o.handled,
    preventDefault() {
      this.defaultPrevented = true;
    },
  };
  fire(e);
  return e;
};

describe("layers", () => {
  it("Esc closes the top layer only", () => {
    const closed = [];
    const offA = openLayer(() => closed.push("drawer"));
    const offB = openLayer(() => closed.push("menu"));
    press("Escape");
    expect(closed).toEqual(["menu"]);
    offB();
    press("Escape");
    expect(closed).toEqual(["menu", "drawer"]);
    offA();
  });

  it("Esc never reaches view or global handlers while a layer is open", () => {
    let global = 0;
    const off = register({ id: "t-esc", keys: ["escape"], run: () => global++ });
    const offL = openLayer(() => false); // busy: stays open
    const e = press("Escape");
    expect(global).toBe(0);
    expect(e.defaultPrevented).toBe(false);
    offL();
    press("Escape");
    expect(global).toBe(1);
    off();
  });

  it("leaves Esc to a field that already handled it", () => {
    let closed = 0;
    const off = openLayer(() => closed++);
    press("Escape", { handled: true, inField: true });
    expect(closed).toBe(0);
    press("Escape", { inField: true });
    expect(closed).toBe(1);
    off();
  });

  it("gives the top layer its own keys first", () => {
    let saved = 0,
      global = 0;
    const offG = register({ id: "t-s", keys: ["mod+s"], inFields: true, run: () => global++ });
    const off = openLayer(() => {}, [{ keys: ["mod+s"], inFields: true, run: () => saved++ }]);
    fire({ key: "s", metaKey: true, target: {}, preventDefault() {} });
    expect([saved, global]).toEqual([1, 0]);
    off();
    fire({ key: "s", metaKey: true, target: {}, preventDefault() {} });
    expect([saved, global]).toEqual([1, 1]);
    offG();
  });
});
