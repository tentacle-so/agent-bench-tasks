import type { Node, Value } from "./ast.ts";
import { parseNumeric } from "./duration.ts";
import { globMatch, hasWildcard } from "./glob.ts";

export type LogRecord = Record<string, unknown>;

export interface EvalOptions {
  /** fields searched by free-text terms (default: msg, message) */
  textFields?: string[];
}

/** Read a dotted path (`http.status`); a literal key containing dots wins over the nested path. */
export function getField(rec: LogRecord, path: string): unknown {
  if (path in rec) return rec[path];
  let cur: unknown = rec;
  for (const part of path.split(".")) {
    if (cur === null || typeof cur !== "object") return undefined;
    cur = (cur as Record<string, unknown>)[part];
  }
  return cur;
}

function asText(v: unknown): string | null {
  if (v === null || v === undefined) return null;
  if (typeof v === "string") return v;
  if (typeof v === "number" || typeof v === "boolean") return String(v);
  return null;
}

function asNumber(v: unknown): number | null {
  if (typeof v === "number") return v;
  if (typeof v === "string") return parseNumeric(v.trim());
  return null;
}

/** `field:value`: glob (unquoted with * or ?), numeric equality when both sides are numeric, else case-insensitive. */
function looseMatch(actual: unknown, v: Value): boolean {
  if (Array.isArray(actual)) return actual.some((a) => looseMatch(a, v));
  const s = asText(actual);
  if (s === null) return false;
  if (!v.quoted && hasWildcard(v.raw)) return globMatch(v.raw, s);
  const a = asNumber(actual);
  const b = v.quoted ? null : parseNumeric(v.raw);
  if (a !== null && b !== null) return a === b;
  return s.toLowerCase() === v.raw.toLowerCase();
}

function strictEqual(actual: unknown, v: Value): boolean {
  if (Array.isArray(actual)) return actual.some((a) => strictEqual(a, v));
  const s = asText(actual);
  return s !== null && s === v.raw;
}

function compare(actual: unknown, op: ">" | "<" | ">=" | "<=", v: Value): boolean {
  const a = asNumber(actual);
  const b = parseNumeric(v.raw);
  if (a === null || b === null) return false;
  switch (op) {
    case ">":
      return a > b;
    case "<":
      return a < b;
    case ">=":
      return a >= b;
    case "<=":
      return a <= b;
  }
}

function textMatch(rec: LogRecord, v: Value, fields: string[]): boolean {
  const needle = v.raw.toLowerCase();
  const glob = !v.quoted && hasWildcard(v.raw);
  for (const f of fields) {
    const s = asText(getField(rec, f));
    if (s === null) continue;
    if (glob ? globMatch(`*${v.raw}*`, s) : s.toLowerCase().includes(needle)) return true;
  }
  return false;
}

export function evaluate(n: Node, rec: LogRecord, opt: EvalOptions = {}): boolean {
  const fields = opt.textFields ?? ["msg", "message"];
  const ev = (x: Node): boolean => {
    switch (x.type) {
      case "and":
        return x.children.every(ev);
      case "or":
        return x.children.some(ev);
      case "not":
        return !ev(x.child);
      case "exists": {
        const v = getField(rec, x.field);
        return v !== undefined && v !== null;
      }
      case "text":
        return textMatch(rec, x.value, fields);
      case "cmp": {
        const actual = getField(rec, x.field);
        switch (x.op) {
          case ":":
            return looseMatch(actual, x.value);
          case "=":
            return strictEqual(actual, x.value);
          case "!=":
            return actual !== undefined && !strictEqual(actual, x.value);
          default:
            return compare(actual, x.op, x.value);
        }
      }
    }
  };
  return ev(n);
}

/** Compile once, evaluate many times. */
export function compile(n: Node, opt: EvalOptions = {}): (rec: LogRecord) => boolean {
  return (rec) => evaluate(n, rec, opt);
}
