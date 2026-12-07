# bgraph

Build-graph queries for our monorepo. Every directory with a `BUILD` file is a package; `bgraph` loads them all and
answers dependency questions. CI uses `bgraph impacted <changed files> --kind test` to pick the tests to run.
Pure Python (3.11+), no dependencies; tests use pytest.

```
python -m bgraph -C examples/shop deps -t //app:server
python -m bgraph -C examples/shop rdeps //base:config
python -m bgraph -C examples/shop impacted lib/money/fx.py --kind test
python -m bgraph -C examples/shop path //app:server //base:log
python -m bgraph -C examples/shop check
python -m pytest
```

## BUILD files

```
target money
  srcs money.py round.py
  deps //base:log fx
target money_test
  kind test
  srcs money_test.py
  deps :money //base:testing
```

Label spellings accepted in `deps` (see `bgraph/labels.py`): `//pkg/path:name` (canonical), `//pkg/path`
(= `//pkg/path:path`), `:name` and `name` (same package).

## Modules

| module | role |
|---|---|
| `labels.py` | label parsing and canonical form |
| `buildfile.py` | BUILD file parser / formatter |
| `graph.py` | the graph: targets, dependency resolution, memoised transitive closure, reverse deps, cycles, checks |
| `workspace.py` | loads every BUILD file under a root |
| `query.py` | owners of files, impacted targets, topological order, shortest path |
| `synth.py` | synthetic layered workspaces (tests, benchmarks) |
| `cli.py` | `python -m bgraph` |
