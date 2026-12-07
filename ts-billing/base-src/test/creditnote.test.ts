import { CreditNoteError, creditAmount, creditLines } from "../src/creditnote";
import { buildInvoice } from "../src/invoice";
import { previewRenewals, upcomingPeriods } from "../src/schedule";
import { catalog, MARCH, SEAT, SUPPORT, subscription, VAT_DE } from "./fixtures";

const cat = catalog(SEAT, SUPPORT);
const inv = buildInvoice({
  catalog: cat,
  subscription: subscription({
    items: [
      { id: "i-seats", priceId: "seat-monthly", quantity: 5 },
      { id: "i-support", priceId: "support-monthly" },
    ],
    coupon: { id: "c", percentOff: 10, duration: "once" },
    taxRate: VAT_DE,
  }),
  period: MARCH,
});

describe("credit notes", () => {
  test("full line and partial line", () => {
    const cn = creditLines(inv, [{ lineIndex: 1 }, { lineIndex: 0, amount: 1000 }], "order_change");
    expect(cn.lines).toEqual([
      { lineIndex: 1, description: "Premium support", amount: 8910, tax: 1693 },
      { lineIndex: 0, description: "Team seats", amount: 1000, tax: 190 },
    ]);
    expect([cn.subtotal, cn.tax, cn.total]).toEqual([9910, 1883, 11793]);
  });

  test("earlier credit notes reduce what is creditable", () => {
    const first = creditLines(inv, [{ lineIndex: 0, amount: 5000 }], "order_change");
    expect(() => creditLines(inv, [{ lineIndex: 0, amount: 401 }], "order_change", [first])).toThrow("only 400 left");
    const second = creditLines(inv, [{ lineIndex: 0 }], "order_change", [first]);
    expect(second.lines[0].amount).toBe(400);
  });

  test("errors", () => {
    expect(() => creditLines(inv, [{ lineIndex: 9 }], "duplicate")).toThrow(CreditNoteError);
    expect(() => creditLines(inv, [{ lineIndex: 0, amount: 0 }], "duplicate")).toThrow("positive integer");
    expect(() => creditLines(inv, [], "duplicate")).toThrow("at least one line");
  });

  test("amount spread over lines", () => {
    const cn = creditAmount(inv, 1000, "product_unsatisfactory");
    expect(cn.lines.map((l) => [l.lineIndex, l.amount])).toEqual([
      [0, 377],
      [1, 623],
    ]);
    expect(() => creditAmount(inv, 999999, "duplicate")).toThrow("left to credit");
  });
});

describe("schedule", () => {
  test("periods are anchored, not chained", () => {
    expect(upcomingPeriods("2027-01-31", "month", 1, 3)).toEqual([
      { start: "2027-01-31", end: "2027-02-28" },
      { start: "2027-02-28", end: "2027-03-31" },
      { start: "2027-03-31", end: "2027-04-30" },
    ]);
  });

  test("renewal previews apply coupon durations", () => {
    const sub = subscription({ items: [{ id: "i", priceId: "seat-monthly", quantity: 2 }], coupon: { id: "r", percentOff: 50, duration: "repeating", durationInPeriods: 2 } });
    expect(previewRenewals(cat, sub, "2027-03-01", 3).map((i) => i.total)).toEqual([1200, 1200, 2400]);
  });

  test("mixed intervals are rejected", () => {
    const c = catalog(SEAT, { ...SUPPORT, id: "support-yearly", interval: "year" });
    const sub = subscription({ items: [{ id: "a", priceId: "seat-monthly" }, { id: "b", priceId: "support-yearly" }] });
    expect(() => previewRenewals(c, sub, "2027-03-01", 1)).toThrow("different billing intervals");
  });
});
