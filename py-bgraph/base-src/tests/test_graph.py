import pytest

from bgraph import CycleError, Label, UnknownTargetError
from bgraph.synth import layered, layered_texts

from conftest import make_graph


def L(s):
    from bgraph import parse_label
    return parse_label(s)


def test_deps_resolve_all_spellings(shop):
    assert [str(l) for l in shop.deps("//app:server")] == ["//lib/http:http", "//lib/money:money", "//app:cart"]
    assert [str(l) for l in shop.deps("//lib/money:money")] == ["//base:log", "//lib/money:fx"]


def test_closure(shop):
    got = sorted(str(l) for l in shop.closure("//app:server"))
    assert got == ["//app:cart", "//base:config", "//base:log", "//lib/http:http", "//lib/money:fx", "//lib/money:money"]
    assert shop.closure("//base:log") == frozenset()


def test_rdeps_and_reverse_closure(shop):
    assert sorted(str(l) for l in shop.rdeps("//lib/money:money")) == ["//app:cart", "//app:server", "//lib/money:money_test"]
    rc = sorted(str(l) for l in shop.reverse_closure(["//lib/money:fx"]))
    assert rc == ["//app:cart", "//app:cart_test", "//app:server", "//lib/money:money", "//lib/money:money_test"]


def test_unknown_dep_reports_referrer():
    g = make_graph({"a": "target a\n  deps //b:missing\n"})
    with pytest.raises(UnknownTargetError) as ei:
        g.deps("//a:a")
    assert ei.value.referrer == "//a:a" and "unknown target //b:missing" in str(ei.value)
    with pytest.raises(UnknownTargetError):
        g.target("//nope:nope")


def test_cycle_detection():
    g = make_graph({
        "a": "target a\n  deps //b\n",
        "b": "target b\n  deps //c:c\n",
        "c": "target c\n  deps //a:a\n",
        "d": "target d\n  deps //a\n",
    })
    with pytest.raises(CycleError) as ei:
        g.closure("//d:d")
    assert [str(l) for l in ei.value.cycle] == ["//a:a", "//b:b", "//c:c", "//a:a"]
    assert [[str(l) for l in c] for c in g.find_cycles()] == [["//a:a", "//b:b", "//c:c", "//a:a"]]


def test_mutation_invalidates_closure():
    g = make_graph({"a": "target a\n  deps //b:b\n", "b": "target b\n"})
    assert g.closure("//a:a") == {L("//b:b")}
    from bgraph import Target
    g.remove_target("//b:b")
    g.add_target(Target(Label("b", "b"), raw_deps=("//c:c",)))
    g.add_target(Target(Label("c", "c")))
    assert g.closure("//a:a") == {L("//b:b"), L("//c:c")}


def test_aliases_are_recorded(shop):
    shop.closure("//app:server")
    al = shop.aliases()
    assert al["app|//lib/http"] == "//lib/http:http"
    assert al["app|:cart"] == "//app:cart"
    assert al["lib/money|fx"] == "//lib/money:fx"
    assert "base|//base:log" not in al  # canonical spellings are not aliases


def test_check(shop):
    assert shop.check() == []
    g = make_graph({
        "a": "target a\n  deps //b:priv //b:t\n",
        "b": "target priv\n  visibility private\ntarget t\n  kind test\n",
    })
    assert g.check() == ["//a:a: depends on private target //b:priv", "//a:a: depends on test target //b:t"]


def test_synth_canonical_small():
    g = layered(4, 5, 2, style="canonical", seed=3)
    assert len(g) == 4 * 5 + 5
    top = g.closure("//l0/p0:p0")
    assert all(l.package.startswith(("l1/", "l2/", "l3/")) for l in top)
    texts = layered_texts(2, 2, 2, style="short")
    assert "deps //l1/p0 //l1/p1" in texts["l0/p0"]


def test_synth_styles_agree():
    a = layered(5, 6, 3, style="canonical", seed=1)
    b = layered(5, 6, 3, style="mixed", seed=1)
    for lab in a.labels():
        assert a.closure(lab) == b.closure(lab)
