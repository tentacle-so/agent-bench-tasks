"""BUILD file format.

A BUILD file declares the targets of one package (the directory that contains it)::

    # comment
    target money
      kind lib
      srcs money.py round.py
      deps //base:log :fx
      tags core
    target money_test
      kind test
      srcs money_test.py
      deps :money

A ``target NAME`` line opens a target; indented ``key value...`` lines belong to it. Keys: ``kind`` (lib, bin, test;
default lib), ``srcs``, ``deps``, ``tags`` (each takes a whitespace-separated list and may be repeated), ``visibility``
(public or private; default public).
"""

from __future__ import annotations

from dataclasses import dataclass, field

KINDS = ("lib", "bin", "test")
LIST_KEYS = ("srcs", "deps", "tags")


class BuildFileError(ValueError):
    def __init__(self, path: str, line: int, msg: str):
        super().__init__(f"{path}:{line}: {msg}")
        self.path, self.line, self.msg = path, line, msg


@dataclass
class TargetDecl:
    name: str
    line: int
    kind: str = "lib"
    srcs: list[str] = field(default_factory=list)
    deps: list[str] = field(default_factory=list)  # as written (any accepted label spelling)
    tags: list[str] = field(default_factory=list)
    visibility: str = "public"


def parse_build_file(text: str, path: str = "BUILD") -> list[TargetDecl]:
    out: list[TargetDecl] = []
    cur: TargetDecl | None = None
    names: set[str] = set()
    for n, raw in enumerate(text.splitlines(), 1):
        line = raw.split("#", 1)[0].rstrip()
        if not line.strip():
            continue
        indented = line[0] in " \t"
        words = line.split()
        if not indented:
            if words[0] != "target" or len(words) != 2:
                raise BuildFileError(path, n, "expected 'target NAME'")
            if words[1] in names:
                raise BuildFileError(path, n, f"target {words[1]!r} declared twice")
            names.add(words[1])
            cur = TargetDecl(name=words[1], line=n)
            out.append(cur)
            continue
        if cur is None:
            raise BuildFileError(path, n, "attribute outside a target")
        key, vals = words[0], words[1:]
        if key in LIST_KEYS:
            getattr(cur, key).extend(vals)
        elif key == "kind":
            if len(vals) != 1 or vals[0] not in KINDS:
                raise BuildFileError(path, n, f"kind must be one of {', '.join(KINDS)}")
            cur.kind = vals[0]
        elif key == "visibility":
            if vals not in (["public"], ["private"]):
                raise BuildFileError(path, n, "visibility must be public or private")
            cur.visibility = vals[0]
        else:
            raise BuildFileError(path, n, f"unknown attribute {key!r}")
    for t in out:
        if len(set(t.srcs)) != len(t.srcs):
            raise BuildFileError(path, t.line, f"target {t.name!r} lists a source twice")
    return out


def format_build_file(decls: list[TargetDecl]) -> str:
    """Render declarations back to text (stable order of keys)."""
    lines: list[str] = []
    for d in decls:
        lines.append(f"target {d.name}")
        if d.kind != "lib":
            lines.append(f"  kind {d.kind}")
        for key in LIST_KEYS:
            vals = getattr(d, key)
            if vals:
                lines.append(f"  {key} {' '.join(vals)}")
        if d.visibility != "public":
            lines.append(f"  visibility {d.visibility}")
    return "\n".join(lines) + ("\n" if lines else "")
