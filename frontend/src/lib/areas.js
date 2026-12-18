// Which parts of the screen an update touches. The store counts every
// update; a plain one is for the whole app, one with an area ("canvas",
// "designer") only for the components that follow that area. A component
// redraws when the version it follows moves on (store.js: useApp, useArea).

export function createAreas() {
  let n = 0,
    whole = 0;
  /** @type {Map<string, number>} */
  const areas = new Map();
  return {
    /** Records an update: for one area, or with none for the whole app. @param {string} [area] */
    bump(area) {
      n++;
      if (area) areas.set(area, n);
      else whole = n;
    },
    /** The version a component following these areas sees. @param {string[]} names */
    version(names = []) {
      let v = whole;
      for (const a of names) v = Math.max(v, areas.get(a) || 0);
      return v;
    },
  };
}

/** True when a and b are the same value, or hold the same values one level down. @param {any} a @param {any} b */
export function sameShallow(a, b) {
  if (Object.is(a, b)) return true;
  if (!a || !b || typeof a !== "object" || typeof b !== "object") return false;
  if (Array.isArray(a) !== Array.isArray(b)) return false;
  const ka = Object.keys(a),
    kb = Object.keys(b);
  return ka.length === kb.length && ka.every((k) => Object.is(a[k], b[k]));
}
