You are working in `ledgerd`, a Go module in the current directory (standard library only, no network needed). See `README.md`.

Bug report:

We import our nightly account events with

    ledgerd -in events.jsonl -autoscale -min 1 -max 12 -dead dead.tsv

and some nights the run exits with status 3 and `dead.tsv` lists a handful of events with reason `seq_gap`. Those events are never applied, so the affected accounts end up with wrong balances. The input is fine: every account's events are in order with no missing sequence numbers (we checked with a script), and re-running the same file gives zero gaps one time and a different handful the next. It only happens on the big nights, when the import starts with a large backlog and applying each event is slow (production writes every applied event to an audit store); small files never show it.

A correctly ordered stream must never produce sequence gaps, and the import must keep using several workers when the backlog is large (running everything on one worker is not an option for us).

Please find the cause and fix it, and add or adjust unit tests that cover the bug. Run the tests with `go test ./...`.
