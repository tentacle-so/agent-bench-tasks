"""Exports built from payslip dicts: bank payment file and accounting journal."""

from __future__ import annotations

import csv
import io
from decimal import Decimal

from .money import D0, fmt2

# accounting accounts per line code (debit for earnings, credit for deductions)
ACCOUNTS = {
    "BASE": "5000", "OT25": "5010", "OT50": "5010", "NIGHT": "5020", "SUN": "5020", "HOL": "5020",
    "MEAL": "5800", "TRAVEL": "5810", "SOC": "2270", "PEN": "2271", "TAX": "2279",
}
NET_ACCOUNT = "2200"  # wages payable
DEFAULT_EXPENSE = "5090"


def bank_file(slips: list[dict], ibans: dict[str, str], execution_date: str) -> str:
    """CSV for the bank: one payment per employee with a positive net. Raises KeyError for a missing IBAN."""
    buf = io.StringIO()
    w = csv.writer(buf, lineterminator="\n")
    w.writerow(["execution_date", "employee", "iban", "amount", "reference"])
    total = D0
    for s in sorted(slips, key=lambda x: x["employee"]):
        net = Decimal(s["net"])
        if net <= 0:
            continue
        w.writerow([execution_date, s["employee"], ibans[s["employee"]], s["net"], f"Salary {s['period']}"])
        total += net
    w.writerow(["", "TOTAL", "", fmt2(total), ""])
    return buf.getvalue()


def journal(slips: list[dict]) -> list[tuple[str, str, str]]:
    """Accounting entries (account, debit, credit) summed over all payslips, sorted by account.
    Earnings are debits, deductions credits, the net is credited to wages payable and rounding goes to 5090."""
    debit: dict[str, Decimal] = {}
    credit: dict[str, Decimal] = {}

    def add(book: dict[str, Decimal], acc: str, amt: Decimal) -> None:
        book[acc] = book.get(acc, D0) + amt

    for s in slips:
        for l in s["lines"]:
            amt = Decimal(l["amount"])
            acc = ACCOUNTS.get(l["code"], DEFAULT_EXPENSE)
            if amt >= 0:
                add(debit, acc, amt)
            else:
                add(credit, acc, -amt)
        add(credit, NET_ACCOUNT, Decimal(s["net"]))
        r = Decimal(s["rounding"])
        if r > 0:
            add(debit, DEFAULT_EXPENSE, r)
        elif r < 0:
            add(credit, DEFAULT_EXPENSE, -r)
    accounts = sorted(set(debit) | set(credit))
    return [(a, fmt2(debit.get(a, D0)), fmt2(credit.get(a, D0))) for a in accounts]


def journal_balanced(entries: list[tuple[str, str, str]]) -> bool:
    return sum(Decimal(d) for _, d, _ in entries) == sum(Decimal(c) for _, _, c in entries)
