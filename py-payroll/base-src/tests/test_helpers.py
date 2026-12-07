from datetime import date, datetime
from decimal import Decimal

import pytest

from payroll.calendar import HolidayCalendar, easter
from payroll.money import D, fmt2, fmt_rate, round_005, round_cents
from payroll.timeutil import TimeError, iso_week, night_minutes, shift_interval


def test_money():
    assert round_cents(Decimal("2.345")) == Decimal("2.35")
    assert round_cents(Decimal("-2.345")) == Decimal("-2.35")
    assert round_005(Decimal("10.024")) == Decimal("10.00")
    assert round_005(Decimal("10.025")) == Decimal("10.05")
    assert round_005(Decimal("10.074")) == Decimal("10.05")
    assert fmt2(Decimal("1234.5")) == "1234.50"
    assert fmt2(Decimal("-0.001")) == "0.00"
    assert fmt_rate(Decimal("0.053")) == "0.0530"
    with pytest.raises(TypeError):
        D(1.5)


def test_shift_interval_and_night():
    s, e = shift_interval("2027-03-05", "21:00", "02:30")
    assert e - s == datetime(2027, 3, 6, 2, 30) - datetime(2027, 3, 5, 21, 0)
    assert night_minutes(s, e) == 270
    s, e = shift_interval("2027-03-05", "05:00", "23:00")
    assert night_minutes(s, e) == 120
    s, e = shift_interval("2027-03-05", "08:00", "17:00")
    assert night_minutes(s, e) == 0
    s, e = shift_interval("2027-03-05", "22:00", "22:00")  # 24h
    assert night_minutes(s, e) == 480
    with pytest.raises(TimeError):
        shift_interval("2027-03-05", "8h", "17:00")


def test_iso_week():
    assert iso_week(date(2027, 1, 1)) == "2026-W53"
    assert iso_week(date(2027, 3, 8)) == "2027-W10"


def test_calendar():
    assert easter(2027) == date(2027, 3, 28)
    cal = HolidayCalendar(["2027-03-19"])
    assert cal.is_holiday(date(2027, 3, 26))  # Good Friday
    assert cal.is_holiday(date(2027, 3, 29))  # Easter Monday
    assert cal.is_holiday(date(2027, 3, 19))
    assert not cal.is_holiday(date(2027, 3, 18))
    assert not HolidayCalendar(easter_based=False).is_holiday(date(2027, 3, 26))
