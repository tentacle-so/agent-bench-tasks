import pytest

from bgraph.buildfile import BuildFileError, TargetDecl, format_build_file, parse_build_file

TEXT = """
# money package
target money
  srcs money.py round.py
  deps //base:log fx   # fx is local
  deps //base:config
  tags core
target money_test
  kind test
  srcs money_test.py
  deps :money
  visibility private
"""


def test_parse():
    ds = parse_build_file(TEXT)
    assert [d.name for d in ds] == ["money", "money_test"]
    m = ds[0]
    assert m.kind == "lib" and m.srcs == ["money.py", "round.py"]
    assert m.deps == ["//base:log", "fx", "//base:config"]
    assert m.tags == ["core"] and m.line == 3
    assert ds[1].kind == "test" and ds[1].visibility == "private"


@pytest.mark.parametrize("text,line,fragment", [
    ("  srcs a.py\n", 1, "outside a target"),
    ("target a b\n", 1, "expected 'target NAME'"),
    ("target a\ntarget a\n", 2, "declared twice"),
    ("target a\n  kind service\n", 2, "kind must be"),
    ("target a\n  colour red\n", 2, "unknown attribute"),
    ("target a\n  visibility friends\n", 2, "visibility"),
    ("target a\n  srcs x.py x.py\n", 1, "twice"),
])
def test_errors(text, line, fragment):
    with pytest.raises(BuildFileError) as ei:
        parse_build_file(text, "pkg/BUILD")
    assert ei.value.line == line and fragment in str(ei.value) and str(ei.value).startswith(f"pkg/BUILD:{line}:")


def test_format_round_trip():
    ds = parse_build_file(TEXT)
    again = parse_build_file(format_build_file(ds))
    strip = lambda xs: [(d.name, d.kind, d.srcs, d.deps, d.tags, d.visibility) for d in xs]
    assert strip(again) == strip(ds)
    assert format_build_file([TargetDecl(name="x", line=1)]) == "target x\n"
    assert format_build_file([]) == ""
