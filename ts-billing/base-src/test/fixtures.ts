import { Catalog, type Price } from "../src/catalog";
import type { Subscription } from "../src/invoice";
import type { TaxRate } from "../src/tax";

export const VAT_DE: TaxRate = { id: "vat-de", name: "VAT DE 19%", percentage: 19, inclusive: false };
export const VAT_CH_INCL: TaxRate = { id: "vat-ch", name: "MWST 8.1% (incl.)", percentage: 8.1, inclusive: true };

export function catalog(...prices: Price[]): Catalog {
  const c = new Catalog()
    .addProduct({ id: "seats", name: "Team seats" })
    .addProduct({ id: "api", name: "API calls" })
    .addProduct({ id: "support", name: "Premium support" })
    .addProduct({ id: "storage", name: "Storage (GB)" });
  for (const p of prices) c.addPrice(p);
  return c;
}

export const SEAT: Price = { id: "seat-monthly", productId: "seats", currency: "EUR", scheme: "per_unit", unitAmount: 1200, interval: "month" };
export const SUPPORT: Price = { id: "support-monthly", productId: "support", currency: "EUR", scheme: "flat", unitAmount: 9900, interval: "month" };
export const STORAGE: Price = {
  id: "storage-metered",
  productId: "storage",
  currency: "EUR",
  scheme: "per_unit",
  unitAmount: 15,
  interval: "month",
  usageType: "metered",
  aggregation: "max",
};

export function subscription(over: Partial<Subscription> = {}): Subscription {
  return { id: "sub_1", customerId: "cus_acme", currency: "EUR", items: [], periodIndex: 0, ...over };
}

export const MARCH = { start: "2027-03-01", end: "2027-04-01" };
