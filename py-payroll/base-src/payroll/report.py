"""Plain-text payslip (what employees get by e-mail)."""

from __future__ import annotations


def render_payslip(slip: dict, currency: str = "CHF") -> str:
    w_label = max([len("Net pay")] + [len(l["label"]) for l in slip["lines"]])
    w_qty = max([3] + [len(l["quantity"]) for l in slip["lines"]])
    w_rate = max([4] + [len(l["rate"]) for l in slip["lines"]])
    w_amt = max([len(slip["net"]), len(slip["gross"])] + [len(l["amount"]) for l in slip["lines"]])
    out = [f"Payslip {slip['period']} — employee {slip['employee']}", ""]
    out.append(f"{'':{w_label}}  {'Qty':>{w_qty}}  {'Rate':>{w_rate}}  {currency:>{w_amt}}")
    for l in slip["lines"]:
        if l["code"] == "SOC":
            out.append(f"{'Gross pay':{w_label}}  {'':>{w_qty}}  {'':>{w_rate}}  {slip['gross']:>{w_amt}}")
        out.append(f"{l['label']:{w_label}}  {l['quantity']:>{w_qty}}  {l['rate']:>{w_rate}}  {l['amount']:>{w_amt}}")
    out.append(f"{'Net pay':{w_label}}  {'':>{w_qty}}  {'':>{w_rate}}  {slip['net']:>{w_amt}}")
    if slip["rounding"] != "0.00":
        out.append(f"  (rounded by {slip['rounding']})")
    h = slip["hours"]
    out += ["", f"Hours: paid {h['paid']}, regular {h['regular']}, overtime {h['overtime']}, night {h['night']}"]
    for wmsg in slip["warnings"]:
        out.append(f"! {wmsg}")
    return "\n".join(out) + "\n"
