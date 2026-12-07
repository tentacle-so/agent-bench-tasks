"""Graph metrics for the weekly build-health report, and DOT / JSON export."""

from __future__ import annotations

import json
from dataclasses import dataclass
from functools import lru_cache

from .graph import Graph
from .labels import Label


@dataclass(frozen=True)
class TargetMetrics:
    label: Label
    fan_out: int      # direct deps
    fan_in: int       # direct reverse deps
    closure: int      # transitive deps
    depth: int        # longest dependency chain below the target (0 for a leaf)


def target_metrics(g: Graph) -> list[TargetMetrics]:
    """Metrics for every target, sorted by label."""
    depth_of = _depths(g)
    out = []
    for t in g:
        out.append(TargetMetrics(
            label=t.label,
            fan_out=len(g.deps(t.label)),
            fan_in=len(g.rdeps(t.label)),
            closure=len(g.closure(t.label)),
            depth=depth_of[t.label],
        ))
    return out


def _depths(g: Graph) -> dict[Label, int]:
    @lru_cache(maxsize=None)
    def depth(lab: Label) -> int:
        ds = g.deps(lab)
        return 0 if not ds else 1 + max(depth(d) for d in ds)

    return {lab: depth(lab) for lab in g.labels()}


def critical_path(g: Graph, root: Label | str) -> list[Label]:
    """The longest dependency chain starting at ``root`` (ties: smallest label first)."""
    lab = g.target(root).label
    best: dict[Label, list[Label]] = {}

    def longest(cur: Label) -> list[Label]:
        if cur in best:
            return best[cur]
        tails = [longest(d) for d in sorted(g.deps(cur))]
        path = [cur] + (max(tails, key=len) if tails else [])
        best[cur] = path
        return path

    return longest(lab)


def hotspots(g: Graph, top: int = 10) -> list[tuple[Label, int]]:
    """Targets with the most transitive dependents: a change there rebuilds the most. Sorted by count desc, label."""
    counts = []
    for t in g:
        counts.append((t.label, len(g.reverse_closure([t.label]))))
    counts.sort(key=lambda x: (-x[1], x[0]))
    return counts[:top]


def to_dot(g: Graph, roots: list[Label | str] | None = None) -> str:
    """Graphviz DOT of the whole graph or of ``roots`` and their transitive deps."""
    if roots:
        keep: set[Label] = set()
        for r in roots:
            lab = g.target(r).label
            keep.add(lab)
            keep |= g.closure(lab)
    else:
        keep = set(g.labels())
    lines = ["digraph build {", "  rankdir=LR;", "  node [shape=box, fontsize=10];"]
    for lab in sorted(keep):
        t = g.target(lab)
        style = {"bin": ", style=bold", "test": ", style=dashed"}.get(t.kind, "")
        lines.append(f'  "{lab}" [label="{lab.package}:{lab.name}"{style}];')
    for lab in sorted(keep):
        for d in g.deps(lab):
            if d in keep:
                lines.append(f'  "{lab}" -> "{d}";')
    lines.append("}")
    return "\n".join(lines) + "\n"


def to_json(g: Graph) -> str:
    """Stable JSON: {"targets": [{"label", "kind", "srcs", "deps" (canonical), "tags", "visibility"}]}."""
    items = []
    for t in g:
        items.append({
            "label": str(t.label),
            "kind": t.kind,
            "srcs": list(t.srcs),
            "deps": [str(d) for d in g.deps(t.label)],
            "tags": sorted(t.tags),
            "visibility": t.visibility,
        })
    return json.dumps({"targets": items}, indent=2, sort_keys=True) + "\n"
