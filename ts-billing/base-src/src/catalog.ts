import { assertMinor, isCurrency, type Currency } from "./money";

export type Interval = "day" | "week" | "month" | "year";
export type BillingScheme = "per_unit" | "flat";
export type UsageType = "licensed" | "metered";
export type UsageAggregation = "sum" | "max" | "last";

export interface Product {
  id: string;
  name: string;
  taxCode?: string;
  active?: boolean;
}

/**
 * A price of a product.
 *  - per_unit: quantity × unitAmount
 *  - flat:     unitAmount once per period, whatever the quantity (quantity must be 0 or 1)
 * Licensed prices are billed in advance with the item's quantity; metered prices are billed in arrears with the
 * aggregated usage of the period as quantity.
 */
export interface Price {
  id: string;
  productId: string;
  currency: Currency;
  scheme: BillingScheme;
  unitAmount?: number;
  interval: Interval;
  intervalCount?: number; // default 1
  usageType?: UsageType; // default licensed
  aggregation?: UsageAggregation; // metered only, default sum
  nickname?: string;
}

export type PriceErrorCode =
  | "id_missing"
  | "currency_invalid"
  | "scheme_invalid"
  | "unit_amount_missing"
  | "unit_amount_invalid"
  | "interval_invalid"
  | "aggregation_not_allowed";

export class PriceValidationError extends Error {
  constructor(
    public readonly code: string,
    message: string,
  ) {
    super(`${code}: ${message}`);
    this.name = "PriceValidationError";
  }
}

const INTERVALS: Interval[] = ["day", "week", "month", "year"];

/** Throws PriceValidationError (with a stable `code`) for an invalid price. */
export function validatePrice(p: Price): void {
  const fail = (code: PriceErrorCode, msg: string): never => {
    throw new PriceValidationError(code, msg);
  };
  if (!p.id || !p.productId) fail("id_missing", "price needs id and productId");
  if (!isCurrency(p.currency)) fail("currency_invalid", `unsupported currency ${p.currency}`);
  if (p.scheme !== "per_unit" && p.scheme !== "flat") fail("scheme_invalid", `unknown billing scheme ${String(p.scheme)}`);
  if (p.unitAmount === undefined) fail("unit_amount_missing", `${p.scheme} price needs unitAmount`);
  if (!Number.isInteger(p.unitAmount) || (p.unitAmount as number) < 0) fail("unit_amount_invalid", "unitAmount must be a non-negative integer");
  if (!INTERVALS.includes(p.interval)) fail("interval_invalid", `unknown interval ${p.interval}`);
  if (p.intervalCount !== undefined && (!Number.isInteger(p.intervalCount) || p.intervalCount < 1 || p.intervalCount > 36)) {
    fail("interval_invalid", "intervalCount must be an integer between 1 and 36");
  }
  if (p.aggregation !== undefined && p.usageType !== "metered") fail("aggregation_not_allowed", "aggregation is only for metered prices");
}

/** In-memory catalog of products and prices. */
export class Catalog {
  private products = new Map<string, Product>();
  private prices = new Map<string, Price>();

  addProduct(p: Product): this {
    if (this.products.has(p.id)) throw new Error(`duplicate product ${p.id}`);
    this.products.set(p.id, { active: true, ...p });
    return this;
  }

  addPrice(p: Price): this {
    validatePrice(p);
    if (!this.products.has(p.productId)) throw new Error(`price ${p.id}: unknown product ${p.productId}`);
    if (this.prices.has(p.id)) throw new Error(`duplicate price ${p.id}`);
    this.prices.set(p.id, p);
    return this;
  }

  product(id: string): Product {
    const p = this.products.get(id);
    if (!p) throw new Error(`unknown product ${id}`);
    return p;
  }

  price(id: string): Price {
    const p = this.prices.get(id);
    if (!p) throw new Error(`unknown price ${id}`);
    return p;
  }

  pricesOf(productId: string): Price[] {
    return [...this.prices.values()].filter((p) => p.productId === productId).sort((a, b) => a.id.localeCompare(b.id));
  }
}

/** Number of minor units for display only; amounts are validated as integers. */
export function checkAmount(n: number): void {
  assertMinor(n);
}
