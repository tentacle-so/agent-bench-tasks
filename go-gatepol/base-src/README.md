# gatepol

Policy engine of our edge gateway: per-tenant rate limits, allow lists, deny rules and response headers, configured in
a small block language. Go standard library only.

```
go run ./cmd/gatepol -config testdata/gw.conf -check
go run ./cmd/gatepol -config testdata/gw.conf -explain partner-x:/api/v1/items
go run ./cmd/gatepol -config testdata/gw.conf -replay access.log
go test ./...
```

## Configuration

```
defaults {
  limit /export 10/min burst 2      # route pattern, rate, optional burst
  limit /api/** 600/min burst 50
  timeout 30s
  header X-Served-By "gatepol edge"
}
tenant partner-x {
  limit /api/** 120/min             # keeps the inherited burst (50) unless "burst N" is given
  deny /admin/**
  allow 203.0.113.0/24
  plan partner
}
```

A tenant's effective policy = the defaults with the tenant's statements applied on top, in order (see
`internal/policy`). Statements: `limit`, `unlimit`, `timeout`, `header` (value `-` removes an inherited header),
`allow`, `deny`, `plan`. Route patterns: `*` = one segment, a final `**` = any number of segments; the most specific
matching limited route applies.

Rate limits are token buckets per (tenant, route pattern): capacity = rate + burst, refilled continuously
(`internal/ratelimit`). Unknown tenants get the defaults as tenant `anonymous` (or 401 with `-strict`).

## Packages

| package | role |
|---|---|
| `internal/conf` | lexer + parser of the configuration language |
| `internal/policy` | rates, limits, effective policy resolution (defaults + tenant overlay) |
| `internal/route` | route pattern matching and specificity |
| `internal/ratelimit` | token buckets |
| `internal/gateway` | the decision engine (`Decide`), reload, explain |
| `internal/audit` | ring buffer of recent decisions + per-tenant counters |
| `cmd/gatepol` | CLI: check, explain, replay access logs |
