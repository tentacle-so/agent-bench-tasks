import json

from bgraph.metrics import critical_path, hotspots, target_metrics, to_dot, to_json


def test_target_metrics(shop):
    m = {str(x.label): x for x in target_metrics(shop)}
    s = m["//app:server"]
    assert (s.fan_out, s.fan_in, s.closure, s.depth) == (3, 0, 6, 5)
    log = m["//base:log"]
    assert log.fan_out == 0 and log.depth == 0 and log.fan_in == 4


def test_critical_path(shop):
    assert [str(l) for l in critical_path(shop, "//app:server")] == [
        "//app:server", "//app:cart", "//lib/money:money", "//lib/money:fx", "//base:config", "//base:log",
    ]
    assert [str(l) for l in critical_path(shop, "//lib/http:http")] == ["//lib/http:http", "//base:config", "//base:log"]


def test_hotspots(shop):
    top = hotspots(shop, 2)
    assert [str(l) for l, _ in top] == ["//base:log", "//base:config"]
    assert top[0][1] == len(shop) - 1


def test_dot_subgraph(shop):
    dot = to_dot(shop, ["//app:cart"])
    assert dot.startswith("digraph build {")
    assert '"//app:cart" -> "//lib/money:money";' in dot
    assert "//lib/http:http" not in dot
    assert 'style=dashed' not in dot
    assert 'style=bold' in to_dot(shop)


def test_json(shop):
    data = json.loads(to_json(shop))
    by = {t["label"]: t for t in data["targets"]}
    assert by["//app:server"]["deps"] == ["//lib/http:http", "//lib/money:money", "//app:cart"]
    assert by["//lib/money:fx"]["visibility"] == "private"
    assert by["//lib/money:money"]["tags"] == ["core"]
