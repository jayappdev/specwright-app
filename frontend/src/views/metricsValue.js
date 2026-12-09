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
