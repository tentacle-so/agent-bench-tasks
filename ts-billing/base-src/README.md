# billkit

Subscription billing core used by our billing service: catalog, pricing, periods and proration, coupons, taxes,
usage aggregation and invoice building. Pure TypeScript, no runtime dependencies.

```
npm test            # jest
npx tsc --noEmit    # type check
```

## Concepts

- **Money** — integers in the currency's minor unit; rounding is half away from zero (`money.ts`).
- **Catalog** — products and prices (`catalog.ts`). Billing schemes: `per_unit` (quantity × unitAmount) and `flat`
  (once per period). Prices are `licensed` (billed in advance with the item quantity) or `metered` (billed in arrears
  with the aggregated usage: `sum`, `max` or `last`, see `usage.ts`).
- **Pricing** — `computePrice(price, quantity)` returns the amount and a breakdown (`pricing.ts`); invoice lines are
  built from the breakdown.
- **Periods** — half-open `[start, end)` in UTC; month arithmetic clamps to month ends (`period.ts`). Proration is by
  time (`proration.ts`).
- **Coupons** — percent or fixed amount, `once` / `repeating` / `forever`, optionally restricted to products
  (`discount.ts`). Percent discounts round per line; fixed amounts are allocated by largest remainder.
- **Taxes** — one rate per subscription, inclusive or exclusive, rounded per line (`tax.ts`).
- **Invoices** — `buildInvoice` (`invoice.ts`), `renderInvoice` for the plain-text version (`render.ts`).

## Example

```ts
import { Catalog, buildInvoice, renderInvoice } from "billkit";

const catalog = new Catalog()
  .addProduct({ id: "seats", name: "Team seats" })
  .addPrice({ id: "seat-monthly", productId: "seats", currency: "EUR", scheme: "per_unit", unitAmount: 1200, interval: "month" });

const invoice = buildInvoice({
  catalog,
  subscription: { id: "sub_1", customerId: "cus_acme", currency: "EUR", periodIndex: 0, items: [{ id: "i1", priceId: "seat-monthly", quantity: 5 }] },
  period: { start: "2027-03-01", end: "2027-04-01" },
});
console.log(renderInvoice(invoice));
```
