// Return on investment: hours saved as money, beside the AI's cost
// (Metrics). The settings are core.ValueSettings.
import { sum } from "./metricsSlice.js";

export const DEFAULT_VALUE = { hourlyRate: 0, currency: "USD", premiumPrice: 0.04, usdRate: 1 };

// valueOf: the figures for rows (Metrics' rows in the range and filter)
export function valueOf(rows, v = DEFAULT_VALUE) {
  const hours = sum(rows, "hours");
  const usd = sum(rows, "cost"),
    premium = sum(rows, "premium");
  const fx = v.currency === "USD" ? 1 : v.usdRate > 0 ? v.usdRate : 1;
  const cost = usd * fx + premium * (v.premiumPrice || 0);
  const value = hours * (v.hourlyRate || 0);
  return {
    hours,
    value,
    cost,
    usd,
    premium,
    perHour: hours > 0 ? cost / hours : null, // the AI's cost of one hour saved
    ratio: cost > 0 && value > 0 ? value / cost : null, // value per unit of cost
    net: value - cost,
  };
}

// money: 1234.5 → "$1,235" (cents below 100)
export function money(n, currency = "USD") {
  if (n == null || !isFinite(n)) return "–";
  const digits = Math.abs(n) < 100 ? 2 : 0;
  try {
    return new Intl.NumberFormat(undefined, {
      style: "currency",
      currency,
      minimumFractionDigits: digits,
      maximumFractionDigits: digits,
    }).format(n);
  } catch {
    return currency + " " + n.toFixed(digits);
  }
}

// ratio: 18.2 → "18×", 1.46 → "1.5×"
export const ratioText = (r) => (r == null ? "–" : (r >= 10 ? Math.round(r) : r.toFixed(1)) + "×");

// hoursRange: the headline as a range. High: every hour counted. Low: less
// the time people spend reviewing, with hours from estimated flows counted
// at half (their minutes are a guess from the steps, not a person's).
export const ESTIMATE_LOW = 0.5;
export function hoursRange(rows) {
  let high = 0,
    low = 0,
    review = 0,
    estimated = 0,
    calibrated = 0;
  for (const r of rows) {
    const h = r.hours || 0,
      rv = Math.min(h, r.reviewHours || 0);
    high += h;
    review += rv;
    if (r.hoursFrom === "estimate") {
      estimated += h;
      low += (h - rv) * ESTIMATE_LOW;
    } else {
      if (r.hoursFrom === "owner") calibrated += h;
      low += h - rv;
    }
  }
  return { low, high, net: high - review, review, estimated, calibrated };
}
