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

## W6 and the W0 results that are not in

W6 was built before the user ran the W0 spike (`05-spike-results.md` has no browser
results). It uses the planned `h<16 hex>.localhost:PORT` artifact origins as if W0 had
passed everywhere. The host form is spelled in one Go package, `ccweb/internal/artifacthost`
(label, host, origin, URL, the CSP source), and in one TS function, `pagePattern` of
`ccweb/frontend/src/frames.ts`; the rest of the code asks them. If W0 changes the scheme,
those two places and `docs/ccweb/02-security.md` WR2/WR6/WR7 change, and the tests that
spell hosts (`host_test.go`, `artifacthost_test.go`, `headers_test.go`).

### Unverified assumptions (W0 pending)

Each of these is what W6 (and W2-W5 before it) relies on and W0's rows check. A FAIL in
any of them is a design question for the user (`00-overview.md` section 3), not a bug to
patch around.

| # | Assumption | W0 probe | What breaks if it is false |
|---|---|---|---|
| U1 | `h<hex>.localhost` resolves to the loopback in every supported browser without `/etc/hosts` (RFC 6761 handling in the browser or the system resolver). | S1 | Artifact frames and tabs do not load. Fallback: one port per artifact. |
| U2 | IPv6: a browser that tries `::1` first for `*.localhost` falls back to `127.0.0.1` quickly. ccweb listens on `127.0.0.1` only (`server.Listen` is `tcp4`; WR1 allows `[::1]` only if W0 requires it). | S1 with and without `-v6` | Every artifact load is slow, or fails, if the browser does not fall back; then also listen on `[::1]:P` with the same handler. |
| U3 | Two hosts `h1.localhost`, `h2.localhost` on one port are two origins: no shared storage, no script access, and `parent`/`top` of a frame is blocked. | S2, S6 | R1 does not hold: artifacts could read each other. Stops W6. |
| U4 | Safari applies the above (resolves `*.localhost`, separates the origins, applies `frame-src` to nested navigations). Open question 3 of `00-overview.md` is what to do if not. | S1-S5 in Safari | Safari unsupported, or the port-per-artifact fallback. |
| U5 | Cookie scoping: the `Strict` cookie of `127.0.0.1` is never sent to `h….localhost` (WR3, WR7: the artifact host does not read cookies, and a request from an artifact to the app is cross-site); a `Domain=localhost` cookie set by an artifact reaches neither. The artifact adapter strips `Cookie` anyway. | S3, S12 (PW14 later) | Barrier (b) of WR8 is weaker; barriers (a), (c), (d) still hold. |
| U6 | `Origin` and `Sec-Fetch-Site` are what WR4 expects: `same-origin` for the app's own POST, `/events` and `window.open` of `/open/artifact/…` (also `none` for a typed address); `Origin` of a fetch from an artifact is the artifact's. | S3, S7 | `/open/artifact` or an RPC is refused for the app itself (a 403 on every call), or an artifact's request is not refused. |
| U7 | `Cross-Origin-Resource-Policy: same-origin` is enforced between hosts of one port (script and stylesheet of another artifact blocked; images load because the handler drops CORP on them). | S5 | R12's script/stylesheet half rests on host secrecy alone, as in ccviewer. |
| U8 | `blockedURI` of the `securitypolicyviolation` event for a blocked frame navigation (the R13 "tried to open" bar): full URL or origin only, per browser. The shared viewer code reads it as ccviewer's does. | S4 | The bar may show an origin instead of a URL, or nothing. W6 does not change that code. |
| U9 | Storage: an artifact framed by the app has storage partitioned under the app's site; its own tab has another (WK7). | S6 | None for correctness; the user may see an artifact "forget" its data between frame and tab. |
| U10 | `window.open(path, "_blank", "noopener,noreferrer")` from a click handler opens the tab, with nothing awaited before it (`tabs.ts`, "Open in new window"). | S9 | The artifact tab is blocked as a popup. |
| U11 | The `cancel` event of `<input type=file>` fires when the dialog is dismissed (`pickFiles` resolves `[]` on it, and nothing else ends the call), for files and for folders. | S10 | The create form stays "busy" after Cancel until the next choice. |
| U12 | `webkitdirectory` on an `<input>` gives `webkitRelativePath` with the folder name first, and `DataTransferItem.webkitGetAsEntry()` walks a dropped folder (`readEntries` in batches until empty). An input that is detached from the document may open no dialog in Safari, so the input is appended to the body first. | S10 | Folder upload or drop does not work in that browser. |
| U13 | A `multipart/form-data` body built by `FormData` with a `File` or `Blob` part streams from disk without the browser reading it all into memory first, up to 200 MiB. | none (untested in W0) | Memory spikes on a large folder. |
| U14 | The Service-Worker request header (`Service-Worker: script`) is sent by every browser for a worker script; WR17 refuses it. | S11 | A worker could register (the registration also needs a secure context and a same-origin script; `http://h….localhost` is a secure context in Chrome and Firefox). |
| U15 | Go's net/http parses `Host: h….localhost:P` as sent by the browsers (lower-case, no trailing dot). WR2 refuses a trailing dot; a browser that sends one for `*.localhost.` would get a 421. | S1 (`requests.jsonl`) | Artifacts do not load in that browser. |

What W6 did not do because of this: no IPv6 listener, no per-artifact port fallback, no
change to `core/artifactfs` (it still compares `URL.Host` with `Key.Host(id)`).
