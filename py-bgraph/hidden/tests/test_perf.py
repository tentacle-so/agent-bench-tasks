"""Large graphs: queries must finish in seconds whatever label spelling the BUILD files use."""

import contextlib
import io
import signal
import time

import pytest

from bgraph import impacted, load_workspace
from bgraph.cli import run
from bgraph.synth import layered, layered_texts


@contextlib.contextmanager
def deadline(seconds: float):
    def boom(signum, frame):
        raise TimeoutError(f"query took longer than {seconds}s")

    old = signal.signal(signal.SIGALRM, boom)
    signal.setitimer(signal.ITIMER_REAL, seconds)
    try:
        yield
    finally:
        signal.setitimer(signal.ITIMER_REAL, 0)
        signal.signal(signal.SIGALRM, old)


@pytest.mark.parametrize("style", ["short", "mixed"])
def test_closure_large_graph(style):
    ref = layered(18, 40, 3, style="canonical", seed=5)
    g = layered(18, 40, 3, style=style, seed=5)
    with deadline(15):
        got = g.closure("//l0/p0:p0")
    assert got == ref.closure("//l0/p0:p0")
    assert len(got) > 300


@pytest.mark.parametrize("style", ["short", "mixed"])
def test_impacted_large_graph(style):
    ref = layered(14, 80, 3, style="canonical", seed=11)
    g = layered(14, 80, 3, style=style, seed=11)
    changed = ["l13/p7/p7.py", "l9/p40/p40.py"]
    want = impacted(ref, changed, kinds=["test"])
    t = time.monotonic()
    with deadline(20):
        got = impacted(g, changed, kinds=["test"])
    assert got == want and len(got) > 10, (len(got), time.monotonic() - t)


def test_impacted_monorepo_size():
    # ~3,200 targets like the reporter's workspace: must stay well under a few seconds
    # (reference: ~0.3 s on a laptop; a fix that still drops the memo on every new spelling takes ~30 s)
    g = layered(15, 200, 3, style="short", seed=11)
    with deadline(8):
        got = impacted(g, ["l14/p7/p7.py"], kinds=["test"])
    assert len(got) == 200


def test_aliases_still_recorded_on_large_graph():
    g = layered(10, 30, 3, style="short", seed=2)
    with deadline(15):
        g.closure("//l0/p3:p3")
        g.check()
    al = g.aliases()
    assert any(k.startswith("l0/p3|//l1/") for k in al)
    assert all(v.endswith(":" + v.rsplit("/", 1)[-1].split(":")[0]) for v in al.values())


def test_cli_impacted_on_large_workspace(tmp_path):
    for pkg, text in layered_texts(12, 60, 3, style="mixed", seed=4).items():
        d = tmp_path / pkg
        d.mkdir(parents=True)
        (d / "BUILD").write_text(text)
    out, err = io.StringIO(), io.StringIO()
    with deadline(25):
        rc = run(["-C", str(tmp_path), "impacted", "l11/p0/p0.py", "--kind", "test"], out, err)
    assert rc == 0, err.getvalue()
    lines = out.getvalue().splitlines()
    assert lines and all(l.endswith("_test") for l in lines)
    ref = load_workspace(tmp_path)
    assert lines == [str(l) for l in impacted(ref, ["l11/p0/p0.py"], kinds=["test"])]


def test_repeated_queries_stay_fast():
    g = layered(12, 50, 3, style="short", seed=8)
    with deadline(20):
        for i in range(0, 50, 5):
            g.closure(f"//l0/p{i}:p{i}")
        for lab in g.labels()[:200]:
            g.rdeps(lab)
