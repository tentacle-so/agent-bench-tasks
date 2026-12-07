"""Command line: ``python -m bgraph [-C ROOT] [--stats] COMMAND ...``

    deps LABEL [--transitive]     direct (or transitive) dependencies
    rdeps LABEL [--transitive]    direct (or transitive) reverse dependencies
    impacted FILE... [--kind K]   targets to rebuild/test for changed files (CI uses --kind test)
    path FROM TO                  a shortest dependency path
    topo [LABEL...]               build order
    check                         validation problems (exit 1 if any)
    aliases                       non-canonical label spellings seen while resolving

``--stats`` prints resolution/cache counters to stderr after the command (debugging).
"""

from __future__ import annotations

import argparse
import sys

from .graph import CycleError, UnknownTargetError
from .labels import LabelError
from .query import impacted, somepath, topo_order
from .workspace import load_workspace


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="bgraph", description="build-graph queries")
    p.add_argument("-C", dest="root", default=".", help="workspace root (default: .)")
    p.add_argument("--stats", action="store_true", help="print cache statistics to stderr at the end")
    sub = p.add_subparsers(dest="cmd", required=True)
    for name in ("deps", "rdeps"):
        s = sub.add_parser(name)
        s.add_argument("label")
        s.add_argument("--transitive", "-t", action="store_true")
    s = sub.add_parser("impacted")
    s.add_argument("files", nargs="+")
    s.add_argument("--kind", action="append")
    s = sub.add_parser("path")
    s.add_argument("src")
    s.add_argument("dst")
    s = sub.add_parser("topo")
    s.add_argument("labels", nargs="*")
    sub.add_parser("check")
    sub.add_parser("aliases")
    return p


def run(argv: list[str], out=sys.stdout, err=sys.stderr) -> int:
    args = build_parser().parse_args(argv)
    try:
        g = load_workspace(args.root)
        rc = 0
        if args.cmd == "deps":
            labs = sorted(g.closure(args.label)) if args.transitive else g.deps(args.label)
            for l in labs:
                print(l, file=out)
        elif args.cmd == "rdeps":
            lab = g.target(args.label).label
            labs = g.reverse_closure([lab]) if args.transitive else g.rdeps(lab)
            for l in sorted(labs):
                print(l, file=out)
        elif args.cmd == "impacted":
            for l in impacted(g, args.files, args.kind):
                print(l, file=out)
        elif args.cmd == "path":
            p = somepath(g, args.src, args.dst)
            if p is None:
                print(f"no path from {args.src} to {args.dst}", file=err)
                rc = 1
            else:
                print(" -> ".join(str(l) for l in p), file=out)
        elif args.cmd == "topo":
            for l in topo_order(g, args.labels or None):
                print(l, file=out)
        elif args.cmd == "check":
            problems = g.check()
            for pr in problems:
                print(pr, file=out)
            rc = 1 if problems else 0
        elif args.cmd == "aliases":
            g.check()
            for k, v in g.aliases().items():
                print(f"{k} -> {v}", file=out)
        if args.stats:
            s = g.stats
            print(f"targets={len(g)} resolutions={s.resolutions} closure hits={s.closure_hits} "
                  f"misses={s.closure_misses} invalidations={s.invalidations}", file=err)
        return rc
    except (UnknownTargetError, LabelError, CycleError) as e:
        print(f"bgraph: {e}", file=err)
        return 2


def main() -> None:
    sys.exit(run(sys.argv[1:]))
