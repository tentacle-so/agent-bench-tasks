"""Year-end statement per employee (the annual salary certificate) from twelve monthly payslip dicts."""

from __future__ import annotations

from dataclasses import dataclass, field
from decimal import Decimal

from .money import D0, fmt2

EARNING_GROUPS = {
    "salary": ("BASE",),
    "overtime": ("OT25", "OT50"),
    "premiums": ("NIGHT", "SUN", "HOL"),
    "allowances": ("MEAL", "TRAVEL"),
}


@dataclass
class YearStatement:
    employee: str
    year: str
    months: list[str] = field(default_factory=list)
    groups: dict[str, Decimal] = field(default_factory=dict)
    gross: Decimal = D0
    social: Decimal = D0
    pension: Decimal = D0
    tax: Decimal = D0
    net: Decimal = D0
    overtime_hours: Decimal = D0

    def to_dict(self) -> dict:
        return {
            "employee": self.employee,
            "year": self.year,
            "months": self.months,
            "groups": {k: fmt2(v) for k, v in self.groups.items()},
            "gross": fmt2(self.gross),
            "social": fmt2(self.social),
            "pension": fmt2(self.pension),
            "tax": fmt2(self.tax),
            "net": fmt2(self.net),
            "overtime_hours": fmt2(self.overtime_hours),
        }


class YearEndError(ValueError):
    pass


def year_statement(slips: list[dict]) -> YearStatement:
    if not slips:
        raise YearEndError("no payslips")
    emps = {s["employee"] for s in slips}
    years = {s["period"][:4] for s in slips}
    if len(emps) != 1 or len(years) != 1:
        raise YearEndError("payslips of one employee and one year expected")
    months = sorted(s["period"] for s in slips)
    if len(set(months)) != len(months):
        raise YearEndError("duplicate month")
    st = YearStatement(employee=emps.pop(), year=years.pop(), months=months, groups={g: D0 for g in EARNING_GROUPS})
    other = D0
    for s in slips:
        st.gross += Decimal(s["gross"])
        st.net += Decimal(s["net"])
        st.overtime_hours += Decimal(s["hours"]["overtime"])
        for l in s["lines"]:
            amt = Decimal(l["amount"])
            code = l["code"]
            group = next((g for g, codes in EARNING_GROUPS.items() if code in codes), None)
            if group:
                st.groups[group] += amt
            elif code == "SOC":
                st.social -= amt
            elif code == "PEN":
                st.pension -= amt
            elif code == "TAX":
                st.tax -= amt
            elif amt > 0:
                other += amt
    if other:
        st.groups["other"] = other
    return st
