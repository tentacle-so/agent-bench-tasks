# kvlog

A small append-only key-value store: one log file per directory, an in-memory index (key → record offset), crash
recovery of a torn last write, and compaction. Rust 2021, no external crates.

```
cargo test
cargo run -- /tmp/kv put user:1 alice
cargo run -- /tmp/kv get user:1
cargo run -- /tmp/kv compact
cargo run -- /tmp/kv dump        # every record with its offset
```

## Log format

Each record is `crc u32 | kind u8 | key_len u16 | val_len u32 | key | value` (little endian); the CRC-32 covers
everything after it. `kind` 1 = put, 2 = delete (empty value). See `src/record.rs`.

## Modules

| module | role |
|---|---|
| `record.rs` | record encoding/decoding |
| `crc.rs` | CRC-32 |
| `reader.rs` | sequential scan of a log buffer (used when opening) |
| `store.rs` | the store: open (index rebuild, torn-tail recovery), put/get/delete, prefix scan, stats, auto-compaction |
| `compact.rs` | rewrites the live records into a new log |
| `bin/kvlog.rs` | CLI |
