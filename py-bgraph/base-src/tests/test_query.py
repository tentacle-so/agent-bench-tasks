from bgraph import impacted, owners, somepath, topo_order


def S(labels):
    return [str(l) for l in labels]


def test_owners(shop):
    got = owners(shop, ["lib/money/round.py", "./app/cart.py", "README.md"])
    assert {k: S(v) for k, v in got.items()} == {
        "lib/money/round.py": ["//lib/money:money"],
        "./app/cart.py": ["//app:cart"],
        "README.md": [],
    }


def test_impacted(shop):
    assert S(impacted(shop, ["lib/money/fx.py"])) == [
        "//app:cart", "//app:cart_test", "//app:server", "//lib/money:fx", "//lib/money:money", "//lib/money:money_test",
    ]
    assert S(impacted(shop, ["lib/money/fx.py"], kinds=["test"])) == ["//app:cart_test", "//lib/money:money_test"]
    assert impacted(shop, ["docs/index.md"]) == []


def test_impacted_base_change_hits_everything(shop):
    assert len(impacted(shop, ["base/log.py"])) == len(shop)


def test_topo_order(shop):
    order = S(topo_order(shop, ["//app:server"]))
    assert order == ["//base:log", "//base:config", "//lib/http:http", "//lib/money:fx", "//lib/money:money", "//app:cart", "//app:server"]
    full = S(topo_order(shop))
    assert len(full) == len(shop)
    for t in shop:
        for d in shop.deps(t.label):
            assert full.index(str(d)) < full.index(str(t.label))


def test_somepath(shop):
    assert S(somepath(shop, "//app:server", "//base:config")) == ["//app:server", "//lib/http:http", "//base:config"]
    assert somepath(shop, "//base:log", "//app:server") is None
