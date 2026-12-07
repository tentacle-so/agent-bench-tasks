"""Decimal helpers. All money is Decimal; never float."""

from __future__ import annotations

from decimal import ROUND_HALF_UP, Decimal

D0 = Decimal("0")
CENT = Decimal("0.01")
FIVE_CENTS = Decimal("0.05")


def D(x) -> Decimal:
    """Decimal from str/int/Decimal. Floats are refused (they carry binary noise)."""
    if isinstance(x, float):
        raise TypeError("use strings for money and rates, not floats")
    return x if isinstance(x, Decimal) else Decimal(str(x))


def round_cents(x: Decimal) -> Decimal:
    return x.quantize(CENT, rounding=ROUND_HALF_UP)


def round_005(x: Decimal) -> Decimal:
    """Round to the nearest 0.05 (half up), e.g. 10.024 -> 10.00, 10.025 -> 10.05."""
    return (x / FIVE_CENTS).quantize(Decimal("1"), rounding=ROUND_HALF_UP) * FIVE_CENTS


def fmt2(x: Decimal) -> str:
    """Two decimals, no exponent: 1234.5 -> '1234.50', -0 -> '0.00'."""
    q = x.quantize(CENT, rounding=ROUND_HALF_UP)
    if q == 0:
        q = abs(q)
    return f"{q:.2f}"


def fmt_rate(x: Decimal) -> str:
    """Rates keep up to four decimals: 32.5 -> '32.5000', 0.053 -> '0.0530'."""
    q = x.quantize(Decimal("0.0001"), rounding=ROUND_HALF_UP)
    if q == 0:
        q = abs(q)
    return f"{q:.4f}"
