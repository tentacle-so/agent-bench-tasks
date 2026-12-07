import pytest

from payroll import compute_payslip
from payroll.export import bank_file, journal, journal_balanced
from payroll.timesheet_io import read_timesheets
from payroll.yearend import YearEndError, year_statement

CONTRACT = {"type": "hourly", "hourly_rate": "40.00", "meal_allowance": "15.00"}

CSV = """employee,date,start,end,break
E1,2027-03-01,08:00,17:00,
E1,2027-03-02,22:00,06:00,0
E2,2027-03-01,09:00,15:00,
E1,2027-04-01,08:00,12:00,
E1,2027-03-02,22:00,06:00,
E3,2027-03-xx,08:00,12:00,
E2,2027-03-03,9h,15:00,
E2,2027-03-04,09:00,15:00,ten
,2027-03-04,09:00,15:00,
"""


def test_read_timesheets():
    sheets, errors = read_timesheets(CSV)
    assert [(s["employee"], s["period"], len(s["shifts"])) for s in sheets] == [("E1", "2027-03", 2), ("E1", "2027-04", 1), ("E2", "2027-03", 1)]
    assert sheets[0]["shifts"][1] == {"date": "2027-03-02", "start": "22:00", "end": "06:00", "break": 0}
    assert [str(e) for e in errors] == [
        "line 6: duplicate shift for E1 on 2027-03-02 at 22:00",
        "line 7: invalid date '2027-03-xx'",
        "line 8: invalid time '9h' (want HH:MM)",
        "line 9: invalid break 'ten' (minutes)",
        "line 10: empty employee",
    ]
    assert read_timesheets("who,when\nx,y\n")[1][0].message == "missing column(s): employee, date, start, end"


@pytest.fixture
def slips():
    sheets, _ = read_timesheets(CSV)
    return [compute_payslip(s, CONTRACT) for s in sheets if s["period"] == "2027-03"]


def test_bank_file(slips):
    text = bank_file(slips, {"E1": "CH93 0076 2011 6238 5295 7", "E2": "CH56 0483 5012 3456 7800 9"}, "2027-03-25")
    rows = text.splitlines()
    assert rows[0] == "execution_date,employee,iban,amount,reference"
    assert rows[1].startswith("2027-03-25,E1,CH93 0076 2011 6238 5295 7,") and rows[1].endswith(",Salary 2027-03")
    assert rows[-1].startswith(",TOTAL,,")
    with pytest.raises(KeyError):
        bank_file(slips, {"E1": "x"}, "2027-03-25")


def test_journal_balances(slips):
    j = journal(slips)
    assert journal_balanced(j)
    accounts = [a for a, _, _ in j]
    assert accounts == sorted(accounts) and "2200" in accounts and "5000" in accounts


def test_year_statement():
    slips = []
    for m in ("01", "02", "03"):
        ts = {"employee": "E9", "period": f"2027-{m}", "shifts": [{"date": f"2027-{m}-1{d}", "start": "07:00", "end": "18:00"} for d in range(1, 6)]}
        slips.append(compute_payslip(ts, CONTRACT))
    st = year_statement(slips).to_dict()
    assert st["months"] == ["2027-01", "2027-02", "2027-03"]
    total = sum(float(v) for v in st["groups"].values())
    assert abs(total - float(st["gross"])) < 0.005
    assert float(st["overtime_hours"]) > 0
    with pytest.raises(YearEndError):
        year_statement(slips + slips[:1])
    with pytest.raises(YearEndError):
        year_statement([])
