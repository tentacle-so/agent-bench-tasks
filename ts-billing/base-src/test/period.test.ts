import { addInterval, contains, days, periodFrom } from "../src/period";
import { fractionBetween, remainingDays, remainingFraction } from "../src/proration";
import { aggregateUsage, type UsageRecord } from "../src/usage";

describe("periods", () => {
  test("month arithmetic clamps", () => {
    expect(addInterval("2027-01-31", "month")).toBe("2027-02-28");
    expect(addInterval("2028-01-31", "month")).toBe("2028-02-29");
    expect(addInterval("2027-03-15", "year", 2)).toBe("2029-03-15");
    expect(addInterval("2027-03-15", "week")).toBe("2027-03-22");
    expect(periodFrom("2027-03-01", "month")).toEqual({ start: "2027-03-01", end: "2027-04-01" });
  });

  test("days and contains", () => {
    const p = { start: "2027-02-01", end: "2027-03-01" };
    expect(days(p)).toBe(28);
    expect(contains(p, "2027-02-01")).toBe(true);
    expect(contains(p, "2027-03-01")).toBe(false);
  });
});

describe("proration", () => {
  const p = { start: "2027-04-01", end: "2027-05-01" }; // 30 days
  test("remaining fraction", () => {
    expect(remainingFraction(p, "2027-04-16")).toBeCloseTo(0.5, 10);
    expect(remainingFraction(p, "2027-03-20")).toBe(1);
    expect(remainingFraction(p, "2027-05-02")).toBe(0);
    expect(fractionBetween(p, "2027-04-01", "2027-04-04")).toBeCloseTo(0.1, 10);
    expect(remainingDays(p, "2027-04-21")).toBe(10);
  });
});

describe("usage", () => {
  const p = { start: "2027-03-01", end: "2027-04-01" };
  const rs: UsageRecord[] = [
    { itemId: "i1", quantity: 5, timestamp: "2027-03-02T10:00:00Z" },
    { itemId: "i1", quantity: 7, timestamp: "2027-03-05T10:00:00Z" },
    { itemId: "i1", quantity: 3, timestamp: "2027-03-04T10:00:00Z", action: "set" },
    { itemId: "i1", quantity: 100, timestamp: "2027-04-01T00:00:00Z" },
    { itemId: "i2", quantity: 1, timestamp: "2027-03-03T00:00:00Z" },
  ];
  test("aggregations", () => {
    expect(aggregateUsage(rs, "i1", p, "sum")).toBe(10); // 5, set 3, +7
    expect(aggregateUsage(rs, "i1", p, "max")).toBe(7);
    expect(aggregateUsage(rs, "i1", p, "last")).toBe(7);
    expect(aggregateUsage(rs, "nope", p)).toBe(0);
    expect(() => aggregateUsage([{ itemId: "x", quantity: 1.5, timestamp: "2027-03-02" }], "x", p)).toThrow(RangeError);
  });
});
