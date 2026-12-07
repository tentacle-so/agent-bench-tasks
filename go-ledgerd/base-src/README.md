# ledgerd

Imports account event streams (JSON lines) into an in-memory ledger. Go standard library only.

```
go run ./cmd/ledgerd -gen 200x300 > /tmp/events.jsonl
go run ./cmd/ledgerd -in /tmp/events.jsonl -workers 4 -metrics
go run ./cmd/ledgerd -in /tmp/events.jsonl -autoscale -min 1 -max 12
go test ./...
```

## Events

```json
{"account":"acc-1","seq":1,"kind":"open","currency":"EUR","at":"2027-01-02T10:00:00Z"}
{"account":"acc-1","seq":2,"kind":"deposit","amount":1500}
{"account":"acc-1","seq":3,"kind":"hold","amount":200,"ref":"card-77"}
{"account":"acc-1","seq":4,"kind":"capture","ref":"card-77"}
```

Kinds: `open`, `deposit`, `withdraw`, `hold`, `release`, `capture` (amount 0 = whole hold), `close`.
Amounts are minor units. Every account has its own sequence starting at 1 with the `open` event.

## Design

| package | role |
|---|---|
| `internal/event` | event type, validation, JSON-lines reader |
| `internal/ledger` | balances, holds, per-account sequence check, snapshots |
| `internal/dispatch` | keyed worker pool: a key always maps to one worker, so tasks of a key run in order |
| `internal/autoscale` | grows/shrinks the pool from its backlog (depth per worker), with a cooldown |
| `internal/ingest` | reads the stream (one goroutine), submits each event keyed by account, dead-letters failures |
| `internal/metrics` | counters/gauges with a text dump |
| `cmd/ledgerd` | CLI |

Sequence rules (ledger): `seq == last+1` is applied; `seq <= last` is a duplicate (replay, dropped and counted);
`seq > last+1` is a gap (dead-lettered with reason `seq_gap`, sequence not consumed). Business-rule rejections
(insufficient funds, unknown hold, …) consume the sequence number. `ledgerd` exits with status 3 when there were gaps.
