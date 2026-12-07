import io

from bgraph.cli import run

from conftest import EXAMPLE


def cli(*args):
    out, err = io.StringIO(), io.StringIO()
    rc = run(["-C", str(EXAMPLE), *args], out, err)
    return rc, out.getvalue(), err.getvalue()


def test_deps_and_transitive():
    rc, out, _ = cli("deps", "//app:cart")
    assert rc == 0 and out == "//lib/money:money\n"
    rc, out, _ = cli("deps", "-t", "//app:cart")
    assert out.splitlines() == ["//base:config", "//base:log", "//lib/money:fx", "//lib/money:money"]


def test_rdeps():
    rc, out, _ = cli("rdeps", "//base:config")
    assert out.splitlines() == ["//lib/http:http", "//lib/money:fx"]


def test_impacted_tests_only():
    rc, out, _ = cli("impacted", "lib/http/client.py", "--kind", "test")
    assert rc == 0 and out.splitlines() == ["//lib/http:http_test"]


def test_path_and_errors():
    rc, out, _ = cli("path", "//app:cart", "//base:log")
    assert out.strip() == "//app:cart -> //lib/money:money -> //base:log"
    rc, _, err = cli("path", "//base:log", "//app:cart")
    assert rc == 1 and "no path" in err
    rc, _, err = cli("deps", "//nope:x")
    assert rc == 2 and err.startswith("bgraph: unknown target")


def test_check_and_aliases():
    assert cli("check")[0] == 0
    rc, out, _ = cli("aliases")
    assert "app|//lib/money -> //lib/money:money" in out.splitlines()


def test_stats_flag():
    rc, _, err = cli("--stats", "deps", "-t", "//base:config")
    assert rc == 0 and err.startswith("targets=11 ")
