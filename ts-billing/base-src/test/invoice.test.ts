import type { Coupon } from "../src/discount";
import { CouponError, couponActive, discountLines } from "../src/discount";
import { buildInvoice } from "../src/invoice";
import { renderInvoice } from "../src/render";
import { taxLine } from "../src/tax";
import { catalog, MARCH, SEAT, STORAGE, SUPPORT, subscription, VAT_CH_INCL, VAT_DE } from "./fixtures";

describe("taxes", () => {
  test("exclusive and inclusive", () => {
    expect(taxLine(1000, VAT_DE)).toEqual({ net: 1000, tax: 190, gross: 1190 });
    expect(taxLine(1081, VAT_CH_INCL)).toEqual({ net: 1000, tax: 81, gross: 1081 });
  });
});

describe("discounts", () => {
  const lines = [
    { productId: "seats", amount: 3600 },
    { productId: "support", amount: 9900 },
    { productId: "seats", amount: -400 },
  ];
  test("percent per line", () => {
    expect(discountLines({ id: "c", percentOff: 10, duration: "once" }, lines, "EUR")).toEqual([-360, -990, 0]);
    expect(discountLines({ id: "c", percentOff: 25, duration: "once", appliesTo: ["seats"] }, lines, "EUR")).toEqual([-900, 0, 0]);
  });
  test("amount allocated and capped", () => {
    expect(discountLines({ id: "c", amountOff: 1000, currency: "EUR", duration: "once" }, lines, "EUR")).toEqual([-267, -733, 0]);
    expect(discountLines({ id: "c", amountOff: 99999, currency: "EUR", duration: "once", appliesTo: ["seats"] }, lines, "EUR")).toEqual([-3600, 0, 0]);
    expect(() => discountLines({ id: "c", amountOff: 10, currency: "USD", duration: "once" }, lines, "EUR")).toThrow(CouponError);
  });
  test("durations", () => {
    const rep: Coupon = { id: "r", percentOff: 5, duration: "repeating", durationInPeriods: 3 };
    expect([0, 1, 2, 3].map((i) => couponActive(rep, i))).toEqual([true, true, true, false]);
    expect(couponActive({ id: "o", percentOff: 5, duration: "once" }, 1)).toBe(false);
    expect(() => discountLines({ id: "bad", duration: "once" } as Coupon, lines, "EUR")).toThrow("exactly one");
  });
});

describe("buildInvoice", () => {
  const cat = catalog(SEAT, SUPPORT, STORAGE);

  test("licensed + flat + metered with coupon and VAT", () => {
    const inv = buildInvoice({
      catalog: cat,
      subscription: subscription({
        items: [
          { id: "i-seats", priceId: "seat-monthly", quantity: 5 },
          { id: "i-support", priceId: "support-monthly" },
          { id: "i-storage", priceId: "storage-metered" },
        ],
        coupon: { id: "launch", percentOff: 10, duration: "once" },
        taxRate: VAT_DE,
      }),
      period: MARCH,
      usage: [
        { itemId: "i-storage", quantity: 120, timestamp: "2027-03-10T00:00:00Z" },
        { itemId: "i-storage", quantity: 80, timestamp: "2027-03-20T00:00:00Z" },
      ],
    });
    expect(inv.lines.map((l) => [l.description, l.quantity, l.unitAmount, l.amount, l.discount, l.tax])).toEqual([
      ["Team seats", 5, 1200, 6000, -600, 1026],
      ["Premium support", 1, 9900, 9900, -990, 1693],
      ["Storage (GB)", 120, 15, 1800, -180, 308],
    ]);
    expect([inv.subtotal, inv.discountTotal, inv.taxTotal, inv.total]).toEqual([17700, -1770, 3027, 18957]);
    expect(inv.taxSummary).toEqual([{ rateId: "vat-de", name: "VAT DE 19%", net: 15930, tax: 3027 }]);
  });

  test("mid-period quantity change is prorated", () => {
    const inv = buildInvoice({
      catalog: cat,
      subscription: subscription({ items: [{ id: "i-seats", priceId: "seat-monthly", quantity: 2 }] }),
      period: { start: "2027-04-01", end: "2027-05-01" },
      changes: [{ itemId: "i-seats", at: "2027-04-21", quantity: 5 }],
    });
    expect(inv.lines.map((l) => [l.description, l.quantity, l.amount, l.proration])).toEqual([
      ["Team seats", 2, 2400, false],
      ["Team seats (unused time, prorated)", 2, -800, true],
      ["Team seats (remaining time, prorated)", 5, 2000, true],
    ]);
    expect(inv.total).toBe(3600);
  });

  test("inclusive tax does not change the total", () => {
    const inv = buildInvoice({
      catalog: cat,
      subscription: subscription({ items: [{ id: "i", priceId: "seat-monthly", quantity: 1 }], taxRate: VAT_CH_INCL }),
      period: MARCH,
    });
    expect([inv.subtotal, inv.taxTotal, inv.total]).toEqual([1200, 90, 1200]);
  });

  test("currency mismatch", () => {
    const c = catalog(SEAT, { ...SEAT, id: "seat-usd", currency: "USD" });
    expect(() => buildInvoice({ catalog: c, subscription: subscription({ items: [{ id: "i", priceId: "seat-usd" }] }), period: MARCH })).toThrow("differs from EUR");
  });

  test("render", () => {
    const inv = buildInvoice({
      catalog: cat,
      subscription: subscription({ items: [{ id: "i", priceId: "seat-monthly", quantity: 3 }], taxRate: VAT_DE, coupon: { id: "x", amountOff: 600, currency: "EUR", duration: "forever" } }),
      period: MARCH,
    });
    expect(renderInvoice(inv)).toBe(
      [
        "Invoice for cus_acme — subscription sub_1",
        "Period 2027-03-01 to 2027-04-01",
        "",
        "Description  Qty       Unit     Amount",
        "-----------  ---  ---------  ---------",
        "Team seats     3  EUR 12.00  EUR 36.00",
        "",
        "Subtotal                     EUR 36.00",
        "Discount                     -EUR 6.00",
        "VAT DE 19%                    EUR 5.70",
        "Total                        EUR 35.70",
        "",
      ].join("\n"),
    );
  });
});
