"""Monthly payslip computation.

``compute_payslip(timesheet, contract, calendar=None)`` is the entry point used by the payroll export, the employee
portal and the CLI. Its output (a plain dict of strings) is stored by downstream systems and compared across runs,
so it must stay byte-for-byte stable.
"""

from __future__ import annotations

from collections import defaultdict
from datetime import timedelta
from decimal import Decimal

from .calendar import HolidayCalendar
from .money import D, D0, fmt2, fmt_rate, round_005, round_cents
from .timeutil import iso_week, night_minutes, parse_date, shift_interval

SALARIED_MONTHLY_HOURS = Decimal("173.33")
DAILY_HOURS = Decimal("8")
DAILY_OT25_HOURS = Decimal("2")
WEEKLY_HOURS = Decimal("40")
SS_RATE = Decimal("0.053")
PENSION_RATE = Decimal("0.02")
TAX_BRACKETS = [  # monthly taxable income: (upper bound, rate)
    (Decimal("1500"), Decimal("0")),
    (Decimal("4000"), Decimal("0.10")),
    (Decimal("8000"), Decimal("0.20")),
    (None, Decimal("0.30")),
]


class PayrollError(ValueError):
    pass


def _h(minutes: int) -> Decimal:
    return Decimal(minutes) / Decimal(60)


def compute_payslip(timesheet: dict, contract: dict, calendar: HolidayCalendar | None = None) -> dict:
    calendar = calendar or HolidayCalendar()
    warnings: list[str] = []
    period = timesheet["period"]  # "YYYY-MM"

    # --- hourly rate ---------------------------------------------------------------------------------------------
    ctype = contract.get("type")
    if ctype == "hourly":
        rate = D(contract["hourly_rate"])
    elif ctype == "salaried":
        rate = round_cents(D(contract["monthly_salary"]) / SALARIED_MONTHLY_HOURS)
    else:
        raise PayrollError(f"unknown contract type {ctype!r}")

    # --- shifts --------------------------------------------------------------------------------------------------
    shifts = sorted(timesheet.get("shifts", []), key=lambda s: (s["date"], s["start"]))
    day_paid: dict = defaultdict(lambda: D0)  # date -> paid hours (all categories)
    day_cat_hours: dict = defaultdict(lambda: defaultdict(lambda: D0))  # date -> category -> paid hours
    night = D0
    meal_days: set = set()
    days_worked: set = set()
    week_paid: dict = defaultdict(lambda: D0)
    prev_end = None
    for sh in shifts:
        d = parse_date(sh["date"])
        if d.strftime("%Y-%m") != period:
            raise PayrollError(f"shift on {sh['date']} outside period {period}")
        s, e = shift_interval(sh["date"], sh["start"], sh["end"])
        raw = int((e - s).total_seconds() // 60)
        brk = sh.get("break")
        if brk is None:
            brk = 45 if raw > 9 * 60 else 30 if raw > 6 * 60 else 0
        paid_min = raw - int(brk)
        if paid_min <= 0:
            warnings.append(f"shift on {sh['date']} has no paid time")
            continue
        if raw > 12 * 60:
            warnings.append(f"long shift on {sh['date']} ({raw / 60:.1f}h)")
        if prev_end is not None and s - prev_end < timedelta(hours=11):
            gap = (s - prev_end).total_seconds() / 3600
            warnings.append(f"short rest before {sh['date']} ({gap:.1f}h)")
        prev_end = max(prev_end, e) if prev_end else e
        paid = _h(paid_min)
        # night hours are measured on the clock interval (the break is not located, so it is not subtracted)
        night += _h(night_minutes(s, e))
        if calendar.is_holiday(d):
            cat = "holiday"
        elif d.weekday() == 6:
            cat = "sunday"
        else:
            cat = "normal"
        day_paid[d] += paid
        day_cat_hours[d][cat] += paid
        week_paid[iso_week(d)] += paid
        days_worked.add(d)
        if paid_min >= 6 * 60:
            meal_days.add(d)

    # --- overtime --------------------------------------------------------------------------------------------------
    ot25 = D0
    ot50 = D0
    regular = D0
    week_regular_non_holiday: dict = defaultdict(lambda: D0)
    for d in sorted(day_paid):
        total = day_paid[d]
        ot = max(D0, total - DAILY_HOURS)
        o25 = min(ot, DAILY_OT25_HOURS)
        ot25 += o25
        ot50 += ot - o25
        reg = total - ot
        regular += reg
        # holiday hours count towards the daily limit but not towards the weekly one
        hol = day_cat_hours[d]["holiday"]
        week_regular_non_holiday[iso_week(d)] += max(D0, reg - hol)
    for wk in sorted(week_regular_non_holiday):
        extra = week_regular_non_holiday[wk] - WEEKLY_HOURS
        if extra > 0:
            ot25 += extra
            regular -= extra
    for wk in sorted(week_paid):
        if week_paid[wk] > 50:
            warnings.append(f"more than 50h in week {wk} ({week_paid[wk]:.1f}h)")
    sunday = sum((day_cat_hours[d]["sunday"] for d in day_cat_hours), D0)
    holiday = sum((day_cat_hours[d]["holiday"] for d in day_cat_hours), D0)

    # --- earnings ----------------------------------------------------------------------------------------------------
    lines: list[dict] = []

    def add(code: str, label: str, qty: Decimal, r: Decimal, amount: Decimal | None = None) -> Decimal:
        amt = round_cents(qty * r) if amount is None else amount
        if qty == 0 and amt == 0:
            return D0
        lines.append({"code": code, "label": label, "quantity": fmt2(qty), "rate": fmt_rate(r), "amount": fmt2(amt)})
        return amt

    gross = D0
    if ctype == "hourly":
        gross += add("BASE", "Base pay", regular, rate)
    else:
        monthly = D(contract["monthly_salary"])
        gross += add("BASE", "Monthly salary", Decimal(1), monthly, monthly)
    gross += add("OT25", "Overtime 125%", ot25, round_cents(rate * Decimal("1.25")))
    gross += add("OT50", "Overtime 150%", ot50, round_cents(rate * Decimal("1.5")))
    gross += add("NIGHT", "Night premium 25%", night, round_cents(rate * Decimal("0.25")))
    gross += add("SUN", "Sunday premium 50%", sunday, round_cents(rate * Decimal("0.5")))
    gross += add("HOL", "Holiday premium 100%", holiday, rate)
    meal = D(contract.get("meal_allowance", "0"))
    if meal > 0:
        gross += add("MEAL", "Meal allowance", Decimal(len(meal_days)), meal)
    travel = D(contract.get("travel_per_day", "0"))
    if travel > 0:
        gross += add("TRAVEL", "Travel allowance", Decimal(len(days_worked)), travel)

    # --- deductions ----------------------------------------------------------------------------------------------
    deductions = D0
    ceiling = D(contract.get("ss_ceiling", "12350.00"))
    ss_base = min(gross, ceiling)
    soc = -round_cents(ss_base * SS_RATE)
    deductions += add("SOC", "Social security 5.3%", ss_base, SS_RATE, soc)
    pen = D0
    if contract.get("pension", True):
        pen_base = gross - D(contract.get("pension_coordination", "2000.00"))
        if pen_base > 0:
            pen = -round_cents(pen_base * PENSION_RATE)
            deductions += add("PEN", "Pension 2%", pen_base, PENSION_RATE, pen)
    taxable = gross + soc + pen
    tax = D0
    lower = D0
    for upper, r in TAX_BRACKETS:
        if taxable <= lower:
            break
        top = taxable if upper is None else min(taxable, upper)
        tax += (top - lower) * r
        if upper is None:
            break
        lower = upper
    eff = tax / taxable if taxable > 0 else D0
    deductions += add("TAX", "Income tax", max(taxable, D0), eff, -round_cents(tax))

    net_raw = gross + deductions
    net = round_005(net_raw)
    return {
        "employee": timesheet["employee"],
        "period": period,
        "lines": lines,
        "gross": fmt2(gross),
        "deductions": fmt2(deductions),
        "net": fmt2(net),
        "rounding": fmt2(net - net_raw),
        "hours": {
            "paid": fmt2(sum(day_paid.values(), D0)),
            "regular": fmt2(regular),
            "overtime": fmt2(ot25 + ot50),
            "night": fmt2(night),
        },
        "warnings": warnings,
    }
