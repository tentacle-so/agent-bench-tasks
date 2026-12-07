"""``python -m payroll TIMESHEET.json CONTRACT.json [--holiday YYYY-MM-DD]... [--json]``"""

from __future__ import annotations

import argparse
import json
import sys

from .calendar import HolidayCalendar
from .legacy import PayrollError, compute_payslip
from .report import render_payslip


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="payroll")
    p.add_argument("timesheet")
    p.add_argument("contract")
    p.add_argument("--holiday", action="append", default=[], help="extra holiday (repeatable)")
    p.add_argument("--json", action="store_true", help="print the payslip dict as JSON")
    a = p.parse_args(argv)
    with open(a.timesheet) as f:
        ts = json.load(f)
    with open(a.contract) as f:
        ct = json.load(f)
    try:
        slip = compute_payslip(ts, ct, HolidayCalendar(a.holiday))
    except PayrollError as e:
        print(f"payroll: {e}", file=sys.stderr)
        return 2
    print(json.dumps(slip, indent=2) if a.json else render_payslip(slip), end="" if not a.json else "\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
