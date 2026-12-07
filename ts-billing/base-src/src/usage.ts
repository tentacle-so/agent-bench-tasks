import type { UsageAggregation } from "./catalog";
import { contains, type Period } from "./period";

export interface UsageRecord {
  itemId: string;
  quantity: number; // non-negative integer
  timestamp: string;
  action?: "increment" | "set"; // default increment
}

/**
 * Aggregate the usage of one subscription item over a period.
 *  sum:  total of increments; a "set" record replaces the running total
 *  max:  largest single reported quantity
 *  last: quantity of the latest record in the period (0 if none)
 */
export function aggregateUsage(records: UsageRecord[], itemId: string, period: Period, how: UsageAggregation = "sum"): number {
  const rs = records
    .filter((r) => r.itemId === itemId && contains(period, r.timestamp))
    .sort((a, b) => a.timestamp.localeCompare(b.timestamp));
  for (const r of rs) {
    if (!Number.isInteger(r.quantity) || r.quantity < 0) throw new RangeError(`usage quantity must be a non-negative integer, got ${r.quantity}`);
  }
  switch (how) {
    case "sum": {
      let total = 0;
      for (const r of rs) total = r.action === "set" ? r.quantity : total + r.quantity;
      return total;
    }
    case "max":
      return rs.reduce((m, r) => Math.max(m, r.quantity), 0);
    case "last":
      return rs.length ? rs[rs.length - 1].quantity : 0;
  }
}
