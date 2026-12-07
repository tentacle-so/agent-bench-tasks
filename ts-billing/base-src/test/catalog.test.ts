import { Catalog, PriceValidationError, validatePrice, type Price } from "../src/catalog";
import { SEAT } from "./fixtures";

function code(p: Price): string | undefined {
  try {
    validatePrice(p);
    return undefined;
  } catch (e) {
    expect(e).toBeInstanceOf(PriceValidationError);
    return (e as PriceValidationError).code;
  }
}

describe("validatePrice", () => {
  test("valid prices", () => {
    expect(code(SEAT)).toBeUndefined();
    expect(code({ ...SEAT, scheme: "flat", intervalCount: 3 })).toBeUndefined();
    expect(code({ ...SEAT, usageType: "metered", aggregation: "last" })).toBeUndefined();
  });

  test("error codes", () => {
    expect(code({ ...SEAT, id: "" })).toBe("id_missing");
    expect(code({ ...SEAT, currency: "XXX" as never })).toBe("currency_invalid");
    expect(code({ ...SEAT, scheme: "stairs" as never })).toBe("scheme_invalid");
    expect(code({ ...SEAT, unitAmount: undefined })).toBe("unit_amount_missing");
    expect(code({ ...SEAT, unitAmount: 12.5 })).toBe("unit_amount_invalid");
    expect(code({ ...SEAT, unitAmount: -1 })).toBe("unit_amount_invalid");
    expect(code({ ...SEAT, interval: "decade" as never })).toBe("interval_invalid");
    expect(code({ ...SEAT, intervalCount: 0 })).toBe("interval_invalid");
    expect(code({ ...SEAT, aggregation: "sum" })).toBe("aggregation_not_allowed");
  });

  test("error message carries the code", () => {
    expect(() => validatePrice({ ...SEAT, unitAmount: -1 })).toThrow(/^unit_amount_invalid: /);
  });
});

describe("Catalog", () => {
  test("products and prices", () => {
    const c = new Catalog().addProduct({ id: "seats", name: "Seats" }).addPrice(SEAT).addPrice({ ...SEAT, id: "seat-yearly", interval: "year", unitAmount: 12000 });
    expect(c.product("seats").active).toBe(true);
    expect(c.pricesOf("seats").map((p) => p.id)).toEqual(["seat-monthly", "seat-yearly"]);
    expect(() => c.addPrice(SEAT)).toThrow("duplicate price");
    expect(() => c.addPrice({ ...SEAT, id: "x", productId: "nope" })).toThrow("unknown product");
    expect(() => c.price("nope")).toThrow("unknown price");
  });
});
