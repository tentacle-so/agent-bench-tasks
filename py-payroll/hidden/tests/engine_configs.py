"""Rule configurations exercised by test_engine_api.py (imports are deferred so a missing module fails per test)."""

from decimal import Decimal


def configs():
    from payroll.engine import Line
    from payroll.rules import (DEFAULT_RULES, IncomeTaxRule, NightPremiumRule, Rule, SocialSecurityRule)

    class ShiftBonus(Rule):
        code = "BONUS"
        kind = "earning"

        def apply(self, ctx):
            n = Decimal(ctx.hours.days_worked)
            return [Line("BONUS", "Shift bonus", n, Decimal("7.50"), n * Decimal("7.50"))]

    class UnionFee(Rule):
        code = "UNION"
        kind = "deduction"

        def apply(self, ctx):
            fee = -(ctx.gross * Decimal("0.01")).quantize(Decimal("0.01"))
            return [Line("UNION", "Union fee 1%", ctx.gross, Decimal("0.01"), fee)]

    def without(cls):
        return [r for r in DEFAULT_RULES if not isinstance(r, cls)]

    return {
        "no_night": without(NightPremiumRule),
        "no_social_security": without(SocialSecurityRule),
        "bonus_listed_last": [*DEFAULT_RULES, ShiftBonus()],
        "tax_listed_first": [IncomeTaxRule(), *without(IncomeTaxRule)],
        "union_fee": [*DEFAULT_RULES, UnionFee()],
    }
