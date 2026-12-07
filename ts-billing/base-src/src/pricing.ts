import type { Price } from "./catalog";

/** One charged component of a price for a quantity. */
export interface BreakdownEntry {
  quantity: number;
  unitAmount: number;
  amount: number;
}

export interface PriceResult {
  amount: number;
  breakdown: BreakdownEntry[];
}

function assertQuantity(q: number): void {
  if (!Number.isInteger(q) || q < 0) throw new RangeError(`quantity must be a non-negative integer, got ${q}`);
}

/** Amount of a price for one period at a quantity. */
export function computePrice(price: Price, quantity: number): PriceResult {
  assertQuantity(quantity);
  switch (price.scheme) {
    case "per_unit": {
      const unit = price.unitAmount ?? 0;
      if (quantity === 0) return { amount: 0, breakdown: [] };
      return { amount: quantity * unit, breakdown: [{ quantity, unitAmount: unit, amount: quantity * unit }] };
    }
    case "flat": {
      if (quantity > 1) throw new RangeError(`flat price ${price.id} takes quantity 0 or 1, got ${quantity}`);
      const unit = price.unitAmount ?? 0;
      if (quantity === 0) return { amount: 0, breakdown: [] };
      return { amount: unit, breakdown: [{ quantity: 1, unitAmount: unit, amount: unit }] };
    }
    default:
      throw new Error(`unsupported billing scheme ${String((price as Price).scheme)}`);
  }
}

/** Monthly-equivalent amount of a price at a quantity (for MRR reports), rounded half-up. */
export function monthlyEquivalent(price: Price, quantity: number): number {
  const { amount } = computePrice(price, quantity);
  const n = price.intervalCount ?? 1;
  const perMonth: Record<Price["interval"], number> = { day: 30, week: 52 / 12, month: 1, year: 1 / 12 };
  return Math.round((amount * perMonth[price.interval]) / n);
}
