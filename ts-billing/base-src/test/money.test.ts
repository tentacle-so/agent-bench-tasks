import { allocate, formatMoney, parseMajor, percentOf, roundHalfUp, scale } from "../src/money";

describe("money", () => {
  test("roundHalfUp rounds half away from zero", () => {
    expect(roundHalfUp(2.5)).toBe(3);
    expect(roundHalfUp(-2.5)).toBe(-3);
    expect(roundHalfUp(2.4999)).toBe(2);
    expect(roundHalfUp(-0.4)).toBe(0);
    expect(Object.is(roundHalfUp(-0.4), -0)).toBe(false);
  });

  test("scale and percentOf", () => {
    expect(scale(1000, 0.3333)).toBe(333);
    expect(scale(1, 0.5)).toBe(1);
    expect(percentOf(1999, 19)).toBe(380);
    expect(() => scale(1.5, 2)).toThrow(RangeError);
  });

  test("allocate keeps the total", () => {
    expect(allocate(100, [1, 1, 1])).toEqual([34, 33, 33]);
    expect(allocate(-100, [1, 1, 1])).toEqual([-34, -33, -33]);
    expect(allocate(10, [0, 0])).toEqual([10, 0]);
    expect(allocate(7, [5000, 2000, 3000])).toEqual([4, 1, 2]);
    expect(allocate(5, [])).toEqual([]);
  });

  test("format and parse", () => {
    expect(formatMoney(123450, "EUR")).toBe("EUR 1,234.50");
    expect(formatMoney(1200, "JPY")).toBe("JPY 1,200");
    expect(formatMoney(125, "KWD")).toBe("KWD 0.125");
    expect(formatMoney(-300, "USD")).toBe("-USD 3.00");
    expect(parseMajor("12.3", "EUR")).toBe(1230);
    expect(parseMajor("-0.125", "KWD")).toBe(-125);
    expect(parseMajor("1200", "JPY")).toBe(1200);
    expect(() => parseMajor("1.234", "EUR")).toThrow("more than 2 decimals");
    expect(() => parseMajor("1,2", "EUR")).toThrow("invalid amount");
  });
});
