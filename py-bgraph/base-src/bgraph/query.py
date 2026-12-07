"""Higher-level queries used by CI: which targets own a file, which are impacted by a change, build order."""

from __future__ import annotations

import heapq
from collections import deque
from typing import Iterable

from .graph import CycleError, Graph
from .labels import Label


def owners(g: Graph, paths: Iterable[str]) -> dict[str, list[Label]]:
    """Map each path to the targets that list it in ``srcs`` (a path may be owned by several targets)."""
    index: dict[str, list[Label]] = {}
    for t in g:
        for s in t.srcs:
            index.setdefault(s, []).append(t.label)
    return {p: sorted(index.get(p.lstrip("./"), [])) for p in paths}


def impacted(g: Graph, changed: Iterable[str], kinds: Iterable[str] | None = None) -> list[Label]:
    """Targets that must be rebuilt/tested when ``changed`` files change: the owners of the files and every target
    whose transitive dependencies include an owner. Optionally filtered by kind (e.g. ``["test"]``). Sorted."""
    own: set[Label] = set()
    for labs in owners(g, changed).values():
        own.update(labs)
    if not own:
        return []
    want = set(kinds) if kinds else None
    out = []
    for t in g:
        if want is not None and t.kind not in want:
            continue
        if t.label in own or not own.isdisjoint(g.closure(t.label)):
            out.append(t.label)
    return out


def topo_order(g: Graph, roots: Iterable[Label | str] | None = None) -> list[Label]:
    """Dependencies before dependents. With ``roots``, only the roots and their transitive deps. Deterministic:
    among ready targets the smallest label goes first."""
    if roots is None:
        nodes = set(g.labels())
    else:
        nodes = set()
        for r in roots:
            lab = r if isinstance(r, Label) else g.target(r).label
            nodes.add(lab)
            nodes |= g.closure(lab)
    indeg = {n: 0 for n in nodes}
    users: dict[Label, list[Label]] = {n: [] for n in nodes}
    for n in nodes:
        for d in g.deps(n):
            if d in nodes:
                indeg[n] += 1
                users[d].append(n)
    ready = sorted(n for n, k in indeg.items() if k == 0)
    out: list[Label] = []
    heapq.heapify(ready)
    while ready:
        n = heapq.heappop(ready)
        out.append(n)
        for u in users[n]:
            indeg[u] -= 1
            if indeg[u] == 0:
                heapq.heappush(ready, u)
    if len(out) != len(nodes):
        raise CycleError(sorted(n for n, k in indeg.items() if k > 0))
    return out


def somepath(g: Graph, src: Label | str, dst: Label | str) -> list[Label] | None:
    """A shortest dependency path from ``src`` to ``dst`` (BFS), or None."""
    a = src if isinstance(src, Label) else g.target(src).label
    b = dst if isinstance(dst, Label) else g.target(dst).label
    prev: dict[Label, Label | None] = {a: None}
    q = deque([a])
    while q:
        cur = q.popleft()
        if cur == b:
            path = [cur]
            while prev[path[-1]] is not None:
                path.append(prev[path[-1]])  # type: ignore[arg-type]
            return path[::-1]
        for d in g.deps(cur):
            if d not in prev:
                prev[d] = cur
                q.append(d)
    return None
