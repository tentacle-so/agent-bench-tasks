"""Target labels.

Canonical form: ``//package/path:name``. Accepted spellings when resolving a dependency written in a BUILD file:

* ``//pkg/path:name``  canonical
* ``//pkg/path``       shorthand for ``//pkg/path:path`` (name = last package segment)
* ``:name``            a target in the same package as the referring BUILD file
* ``name``             same as ``:name`` (legacy spelling, still common in older BUILD files)
"""

from __future__ import annotations

import re
from dataclasses import dataclass

_PKG = re.compile(r"^[a-z0-9_]+(/[a-z0-9_]+)*$")
_NAME = re.compile(r"^[A-Za-z0-9_][A-Za-z0-9_.+-]*$")


class LabelError(ValueError):
    """Raised for a malformed label."""


@dataclass(frozen=True, order=True)
class Label:
    package: str  # "" is the root package
    name: str

    def __str__(self) -> str:
        return f"//{self.package}:{self.name}"

    @property
    def is_root(self) -> bool:
        return self.package == ""


def _check(package: str, name: str, raw: str) -> Label:
    if package and not _PKG.match(package):
        raise LabelError(f"invalid package in label {raw!r}")
    if not _NAME.match(name):
        raise LabelError(f"invalid target name in label {raw!r}")
    return Label(package, name)


def parse_label(raw: str, current_package: str | None = None) -> Label:
    """Parse any accepted spelling into a Label. Relative spellings need ``current_package``."""
    s = raw.strip()
    if not s:
        raise LabelError("empty label")
    if s.startswith("//"):
        body = s[2:]
        if ":" in body:
            pkg, _, name = body.partition(":")
        else:
            pkg = body
            if not pkg:
                raise LabelError(f"label {raw!r} needs a target name")
            name = pkg.rsplit("/", 1)[-1]
        return _check(pkg.rstrip("/"), name, raw)
    if current_package is None:
        raise LabelError(f"relative label {raw!r} outside a package")
    name = s[1:] if s.startswith(":") else s
    if "/" in name or ":" in name:
        raise LabelError(f"invalid relative label {raw!r}")
    return _check(current_package, name, raw)


def is_canonical(raw: str) -> bool:
    """True when ``raw`` is already written in canonical form."""
    try:
        return str(parse_label(raw)) == raw
    except LabelError:
        return False
