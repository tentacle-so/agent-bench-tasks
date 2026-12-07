You are working in `payroll`, a Python package (current directory, standard library only; tests use pytest, already installed; no network needed). See `README.md`.

Request: refactor the payslip computation into a rule engine, without changing its results.

`payroll/legacy.py::compute_payslip` is one long function. We need to switch premiums and deductions on and off per customer and add customer-specific rules, so please split it into the following modules. `compute_payslip(timesheet, contract, calendar=None)` must stay, and it must keep returning **exactly** the same dict as today for every input (downstream systems compare payslips byte for byte, including line order, labels, formatting, rounding and warnings).

**`payroll/classify.py`**
- `classify(timesheet, calendar) -> Hours`: everything about hours, independent of pricing. `Hours` is a dataclass with the `Decimal` fields `paid`, `regular`, `ot25`, `ot50`, `night`, `sunday`, `holiday`, the `int` fields `meal_days` (days with a shift of at least 6 paid hours) and `days_worked`, and `warnings: list[str]`. It raises `PayrollError` for shifts outside the period.
- `hourly_rate(contract) -> Decimal`, which raises `PayrollError` for an unknown contract type.
- `PayrollError` is defined here, and `payroll.PayrollError` / `payroll.legacy.PayrollError` must be this same class.

**`payroll/engine.py`**
- `Line(code, label, quantity, rate, amount)`: a dataclass with `Decimal` numbers.
- `Context`: what a rule receives. It has at least `timesheet`, `contract`, `calendar`, `hours` (the `Hours`), `rate` (the hourly rate), `lines` (the lines produced so far) and `gross` (`None` while earnings are computed; the gross pay once deductions run).
- `Payslip`, with `employee`, `period`, `lines` (list of `Line`), `gross`, `deductions`, `net`, `rounding` (all `Decimal`), `hours`, `warnings`, and `to_dict()` returning the `compute_payslip` dict.
- `PayrollEngine(rules=None)`, where `None` means `rules.DEFAULT_RULES`. `.compute(timesheet, contract, calendar=None) -> Payslip`:
  1. run every rule with `kind == "earning"`, in list order;
  2. compute gross = the sum of the earning lines;
  3. run every rule with `kind == "deduction"`, in list order;
  4. compute net and its 0.05 rounding as today.

  Lines are kept in the order they are produced. A line whose quantity and amount are both zero is dropped, as today.

**`payroll/rules.py`**
- A base class `Rule` with class attributes `code` (str) and `kind` (`"earning"` or `"deduction"`), and a method `apply(self, ctx) -> list[Line]`.
- One class per component, constructed without arguments: `BaseRule` (code `BASE`), `OvertimeRule` (`OT`, produces the `OT25` and `OT50` lines), `NightPremiumRule` (`NIGHT`), `SundayPremiumRule` (`SUN`), `HolidayPremiumRule` (`HOL`), `MealAllowanceRule` (`MEAL`), `TravelAllowanceRule` (`TRAVEL`), and the deductions `SocialSecurityRule` (`SOC`), `PensionRule` (`PEN`) and `IncomeTaxRule` (`TAX`).
- `DEFAULT_RULES`: one instance of each, in that order.
- Each rule prices only its own component. Removing a rule from the list removes only its lines: hour classification does not change, so removing `NightPremiumRule` drops the night premium and nothing else among the earnings. Deductions are always computed from the gross of the earnings that were actually produced. `IncomeTaxRule` taxes the gross minus the `SOC` and `PEN` lines already produced at the point where it runs; if they have not been produced (removed, or listed after it), they are not deducted.

Please do the refactor, add tests for the new API, and run the test suite with `python -m pytest`.
