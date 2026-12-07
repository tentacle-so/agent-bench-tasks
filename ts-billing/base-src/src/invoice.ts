import type { Catalog, Price, Product } from "./catalog";
import { couponActive, discountLines, type Coupon } from "./discount";
import { scale, type Currency } from "./money";
import { contains, type Period } from "./period";
import { computePrice, type BreakdownEntry } from "./pricing";
import { remainingFraction } from "./proration";
import { summarizeTaxes, taxLine, type TaxRate } from "./tax";
import { aggregateUsage, type UsageRecord } from "./usage";

export interface SubscriptionItem {
  id: string;
  priceId: string;
  quantity?: number; // licensed prices; default 1
}

export interface Subscription {
  id: string;
  customerId: string;
  currency: Currency;
  items: SubscriptionItem[];
  /** how many periods were invoiced before this one (coupon durations count from 0) */
  periodIndex: number;
  coupon?: Coupon;
  taxRate?: TaxRate;
}

/** A licensed item's quantity changed at `at` (inside the period). */
export interface QuantityChange {
  itemId: string;
  at: string;
  quantity: number;
}

export interface InvoiceLine {
  description: string;
  itemId: string;
  priceId: string;
  productId: string;
  quantity: number;
  unitAmount: number;
  amount: number; // before discount
  discount: number; // <= 0
  tax: number;
  proration: boolean;
}

export interface Invoice {
  subscriptionId: string;
  customerId: string;
  currency: Currency;
  period: Period;
  lines: InvoiceLine[];
  subtotal: number;
  discountTotal: number;
  taxTotal: number;
  total: number;
  taxSummary: Array<{ rateId: string; name: string; net: number; tax: number }>;
}

export interface InvoiceInput {
  catalog: Catalog;
  subscription: Subscription;
  period: Period;
  usage?: UsageRecord[];
  changes?: QuantityChange[];
}

type DraftLine = Omit<InvoiceLine, "discount" | "tax">;

/** Description of an invoice line for one breakdown entry of a price. */
function describe(product: Product, _price: Price, _entry: BreakdownEntry, suffix = ""): string {
  return product.name + suffix;
}

function linesFor(item: SubscriptionItem, price: Price, product: Product, quantity: number, factor = 1, suffix = ""): DraftLine[] {
  const { breakdown } = computePrice(price, quantity);
  const proration = factor !== 1;
  return breakdown.map((e) => ({
    description: describe(product, price, e, suffix),
    itemId: item.id,
    priceId: price.id,
    productId: product.id,
    quantity: e.quantity,
    unitAmount: e.unitAmount,
    amount: proration ? Math.sign(factor) * scale(e.amount, Math.abs(factor)) : e.amount,
    proration,
  }));
}

/**
 * Build the invoice of one subscription period.
 *  - licensed items: billed in advance at their quantity; quantity changes inside the period add a credit for the
 *    unused time at the old quantity and a charge for the remaining time at the new quantity (prorated by time,
 *    each line rounded half-up);
 *  - metered items: billed with the aggregated usage of the period;
 *  - the coupon (if active for this period) discounts the lines; the tax rate is applied to each discounted line.
 */
export function buildInvoice(input: InvoiceInput): Invoice {
  const { catalog, subscription: sub, period } = input;
  const drafts: DraftLine[] = [];
  for (const item of sub.items) {
    const price = catalog.price(item.priceId);
    const product = catalog.product(price.productId);
    if (price.currency !== sub.currency) throw new Error(`item ${item.id}: price currency ${price.currency} differs from ${sub.currency}`);
    if (price.usageType === "metered") {
      const qty = aggregateUsage(input.usage ?? [], item.id, period, price.aggregation ?? "sum");
      drafts.push(...linesFor(item, price, product, qty));
      continue;
    }
    let qty = item.quantity ?? 1;
    drafts.push(...linesFor(item, price, product, qty));
    const changes = (input.changes ?? []).filter((c) => c.itemId === item.id && contains(period, c.at)).sort((a, b) => a.at.localeCompare(b.at));
    for (const ch of changes) {
      const f = remainingFraction(period, ch.at);
      drafts.push(...linesFor(item, price, product, qty, -f, " (unused time, prorated)"));
      drafts.push(...linesFor(item, price, product, ch.quantity, f, " (remaining time, prorated)"));
      qty = ch.quantity;
    }
  }

  const coupon = sub.coupon && couponActive(sub.coupon, sub.periodIndex) ? sub.coupon : undefined;
  const discounts = coupon ? discountLines(coupon, drafts, sub.currency) : drafts.map(() => 0);
  const taxEntries: Array<{ rate: TaxRate; result: ReturnType<typeof taxLine> }> = [];
  const lines: InvoiceLine[] = drafts.map((d, i) => {
    let tax = 0;
    if (sub.taxRate) {
      const result = taxLine(d.amount + discounts[i], sub.taxRate);
      taxEntries.push({ rate: sub.taxRate, result });
      tax = result.tax;
    }
    return { ...d, discount: discounts[i], tax };
  });
  const subtotal = lines.reduce((a, l) => a + l.amount, 0);
  const discountTotal = lines.reduce((a, l) => a + l.discount, 0);
  const taxTotal = lines.reduce((a, l) => a + l.tax, 0);
  const exclusiveTax = sub.taxRate && !sub.taxRate.inclusive ? taxTotal : 0;
  return {
    subscriptionId: sub.id,
    customerId: sub.customerId,
    currency: sub.currency,
    period,
    lines,
    subtotal,
    discountTotal,
    taxTotal,
    total: subtotal + discountTotal + exclusiveTax,
    taxSummary: summarizeTaxes(taxEntries).map((t) => ({ rateId: t.rate.id, name: t.rate.name, net: t.net, tax: t.tax })),
  };
}
