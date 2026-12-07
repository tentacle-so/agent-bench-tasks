"""Loading a workspace: every ``BUILD`` file under a root directory defines one package."""

from __future__ import annotations

import os
from pathlib import Path

from .buildfile import parse_build_file
from .graph import Graph, Target
from .labels import Label

SKIP_DIRS = {".git", "node_modules", "__pycache__", ".venv", "bazel-out"}


def find_build_files(root: str | os.PathLike) -> list[Path]:
    rootp = Path(root)
    out: list[Path] = []
    for dirpath, dirnames, filenames in os.walk(rootp):
        dirnames[:] = sorted(d for d in dirnames if d not in SKIP_DIRS and not d.startswith("."))
        if "BUILD" in filenames:
            out.append(Path(dirpath) / "BUILD")
    return out


def package_of(root: Path, build_file: Path) -> str:
    rel = build_file.parent.relative_to(root).as_posix()
    return "" if rel == "." else rel


def add_package(g: Graph, package: str, text: str, path: str = "BUILD") -> list[Target]:
    """Parse one BUILD file's text and add its targets to ``g``."""
    added = []
    for d in parse_build_file(text, path):
        srcs = tuple(f"{package}/{s}" if package else s for s in d.srcs)
        t = Target(Label(package, d.name), kind=d.kind, srcs=srcs, raw_deps=tuple(d.deps),
                   tags=frozenset(d.tags), visibility=d.visibility)
        g.add_target(t)
        added.append(t)
    return added


def load_workspace(root: str | os.PathLike) -> Graph:
    rootp = Path(root).resolve()
    g = Graph()
    for bf in find_build_files(rootp):
        add_package(g, package_of(rootp, bf), bf.read_text(), str(bf.relative_to(rootp)))
    return g
