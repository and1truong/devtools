# ccweb review log

## Review A (Opus review of W1-W3)

Fixed, one commit each (`fix(ccweb-review-a): ...`):

1. WR2: net/http overwrites `r.Host` with the host of an absolute-form target, so a
   mismatch could not be seen. Every request target that is not a path is now `421`; the test
   uses a raw connection.
2. SSE ids: the hub starts its ids at the start time in ms x 1024, so a tab reconnecting
   with an id of a previous run gets a `reset`. `events.ts` accepts 16-digit ids.
3. RPC: a panic while encoding a result is recovered and answered with the JSON error.
4. `CCWEB_PORT=80` is refused (browsers omit it from Host, Origin and `location.port`).
5. "ccweb is already running" only for the data-dir lock plus a `ccweb.url` whose port
   answers; any other lock is reported by `appcore.LockedError` with its path.
6. `checkRoute` (TS) counts UTF-8 bytes like Go's `len`, not UTF-16 units.

Decisions, not defects:

- `make ccweb-sandbox` intentionally does not set `CCWEB_NO_OPEN=1`: it is a user-only
  target whose purpose is to open the browser on the sandbox (`04-tests.md`). Tests and
  the smoke harness set it (WR18).
