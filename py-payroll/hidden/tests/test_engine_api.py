"""The rule-engine API requested in the issue. Imports happen inside the tests so each one fails on its own."""

import json
from decimal import Decimal
from pathlib import Path

import pytest

from engine_configs import configs
from payroll import HolidayCalendar, compute_payslip

HERE = Path(__file__).parent
CASES = json.loads((HERE / "golden_payslips.json").read_text())
ENGINE_GOLDEN = json.loads((HERE / "golden_engine.json").read_text())
EXPECTED_ORDER = ["BASE", "OT", "NIGHT", "SUN", "HOL", "MEAL", "TRAVEL", "SOC", "PEN", "TAX"]


def run(rules, case):
    from payroll.engine import PayrollEngine

    return PayrollEngine(rules).compute(case["timesheet"], case["contract"], HolidayCalendar(case["extra_holidays"]))


def test_default_rules_and_kinds():
    from payroll import rules as R

    assert [r.code for r in R.DEFAULT_RULES] == EXPECTED_ORDER
    kinds = {r.code: r.kind for r in R.DEFAULT_RULES}
    assert {k for k, v in kinds.items() if v == "deduction"} == {"SOC", "PEN", "TAX"}
    assert all(v == "earning" for k, v in kinds.items() if k not in ("SOC", "PEN", "TAX"))
    for name in ["BaseRule", "OvertimeRule", "NightPremiumRule", "SundayPremiumRule", "HolidayPremiumRule",
                 "MealAllowanceRule", "TravelAllowanceRule", "SocialSecurityRule", "PensionRule", "IncomeTaxRule"]:
        cls = getattr(R, name)
        assert issubclass(cls, R.Rule) and isinstance(cls(), R.Rule)


@pytest.mark.parametrize("case", CASES[:40], ids=[c["timesheet"]["employee"] for c in CASES[:40]])
def test_engine_default_equals_compute_payslip(case):
    slip = run(None, case)
    assert slip.to_dict() == case["expected"]
    assert compute_payslip(case["timesheet"], case["contract"], HolidayCalendar(case["extra_holidays"])) == case["expected"]


def test_payslip_object():
    from payroll.engine import Line, Payslip

    case = CASES[3]
    slip = run(None, case)
    assert isinstance(slip, Payslip)
    assert all(isinstance(l, Line) for l in slip.lines)
    assert [l.code for l in slip.lines] == [l["code"] for l in case["expected"]["lines"]]
    assert isinstance(slip.gross, Decimal) and str(slip.gross.quantize(Decimal("0.01"))) == case["expected"]["gross"]
    assert slip.warnings == case["expected"]["warnings"]


def test_classify_hours():
    from payroll.classify import classify

    ts = {"employee": "E", "period": "2027-03", "shifts": [
        {"date": "2027-03-07", "start": "20:00", "end": "08:00"},  # Sunday night, 12 h with a 45 min break
        {"date": "2027-03-26", "start": "09:00", "end": "13:00"},  # Good Friday
    ]}
    h = classify(ts, HolidayCalendar())
    assert (h.paid, h.night, h.sunday, h.holiday) == (Decimal("15.25"), Decimal("8"), Decimal("11.25"), Decimal("4"))
    assert (h.regular, h.ot25, h.ot50) == (Decimal("12"), Decimal("2"), Decimal("1.25"))
    assert (h.meal_days, h.days_worked) == (1, 2)


@pytest.mark.parametrize("name", sorted(ENGINE_GOLDEN))
def test_custom_rule_lists(name):
    rules = configs()[name]
    got = [run(rules, c).to_dict() for c in CASES[:30]]
    assert got == ENGINE_GOLDEN[name]


def test_removed_rule_only_removes_its_lines_from_earnings():
    from payroll.rules import DEFAULT_RULES, NightPremiumRule

    rules = [r for r in DEFAULT_RULES if not isinstance(r, NightPremiumRule)]
    for case in CASES[:30]:
        full = case["expected"]["lines"]
        got = run(rules, case).to_dict()["lines"]
        earn = lambda ls: [l for l in ls if l["code"] not in ("SOC", "PEN", "TAX")]
        assert earn(got) == [l for l in earn(full) if l["code"] != "NIGHT"]


def test_unknown_contract_type_still_raises():
    from payroll import PayrollError

    with pytest.raises(PayrollError):
        run(None, {"timesheet": {"employee": "E", "period": "2027-03", "shifts": []}, "contract": {"type": "x"}, "extra_holidays": []})
