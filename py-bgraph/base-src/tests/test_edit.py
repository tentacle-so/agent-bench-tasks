import shutil

import pytest

from bgraph import load_workspace, parse_label
from bgraph.edit import EditError, add_dep, apply_rename, remove_dep, rename_in_text, respell

from conftest import EXAMPLE

TEXT = "target a\n  deps //x/y :b\ntarget b\n"


def test_add_dep():
    out = add_dep(TEXT, "p", "b", "//x/y:y")
    assert out == "target a\n  deps //x/y :b\ntarget b\n  deps //x/y:y\n"
    assert add_dep(TEXT, "p", "a", "//x/y:y") == "target a\n  deps //x/y :b\ntarget b\n"  # same label, other spelling
    with pytest.raises(EditError):
        add_dep(TEXT, "p", "zzz", ":a")


def test_remove_dep():
    assert remove_dep(TEXT, "p", "a", "//p:b") == "target a\n  deps //x/y\ntarget b\n"
    with pytest.raises(EditError):
        remove_dep(TEXT, "p", "b", ":a")


@pytest.mark.parametrize("spelling,pkg,old,new,want", [
    ("//lib/money", "app", "//lib/money:money", "//lib/money:cash", "//lib/money:cash"),
    ("//lib/money:money", "app", "//lib/money:money", "//lib/money:cash", "//lib/money:cash"),
    (":cart", "app", "//app:cart", "//app:basket", ":basket"),
    ("cart", "app", "//app:cart", "//app:basket", "basket"),
    ("//lib/x:old", "app", "//lib/x:old", "//lib/x:x", "//lib/x:x"),
    ("//lib/x", "app", "//lib/x:x", "//lib/x:y", "//lib/x:y"),
    ("//other:thing", "app", "//lib/x:old", "//lib/x:x", "//other:thing"),
])
def test_respell(spelling, pkg, old, new, want):
    assert respell(spelling, pkg, parse_label(old), parse_label(new)) == want


def test_rename_in_text():
    out = rename_in_text("target cart\ntarget cart_test\n  deps :cart\n", "app", parse_label("//app:cart"), parse_label("//app:basket"))
    assert out == "target basket\ntarget cart_test\n  deps :basket\n"


def test_apply_rename(tmp_path):
    ws = tmp_path / "shop"
    shutil.copytree(EXAMPLE, ws)
    changed = apply_rename(ws, "//lib/money:money", "//lib/money:cash")
    assert sorted(p.relative_to(ws).as_posix() for p in changed) == ["app/BUILD", "lib/money/BUILD"]
    g = load_workspace(ws)
    assert "//lib/money:cash" in [str(l) for l in g.deps("//app:server")]
    assert g.check() == []
    with pytest.raises(EditError):
        apply_rename(ws, "//lib/money:cash", "//lib/cash:cash")
