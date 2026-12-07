import { describe, expect, test } from "bun:test";
import { QuerySyntaxError } from "../src/errors.ts";
import { tokenize } from "../src/lexer.ts";

const kinds = (q: string) => tokenize(q).map((t) => t.kind);
const texts = (q: string) => tokenize(q).map((t) => t.text);

describe("tokenize", () => {
  test("fields, operators and keywords", () => {
    expect(kinds("level:error AND http.status>=500")).toEqual(["word", "op", "word", "and", "word", "op", "word", "eof"]);
    expect(texts("a!=b c<=1 d<2")).toEqual(["a", "!=", "b", "c", "<=", "1", "d", "<", "2", ""]);
  });

  test("keywords are upper case only", () => {
    expect(kinds("a and b")).toEqual(["word", "word", "word", "eof"]);
    expect(kinds("NOT a OR b")).toEqual(["not", "word", "or", "word", "eof"]);
  });

  test("minus negates only at the start of a term", () => {
    expect(kinds("-path:/health")).toEqual(["minus", "word", "op", "word", "eof"]);
    expect(kinds("(-a)")).toEqual(["lparen", "minus", "word", "rparen", "eof"]);
    expect(texts("delta:-5")).toEqual(["delta", ":", "-5", ""]);
    expect(texts("a-b")).toEqual(["a-b", ""]);
  });

  test("glued flag", () => {
    const t = tokenize("level: error");
    expect(t[1].glued).toBe(true);
    expect(t[2].glued).toBe(false);
  });

  test("quoted strings and escapes", () => {
    expect(texts('msg:"disk full"')).toEqual(["msg", ":", "disk full", ""]);
    expect(texts('msg:"say \\"hi\\""')).toEqual(["msg", ":", 'say "hi"', ""]);
    expect(texts('path:"C:\\logs\\app.log"')).toEqual(["path", ":", "C:\\logs\\app.log", ""]);
    expect(texts('path:"C:\\\\logs\\\\app.log"')).toEqual(["path", ":", "C:\\logs\\app.log", ""]);
    expect(texts('""')).toEqual(["", ""]);
  });

  test("errors", () => {
    expect(() => tokenize('msg:"oops')).toThrow(QuerySyntaxError);
    expect(() => tokenize("a ! b")).toThrow("unexpected '!' at 2");
    try {
      tokenize('x "abc');
    } catch (e) {
      expect((e as QuerySyntaxError).pos).toBe(2);
    }
  });
});
