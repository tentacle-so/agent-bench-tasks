import pytest

from bgraph.labels import Label, LabelError, is_canonical, parse_label


@pytest.mark.parametrize("raw,pkg,want", [
    ("//lib/money:money", None, "//lib/money:money"),
    ("//lib/money", None, "//lib/money:money"),
    ("//lib/money:fx", "app", "//lib/money:fx"),
    (":cart", "app", "//app:cart"),
    ("cart", "app", "//app:cart"),
    ("//:root_tool", None, "//:root_tool"),
    (" //base:log ", None, "//base:log"),
])
def test_parse(raw, pkg, want):
    assert str(parse_label(raw, pkg)) == want


@pytest.mark.parametrize("raw,pkg", [
    ("", None),
    ("//", None),
    ("//Lib:x", None),
    ("//lib:", None),
    ("//lib:a b", None),
    (":x", None),
    ("a/b", "pkg"),
    ("x:y", "pkg"),
])
def test_parse_errors(raw, pkg):
    with pytest.raises(LabelError):
        parse_label(raw, pkg)


def test_label_ordering_and_root():
    a, b = Label("a", "z"), Label("b", "a")
    assert sorted([b, a]) == [a, b]
    assert Label("", "x").is_root and str(Label("", "x")) == "//:x"


def test_is_canonical():
    assert is_canonical("//a/b:c")
    assert not is_canonical("//a/b")
    assert not is_canonical(":c")
    assert not is_canonical("//bad label")
