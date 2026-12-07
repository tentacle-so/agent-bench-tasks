import { parseDuration } from "./duration.ts";
import { getField, type LogRecord } from "./eval.ts";

/** A half-open time window [from, to) in epoch milliseconds; either side may be open. */
export interface TimeWindow {
  from?: number;
  to?: number;
}

export class TimeWindowError extends Error {}

/**
 * Parse a time bound: an ISO-8601 timestamp, a date (YYYY-MM-DD, UTC midnight), epoch milliseconds, or a duration
 * relative to `now` ("15m" = 15 minutes ago, "now" = now).
 */
export function parseTimeBound(s: string, now: number): number {
  const t = s.trim();
  if (t === "now") return now;
  if (/^\d{4}-\d{2}-\d{2}$/.test(t)) return Date.parse(t + "T00:00:00Z");
  if (/^\d{12,}$/.test(t)) return Number(t);
  const rel = parseDuration(t);
  if (rel !== null) return now - rel;
  const abs = Date.parse(t);
  if (!Number.isNaN(abs) && /\d{4}-\d{2}-\d{2}T/.test(t)) return abs;
  throw new TimeWindowError(`invalid time '${s}' (want ISO time, YYYY-MM-DD, epoch ms or a duration like 15m)`);
}

export function makeWindow(since: string | undefined, until: string | undefined, now = Date.now()): TimeWindow {
  const w: TimeWindow = {};
  if (since !== undefined) w.from = parseTimeBound(since, now);
  if (until !== undefined) w.to = parseTimeBound(until, now);
  if (w.from !== undefined && w.to !== undefined && w.from >= w.to) throw new TimeWindowError("--since must be before --until");
  return w;
}

/** The record's timestamp (ISO string or epoch ms in `field`), or null. */
export function recordTime(rec: LogRecord, field = "ts"): number | null {
  const v = getField(rec, field);
  if (typeof v === "number") return v;
  if (typeof v === "string") {
    const t = Date.parse(v);
    return Number.isNaN(t) ? null : t;
  }
  return null;
}

/** Records without a timestamp are outside any bounded window, inside an unbounded one. */
export function inWindow(rec: LogRecord, w: TimeWindow, field = "ts"): boolean {
  if (w.from === undefined && w.to === undefined) return true;
  const t = recordTime(rec, field);
  if (t === null) return false;
  return (w.from === undefined || t >= w.from) && (w.to === undefined || t < w.to);
}
