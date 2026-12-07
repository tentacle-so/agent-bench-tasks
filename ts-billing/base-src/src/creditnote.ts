import type { Invoice, InvoiceLine } from "./invoice";
import { allocate, roundHalfUp } from "./money";

/** A credit note refunds (part of) an issued invoice. Amounts are positive numbers (what is given back). */
export interface CreditNoteLine {
  lineIndex: number; // index into invoice.lines
  description: string;
  amount: number; // net amount credited (after the line's discount share), > 0
  tax: number;
}

export interface CreditNote {
  invoiceSubscriptionId: string;
  reason: "duplicate" | "fraudulent" | "order_change" | "product_unsatisfactory";
  lines: CreditNoteLine[];
  subtotal: number;
  tax: number;
  total: number;
}

export class CreditNoteError extends Error {}

/** What is still creditable on a line: its discounted amount minus what earlier credit notes already gave back. */
export function creditableAmount(line: InvoiceLine, alreadyCredited = 0): number {
  return Math.max(0, line.amount + line.discount - alreadyCredited);
}

/**
 * Credit specific lines fully or partially. `requests` maps a line index to the net amount to credit (omit amount =
 * the whole creditable amount). Tax is credited proportionally to the line's tax, rounded half-up per line.
 * `previous` are earlier credit notes of the same invoice (they reduce what is creditable).
 */
export function creditLines(
  inv: Invoice,
  requests: Array<{ lineIndex: number; amount?: number }>,
  reason: CreditNote["reason"],
  previous: CreditNote[] = [],
): CreditNote {
  const credited = new Map<number, number>();
  for (const cn of previous) for (const l of cn.lines) credited.set(l.lineIndex, (credited.get(l.lineIndex) ?? 0) + l.amount);
  const lines: CreditNoteLine[] = [];
  for (const r of requests) {
    const line = inv.lines[r.lineIndex];
    if (!line) throw new CreditNoteError(`no line ${r.lineIndex}`);
    const max = creditableAmount(line, credited.get(r.lineIndex) ?? 0);
    const amount = r.amount ?? max;
    if (!Number.isInteger(amount) || amount <= 0) throw new CreditNoteError(`line ${r.lineIndex}: amount must be a positive integer`);
    if (amount > max) throw new CreditNoteError(`line ${r.lineIndex}: only ${max} left to credit`);
    const base = line.amount + line.discount;
    const tax = base === 0 ? 0 : roundHalfUp((line.tax * amount) / base);
    lines.push({ lineIndex: r.lineIndex, description: line.description, amount, tax });
    credited.set(r.lineIndex, (credited.get(r.lineIndex) ?? 0) + amount);
  }
  if (!lines.length) throw new CreditNoteError("a credit note needs at least one line");
  const subtotal = lines.reduce((a, l) => a + l.amount, 0);
  const tax = lines.reduce((a, l) => a + l.tax, 0);
  return { invoiceSubscriptionId: inv.subscriptionId, reason, lines, subtotal, tax, total: subtotal + tax };
}

/**
 * Credit a total amount spread over all creditable lines proportionally to what is left on each (largest
 * remainder), e.g. a goodwill credit of EUR 10 on the whole invoice.
 */
export function creditAmount(inv: Invoice, amount: number, reason: CreditNote["reason"], previous: CreditNote[] = []): CreditNote {
  const credited = new Map<number, number>();
  for (const cn of previous) for (const l of cn.lines) credited.set(l.lineIndex, (credited.get(l.lineIndex) ?? 0) + l.amount);
  const left = inv.lines.map((l, i) => creditableAmount(l, credited.get(i) ?? 0));
  const total = left.reduce((a, b) => a + b, 0);
  if (amount > total) throw new CreditNoteError(`only ${total} left to credit on this invoice`);
  const parts = allocate(amount, left);
  const requests = parts.map((p, i) => ({ lineIndex: i, amount: p })).filter((r) => r.amount > 0);
  return creditLines(inv, requests, reason, previous);
}
