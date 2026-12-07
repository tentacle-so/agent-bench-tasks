import { describe, expect, test } from "bun:test";
import { and, cmp, exists, fieldsOf, not, or, text } from "../src/ast.ts";
import { parse } from "../src/parser.ts";

describe("parse", () => {
  test("comparison and free text", () => {
    expect(parse("level:error")).toEqual(cmp("level", ":", "error"));
    expect(parse('service:"api gateway"')).toEqual(cmp("service", ":", "api gateway", true));
    expect(parse("timeout")).toEqual(text("timeout"));
    expect(parse('"connection reset"')).toEqual(text("connection reset", true));
  });

  test("implicit and explicit AND, OR precedence", () => {
    expect(parse("a:1 b:2")).toEqual(and(cmp("a", ":", "1"), cmp("b", ":", "2")));
    expect(parse("a:1 AND b:2 OR c:3")).toEqual(or(and(cmp("a", ":", "1"), cmp("b", ":", "2")), cmp("c", ":", "3")));
    expect(parse("a:1 AND (b:2 OR c:3)")).toEqual(and(cmp("a", ":", "1"), or(cmp("b", ":", "2"), cmp("c", ":", "3"))));
  });

  test("negation", () => {
    expect(parse("-path:/health*")).toEqual(not(cmp("path", ":", "/health*")));
    expect(parse("NOT NOT x")).toEqual(not(not(text("x"))));
    expect(parse("NOT (a OR b)")).toEqual(not(or(text("a"), text("b"))));
  });

  test("exists", () => {
    expect(parse("trace_id:*")).toEqual(exists("trace_id"));
    expect(parse('trace_id:"*"')).toEqual(cmp("trace_id", ":", "*", true));
  });

  test("numeric comparisons", () => {
    expect(parse("latency>250ms")).toEqual(cmp("latency", ">", "250ms"));
    expect(parse("http.status>=500")).toEqual(cmp("http.status", ">=", "500"));
  });

  test("errors", () => {
    const bad: Array<[string, string]> = [
      ["", "empty query"],
      ["a:1 )", "unbalanced ')'"],
      ["(a:1", "missing ')'"],
      ["level:", "missing value after 'level:'"],
      ["level: error", "space between 'level:' and its value"],
      ['latency>"5s"', "'>' needs a number or a duration"],
      ["9lives:1", "invalid field name '9lives'"],
      ["a AND", "unexpected end of query"],
      ["OR a", "unexpected 'OR'"],
    ];
    for (const [q, msg] of bad) expect(() => parse(q)).toThrow(msg);
  });

  test("fieldsOf", () => {
    expect(fieldsOf(parse("b:1 a:2 OR (NOT c:* d) b>3"))).toEqual(["a", "b", "c"]);
  });
});
