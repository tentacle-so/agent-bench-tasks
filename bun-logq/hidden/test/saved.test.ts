import { afterEach, describe, expect, test } from "bun:test";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { main, type Io } from "../src/cli.ts";
import { evaluate } from "../src/eval.ts";
import { SavedSearchError, SavedStore } from "../src/saved.ts";

const dirs: string[] = [];
const tmpFile = () => {
  const d = mkdtempSync(join(tmpdir(), "logq-"));
  dirs.push(d);
  return join(d, "saved.json");
};
afterEach(() => {
  for (const d of dirs.splice(0)) rmSync(d, { recursive: true, force: true });
});

describe("SavedStore", () => {
  test("save canonicalises and persists", () => {
    const f = tmpFile();
    const s = new SavedStore(f);
    const e = s.save("errors", "level:error -path:/health*", { tags: ["ops", "ops"], now: new Date("2027-01-01T00:00:00Z") });
    expect(e).toEqual({ name: "errors", query: "level:error AND NOT path:/health*", createdAt: "2027-01-01T00:00:00.000Z", tags: ["ops"] });
    const again = new SavedStore(f);
    expect(again.get("errors")?.query).toBe("level:error AND NOT path:/health*");
    expect(evaluate(again.load("errors"), { level: "error", path: "/api" })).toBe(true);
  });

  test("names, duplicates and removal", () => {
    const s = new SavedStore();
    expect(() => s.save("Bad Name", "a")).toThrow(SavedSearchError);
    s.save("a", "x");
    expect(() => s.save("a", "y")).toThrow("already exists");
    s.save("a", "y", { overwrite: true });
    expect(s.get("a")?.query).toBe("y");
    expect(s.remove("a")).toBe(true);
    expect(s.remove("a")).toBe(false);
    expect(() => s.load("a")).toThrow("no saved search");
  });

  test("list by tag", () => {
    const s = new SavedStore();
    s.save("b", "x", { tags: ["t"] });
    s.save("a", "y", { tags: ["t"] });
    s.save("c", "z");
    expect(s.list("t").map((x) => x.name)).toEqual(["a", "b"]);
    expect(s.list().length).toBe(3);
  });
});

function fakeIo(stdin = "", env: Record<string, string> = {}) {
  const out: string[] = [];
  const err: string[] = [];
  const io: Io = { stdin: async () => stdin, out: (s) => out.push(s), err: (s) => err.push(s), env };
  return { io, out, err };
}

describe("cli", () => {
  const logs = ['{"level":"error","msg":"boom"}', '{"level":"info","msg":"ok"}', "garbage", '{"level":"ERROR","msg":"again"}'].join("\n");

  test("filter, count, explain", async () => {
    let f = fakeIo(logs);
    expect(await main(["level:error"], f.io)).toBe(0);
    expect(f.out).toEqual(['{"level":"error","msg":"boom"}', '{"level":"ERROR","msg":"again"}']);
    expect(f.err).toEqual(["logq: line 3: not JSON, skipped"]);
    f = fakeIo(logs);
    await main(["--count", "level:debug"], f.io);
    expect(f.out).toEqual(["0"]);
    f = fakeIo();
    await main(["--explain", "a b OR c"], f.io);
    expect(f.out).toEqual(["a AND b OR c"]);
  });

  test("count-by, summary and why", async () => {
    const input = ['{"level":"error","svc":"a","ms":10}', '{"level":"error","svc":"b","ms":30}', '{"level":"info","svc":"a","ms":5}'].join("\n");
    let f = fakeIo(input);
    expect(await main(["--count-by", "svc", "level:error"], f.io)).toBe(0);
    expect(f.out).toEqual(["1\ta", "1\tb"]);
    f = fakeIo(input);
    await main(["--summary", "ms", "level:error"], f.io);
    expect(f.out).toEqual(["ms: count=2 min=10 p50=10 p90=30 p99=30 max=30 mean=20"]);
    f = fakeIo('{"level":"info"}');
    await main(["--why", "level:error OR level:info"], f.io);
    expect(f.out).toEqual(["✓ level:error OR level:info\n  ✗ level:error\n  ✓ level:info"]);
  });

  test("time window flags", async () => {
    const input = ['{"ts":"2027-04-01T10:00:00Z","level":"error"}', '{"ts":"2027-04-01T11:00:00Z","level":"error"}'].join("\n");
    let f = fakeIo(input);
    await main(["--count", "--since", "2027-04-01T10:30:00Z", "level:error"], f.io);
    expect(f.out).toEqual(["1"]);
    f = fakeIo(input);
    expect(await main(["--since", "tomorrowish", "x"], f.io)).toBe(2);
    expect(f.err[0]).toStartWith("logq: invalid time 'tomorrowish'");
  });

  test("syntax errors exit 2", async () => {
    const f = fakeIo();
    expect(await main(['msg:"x'], f.io)).toBe(2);
    expect(f.err[0]).toBe("logq: unterminated string at 4");
  });

  test("saved searches", async () => {
    const env = { LOGQ_SAVED: tmpFile() };
    let f = fakeIo("", env);
    expect(await main(["saved", "add", "errs", "level:error", "--tag", "ops"], f.io)).toBe(0);
    f = fakeIo("", env);
    await main(["saved", "show", "errs"], f.io);
    expect(f.out).toEqual(["errs: level:error"]);
    f = fakeIo(logs, env);
    expect(await main(["saved", "run", "errs"], f.io)).toBe(0);
    expect(f.out.length).toBe(2);
  });
});
