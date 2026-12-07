/** Amounts are integers in the currency's minor unit (cents for EUR, yen for JPY, fils for KWD). */

export type Currency = "EUR" | "USD" | "GBP" | "CHF" | "JPY" | "KWD";

export const EXPONENT: Record<Currency, number> = { EUR: 2, USD: 2, GBP: 2, CHF: 2, JPY: 0, KWD: 3 };

export function isCurrency(c: string): c is Currency {
  return Object.prototype.hasOwnProperty.call(EXPONENT, c);
}

export class CurrencyMismatchError extends Error {
  constructor(a: string, b: string) {
    super(`currency mismatch: ${a} vs ${b}`);
    this.name = "CurrencyMismatchError";
  }
}

/** Round half away from zero (the rounding used everywhere in billkit). */
export function roundHalfUp(x: number): number {
  const r = Math.sign(x) * Math.round(Math.abs(x) + 1e-9);
  return r === 0 ? 0 : r; // no -0
}

export function assertMinor(n: number, what = "amount"): void {
  if (!Number.isInteger(n)) throw new RangeError(`${what} must be an integer number of minor units, got ${n}`);
}

/** Multiply an amount by a factor and round half-up. */
export function scale(amount: number, factor: number): number {
  assertMinor(amount);
  return roundHalfUp(amount * factor);
}

/** Percentage of an amount (e.g. 19 for 19 %), rounded half-up. */
export function percentOf(amount: number, percent: number): number {
  return scale(amount, percent / 100);
}

/**
 * Split `total` across `weights` proportionally with the largest-remainder method, so the parts sum exactly to
 * `total`. Ties go to the earlier weight.
 */
export function allocate(total: number, weights: number[]): number[] {
  assertMinor(total, "total");
  if (weights.length === 0) return [];
  const sum = weights.reduce((a, b) => a + b, 0);
  if (sum === 0) return weights.map((_, i) => (i === 0 ? total : 0));
  const sign = total < 0 ? -1 : 1;
  const abs = Math.abs(total);
  const raw = weights.map((w) => (abs * w) / sum);
  const parts = raw.map((r) => Math.floor(r + 1e-9));
  let rest = abs - parts.reduce((a, b) => a + b, 0);
  const order = raw.map((r, i) => ({ i, frac: r - Math.floor(r + 1e-9) })).sort((a, b) => b.frac - a.frac || a.i - b.i);
  for (let k = 0; rest > 0; k = (k + 1) % order.length, rest--) parts[order[k].i]++;
  return parts.map((p) => sign * p);
}

/** "EUR 1,234.50", "JPY 1,200", "KWD 0.125", "-EUR 3.00". */
export function formatMoney(amount: number, currency: Currency): string {
  assertMinor(amount);
  const e = EXPONENT[currency];
  const neg = amount < 0;
  const abs = Math.abs(amount);
  const major = Math.floor(abs / 10 ** e);
  const minor = abs % 10 ** e;
  const majorStr = major.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  const s = e === 0 ? majorStr : `${majorStr}.${minor.toString().padStart(e, "0")}`;
  return `${neg ? "-" : ""}${currency} ${s}`;
}

/** Parse "12.34" (major units) into minor units for a currency; rejects more decimals than the currency has. */
export function parseMajor(s: string, currency: Currency): number {
  const m = /^(-?)(\d+)(?:\.(\d+))?$/.exec(s.trim());
  if (!m) throw new RangeError(`invalid amount '${s}'`);
  const e = EXPONENT[currency];
  const frac = m[3] ?? "";
  if (frac.length > e) throw new RangeError(`'${s}' has more than ${e} decimals for ${currency}`);
  const v = Number(m[2]) * 10 ** e + Number(frac.padEnd(e, "0") || "0");
  return m[1] === "-" ? -v : v;
}
