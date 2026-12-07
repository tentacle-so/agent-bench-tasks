import { computePrice, monthlyEquivalent } from "../src/pricing";
import { SEAT, SUPPORT } from "./fixtures";

describe("computePrice", () => {
  test("per unit", () => {
    expect(computePrice(SEAT, 3)).toEqual({ amount: 3600, breakdown: [{ quantity: 3, unitAmount: 1200, amount: 3600 }] });
    expect(computePrice(SEAT, 0)).toEqual({ amount: 0, breakdown: [] });
  });

  test("flat", () => {
    expect(computePrice(SUPPORT, 1)).toEqual({ amount: 9900, breakdown: [{ quantity: 1, unitAmount: 9900, amount: 9900 }] });
    expect(computePrice(SUPPORT, 0).amount).toBe(0);
    expect(() => computePrice(SUPPORT, 2)).toThrow(RangeError);
  });

  test("quantity must be a non-negative integer", () => {
    expect(() => computePrice(SEAT, -1)).toThrow(RangeError);
    expect(() => computePrice(SEAT, 1.5)).toThrow(RangeError);
  });
});

describe("monthlyEquivalent", () => {
  test("intervals", () => {
    expect(monthlyEquivalent(SEAT, 2)).toBe(2400);
    expect(monthlyEquivalent({ ...SEAT, interval: "year", unitAmount: 12000 }, 1)).toBe(1000);
    expect(monthlyEquivalent({ ...SEAT, intervalCount: 3 }, 1)).toBe(400);
    expect(monthlyEquivalent({ ...SEAT, interval: "week", unitAmount: 300 }, 1)).toBe(1300);
  });
});
