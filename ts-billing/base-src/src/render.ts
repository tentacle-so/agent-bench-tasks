import type { Invoice } from "./invoice";
import { formatMoney } from "./money";

function pad(s: string, n: number, right = false): string {
  return right ? s.padStart(n) : s.padEnd(n);
}

/** Plain-text invoice used in e-mails and the CLI. Column widths adapt to the content. */
export function renderInvoice(inv: Invoice): string {
  const money = (n: number) => formatMoney(n, inv.currency);
  const rows = inv.lines.map((l) => [l.description, String(l.quantity), money(l.unitAmount), money(l.amount)]);
  const head = ["Description", "Qty", "Unit", "Amount"];
  const w = head.map((h, i) => Math.max(h.length, ...rows.map((r) => r[i].length)));
  const line = (r: string[]) => r.map((c, i) => pad(c, w[i], i > 0)).join("  ");
  const out = [`Invoice for ${inv.customerId} — subscription ${inv.subscriptionId}`, `Period ${inv.period.start} to ${inv.period.end}`, "", line(head), w.map((n) => "-".repeat(n)).join("  ")];
  for (const r of rows) out.push(line(r));
  const total = (label: string, n: number) => pad(label, w[0] + w[1] + w[2] + 4) + "  " + pad(money(n), w[3], true);
  out.push("");
  out.push(total("Subtotal", inv.subtotal));
  if (inv.discountTotal !== 0) out.push(total("Discount", inv.discountTotal));
  for (const t of inv.taxSummary) out.push(total(t.name, t.tax));
  out.push(total("Total", inv.total));
  return out.join("\n") + "\n";
}
