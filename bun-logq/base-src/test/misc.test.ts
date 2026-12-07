import { describe, expect, test } from "bun:test";
import { formatDuration, parseDuration, parseNumeric } from "../src/duration.ts";
import { globMatch } from "../src/glob.ts";

describe("durations", () => {
  test("parse", () => {
    expect(parseDuration("250ms")).toBe(250);
    expect(parseDuration("1.5s")).toBe(1500);
    expect(parseDuration("1m30s")).toBe(90_000);
    expect(parseDuration("2h")).toBe(7_200_000);
    expect(parseDuration("500us")).toBe(0.5);
    expect(parseDuration("5")).toBeNull();
    expect(parseDuration("5 s")).toBeNull();
    expect(parseDuration("")).toBeNull();
    expect(parseNumeric("-3.5")).toBe(-3.5);
    expect(parseNumeric("abc")).toBeNull();
  });

  test("format", () => {
    expect(formatDuration(90_000)).toBe("90s");
    expect(formatDuration(120_000)).toBe("2m");
    expect(formatDuration(3_600_000)).toBe("1h");
    expect(formatDuration(1500)).toBe("1500ms");
  });
});

describe("glob", () => {
  test("wildcards and literals", () => {
    expect(globMatch("/api/*", "/api/v1/x")).toBe(true);
    expect(globMatch("a?c", "ABC")).toBe(true);
    expect(globMatch("a.c", "abc")).toBe(false);
    expect(globMatch("C:\\logs\\*", "C:\\logs\\app.log")).toBe(true);
    expect(globMatch("(x)", "(x)")).toBe(true);
    expect(globMatch("*", "")).toBe(true);
  });
});
