"""payroll: monthly payslips from timesheets and contracts."""

from .calendar import HolidayCalendar
from .legacy import PayrollError, compute_payslip
from .report import render_payslip

__all__ = ["HolidayCalendar", "PayrollError", "compute_payslip", "render_payslip"]
