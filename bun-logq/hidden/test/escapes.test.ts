import { afterEach, describe, expect, test } from "bun:test";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { cmp, text, type Node } from "../src/ast.ts";
import { main, type Io } from "../src/cli.ts";
import { QuerySyntaxError } from "../src/errors.ts";
import { evaluate } from "../src/eval.ts";
import { format } from "../src/format.ts";
import { tokenize } from "../src/lexer.ts";
import { parse } from "../src/parser.ts";
import { SavedStore } from "../src/saved.ts";

// Query texts are written with String.raw: what you read is exactly what the user types.
const R = String.raw;

describe("backslashes inside quoted strings", () => {
  test("value ending with an escaped backslash", () => {
    expect(parse(R`path:"C:\\Logs\\"`)).toEqual(cmp("path", ":", "C:\\Logs\\", true));
    expect(parse(R`path:"C:\\Logs\\" level:error`)).toEqual({
      type: "and",
      children: [cmp("path", ":", "C:\\Logs\\", true), cmp("level", ":", "error")],
    });
  });

  test("strings made of escapes", () => {
    expect(tokenize(R`"\\"`)[0].text).toBe("\\");
    expect(tokenize(R`"\\\\"`)[0].text).toBe("\\\\");
    expect(tokenize(R`"a\\\"b"`)[0].text).toBe('a\\"b');
    expect(tokenize(R`"\""`)[0].text).toBe('"');
  });

  test("two strings after each other", () => {
    const t = tokenize(R`"a\\" "b"`);
    expect(t.map((x) => [x.kind, x.text])).toEqual([["string", "a\\"], ["string", "b"], ["eof", ""]]);
  });

  test("single backslashes are still literal", () => {
    expect(tokenize(R`"C:\logs\app.log"`)[0].text).toBe("C:\\logs\\app.log");
    expect(tokenize(R`"\d+"`)[0].text).toBe("\\d+");
  });

  test("a quote preceded by one backslash is still escaped", () => {
    for (const q of [R`msg:"abc\"`, R`"\\\"`, R`x "oops\"`]) {
      expect(() => tokenize(q)).toThrow(QuerySyntaxError);
    }
    try {
      tokenize(R`level:error msg:"abc\"`);
      throw new Error("no error");
    } catch (e) {
      expect(e).toBeInstanceOf(QuerySyntaxError);
      expect((e as QuerySyntaxError).pos).toBe(16);
      expect((e as Error).message).toBe("unterminated string at 16");
    }
  });
});

const TRICKY = ["C:\\Logs\\", "\\\\fileserver\\logs", 'a"b', 'a\\"b', "\\", "\\\\", 'end\\"', '"', "x\\y\\z", "\\*", " \\ ", 'say "hi" \\'];

function rng(seed: number) {
  let s = seed >>> 0;
  return () => {
    s = (s * 1664525 + 1013904223) >>> 0;
    return s / 2 ** 32;
  };
}

describe("format round trip", () => {
  test("tricky values (comparison and free text)", () => {
    for (const v of TRICKY) {
      for (const n of [cmp("path", ":", v, true), cmp("path", "=", v, true), text(v, true)] as Node[]) {
        const q = format(n);
        expect(parse(q)).toEqual(n);
      }
    }
  });

  test("random values", () => {
    const next = rng(42);
    const alphabet = ["a", "\\", '"', " ", ":", "*", "b"];
    for (let i = 0; i < 600; i++) {
      let v = "";
      const len = Math.floor(next() * 9);
      for (let j = 0; j < len; j++) v += alphabet[Math.floor(next() * alphabet.length)];
      const n: Node = { type: "and", children: [cmp("f", ":", v, true), text(v, true)] };
      expect(parse(format(n))).toEqual(n);
    }
  });

  test("format output of plain values is unchanged", () => {
    expect(format(parse('level:error AND service:"api gateway"'))).toBe('level:error AND service:"api gateway"');
    expect(format(parse(R`msg:"say \"hi\""`))).toBe(R`msg:"say \"hi\""`);
  });
});

const dirs: string[] = [];
afterEach(() => {
  for (const d of dirs.splice(0)) rmSync(d, { recursive: true, force: true });
});
const tmpFile = () => {
  const d = mkdtempSync(join(tmpdir(), "logq-esc-"));
  dirs.push(d);
  return join(d, "saved.json");
};

describe("saved searches with backslashes", () => {
  const unc = { share: "\\\\fileserver\\logs", path: "C:\\Logs\\" };

  test("UNC path still matches after save and reload", () => {
    const f = tmpFile();
    const typed = R`share:"\\\\fileserver\\logs"`;
    expect(evaluate(parse(typed), unc)).toBe(true);
    new SavedStore(f).save("unc", typed);
    const reloaded = new SavedStore(f).load("unc");
    expect(reloaded).toEqual(parse(typed));
    expect(evaluate(reloaded, unc)).toBe(true);
  });

  test("folder path ending with a backslash can be saved and run", async () => {
    const env = { LOGQ_SAVED: tmpFile() };
    const out: string[] = [];
    const err: string[] = [];
    const io: Io = { stdin: async () => JSON.stringify(unc) + "\n" + JSON.stringify({ path: "C:\\Other\\" }), out: (s) => out.push(s), err: (s) => err.push(s), env };
    expect(await main(["saved", "add", "logsdir", R`path:"C:\\Logs\\"`], io)).toBe(0);
    expect(err).toEqual([]);
    out.length = 0;
    expect(await main(["saved", "run", "logsdir"], io)).toBe(0);
    expect(out).toEqual([JSON.stringify(unc)]);
  });

  test("explain output parses back to the same query", async () => {
    const out: string[] = [];
    const io: Io = { stdin: async () => "", out: (s) => out.push(s), err: () => {}, env: {} };
    const q = R`share:"\\\\fileserver\\logs" OR path:"C:\\Logs\\"`;
    expect(await main(["--explain", q], io)).toBe(0);
    expect(parse(out[0])).toEqual(parse(q));
  });
});
