import { describe, expect, test } from "bun:test";
import { format, formatValue } from "../src/format.ts";
import { parse } from "../src/parser.ts";

describe("format", () => {
  test("canonical form", () => {
    expect(format(parse("level:error service:api"))).toBe("level:error AND service:api");
    expect(format(parse("-path:/health* status>=500"))).toBe("NOT path:/health* AND status>=500");
    expect(format(parse("a OR b c"))).toBe("a OR b AND c");
    expect(format(parse("(a OR b) c"))).toBe("(a OR b) AND c");
    expect(format(parse("NOT (a b)"))).toBe("NOT (a AND b)");
    expect(format(parse("trace:*"))).toBe("trace:*");
  });

  test("quoting", () => {
    expect(formatValue({ raw: "api gateway", quoted: false })).toBe('"api gateway"');
    expect(formatValue({ raw: "plain", quoted: true })).toBe('"plain"');
    expect(formatValue({ raw: "OR", quoted: false })).toBe('"OR"');
    expect(formatValue({ raw: 'say "hi"', quoted: true })).toBe('"say \\"hi\\""');
    expect(formatValue({ raw: "", quoted: true })).toBe('""');
  });

  test("round trip", () => {
    const qs = [
      'level:error AND service:"api gateway"',
      "(a OR b) OR c",
      "a OR (b OR c)",
      "NOT NOT x",
      'msg:"say \\"hi\\"" OR latency>1m30s',
      'path:"C:\\logs\\app.log"',
      "delta:-5 -x",
    ];
    for (const q of qs) {
      const n = parse(q);
      expect(parse(format(n))).toEqual(n);
    }
  });
});
