"""The build graph: targets, their (resolved) dependencies, and transitive queries.

Dependencies are stored as written in the BUILD files and resolved to canonical labels on use. Transitive results
(``closure``) are memoised; every mutation of the graph bumps ``version``, which invalidates the memo.
"""

from __future__ import annotations

from collections import defaultdict
from dataclasses import dataclass, field
from typing import Iterable, Iterator

from .labels import Label, LabelError, parse_label


class UnknownTargetError(KeyError):
    def __init__(self, label: str, referrer: str | None = None):
        msg = f"unknown target {label}" + (f" (referenced by {referrer})" if referrer else "")
        super().__init__(msg)
        self.label, self.referrer = label, referrer

    def __str__(self) -> str:  # KeyError quotes its argument; keep the message readable
        return self.args[0]


class CycleError(ValueError):
    def __init__(self, cycle: list[Label]):
        super().__init__("dependency cycle: " + " -> ".join(str(l) for l in cycle))
        self.cycle = cycle


@dataclass
class Target:
    label: Label
    kind: str = "lib"
    srcs: tuple[str, ...] = ()       # paths relative to the workspace root
    raw_deps: tuple[str, ...] = ()   # as written in the BUILD file
    tags: frozenset[str] = frozenset()
    visibility: str = "public"

    @property
    def package(self) -> str:
        return self.label.package


@dataclass
class Stats:
    closure_hits: int = 0
    closure_misses: int = 0
    resolutions: int = 0
    invalidations: int = 0


class Graph:
    def __init__(self) -> None:
        self._targets: dict[Label, Target] = {}
        self._aliases: dict[tuple[str, str], Label] = {}  # (package, spelling) -> canonical label
        self._version = 0
        self._closure_cache: dict[Label, frozenset[Label]] = {}
        self._cache_version = 0
        self._rdeps_cache: dict[Label, set[Label]] | None = None
        self.stats = Stats()

    # ---- mutation -------------------------------------------------------------------------------------------
    @property
    def version(self) -> int:
        return self._version

    def _touch(self) -> None:
        self._version += 1

    def add_target(self, t: Target) -> None:
        if t.label in self._targets:
            raise ValueError(f"duplicate target {t.label}")
        self._targets[t.label] = t
        self._touch()

    def remove_target(self, label: Label | str) -> Target:
        lab = self._lab(label)
        t = self._targets.pop(lab)
        self._touch()
        return t

    def add_alias(self, package: str, spelling: str, target: Label) -> None:
        """Record that ``spelling`` written in ``package`` means ``target``."""
        self._aliases[(package, spelling)] = target
        self._touch()

    # ---- lookup ---------------------------------------------------------------------------------------------
    def _lab(self, label: Label | str) -> Label:
        return label if isinstance(label, Label) else parse_label(label)

    def __contains__(self, label: object) -> bool:
        try:
            return self._lab(label) in self._targets  # type: ignore[arg-type]
        except LabelError:
            return False

    def __len__(self) -> int:
        return len(self._targets)

    def __iter__(self) -> Iterator[Target]:
        return iter(sorted(self._targets.values(), key=lambda t: t.label))

    def target(self, label: Label | str) -> Target:
        lab = self._lab(label)
        try:
            return self._targets[lab]
        except KeyError:
            raise UnknownTargetError(str(lab)) from None

    def labels(self) -> list[Label]:
        return sorted(self._targets)

    def aliases(self) -> dict[str, str]:
        """Non-canonical spellings seen so far: ``"pkg|spelling" -> canonical``, sorted by key."""
        return {f"{p}|{s}": str(l) for (p, s), l in sorted(self._aliases.items())}

    # ---- resolution -----------------------------------------------------------------------------------------
    def resolve(self, spelling: str, package: str, referrer: Label | None = None) -> Label:
        """Resolve a dependency as written in ``package``'s BUILD file to an existing target's label."""
        self.stats.resolutions += 1
        known = self._aliases.get((package, spelling))
        if known is not None:
            lab = known
        else:
            lab = parse_label(spelling, package)
        if lab not in self._targets:
            raise UnknownTargetError(str(lab), str(referrer) if referrer else None)
        if spelling != str(lab):
            self.add_alias(package, spelling, lab)
        return lab

    def deps(self, label: Label | str) -> list[Label]:
        """Direct dependencies, resolved, in BUILD-file order without duplicates."""
        t = self.target(label)
        out: list[Label] = []
        seen: set[Label] = set()
        for d in t.raw_deps:
            lab = self.resolve(d, t.package, t.label)
            if lab not in seen:
                seen.add(lab)
                out.append(lab)
        return out

    # ---- transitive queries ---------------------------------------------------------------------------------
    def _check_cache(self) -> None:
        if self._cache_version != self._version:
            self._closure_cache.clear()
            self._rdeps_cache = None
            self._cache_version = self._version
            self.stats.invalidations += 1

    def closure(self, label: Label | str) -> frozenset[Label]:
        """All transitive dependencies of ``label`` (not including itself). Raises CycleError on a cycle."""
        return self._closure(self._lab(label), ())

    def _closure(self, lab: Label, stack: tuple[Label, ...]) -> frozenset[Label]:
        self._check_cache()
        hit = self._closure_cache.get(lab)
        if hit is not None:
            self.stats.closure_hits += 1
            return hit
        self.stats.closure_misses += 1
        if lab in stack:
            i = stack.index(lab)
            raise CycleError(list(stack[i:]) + [lab])
        acc: set[Label] = set()
        for d in self.deps(lab):
            acc.add(d)
            acc |= self._closure(d, stack + (lab,))
        res = frozenset(acc)
        self._closure_cache[lab] = res
        return res

    def rdeps(self, label: Label | str) -> set[Label]:
        """Direct reverse dependencies."""
        self._check_cache()
        if self._rdeps_cache is None:
            m: dict[Label, set[Label]] = defaultdict(set)
            for t in list(self._targets.values()):
                for d in self.deps(t.label):
                    m[d].add(t.label)
            self._check_cache()
            self._rdeps_cache = dict(m)
        return set(self._rdeps_cache.get(self._lab(label), set()))

    def reverse_closure(self, labels: Iterable[Label | str]) -> set[Label]:
        """Every target that depends (transitively) on any of ``labels``."""
        start = [self._lab(l) for l in labels]
        out: set[Label] = set()
        todo = list(start)
        while todo:
            cur = todo.pop()
            for r in self.rdeps(cur):
                if r not in out:
                    out.add(r)
                    todo.append(r)
        return out

    def find_cycles(self) -> list[list[Label]]:
        """All elementary cycles found by a DFS (each reported once, starting at its smallest label)."""
        color: dict[Label, int] = {}
        stack: list[Label] = []
        found: dict[tuple[Label, ...], list[Label]] = {}

        def visit(lab: Label) -> None:
            color[lab] = 1
            stack.append(lab)
            for d in self.deps(lab):
                c = color.get(d, 0)
                if c == 0:
                    visit(d)
                elif c == 1:
                    cyc = stack[stack.index(d):]
                    k = cyc.index(min(cyc))
                    norm = tuple(cyc[k:] + cyc[:k])
                    found.setdefault(norm, list(norm) + [norm[0]])
            stack.pop()
            color[lab] = 2

        for lab in self.labels():
            if color.get(lab, 0) == 0:
                visit(lab)
        return [found[k] for k in sorted(found)]

    def check(self) -> list[str]:
        """Validation problems: unknown deps, private deps used from another package, test targets used as deps."""
        problems: list[str] = []
        for t in self:
            for d in t.raw_deps:
                try:
                    lab = self.resolve(d, t.package, t.label)
                except (UnknownTargetError, LabelError) as e:
                    problems.append(f"{t.label}: {e}")
                    continue
                dep = self._targets[lab]
                if dep.visibility == "private" and dep.package != t.package:
                    problems.append(f"{t.label}: depends on private target {lab}")
                if dep.kind == "test":
                    problems.append(f"{t.label}: depends on test target {lab}")
        for cyc in self.find_cycles():
            problems.append("cycle: " + " -> ".join(str(l) for l in cyc))
        return problems
