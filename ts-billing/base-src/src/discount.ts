import { allocate, percentOf, type Currency } from "./money";

export type CouponDuration = "once" | "repeating" | "forever";

export interface Coupon {
  id: string;
  percentOff?: number; // 0 < p <= 100
  amountOff?: number; // minor units, needs currency
  currency?: Currency;
  duration: CouponDuration;
  durationInPeriods?: number; // repeating only
  /** restrict to these product ids (default: all lines) */
  appliesTo?: string[];
}

export class CouponError extends Error {}

export function validateCoupon(c: Coupon): void {
  const hasPct = c.percentOff !== undefined;
  const hasAmt = c.amountOff !== undefined;
  if (hasPct === hasAmt) throw new CouponError(`${c.id}: exactly one of percentOff / amountOff`);
  if (hasPct && !(c.percentOff! > 0 && c.percentOff! <= 100)) throw new CouponError(`${c.id}: percentOff must be in (0, 100]`);
  if (hasAmt && (!Number.isInteger(c.amountOff) || c.amountOff! <= 0 || !c.currency)) {
    throw new CouponError(`${c.id}: amountOff must be a positive integer with a currency`);
  }
  if (c.duration === "repeating" && !(Number.isInteger(c.durationInPeriods) && c.durationInPeriods! > 0)) {
    throw new CouponError(`${c.id}: repeating coupons need durationInPeriods`);
  }
}

/** Whether a coupon redeemed at period index 0 still applies at `periodIndex`. */
export function couponActive(c: Coupon, periodIndex: number): boolean {
  switch (c.duration) {
    case "once":
      return periodIndex === 0;
    case "repeating":
      return periodIndex < (c.durationInPeriods ?? 0);
    case "forever":
      return true;
  }
}

export interface DiscountableLine {
  productId: string;
  amount: number;
}

/**
 * Discount per line (negative or zero numbers, same order as `lines`). Percent coupons discount each eligible line
 * by its own percentage (rounded half-up per line); amount coupons are capped at the eligible total and allocated
 * across eligible lines proportionally (largest remainder). Lines with a non-positive amount are not eligible.
 */
export function discountLines(c: Coupon, lines: DiscountableLine[], currency: Currency): number[] {
  validateCoupon(c);
  const neg = (x: number) => (x === 0 ? 0 : -x); // no -0 in invoice data
  const eligible = lines.map((l) => l.amount > 0 && (!c.appliesTo || c.appliesTo.includes(l.productId)));
  if (c.percentOff !== undefined) return lines.map((l, i) => (eligible[i] ? neg(percentOf(l.amount, c.percentOff!)) : 0));
  if (c.currency !== currency) throw new CouponError(`${c.id}: coupon currency ${c.currency} does not match invoice currency ${currency}`);
  const weights = lines.map((l, i) => (eligible[i] ? l.amount : 0));
  const base = weights.reduce((a, b) => a + b, 0);
  const total = Math.min(c.amountOff!, base);
  if (total === 0) return lines.map(() => 0);
  return allocate(total, weights).map(neg);
}
