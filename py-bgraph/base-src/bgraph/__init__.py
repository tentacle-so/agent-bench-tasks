"""bgraph: build-graph queries for a monorepo.

    from bgraph import load_workspace
    g = load_workspace("path/to/repo")
    g.closure("//app:server")              # transitive dependencies
    impacted(g, ["lib/money/round.py"])     # targets to rebuild/test for a change
"""

from .labels import Label, LabelError, parse_label
from .graph import Graph, CycleError, UnknownTargetError, Target
from .buildfile import BuildFileError, parse_build_file
from .workspace import load_workspace
from .query import impacted, owners, somepath, topo_order

__all__ = [
    "Label", "LabelError", "parse_label",
    "Graph", "CycleError", "UnknownTargetError", "Target",
    "BuildFileError", "parse_build_file", "load_workspace",
    "impacted", "owners", "somepath", "topo_order",
]
