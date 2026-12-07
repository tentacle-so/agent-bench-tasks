"""Mechanical edits of BUILD files (what our codemods use): add/remove a dep, rename a target everywhere.

Edits work on the BUILD file text through the parser/formatter, so the output is normalised (comments are dropped,
keys in canonical order). Every function returns the new text and never writes files itself, except
``apply_rename`` which rewrites the files of a workspace and returns the paths it changed.
"""

from __future__ import annotations

from pathlib import Path

from .buildfile import TargetDecl, format_build_file, parse_build_file
from .labels import Label, LabelError, parse_label
from .workspace import find_build_files, package_of


class EditError(ValueError):
    pass


def _find(decls: list[TargetDecl], name: str) -> TargetDecl:
    for d in decls:
        if d.name == name:
            return d
    raise EditError(f"no target {name!r} in this BUILD file")


def add_dep(text: str, package: str, target: str, dep: str) -> str:
    """Add ``dep`` (any spelling) to ``target``; no-op if a spelling of the same label is already there."""
    decls = parse_build_file(text)
    d = _find(decls, target)
    want = parse_label(dep, package)
    for existing in d.deps:
        if parse_label(existing, package) == want:
            return format_build_file(decls)
    d.deps.append(dep)
    return format_build_file(decls)


def remove_dep(text: str, package: str, target: str, dep: str) -> str:
    """Remove every spelling of ``dep`` from ``target``'s deps. Raises EditError if none was present."""
    decls = parse_build_file(text)
    d = _find(decls, target)
    want = parse_label(dep, package)
    kept = [x for x in d.deps if parse_label(x, package) != want]
    if len(kept) == len(d.deps):
        raise EditError(f"{target} does not depend on {want}")
    d.deps = kept
    return format_build_file(decls)


def respell(spelling: str, package: str, old: Label, new: Label) -> str:
    """Rewrite one dep spelling if it refers to ``old``, keeping its style (canonical, short, relative) when the
    new label allows it."""
    try:
        lab = parse_label(spelling, package)
    except LabelError:
        return spelling
    if lab != old:
        return spelling
    if spelling.startswith("//"):
        short_ok = new.name == new.package.rsplit("/", 1)[-1]
        if ":" not in spelling[2:] and short_ok:
            return f"//{new.package}"
        return str(new)
    # relative spelling: only valid if the new target stays in the same package
    if new.package == package:
        return (":" if spelling.startswith(":") else "") + new.name
    return str(new)


def rename_in_text(text: str, package: str, old: Label, new: Label) -> str:
    decls = parse_build_file(text)
    for d in decls:
        if package == old.package and d.name == old.name and new.package == old.package:
            d.name = new.name
        d.deps = [respell(x, package, old, new) for x in d.deps]
    return format_build_file(decls)


def apply_rename(root: str | Path, old: str, new: str) -> list[Path]:
    """Rename target ``old`` to ``new`` (same package only) in every BUILD file of the workspace."""
    o, n = parse_label(old), parse_label(new)
    if o.package != n.package:
        raise EditError("moving a target to another package is not supported")
    rootp = Path(root).resolve()
    changed = []
    for bf in find_build_files(rootp):
        pkg = package_of(rootp, bf)
        text = bf.read_text()
        new_text = rename_in_text(text, pkg, o, n)
        if new_text != format_build_file(parse_build_file(text)):
            bf.write_text(new_text)
            changed.append(bf)
    return changed
