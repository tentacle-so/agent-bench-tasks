import type { Node } from "./ast.ts";
import { evaluate, type EvalOptions, type LogRecord } from "./eval.ts";
import { format } from "./format.ts";

/** One line of an explanation: a sub-query, whether it held for the record, and its depth in the tree. */
export interface WhyLine {
  depth: number;
  query: string;
  result: boolean;
}

/**
 * Explain the evaluation of a query against one record, node by node (pre-order). Used by `logq --why` to answer
 * "why did (or didn't) this line match?".
 */
export function why(n: Node, rec: LogRecord, opt: EvalOptions = {}): WhyLine[] {
  const out: WhyLine[] = [];
  const walk = (x: Node, depth: number) => {
    out.push({ depth, query: format(x), result: evaluate(x, rec, opt) });
    if (x.type === "and" || x.type === "or") x.children.forEach((c) => walk(c, depth + 1));
    else if (x.type === "not") walk(x.child, depth + 1);
  };
  walk(n, 0);
  return out;
}

export function renderWhy(lines: WhyLine[]): string {
  return lines.map((l) => `${"  ".repeat(l.depth)}${l.result ? "✓" : "✗"} ${l.query}`).join("\n");
}
