import type { Node, Value } from "./ast.ts";

const BARE_RE = /^[^\s"():=!<>]+$/;
const KEYWORDS = new Set(["AND", "OR", "NOT"]);

/** Format a value so that parsing it again gives the same value (quoted values stay quoted). */
export function formatValue(v: Value): string {
  const needsQuotes = v.quoted || !BARE_RE.test(v.raw) || KEYWORDS.has(v.raw);
  if (!needsQuotes) return v.raw;
  return '"' + v.raw.replace(/"/g, '\\"') + '"';
}

const PREC: Record<Node["type"], number> = { or: 1, and: 2, not: 3, cmp: 4, exists: 4, text: 4 };

/**
 * Canonical text of a query: explicit AND/OR, NOT instead of '-', parentheses only where precedence needs them.
 * Saved searches are stored in this form, and `parse(format(n))` must give back `n`.
 */
export function format(n: Node, parentPrec = 0): string {
  let s: string;
  switch (n.type) {
    case "or":
      s = n.children.map((c) => format(c, PREC.or)).join(" OR ");
      break;
    case "and":
      s = n.children.map((c) => format(c, PREC.and)).join(" AND ");
      break;
    case "not":
      s = "NOT " + format(n.child, PREC.not);
      break;
    case "cmp":
      s = n.field + n.op + formatValue(n.value);
      break;
    case "exists":
      s = n.field + ":*";
      break;
    case "text":
      s = formatValue(n.value);
      break;
  }
  // wrap lower-precedence children, and AND/OR directly inside the same operator: (a OR b) OR c stays distinct from
  // a OR b OR c, so the round trip gives back the same tree
  const wrap = PREC[n.type] < parentPrec || (PREC[n.type] === parentPrec && (n.type === "and" || n.type === "or"));
  return wrap ? `(${s})` : s;
}
