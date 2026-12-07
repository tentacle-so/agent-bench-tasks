from pathlib import Path

import pytest

from bgraph import Graph, load_workspace
from bgraph.workspace import add_package

EXAMPLE = Path(__file__).resolve().parent.parent / "examples" / "shop"


@pytest.fixture
def shop() -> Graph:
    return load_workspace(EXAMPLE)


def make_graph(packages: dict[str, str]) -> Graph:
    """Build a graph from {package: BUILD text}."""
    g = Graph()
    for pkg, text in packages.items():
        add_package(g, pkg, text, f"{pkg}/BUILD")
    return g
