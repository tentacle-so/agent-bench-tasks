"""compute_payslip must return exactly what the pre-refactor implementation returned (80 recorded cases)."""

import json
from pathlib import Path

import pytest

from payroll import HolidayCalendar, compute_payslip

CASES = json.loads((Path(__file__).parent / "golden_payslips.json").read_text())


@pytest.mark.parametrize("case", CASES, ids=[c["timesheet"]["employee"] for c in CASES])
def test_compute_payslip_unchanged(case):
    got = compute_payslip(case["timesheet"], case["contract"], HolidayCalendar(case["extra_holidays"]))
    assert got == case["expected"]
