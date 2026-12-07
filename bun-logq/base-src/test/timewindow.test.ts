import { describe, expect, test } from "bun:test";
import { inWindow, makeWindow, parseTimeBound, recordTime, TimeWindowError } from "../src/timewindow.ts";

const now = Date.parse("2027-04-01T12:00:00Z");

describe("time window", () => {
  test("bounds", () => {
    expect(parseTimeBound("15m", now)).toBe(now - 900_000);
    expect(parseTimeBound("now", now)).toBe(now);
    expect(parseTimeBound("2027-04-01", now)).toBe(Date.parse("2027-04-01T00:00:00Z"));
    expect(parseTimeBound("2027-04-01T11:30:00Z", now)).toBe(now - 1_800_000);
    expect(parseTimeBound("1806494400000", now)).toBe(1806494400000);
    expect(() => parseTimeBound("yesterday", now)).toThrow(TimeWindowError);
    expect(() => parseTimeBound("April 1", now)).toThrow(TimeWindowError);
  });

  test("window", () => {
    const w = makeWindow("1h", "30m", now);
    expect(inWindow({ ts: "2027-04-01T11:15:00Z" }, w)).toBe(true);
    expect(inWindow({ ts: "2027-04-01T11:30:00Z" }, w)).toBe(false); // half-open
    expect(inWindow({ ts: "2027-04-01T10:59:59Z" }, w)).toBe(false);
    expect(inWindow({ msg: "no ts" }, w)).toBe(false);
    expect(inWindow({ msg: "no ts" }, {})).toBe(true);
    expect(() => makeWindow("10m", "1h", now)).toThrow("--since must be before --until");
  });

  test("record time", () => {
    expect(recordTime({ ts: 5 })).toBe(5);
    expect(recordTime({ time: "2027-04-01T00:00:00Z" }, "time")).toBe(Date.parse("2027-04-01T00:00:00Z"));
    expect(recordTime({ ts: "garbage" })).toBeNull();
  });
});
