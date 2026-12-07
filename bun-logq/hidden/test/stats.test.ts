import { describe, expect, test } from "bun:test";
import { parse } from "../src/parser.ts";
import { countBy, formatSummary, histogram, percentile, summarize } from "../src/stats.ts";
import { renderWhy, why } from "../src/why.ts";

const recs = [
  { ts: "2027-04-01T10:00:05Z", level: "info", latency: 40, tags: ["a"] },
  { ts: "2027-04-01T10:00:50Z", level: "error", latency: "1.5s", tags: ["a", "b"] },
  { ts: "2027-04-01T10:01:10Z", level: "info", latency: 60 },
  { ts: "bad", level: "info", latency: "n/a" },
  { level: "warn" },
];

describe("stats", () => {
  test("countBy", () => {
    expect(countBy(recs, "level")).toEqual([["info", 3], ["error", 1], ["warn", 1]]);
    expect(countBy(recs, "tags", 2)).toEqual([["(none)", 3], ["a", 2]]);
  });

  test("percentile (nearest rank)", () => {
    const xs = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10];
    expect(percentile(xs, 50)).toBe(5);
    expect(percentile(xs, 90)).toBe(9);
    expect(percentile(xs, 99)).toBe(10);
    expect(percentile(xs, 0)).toBe(1);
    expect(percentile([], 50)).toBeNaN();
  });

  test("summarize numbers and durations", () => {
    const s = summarize(recs, "latency")!;
    expect(s).toEqual({ count: 3, min: 40, max: 1500, mean: 1600 / 3, p50: 60, p90: 1500, p99: 1500 });
    expect(formatSummary("latency", s)).toBe("latency: count=3 min=40 p50=60 p90=1500 p99=1500 max=1500 mean=533.33");
    expect(summarize(recs, "nope")).toBeNull();
  });

  test("histogram per minute", () => {
    expect(histogram(recs, 60_000)).toEqual([["2027-04-01T10:00:00.000Z", 2], ["2027-04-01T10:01:00.000Z", 1]]);
    expect(() => histogram(recs, 0)).toThrow(RangeError);
  });
});

describe("why", () => {
  test("explains each node", () => {
    const lines = why(parse("level:error AND (latency>1s OR NOT tags:b)"), recs[1]);
    expect(renderWhy(lines)).toBe(
      ["✓ level:error AND (latency>1s OR NOT tags:b)", "  ✓ level:error", "  ✓ latency>1s OR NOT tags:b", "    ✓ latency>1s", "    ✗ NOT tags:b", "      ✓ tags:b"].join("\n"),
    );
  });
});
