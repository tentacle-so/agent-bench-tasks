/** Durations: a number with a unit (ns, us, ms, s, m, h), possibly compound ("1m30s"). Returned in milliseconds. */
const UNITS: Record<string, number> = { ns: 1e-6, us: 1e-3, "µs": 1e-3, ms: 1, s: 1000, m: 60_000, h: 3_600_000 };
const PART = /(\d+(?:\.\d+)?)(ns|us|µs|ms|s|m|h)/y;

export function parseDuration(s: string): number | null {
  if (!s) return null;
  let total = 0;
  let i = 0;
  let parts = 0;
  while (i < s.length) {
    PART.lastIndex = i;
    const m = PART.exec(s);
    if (!m) return null;
    total += parseFloat(m[1]) * UNITS[m[2]];
    i = PART.lastIndex;
    parts++;
  }
  return parts ? total : null;
}

/** A number, or a duration in ms; null when neither. */
export function parseNumeric(s: string): number | null {
  if (/^-?\d+(\.\d+)?$/.test(s)) return parseFloat(s);
  return parseDuration(s);
}

export function formatDuration(ms: number): string {
  if (ms >= 3_600_000 && ms % 3_600_000 === 0) return `${ms / 3_600_000}h`;
  if (ms >= 60_000 && ms % 60_000 === 0) return `${ms / 60_000}m`;
  if (ms >= 1000 && ms % 1000 === 0) return `${ms / 1000}s`;
  return `${ms}ms`;
}
