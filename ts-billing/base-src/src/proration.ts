import { lengthMs, toMs, type Period } from "./period";

/**
 * Fraction of a period that remains from `from` (inclusive) to the period end, by time. 1 when `from` is at or
 * before the start, 0 at or after the end.
 */
export function remainingFraction(period: Period, from: string): number {
  const t = toMs(from);
  const s = toMs(period.start);
  const e = toMs(period.end);
  if (t <= s) return 1;
  if (t >= e) return 0;
  return (e - t) / lengthMs(period);
}

/** Fraction of a period between two instants inside it. */
export function fractionBetween(period: Period, from: string, to: string): number {
  return Math.max(0, remainingFraction(period, from) - remainingFraction(period, to));
}

/** Days remaining (rounded) — used in line descriptions only. */
export function remainingDays(period: Period, from: string): number {
  return Math.round((toMs(period.end) - Math.max(toMs(from), toMs(period.start))) / 86_400_000);
}
