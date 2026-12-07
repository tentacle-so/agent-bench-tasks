"""Public holidays."""

from __future__ import annotations

from datetime import date, timedelta
from typing import Iterable


def easter(year: int) -> date:
    """Gregorian Easter Sunday (anonymous algorithm)."""
    a = year % 19
    b, c = divmod(year, 100)
    d, e = divmod(b, 4)
    f = (b + 8) // 25
    g = (b - f + 1) // 3
    h = (19 * a + b - d - g + 15) % 30
    i, k = divmod(c, 4)
    l = (32 + 2 * e + 2 * i - h - k) % 7
    m = (a + 11 * h + 22 * l) // 451
    month, day = divmod(h + l - 7 * m + 114, 31)
    return date(year, month, day + 1)


class HolidayCalendar:
    """Fixed national holidays + Easter-based ones + any extra dates (regional holidays, company days)."""

    FIXED = {(1, 1): "New Year", (5, 1): "Labour Day", (8, 1): "National Day", (12, 25): "Christmas", (12, 26): "St Stephen"}

    def __init__(self, extra: Iterable[str] = (), easter_based: bool = True):
        self.extra = {date.fromisoformat(d) for d in extra}
        self.easter_based = easter_based

    def holidays(self, year: int) -> dict[date, str]:
        out = {date(year, m, d): name for (m, d), name in self.FIXED.items()}
        if self.easter_based:
            e = easter(year)
            out[e - timedelta(days=2)] = "Good Friday"
            out[e + timedelta(days=1)] = "Easter Monday"
            out[e + timedelta(days=39)] = "Ascension"
            out[e + timedelta(days=50)] = "Whit Monday"
        for d in self.extra:
            if d.year == year:
                out.setdefault(d, "Extra holiday")
        return out

    def is_holiday(self, d: date) -> bool:
        return d in self.holidays(d.year)
