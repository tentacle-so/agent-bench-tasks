"""Import timesheets from the time-clock CSV export.

Columns: ``employee,date,start,end[,break]`` (header required; break in minutes, empty = default rule). Rows of several
employees and months may be mixed; ``read_timesheets`` groups them into one timesheet per (employee, period).
"""

from __future__ import annotations

import csv
import io
from dataclasses import dataclass

from .timeutil import TimeError, parse_date, parse_hhmm

REQUIRED = ("employee", "date", "start", "end")


@dataclass
class RowError:
    line: int
    message: str

    def __str__(self) -> str:
        return f"line {self.line}: {self.message}"


def read_timesheets(text: str) -> tuple[list[dict], list[RowError]]:
    """Return (timesheets sorted by employee and period, row errors). Invalid rows are skipped and reported."""
    reader = csv.DictReader(io.StringIO(text))
    missing = [c for c in REQUIRED if c not in (reader.fieldnames or [])]
    if missing:
        return [], [RowError(1, f"missing column(s): {', '.join(missing)}")]
    groups: dict[tuple[str, str], list[dict]] = {}
    errors: list[RowError] = []
    seen: set[tuple[str, str, str]] = set()
    for n, row in enumerate(reader, start=2):
        emp = (row.get("employee") or "").strip()
        if not emp:
            errors.append(RowError(n, "empty employee"))
            continue
        try:
            d = parse_date((row.get("date") or "").strip())
            parse_hhmm((row.get("start") or "").strip())
            parse_hhmm((row.get("end") or "").strip())
        except TimeError as e:
            errors.append(RowError(n, str(e)))
            continue
        shift = {"date": d.isoformat(), "start": row["start"].strip(), "end": row["end"].strip()}
        brk = (row.get("break") or "").strip()
        if brk:
            if not brk.isdigit():
                errors.append(RowError(n, f"invalid break {brk!r} (minutes)"))
                continue
            shift["break"] = int(brk)
        key = (emp, shift["date"], shift["start"])
        if key in seen:
            errors.append(RowError(n, f"duplicate shift for {emp} on {shift['date']} at {shift['start']}"))
            continue
        seen.add(key)
        groups.setdefault((emp, d.strftime("%Y-%m")), []).append(shift)
    out = [{"employee": e, "period": p, "shifts": sorted(s, key=lambda x: (x["date"], x["start"]))} for (e, p), s in sorted(groups.items())]
    return out, errors
