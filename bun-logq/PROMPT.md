You are working in `logq`, a TypeScript project run with Bun (current directory, no dependencies to install, no network needed). See `README.md`.

Bug report (from our Windows users; possibly two bugs, possibly one):

1. Following the README, a folder path that ends with a backslash is written with `\\` at the end, but the query

   ```
   path:"C:\\Logs\\"
   ```

   fails with `logq: unterminated string at 5`. The same path with a file name after it, `path:"C:\\Logs\\app.log"`, works.

2. A saved search for a network share works when typed but stops matching after it has been saved. Typed directly, this query matches our backup records (whose `share` field is `\\fileserver\backups`):

   ```
   share:"\\\\fileserver\\backups"
   ```

   After `logq saved add backups 'share:"\\\\fileserver\\backups"'`, `logq saved run backups` matches nothing, and `logq saved show backups` prints `backups: share:"\\fileserver\backups"`.

(The queries above are exactly what we type, inside single quotes in the shell.)

Please find the cause and fix it, and add or adjust tests that cover the bug. Run the tests with `bun test`.
