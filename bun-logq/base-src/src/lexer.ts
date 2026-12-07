import { QuerySyntaxError } from "./errors.ts";

export type TokenKind = "word" | "string" | "op" | "lparen" | "rparen" | "and" | "or" | "not" | "minus" | "eof";

export interface Token {
  kind: TokenKind;
  text: string; // for strings: the value with escapes resolved
  pos: number;
  /** true when no whitespace separates this token from the previous one */
  glued: boolean;
}

export const OPERATORS = [">=", "<=", "!=", ":", "=", ">", "<"] as const;
export type Op = (typeof OPERATORS)[number];

const KEYWORDS: Record<string, TokenKind> = { AND: "and", OR: "or", NOT: "not" };
const SPECIAL = new Set(['"', "(", ")", ":", "=", "!", ">", "<"]);

function isSpace(c: string): boolean {
  return c === " " || c === "\t" || c === "\n" || c === "\r";
}

/**
 * Resolve the escapes of a quoted string body: `\"` is a quote and `\\` a backslash; any other backslash is kept
 * literally (so Windows paths such as C:\logs\app.log can be written with single backslashes).
 */
export function unescapeString(body: string): string {
  return body.replace(/\\(["\\])/g, "$1");
}

/** Split a query into tokens. Keywords are case-sensitive (upper case); `-` directly before a term negates it. */
export function tokenize(src: string): Token[] {
  const out: Token[] = [];
  let i = 0;
  let lastEnd = -1;
  const push = (kind: TokenKind, text: string, pos: number, end: number) => {
    out.push({ kind, text, pos, glued: pos === lastEnd });
    lastEnd = end;
  };
  while (i < src.length) {
    const c = src[i];
    if (isSpace(c)) {
      i++;
      continue;
    }
    if (c === "(" || c === ")") {
      push(c === "(" ? "lparen" : "rparen", c, i, i + 1);
      i++;
      continue;
    }
    if (c === '"') {
      let j = i + 1;
      while (j < src.length && !(src[j] === '"' && src[j - 1] !== "\\")) j++;
      if (j >= src.length) throw new QuerySyntaxError("unterminated string", i);
      push("string", unescapeString(src.slice(i + 1, j)), i, j + 1);
      i = j + 1;
      continue;
    }
    const op = OPERATORS.find((o) => src.startsWith(o, i));
    if (op) {
      push("op", op, i, i + op.length);
      i += op.length;
      continue;
    }
    if (c === "!") throw new QuerySyntaxError("unexpected '!'", i);
    if (c === "-" && i + 1 < src.length && !isSpace(src[i + 1]) && (i === 0 || isSpace(src[i - 1]) || src[i - 1] === "(")) {
      push("minus", "-", i, i + 1);
      i++;
      continue;
    }
    let j = i;
    while (j < src.length && !isSpace(src[j]) && !SPECIAL.has(src[j])) j++;
    const word = src.slice(i, j);
    push(KEYWORDS[word] ?? "word", word, i, j);
    i = j;
  }
  out.push({ kind: "eof", text: "", pos: src.length, glued: false });
  return out;
}
