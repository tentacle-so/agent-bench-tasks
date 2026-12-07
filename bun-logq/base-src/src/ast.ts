import type { Op } from "./lexer.ts";

/** A literal as written: quoted values are always literal; unquoted values may contain glob wildcards (* ?). */
export interface Value {
  raw: string;
  quoted: boolean;
}

export type Node =
  | { type: "and"; children: Node[] }
  | { type: "or"; children: Node[] }
  | { type: "not"; child: Node }
  | { type: "cmp"; field: string; op: Op; value: Value }
  | { type: "exists"; field: string }
  | { type: "text"; value: Value };

export const and = (...children: Node[]): Node => ({ type: "and", children });
export const or = (...children: Node[]): Node => ({ type: "or", children });
export const not = (child: Node): Node => ({ type: "not", child });
export const cmp = (field: string, op: Op, raw: string, quoted = false): Node => ({ type: "cmp", field, op, value: { raw, quoted } });
export const exists = (field: string): Node => ({ type: "exists", field });
export const text = (raw: string, quoted = false): Node => ({ type: "text", value: { raw, quoted } });

/** Fields referenced by a query, sorted and unique. */
export function fieldsOf(n: Node): string[] {
  const s = new Set<string>();
  const walk = (x: Node): void => {
    switch (x.type) {
      case "and":
      case "or":
        x.children.forEach(walk);
        break;
      case "not":
        walk(x.child);
        break;
      case "cmp":
      case "exists":
        s.add(x.field);
        break;
      case "text":
        break;
    }
  };
  walk(n);
  return [...s].sort();
}
