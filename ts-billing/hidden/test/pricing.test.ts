import { Catalog, PriceValidationError, validatePrice, type Price } from "../src/catalog";
import { buildInvoice, type Subscription } from "../src/invoice";
import { computePrice, monthlyEquivalent } from "../src/pricing";
import { renderInvoice } from "../src/render";

// ---- existing behaviour (unchanged) -------------------------------------------------------------------------------
const SEAT: Price = { id: "seat-monthly", productId: "seats", currency: "EUR", scheme: "per_unit", unitAmount: 1200, interval: "month" };
const SUPPORT: Price = { id: "support-monthly", productId: "support", currency: "EUR", scheme: "flat", unitAmount: 9900, interval: "month" };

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

// ---- tiered pricing (the feature) ---------------------------------------------------------------------------------
const API_TIERS = [
  { upTo: 1000, unitAmount: 2 },
  { upTo: 10000, unitAmount: 1, flatAmount: 500 },
  { upTo: null, unitAmount: 0, flatAmount: 2000 },
];
// written without relying on the Price type having tier fields, so this file compiles against any implementation
const P = (x: object): Price => x as unknown as Price;
const API_GRAD = P({ id: "api-grad", productId: "api", currency: "EUR", scheme: "tiered", tiersMode: "graduated", tiers: API_TIERS, interval: "month", usageType: "metered" });
const API_VOL = P({ ...API_GRAD, id: "api-vol", tiersMode: "volume" });
const SEAT_TIERED = P({
  id: "seat-tiered",
  productId: "seats",
  currency: "EUR",
  scheme: "tiered",
  tiersMode: "graduated",
  tiers: [
    { upTo: 5, unitAmount: 1000 },
    { upTo: null, unitAmount: 800 },
  ],
  interval: "month",
});

describe("tiered: graduated", () => {
  test("spans all tiers", () => {
    expect(computePrice(API_GRAD, 12000)).toEqual({
      amount: 13500,
      breakdown: [
        { tier: 1, from: 1, to: 1000, quantity: 1000, unitAmount: 2, flatAmount: 0, amount: 2000 },
        { tier: 2, from: 1001, to: 10000, quantity: 9000, unitAmount: 1, flatAmount: 500, amount: 9500 },
        { tier: 3, from: 10001, to: 12000, quantity: 2000, unitAmount: 0, flatAmount: 2000, amount: 2000 },
      ],
    });
  });

  test("inside the first tier and at boundaries", () => {
    expect(computePrice(API_GRAD, 600)).toEqual({ amount: 1200, breakdown: [{ tier: 1, from: 1, to: 600, quantity: 600, unitAmount: 2, flatAmount: 0, amount: 1200 }] });
    expect(computePrice(API_GRAD, 1000).amount).toBe(2000);
    expect(computePrice(API_GRAD, 1000).breakdown.length).toBe(1);
    const r = computePrice(API_GRAD, 1001);
    expect(r.amount).toBe(2501);
    expect(r.breakdown[1]).toEqual({ tier: 2, from: 1001, to: 1001, quantity: 1, unitAmount: 1, flatAmount: 500, amount: 501 });
  });

  test("flat-only tiers", () => {
    const p = P({ ...API_GRAD, tiers: [{ upTo: 10, flatAmount: 100 }, { upTo: null, flatAmount: 300 }] });
    expect(computePrice(p, 3)).toEqual({ amount: 100, breakdown: [{ tier: 1, from: 1, to: 3, quantity: 3, unitAmount: 0, flatAmount: 100, amount: 100 }] });
    expect(computePrice(p, 11).amount).toBe(400);
  });
});

describe("tiered: volume", () => {
  test("the containing tier prices all units", () => {
    expect(computePrice(API_VOL, 5000)).toEqual({ amount: 5500, breakdown: [{ tier: 2, from: 1, to: 5000, quantity: 5000, unitAmount: 1, flatAmount: 500, amount: 5500 }] });
    expect(computePrice(API_VOL, 12000)).toEqual({ amount: 2000, breakdown: [{ tier: 3, from: 1, to: 12000, quantity: 12000, unitAmount: 0, flatAmount: 2000, amount: 2000 }] });
    expect(computePrice(API_VOL, 1000).breakdown[0]).toMatchObject({ tier: 1 });
    expect(computePrice(API_VOL, 1).amount).toBe(2);
  });
});

describe("tiered: common", () => {
  test("quantity 0 and invalid quantities", () => {
    expect(computePrice(API_GRAD, 0)).toEqual({ amount: 0, breakdown: [] });
    expect(computePrice(API_VOL, 0)).toEqual({ amount: 0, breakdown: [] });
    expect(() => computePrice(API_GRAD, -5)).toThrow(RangeError);
    expect(() => computePrice(API_VOL, 2.5)).toThrow(RangeError);
  });

  test("monthly equivalent", () => {
    const yearly = P({ ...SEAT_TIERED, interval: "year", tiers: [{ upTo: 10, unitAmount: 1200 }, { upTo: null, unitAmount: 600 }] });
    expect(monthlyEquivalent(yearly, 12)).toBe(1100);
  });
});

function code(p: Price): string | undefined {
  try {
    validatePrice(p);
    return undefined;
  } catch (e) {
    expect(e).toBeInstanceOf(PriceValidationError);
    return (e as PriceValidationError).code;
  }
}

describe("tiered: validation", () => {
  const t = (tiers: unknown) => P({ ...API_GRAD, tiers });
  test("valid tiered prices", () => {
    expect(code(API_GRAD)).toBeUndefined();
    expect(code(API_VOL)).toBeUndefined();
    expect(code(t([{ upTo: null, flatAmount: 0 }]))).toBeUndefined();
    expect(() => new Catalog().addProduct({ id: "api", name: "API calls" }).addPrice(API_GRAD)).not.toThrow();
  });

  test.each([
    ["tiers_mode_missing", { ...API_GRAD, tiersMode: undefined }],
    ["tiers_mode_missing", { ...API_GRAD, tiersMode: "stairstep" }],
    ["tiers_empty", t([])],
    ["tiers_empty", t(undefined)],
    ["tiers_not_ascending", t([{ upTo: 10, unitAmount: 1 }, { upTo: 10, unitAmount: 1 }, { upTo: null, unitAmount: 1 }])],
    ["tiers_not_ascending", t([{ upTo: 0, unitAmount: 1 }, { upTo: null, unitAmount: 1 }])],
    ["tiers_not_ascending", t([{ upTo: 2.5, unitAmount: 1 }, { upTo: null, unitAmount: 1 }])],
    ["tiers_last_unbounded", t([{ upTo: 10, unitAmount: 1 }, { upTo: 20, unitAmount: 1 }])],
    ["tiers_last_unbounded", t([{ upTo: null, unitAmount: 1 }, { upTo: 20, unitAmount: 1 }])],
    ["tier_amount_missing", t([{ upTo: 10 }, { upTo: null, unitAmount: 1 }])],
    ["tier_amount_invalid", t([{ upTo: 10, unitAmount: -1 }, { upTo: null, unitAmount: 1 }])],
    ["tier_amount_invalid", t([{ upTo: 10, unitAmount: 1 }, { upTo: null, flatAmount: 1.5 }])],
    ["unit_amount_not_allowed", { ...API_GRAD, unitAmount: 5 }],
    ["tiers_not_allowed", { ...SEAT, tiers: API_TIERS }],
    ["tiers_not_allowed", { ...SEAT, tiersMode: "volume" }],
  ])("%s", (want, price) => {
    expect(code(P(price))).toBe(want);
  });
});

// ---- tiered prices on invoices ------------------------------------------------------------------------------------
function cat(...prices: Price[]): Catalog {
  const c = new Catalog().addProduct({ id: "seats", name: "Team seats" }).addProduct({ id: "api", name: "API calls" });
  for (const p of prices) c.addPrice(p);
  return c;
}
const sub = (over: Partial<Subscription>): Subscription => ({ id: "sub_1", customerId: "cus_acme", currency: "EUR", items: [], periodIndex: 0, ...over });
const VAT = { id: "vat-de", name: "VAT DE 19%", percentage: 19, inclusive: false };

describe("tiered: invoices", () => {
  test("one line per tier, with discount and tax per line", () => {
    const inv = buildInvoice({
      catalog: cat(SEAT_TIERED),
      subscription: sub({ items: [{ id: "i", priceId: "seat-tiered", quantity: 8 }], coupon: { id: "c", percentOff: 10, duration: "once" }, taxRate: VAT }),
      period: { start: "2027-03-01", end: "2027-04-01" },
    });
    expect(inv.lines.map((l) => [l.description, l.quantity, l.unitAmount, l.amount, l.discount, l.tax, l.proration])).toEqual([
      ["Team seats — tier 1 (1–5)", 5, 1000, 5000, -500, 855, false],
      ["Team seats — tier 2 (6–8)", 3, 800, 2400, -240, 410, false],
    ]);
    expect([inv.subtotal, inv.discountTotal, inv.taxTotal, inv.total]).toEqual([7400, -740, 1265, 7925]);
  });

  test("proration is applied per tier line", () => {
    const inv = buildInvoice({
      catalog: cat(SEAT_TIERED),
      subscription: sub({ items: [{ id: "i", priceId: "seat-tiered", quantity: 4 }] }),
      period: { start: "2027-04-01", end: "2027-05-01" },
      changes: [{ itemId: "i", at: "2027-04-21", quantity: 8 }],
    });
    expect(inv.lines.map((l) => [l.description, l.quantity, l.amount, l.proration])).toEqual([
      ["Team seats — tier 1 (1–4)", 4, 4000, false],
      ["Team seats — tier 1 (1–4) (unused time, prorated)", 4, -1333, true],
      ["Team seats — tier 1 (1–5) (remaining time, prorated)", 5, 1667, true],
      ["Team seats — tier 2 (6–8) (remaining time, prorated)", 3, 800, true],
    ]);
    expect(inv.total).toBe(5134);
  });

  test("metered volume price with usage, amount coupon allocated across lines", () => {
    const inv = buildInvoice({
      catalog: cat(SEAT, API_VOL),
      subscription: sub({
        items: [
          { id: "i-seats", priceId: "seat-monthly", quantity: 2 },
          { id: "i-api", priceId: "api-vol" },
        ],
        coupon: { id: "c", amountOff: 1000, currency: "EUR", duration: "forever" },
      }),
      period: { start: "2027-03-01", end: "2027-04-01" },
      usage: [
        { itemId: "i-api", quantity: 3000, timestamp: "2027-03-03T00:00:00Z" },
        { itemId: "i-api", quantity: 2500, timestamp: "2027-03-20T00:00:00Z" },
      ],
    });
    expect(inv.lines.map((l) => [l.description, l.quantity, l.unitAmount, l.amount, l.discount])).toEqual([
      ["Team seats", 2, 1200, 2400, -286],
      ["API calls — tier 2 (1–5500)", 5500, 1, 6000, -714],
    ]);
    expect(inv.total).toBe(7400);
    expect(renderInvoice(inv)).toContain("API calls — tier 2 (1–5500)  5500");
  });

  test("no usage, no lines", () => {
    const inv = buildInvoice({ catalog: cat(API_GRAD), subscription: sub({ items: [{ id: "i-api", priceId: "api-grad" }] }), period: { start: "2027-03-01", end: "2027-04-01" } });
    expect(inv.lines).toEqual([]);
    expect(inv.total).toBe(0);
  });
});
