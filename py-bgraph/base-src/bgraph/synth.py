"""Synthetic workspaces for tests and benchmarks.

``layered(layers, width, fanout)`` builds ``layers`` x ``width`` library targets; every target of layer i depends on
``fanout`` targets of layer i+1 (the last layer has no deps), plus one test target per library in layer 0. Packages are
``l<i>/p<j>`` with one library each, so cross-package deps are the norm, like in a real monorepo.

``style`` controls how deps are spelled in the generated BUILD texts:
  canonical  //l1/p3:p3
  short      //l1/p3          (package shorthand)
  mixed      alternates canonical and short
"""

from __future__ import annotations

import random

from .graph import Graph
from .workspace import add_package

STYLES = ("canonical", "short", "mixed")


def _spell(pkg: str, name: str, style: str, i: int) -> str:
    if style == "canonical" or (style == "mixed" and i % 2 == 0):
        return f"//{pkg}:{name}"
    return f"//{pkg}"


def layered_texts(layers: int, width: int, fanout: int, style: str = "canonical", seed: int = 0) -> dict[str, str]:
    """BUILD file text per package."""
    if style not in STYLES:
        raise ValueError(f"style must be one of {STYLES}")
    rng = random.Random(seed)
    texts: dict[str, str] = {}
    n = 0
    for i in range(layers):
        for j in range(width):
            pkg = f"l{i}/p{j}"
            name = f"p{j}"
            lines = [f"target {name}", f"  srcs {name}.py"]
            if i + 1 < layers:
                picks = sorted(rng.sample(range(width), min(fanout, width)))
                deps = []
                for k in picks:
                    deps.append(_spell(f"l{i + 1}/p{k}", f"p{k}", style, n))
                    n += 1
                lines.append("  deps " + " ".join(deps))
            if i == 0:
                lines += [f"target {name}_test", "  kind test", f"  srcs {name}_test.py", f"  deps :{name}"]
            texts[pkg] = "\n".join(lines) + "\n"
    return texts


def layered(layers: int, width: int, fanout: int, style: str = "canonical", seed: int = 0) -> Graph:
    g = Graph()
    for pkg, text in layered_texts(layers, width, fanout, style, seed).items():
        add_package(g, pkg, text, f"{pkg}/BUILD")
    return g
