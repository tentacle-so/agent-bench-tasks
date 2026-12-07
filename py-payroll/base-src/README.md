# payroll

Monthly payslips from timesheets and contracts. Pure Python (3.11+), `decimal` everywhere; tests use pytest.

```
python -m payroll examples/timesheet.json examples/contract.json [--holiday 2027-03-19] [--json]
python -m pytest
```

## Input

```json
{"employee": "E042", "period": "2027-03",
 "shifts": [{"date": "2027-03-01", "start": "08:00", "end": "17:00"},
            {"date": "2027-03-05", "start": "22:00", "end": "06:00", "break": 0}]}
```
```json
{"type": "hourly", "hourly_rate": "32.50", "meal_allowance": "15.00", "travel_per_day": "9.60"}
{"type": "salaried", "monthly_salary": "6500.00", "pension": true, "ss_ceiling": "12350.00"}
```

## Rules (as implemented in `payroll/legacy.py`)

- A shift ending at or before its start ends the next day. Unpaid break when not given: 30 min above 6 h, 45 min
  above 9 h. Category by the shift's **start date**: holiday, else Sunday, else normal.
- Night hours: the part of the shift between 22:00 and 06:00, measured on the clock interval (break not subtracted).
- Overtime: above 8 paid hours a day, the first 2 h at 125 %, the rest at 150 %; then, per ISO week, regular hours
  above 40 (holiday hours excluded from this weekly count) become 125 % overtime.
- Premiums on top: night +25 %, Sunday +50 %, holiday +100 %. Rates are rounded to cents before multiplying.
- Salaried: fixed monthly salary; hourly rate for overtime/premiums = salary / 173.33 rounded to cents.
- Allowances: meal per day with a shift of ≥ 6 paid hours; travel per day worked.
- Deductions: social security 5.3 % of gross up to the ceiling; pension 2 % of gross above the coordination amount
  (2000.00 by default, optional); income tax by monthly brackets (0 / 10 / 20 / 30 %) on gross − SOC − PEN, rounded
  once at the end.
- Net is rounded to 0.05; lines are rounded to cents.
- Warnings: shifts over 12 h, rest under 11 h between shifts, weeks over 50 h, shifts without paid time.

Modules: `legacy.py` (computation), `timeutil.py`, `calendar.py` (holidays, Easter), `money.py`, `report.py`
(text payslip), `cli.py`.
