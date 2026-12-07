import { parseNumeric } from "./duration.ts";
import { getField, type LogRecord } from "./eval.ts";

/** Count records per value of a field (missing values are counted under "(none)"), most frequent first. */
export function countBy(records: Iterable<LogRecord>, field: string, top = 10): Array<[string, number]> {
  const counts = new Map<string, number>();
  for (const r of records) {
    const v = getField(r, field);
    const keys = Array.isArray(v) ? v.map(String) : [v === undefined || v === null ? "(none)" : String(v)];
    for (const k of keys) counts.set(k, (counts.get(k) ?? 0) + 1);
  }
  return [...counts.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).slice(0, top);
}

export interface NumericSummary {
  count: number;
  min: number;
  max: number;
  mean: number;
  p50: number;
  p90: number;
  p99: number;
}

/** Nearest-rank percentile of sorted values (p in 0..100). */
export function percentile(sorted: number[], p: number): number {
  if (sorted.length === 0) return NaN;
  const rank = Math.ceil((p / 100) * sorted.length);
  return sorted[Math.min(sorted.length, Math.max(1, rank)) - 1];
}

/** Summary of a numeric (or duration, in ms) field; records without a numeric value are skipped. */
export function summarize(records: Iterable<LogRecord>, field: string): NumericSummary | null {
  const xs: number[] = [];
  for (const r of records) {
    const v = getField(r, field);
    const n = typeof v === "number" ? v : typeof v === "string" ? parseNumeric(v.trim()) : null;
    if (n !== null && Number.isFinite(n)) xs.push(n);
  }
  if (!xs.length) return null;
  xs.sort((a, b) => a - b);
  const sum = xs.reduce((a, b) => a + b, 0);
  return {
    count: xs.length,
    min: xs[0],
    max: xs[xs.length - 1],
    mean: sum / xs.length,
    p50: percentile(xs, 50),
    p90: percentile(xs, 90),
    p99: percentile(xs, 99),
  };
}

/** Records per time bucket of `bucketMs`, keyed by the bucket start (ISO), using the `ts` field (or `field`). */
export function histogram(records: Iterable<LogRecord>, bucketMs: number, field = "ts"): Array<[string, number]> {
  if (bucketMs <= 0) throw new RangeError("bucket must be > 0");
  const counts = new Map<number, number>();
  for (const r of records) {
    const v = getField(r, field);
    const t = typeof v === "number" ? v : typeof v === "string" ? Date.parse(v) : NaN;
    if (Number.isNaN(t)) continue;
    const b = Math.floor(t / bucketMs) * bucketMs;
    counts.set(b, (counts.get(b) ?? 0) + 1);
  }
  return [...counts.entries()].sort((a, b) => a[0] - b[0]).map(([b, n]) => [new Date(b).toISOString(), n]);
}

/** Render a NumericSummary on one line. */
export function formatSummary(field: string, s: NumericSummary): string {
  const f = (x: number) => (Number.isInteger(x) ? String(x) : x.toFixed(2));
  return `${field}: count=${s.count} min=${f(s.min)} p50=${f(s.p50)} p90=${f(s.p90)} p99=${f(s.p99)} max=${f(s.max)} mean=${f(s.mean)}`;
}
