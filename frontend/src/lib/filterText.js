// filterText writes a dashboard's filter values as the plain lines its
// "Ask about it" chat reads ("Team: Ops", "Region: EU, US"), named by the
// filters' labels, so the chat's start form shows words, not JSON. A value
// the plain form cannot hold (a date range, a value with a comma) is
// written as JSON after the name, which the chat also reads.

/**
 * @param {Record<string, any>} values filter id → its value ({one}, {many}, a range …)
 * @param {{id: string, label?: string}[]} [filters] the dashboard's filters
 * @returns {string}
 */
export function filterText(values, filters = []) {
  const lines = [];
  for (const [id, v] of Object.entries(values || {})) {
    const f = filters.find((x) => x.id === id);
    const name = f?.label || id;
    const text = valueText(v);
    if (text) lines.push(name + ": " + text);
  }
  return lines.join("\n");
}

/** @param {any} v */
function valueText(v) {
  if (v == null) return "";
  if (typeof v !== "object") return plain(String(v));
  const keys = Object.keys(v).filter((k) => !empty(v[k]));
  if (keys.length === 0) return "";
  if (keys.length === 1 && keys[0] === "one") return plain(String(v.one));
  if (keys.length === 1 && keys[0] === "many") {
    const many = v.many.map(String);
    return many.some((s) => s.includes(",")) ? JSON.stringify(many) : many.join(", ");
  }
  return JSON.stringify(Object.fromEntries(keys.map((k) => [k, v[k]])));
}

/** @param {string} s */
function plain(s) {
  s = s.trim();
  return /[,;\n]|^[{["]/.test(s) ? JSON.stringify(s) : s;
}

/** @param {any} x */
function empty(x) {
  return x == null || x === "" || (Array.isArray(x) && x.length === 0);
}
