"""Shift times: parsing, night-window overlap, ISO weeks."""

from __future__ import annotations

from datetime import date, datetime, time, timedelta

NIGHT_START = time(22, 0)
NIGHT_END = time(6, 0)


class TimeError(ValueError):
    pass


def parse_date(s: str) -> date:
    try:
        return date.fromisoformat(s)
    except ValueError:
        raise TimeError(f"invalid date {s!r}") from None


def parse_hhmm(s: str) -> time:
    try:
        h, m = s.split(":")
        return time(int(h), int(m))
    except (ValueError, TypeError):
        raise TimeError(f"invalid time {s!r} (want HH:MM)") from None


def shift_interval(day: str, start: str, end: str) -> tuple[datetime, datetime]:
    """Start/end datetimes of a shift; an end at or before the start means the shift ends the next day."""
    d = parse_date(day)
    s = datetime.combine(d, parse_hhmm(start))
    e = datetime.combine(d, parse_hhmm(end))
    if e <= s:
        e += timedelta(days=1)
    return s, e


def overlap_minutes(a0: datetime, a1: datetime, b0: datetime, b1: datetime) -> int:
    lo, hi = max(a0, b0), min(a1, b1)
    return max(0, int((hi - lo).total_seconds() // 60))


def night_minutes(s: datetime, e: datetime) -> int:
    """Minutes of [s, e) that fall between 22:00 and 06:00."""
    total = 0
    d = s.date() - timedelta(days=1)
    while datetime.combine(d, NIGHT_START) < e:
        w0 = datetime.combine(d, NIGHT_START)
        w1 = datetime.combine(d + timedelta(days=1), NIGHT_END)
        total += overlap_minutes(s, e, w0, w1)
        d += timedelta(days=1)
    return total


def iso_week(d: date) -> str:
    y, w, _ = d.isocalendar()
    return f"{y}-W{w:02d}"
