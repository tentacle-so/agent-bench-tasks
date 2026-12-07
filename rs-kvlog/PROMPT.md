You are working in `kvlog`, a small Rust key-value store (crate in the current directory, no external dependencies, no network needed). See `README.md`.

Bug report:

We store user profiles in kvlog and since we launched in France and Japan some values come back broken.

- Right after `put("city:zurich", "Zürich")`, `get("city:zurich")` returns `Err(Corrupt { offset: …, reason: "checksum mismatch" })`. Values in plain ASCII work fine.
- After a restart, `Store::open` on the same directory fails with `corrupt record at offset …: checksum mismatch`, so the whole store is unusable until we delete the file.
- An operator also noticed that a `compact` run on a store whose values had accents ("état", "café") left the store returning errors or wrong data for some keys until the process was restarted.

Values can be any UTF-8 text (accents, CJK, emoji), and so can keys.

Please find the cause and fix it, and add or adjust tests that cover the bug. Run the tests with `cargo test`.
