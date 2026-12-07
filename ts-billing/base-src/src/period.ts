import type { Interval } from "./catalog";

/** Billing periods are half-open [start, end) in UTC. Dates are ISO strings (YYYY-MM-DD or full timestamps). */
export interface Period {
  start: string;
  end: string;
}

const DAY = 86_400_000;

export function toMs(d: string): number {
  const t = Date.parse(d.length === 10 ? `${d}T00:00:00Z` : d);
  if (Number.isNaN(t)) throw new RangeError(`invalid date '${d}'`);
  return t;
}

export function isoDate(ms: number): string {
  return new Date(ms).toISOString().slice(0, 10);
}

/** Add n intervals to a date; month/year arithmetic clamps to the last day of the month (Jan 31 + 1 month = Feb 28/29). */
export function addInterval(d: string, interval: Interval, n = 1): string {
  const t = new Date(toMs(d));
  switch (interval) {
    case "day":
      return isoDate(t.getTime() + n * DAY);
    case "week":
      return isoDate(t.getTime() + 7 * n * DAY);
    case "month":
    case "year": {
      const months = interval === "month" ? n : 12 * n;
      const y = t.getUTCFullYear();
      const m = t.getUTCMonth() + months;
      const day = t.getUTCDate();
      const last = new Date(Date.UTC(y, m + 1, 0)).getUTCDate();
      return isoDate(Date.UTC(y, m, Math.min(day, last)));
    }
  }
}

export function periodFrom(start: string, interval: Interval, count = 1): Period {
  return { start: isoDate(toMs(start)), end: addInterval(start, interval, count) };
}

export function lengthMs(p: Period): number {
  return toMs(p.end) - toMs(p.start);
}

export function days(p: Period): number {
  return Math.round(lengthMs(p) / DAY);
}

export function contains(p: Period, d: string): boolean {
  const t = toMs(d);
  return t >= toMs(p.start) && t < toMs(p.end);
}
