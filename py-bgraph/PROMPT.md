You are working in `bgraph`, a pure-Python tool (package in the current directory, standard library only; tests use pytest, already installed; no network needed). See `README.md`.

Bug report:

CI runs `python -m bgraph impacted <changed files> --kind test` on every pull request to pick the tests to run. On our monorepo (about 3,200 targets) that used to take well under a second. Last week we ran a cleanup that rewrote the `deps` in all BUILD files to the shorter label forms the README allows (`//lib/money` instead of `//lib/money:money`, `:cart` for targets in the same package), and since then `impacted` does not finish any more: we killed it after 10 minutes. `deps -t` on a top-level target is just as slow. Nothing else changed, and the results we got on smaller sub-trees before killing it were correct.

`bgraph.synth.layered(15, 200, 3, style="short")` builds a graph of a similar shape if you need one; with `style="canonical"` it is fast.

Please find the cause and fix it so that `impacted` is fast again with any accepted label spelling, without changing any query results or other behaviour (for example, `bgraph aliases` must keep listing the spellings that were resolved). Add or adjust tests that cover the problem, and run the test suite with `python -m pytest`.
