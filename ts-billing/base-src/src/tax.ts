import { roundHalfUp } from "./money";

export interface TaxRate {
  id: string;
  name: string; // "VAT DE"
  percentage: number; // 19 for 19 %
  inclusive: boolean; // true: line amounts already contain the tax
}

export interface TaxResult {
  net: number;
  tax: number;
  gross: number;
}

/** Tax of one (already discounted) line amount, rounded half-up per line. */
export function taxLine(amount: number, rate: TaxRate): TaxResult {
  if (rate.percentage < 0 || rate.percentage > 100) throw new RangeError(`tax rate ${rate.id}: percentage out of range`);
  if (rate.inclusive) {
    const net = roundHalfUp(amount / (1 + rate.percentage / 100));
    return { net, tax: amount - net, gross: amount };
  }
  const tax = roundHalfUp((amount * rate.percentage) / 100);
  return { net: amount, tax, gross: amount + tax };
}

/** Sum taxes per rate id across lines (for the invoice's tax summary), in first-seen order. */
export function summarizeTaxes(entries: Array<{ rate: TaxRate; result: TaxResult }>): Array<{ rate: TaxRate; net: number; tax: number }> {
  const by = new Map<string, { rate: TaxRate; net: number; tax: number }>();
  for (const { rate, result } of entries) {
    const cur = by.get(rate.id) ?? { rate, net: 0, tax: 0 };
    cur.net += result.net;
    cur.tax += result.tax;
    by.set(rate.id, cur);
  }
  return [...by.values()];
}
