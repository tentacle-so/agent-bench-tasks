You are working in `gatepol`, the policy engine of our edge gateway: a Go module in the current directory (standard library only, no network needed). See `README.md`.

Bug report:

Since we gave our customer `acme` a contractual limit on `/export`, customer `beta` is being throttled on `/export` too. beta has no `/export` limit of its own, so it should get the default of 10/min with burst 2, but it gets HTTP 429 after 7 quick requests. This is the relevant part of our configuration:

```
defaults {
  limit /export 10/min burst 2
  limit /api/** 600/min burst 50
  timeout 30s
}
tenant acme {
  limit /export 5/min
  allow 10.0.0.0/8
  plan enterprise
}
tenant beta {
  timeout 10s
  plan standard
}
```

Replaying an access log with `gatepol -config gw.conf -replay access.log` reproduces it: eight `GET /export` requests from beta in the same second end with

```
2027-03-02T09:14:07Z beta GET /export -> 429 rate limit 5/min burst 2 exceeded on /export (retry in 12s)
```

acme itself behaves as expected (5/min, and it keeps the default burst of 2, which is what we want). We suspect the token bucket code in `internal/ratelimit`, which was refactored recently, but its tests pass.

Please find the cause and fix it, and add or adjust unit tests that cover the bug. Run the tests with `go test ./...`.
