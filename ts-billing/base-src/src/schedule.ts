import type { Catalog, Interval } from "./catalog";
import { buildInvoice, type Invoice, type Subscription } from "./invoice";
import { addInterval, type Period } from "./period";

/** The billing cadence of a subscription: all its prices must share interval and intervalCount. */
export function cadence(catalog: Catalog, sub: Subscription): { interval: Interval; count: number } {
  let found: { interval: Interval; count: number } | undefined;
  for (const item of sub.items) {
    const p = catalog.price(item.priceId);
    const c = { interval: p.interval, count: p.intervalCount ?? 1 };
    if (found && (found.interval !== c.interval || found.count !== c.count)) {
      throw new Error(`subscription ${sub.id}: items with different billing intervals (${found.count} ${found.interval} vs ${c.count} ${c.interval})`);
    }
    found = c;
  }
  if (!found) throw new Error(`subscription ${sub.id} has no items`);
  return found;
}

/**
 * The next `n` periods after `anchor` (the start of the first one). Month-based cadences are computed from the
 * anchor each time (Jan 31 → Feb 28 → Mar 31), not chained, so a short month does not shift later periods.
 */
export function upcomingPeriods(anchor: string, interval: Interval, count: number, n: number): Period[] {
  const out: Period[] = [];
  for (let i = 0; i < n; i++) {
    out.push({ start: addInterval(anchor, interval, i * count), end: addInterval(anchor, interval, (i + 1) * count) });
  }
  return out;
}

/** Preview the invoices of the next `n` periods, assuming quantities stay as they are and no usage. */
export function previewRenewals(catalog: Catalog, sub: Subscription, anchor: string, n: number): Invoice[] {
  const { interval, count } = cadence(catalog, sub);
  return upcomingPeriods(anchor, interval, count, n).map((period, i) =>
    buildInvoice({ catalog, subscription: { ...sub, periodIndex: sub.periodIndex + i }, period }),
  );
}
