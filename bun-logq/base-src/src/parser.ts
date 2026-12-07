import type { Node, Value } from "./ast.ts";
import { QuerySyntaxError } from "./errors.ts";
import { tokenize, type Op, type Token } from "./lexer.ts";

/**
 * Grammar (precedence: NOT > AND > OR; juxtaposition is AND):
 *
 *   query   := or EOF
 *   or      := and ("OR" and)*
 *   and     := unary (["AND"] unary)*
 *   unary   := ("NOT" | "-") unary | primary
 *   primary := "(" or ")" | field op value | field ":" "*" | value
 *   field   := word glued to the following op, e.g. level:error, http.status>=500
 *   value   := word | string
 */
export function parse(src: string): Node {
  const p = new Parser(tokenize(src));
  if (p.peek().kind === "eof") throw new QuerySyntaxError("empty query", 0);
  const n = p.or();
  const t = p.peek();
  if (t.kind !== "eof") throw new QuerySyntaxError(t.kind === "rparen" ? "unbalanced ')'" : `unexpected '${t.text}'`, t.pos);
  return n;
}

const FIELD_RE = /^[A-Za-z_@][A-Za-z0-9_.@-]*$/;

class Parser {
  private i = 0;
  constructor(private readonly toks: Token[]) {}

  peek(k = 0): Token {
    return this.toks[Math.min(this.i + k, this.toks.length - 1)];
  }
  private take(): Token {
    return this.toks[this.i++];
  }

  or(): Node {
    const parts = [this.and()];
    while (this.peek().kind === "or") {
      this.take();
      parts.push(this.and());
    }
    return parts.length === 1 ? parts[0] : { type: "or", children: parts };
  }

  and(): Node {
    const parts = [this.unary()];
    for (;;) {
      const k = this.peek().kind;
      if (k === "and") {
        this.take();
        parts.push(this.unary());
      } else if (k === "word" || k === "string" || k === "lparen" || k === "not" || k === "minus") {
        parts.push(this.unary());
      } else break;
    }
    return parts.length === 1 ? parts[0] : { type: "and", children: parts };
  }

  unary(): Node {
    const t = this.peek();
    if (t.kind === "not" || t.kind === "minus") {
      this.take();
      return { type: "not", child: this.unary() };
    }
    return this.primary();
  }

  primary(): Node {
    const t = this.take();
    switch (t.kind) {
      case "lparen": {
        const n = this.or();
        const r = this.take();
        if (r.kind !== "rparen") throw new QuerySyntaxError("missing ')'", r.pos);
        return n;
      }
      case "word": {
        const nx = this.peek();
        if (nx.kind === "op" && nx.glued) return this.comparison(t);
        return { type: "text", value: { raw: t.text, quoted: false } };
      }
      case "string":
        return { type: "text", value: { raw: t.text, quoted: true } };
      case "eof":
        throw new QuerySyntaxError("unexpected end of query", t.pos);
      default:
        throw new QuerySyntaxError(`unexpected '${t.text}'`, t.pos);
    }
  }

  private comparison(fieldTok: Token): Node {
    if (!FIELD_RE.test(fieldTok.text)) throw new QuerySyntaxError(`invalid field name '${fieldTok.text}'`, fieldTok.pos);
    const opTok = this.take();
    const op = opTok.text as Op;
    const v = this.take();
    if (v.kind !== "word" && v.kind !== "string") {
      throw new QuerySyntaxError(`missing value after '${fieldTok.text}${op}'`, v.pos);
    }
    if (!v.glued) throw new QuerySyntaxError(`space between '${fieldTok.text}${op}' and its value`, v.pos);
    const value: Value = { raw: v.text, quoted: v.kind === "string" };
    if (op === ":" && !value.quoted && value.raw === "*") return { type: "exists", field: fieldTok.text };
    if ((op === ">" || op === "<" || op === ">=" || op === "<=") && value.quoted) {
      throw new QuerySyntaxError(`'${op}' needs a number or a duration`, v.pos);
    }
    return { type: "cmp", field: fieldTok.text, op, value };
  }
}
