import pytest

from payroll import HolidayCalendar, PayrollError, compute_payslip, render_payslip

HOURLY = {"type": "hourly", "hourly_rate": "30.00", "meal_allowance": "15.00"}
SALARIED = {"type": "salaried", "monthly_salary": "6500.00", "travel_per_day": "9.60"}


def week(dates, start="08:00", end="17:00", **extra):
    return [dict(date=d, start=start, end=end, **extra) for d in dates]


def lines(slip):
    return {l["code"]: (l["quantity"], l["rate"], l["amount"]) for l in slip["lines"]}


def test_simple_week_hourly():
    # Mon-Fri 08:00-17:00, 30 min break by default -> 8.5 h/day: 0.5 h daily overtime each day
    ts = {"employee": "E001", "period": "2027-03", "shifts": week(["2027-03-01", "2027-03-02", "2027-03-03", "2027-03-04", "2027-03-05"])}
    slip = compute_payslip(ts, HOURLY)
    assert lines(slip) == {
        "BASE": ("40.00", "30.0000", "1200.00"),
        "OT25": ("2.50", "37.5000", "93.75"),
        "MEAL": ("5.00", "15.0000", "75.00"),
        "SOC": ("1368.75", "0.0530", "-72.54"),
        "TAX": ("1296.21", "0.0000", "0.00"),
    }
    assert (slip["gross"], slip["deductions"], slip["net"], slip["rounding"]) == ("1368.75", "-72.54", "1296.20", "-0.01")
    assert slip["hours"] == {"paid": "42.50", "regular": "40.00", "overtime": "2.50", "night": "0.00"}
    assert slip["warnings"] == []


def test_salaried_with_night_sunday_holiday():
    shifts = week(["2027-03-01", "2027-03-02"]) + [
        {"date": "2027-03-07", "start": "10:00", "end": "14:00"},  # Sunday
        {"date": "2027-03-26", "start": "20:00", "end": "02:00", "break": 0},  # Good Friday, crosses midnight
    ]
    slip = compute_payslip({"employee": "E002", "period": "2027-03", "shifts": shifts}, SALARIED)
    got = lines(slip)
    assert got["BASE"] == ("1.00", "6500.0000", "6500.00")
    assert got["SUN"] == ("4.00", "18.7500", "75.00")
    assert got["HOL"] == ("6.00", "37.5000", "225.00")
    assert got["NIGHT"] == ("4.00", "9.3800", "37.52")
    assert got["TRAVEL"] == ("4.00", "9.6000", "38.40")
    assert set(got) >= {"SOC", "PEN", "TAX"}


def test_warnings():
    shifts = [
        {"date": "2027-03-01", "start": "06:00", "end": "19:30"},
        {"date": "2027-03-02", "start": "05:00", "end": "13:00"},
        {"date": "2027-03-03", "start": "09:00", "end": "09:20", "break": 30},
    ]
    slip = compute_payslip({"employee": "E003", "period": "2027-03", "shifts": shifts}, HOURLY)
    assert slip["warnings"] == [
        "long shift on 2027-03-01 (13.5h)",
        "short rest before 2027-03-02 (9.5h)",
        "shift on 2027-03-03 has no paid time",
    ]


def test_errors():
    with pytest.raises(PayrollError, match="outside period"):
        compute_payslip({"employee": "E", "period": "2027-03", "shifts": week(["2027-04-01"])}, HOURLY)
    with pytest.raises(PayrollError, match="unknown contract type"):
        compute_payslip({"employee": "E", "period": "2027-03", "shifts": []}, {"type": "freelance"})


def test_extra_holiday_and_render():
    cal = HolidayCalendar(["2027-03-19"])
    ts = {"employee": "E004", "period": "2027-03", "shifts": week(["2027-03-19"])}
    slip = compute_payslip(ts, HOURLY, cal)
    assert lines(slip)["HOL"] == ("8.50", "30.0000", "255.00")
    text = render_payslip(slip)
    assert text.startswith("Payslip 2027-03 — employee E004\n")
    assert "Gross pay" in text and text.rstrip().splitlines()[-1].startswith("Hours: paid 8.50")
