# logq

A small query language for structured logs (one JSON object per line). TypeScript on Bun, no dependencies.

```
bun src/cli.ts 'level:error AND service:"api gateway"' < examples/app.ndjson
bun src/cli.ts --count 'latency>250ms -path:/health*' < examples/app.ndjson
bun src/cli.ts --explain 'level:error -path:/health* OR status>=500'
bun src/cli.ts saved add slow 'latency>1s' --tag perf      # stored in $LOGQ_SAVED or ./.logq-saved.json
bun src/cli.ts saved run slow < examples/app.ndjson
bun test
```

## Syntax

| query | meaning |
|---|---|
| `level:error` | field matches (case-insensitive; numbers compare numerically) |
| `http.path:/api/*/orders` | unquoted values may use `*` and `?` wildcards; dotted names reach nested fields |
| `level=ERROR`, `level!=ERROR` | exact (case-sensitive) equality / inequality |
| `latency>250ms`, `http.status>=500` | numeric comparison; values may be durations (`ns us ms s m h`, `1m30s`) |
| `trace_id:*` | field exists |
| `timeout`, `"connection reset"` | free text, searched in `msg` / `message` |
| `a b`, `a AND b`, `a OR b`, `NOT a`, `-a`, `( … )` | boolean logic; NOT binds tighter than AND, AND tighter than OR |

Quoted values (`"…"`) are always literal (no wildcards). Inside double quotes `\"` is a quote character and `\\` a
backslash; any other backslash is kept as it is, so `path:"C:\inetpub\logs\w3svc1.log"` works as typed. A value that
ends with a backslash must therefore write it as `\\`: `path:"C:\inetpub\logs\\"`.

Saved searches are stored in canonical form (`--explain` shows it): explicit `AND`/`OR`, `NOT` instead of `-`, and
values quoted and escaped so that the stored text parses back to exactly the same query.

## Layout

`src/lexer.ts` tokens · `src/parser.ts` recursive-descent parser → `src/ast.ts` · `src/format.ts` canonical text ·
`src/eval.ts` evaluation against a record · `src/glob.ts`, `src/duration.ts` · `src/saved.ts` saved searches ·
`src/cli.ts` command line. Tests in `test/`.
