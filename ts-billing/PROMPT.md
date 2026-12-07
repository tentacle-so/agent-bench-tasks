You are working in `billkit`, a TypeScript library (current directory; dependencies are already installed in `node_modules`, no network needed). Tests run with jest. See `README.md`.

Feature request: tiered prices.

We want to sell API calls and seats with tiered prices. Please add a third billing scheme, `"tiered"`, next to `"per_unit"` and `"flat"`.

**Price fields** (amounts are integer minor units, like everywhere else):

```ts
scheme: "tiered"
tiersMode: "graduated" | "volume"
tiers: Array<{ upTo: number | null; unitAmount?: number; flatAmount?: number }>
```

A tier covers the units up to `upTo` (inclusive); `upTo: null` means "no upper bound". A tiered price has no top-level `unitAmount`.

**Validation** (`validatePrice`, so also `Catalog.addPrice`): throw `PriceValidationError` with these codes:

| code | when |
|---|---|
| `tiers_mode_missing` | scheme `tiered` without `tiersMode` `"graduated"` or `"volume"` |
| `tiers_empty` | no tiers (missing or empty array) |
| `tiers_not_ascending` | an `upTo` is not a positive integer greater than the previous tier's `upTo` |
| `tiers_last_unbounded` | the last tier does not have `upTo: null`, or another tier does |
| `tier_amount_missing` | a tier has neither `unitAmount` nor `flatAmount` |
| `tier_amount_invalid` | a tier amount is not a non-negative integer |
| `unit_amount_not_allowed` | a tiered price has a top-level `unitAmount` |
| `tiers_not_allowed` | a `per_unit` or `flat` price has `tiers` or `tiersMode` |

**Amount** (`computePrice(price, quantity)`):

- `graduated`: each tier prices only the units that fall into it (units 1…upTo₁ in tier 1, upTo₁+1…upTo₂ in tier 2, …). A tier's `flatAmount` is added once if at least one unit falls into that tier.
- `volume`: the tier that contains the total quantity prices all units: `quantity × unitAmount + flatAmount`.
- A missing `unitAmount` or `flatAmount` counts as 0. Quantity 0 gives `{ amount: 0, breakdown: [] }` in both modes. Invalid quantities throw `RangeError`, as today.
- The result's `breakdown` has one entry per charged tier, in tier order: `{ tier, from, to, quantity, unitAmount, flatAmount, amount }`, where `tier` is the 1-based tier index, `from`/`to` the first and last unit priced by the entry, and `amount = quantity × unitAmount + flatAmount`. For `volume` there is a single entry, with `from: 1` and `to: quantity`.

Example, tiers `[{ upTo: 1000, unitAmount: 2 }, { upTo: 10000, unitAmount: 1, flatAmount: 500 }, { upTo: null, unitAmount: 0, flatAmount: 2000 }]`:
graduated, 12,000 units → 2,000 + 9,500 + 2,000 = 13,500; volume, 12,000 units → 2,000; volume, 5,000 units → 5,500.

**Invoices** (`buildInvoice`): a tiered item gets one invoice line per breakdown entry, in tier order, with description `` `${product.name} — tier ${tier} (${from}–${to})` `` (an em dash before "tier" and an en dash between the two numbers, e.g. `API calls — tier 2 (1001–10000)`), plus the usual ` (unused time, prorated)` / ` (remaining time, prorated)` suffix on proration lines. The line's quantity and unit amount are the entry's, and its amount is the entry's amount. Proration, discounts and taxes apply to these lines exactly as they do to other lines today: prorated amounts are rounded per line. Metered tiered prices use the aggregated usage as the quantity, like metered per-unit prices.

Please implement it, add tests for it, and make sure the whole test suite passes (`npx jest`). `npx tsc --noEmit` should stay clean.
