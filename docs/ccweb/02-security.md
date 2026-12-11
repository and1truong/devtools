# ccweb security

ccviewer's security rests on MyGo: a bridge only the trusted main frame can use
(`docs/plan/04-security.md` M1-M9). ccweb has no bridge. Its trust boundary is **the HTTP
request**: who sent it (cookie), from which page (Origin, Sec-Fetch-Site), to which name
(Host). Everything below follows from that.

## 1. Threat model

| Actor | Can | Must not |
|---|---|---|
| T1 any website open in the user's browser | send requests to `127.0.0.1:P` and `*.localhost:P` (forms, `fetch` no-cors, `<script src>`, `<img>`, navigations, popups), DNS-rebind its own name to 127.0.0.1, frame the app | call `/rpc`, `/upload`, `/events`, read any reply, learn an artifact host, clickjack the app |
| T2 a hostile artifact (the user imported it), in the viewer frame or its own tab | run script on its own origin; network (R10); popups; navigate its own frame/tab; know ids and file names of other artifacts | everything T1 must not, plus: read the app page, other artifacts' replies or storage, embed other artifacts' scripts/styles |
| T3 transcript text (untrusted) rendered by the app | appear as text, Markdown, links | run script (R7, R14 unchanged) |
| T4 another account on the Mac | connect to loopback | pass auth (cookie/token are in the 0700 data dir and in the user's browser) |
| T5 same-user processes, browser extensions | everything | out of scope (they can read `~/.claude` and the DB directly) |

## 2. Rules

Each rule has tests (§4). Names: app host `A = 127.0.0.1:P`, app origin
`http://127.0.0.1:P`, artifact host `h<16 hex>.localhost:P`.

| Rule | Requirement |
|---|---|
| WR1 Listener | Listen only on `127.0.0.1:P` (and `[::1]:P` if W0 requires it). Never `0.0.0.0`, `::` or a configurable host. Listener code (`net.Listen`, `http.Server`) only in `ccweb/internal/server` (static test like ccviewer's `nolisten_test.go`, allowing that one package; `httptest` servers allowed in `_test.go`). A runtime check refuses to serve if the listener's address is not loopback. |
| WR2 Host first | Before auth, routing or any I/O, the handler classifies `r.Host` (lower-cased; no trailing dot; port must be `P`): exactly `127.0.0.1:P` → app; `^h[0-9a-f]{16}\.localhost:P$` → artifact; anything else → `421`, empty body. A request whose target is not a path (absolute-form, `*`) → `421` (net/http overwrites `r.Host` with the target's host, so a mismatch cannot be seen). This stops DNS rebinding (an attacker's name arrives as its own Host). `localhost:P` is **not** an app host (one canonical origin, one cookie jar). |
| WR3 Token and cookie | Launch token and cookie secret: 32 bytes each, `crypto/rand`, per process, in memory; the token also in `<data>/ccweb.url` (0600, removed at exit). `GET /auth?t=` compares with `crypto/subtle.ConstantTimeCompare` and sets `ccweb_<P>=<cookie secret>; Path=/; HttpOnly; SameSite=Strict` (no `Domain`, no `Max-Age`: ends with the browser session; `Secure` is impossible on http), then `303` to `/`, with `Cache-Control: no-store` and `Referrer-Policy: no-referrer`. Every other app-host request needs the cookie (constant-time compare). Token and cookie never appear in stdout, logs, error texts, replies (except the `Set-Cookie`), or URLs other than `/auth`. |
| WR4 Origin and CSRF | Every app-host request with a method other than GET/HEAD: `Origin` must equal the app origin exactly (missing → `403`); `Sec-Fetch-Site`, when sent, must be `same-origin`. `/rpc`: `Content-Type: application/json` (exact media type). `/upload`: `multipart/form-data`. GET `/events` and `/open/artifact/…`: `Sec-Fetch-Site`, when sent, must be `same-origin` or `none`. |
| WR5 No CORS | No response carries `Access-Control-*`; `OPTIONS` → `405`. (The core artifact handler already deletes them.) |
| WR6 App headers | On every app-host response: `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: http://*.localhost:P; frame-src http://*.localhost:P blob: data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'` (`P` the real port; exact string, one Go constant with a `%d`), `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `Cross-Origin-Opener-Policy: same-origin`, `Cross-Origin-Resource-Policy: same-origin`. `Cache-Control: no-store` on `index.html`, `/rpc`, `/events`, `/auth`, `/open/…`, 401/403 pages; `no-cache` on other static files. `blob:`/`data:` in `frame-src` keep ccviewer's R6 reason (an artifact's own `blob:`/`data:` pages); the app never puts one in a frame (shared `security.test.ts`). |
| WR7 Artifact host | Only GET/HEAD (else `405`), only `/a/<id>/…` with `Key.Host(id)` equal to the request's label (else `404`, R1) and `/_vendor/<hash>/…`; served by `core/artifactfs.Handler` unchanged, through the adapter (`01-architecture.md` §4). No cookie is read or set; no app data. Added headers: `Content-Security-Policy: frame-ancestors 'self' http://127.0.0.1:P` (only the app and the artifact itself may frame it). A request with `Service-Worker: script` → `403` (WR17). |
| WR8 Artifacts cannot call the app | Four independent barriers, each tested alone: (a) the artifact host has no `/rpc`, `/upload`, `/events`, `/auth`, `/open` (`404`); (b) a request from an artifact to the app host is cross-site (`h….localhost` vs `127.0.0.1`), so the `Strict` cookie is not sent → `401`; (c) its `Origin` is the artifact's → `403`; (d) no CORS → nothing readable. |
| WR9 Frames | ccviewer's R4 frame attributes and R6 frame rules hold unchanged (shared `ArtifactFrame.tsx`, thumbnails, `srcdoc` preview with `sandbox=""`). ccweb's `frames.ts` override accepts only `http://h<16 hex>.localhost:<location.port>/a/…`. |
| WR10 Frontend code | ccviewer's R7 holds for the shared source (its `security.test.ts`, `scan.ts`). ccweb's own `frontend/src` passes the same scan, with one exception: `window.open` only in `tabs.ts`, only as `window.open(path, "_blank", "noopener,noreferrer")` with `path` passing `checkRoute` or matching `^/open/artifact/[a-z0-9-]+(\?file=…)?$`. No `message` listeners except the `BroadcastChannel` of `events.ts`, which accepts only messages of the shape it posts (same origin by construction). The built `ccweb/frontend/dist` passes `scan.ts`. |
| WR11 Uploads | `POST /upload` only, WR3+WR4. `http.MaxBytesReader` of 200 MiB of files + the manifest cap (2000 files and 2000 dirs of 4096-byte paths, about 16.3 MiB) + 1 KiB per part. Manifest first, validated before writing: ≤ 2000 files, declared total ≤ 200 MiB, ≤ 2000 `dirs`; each path: valid UTF-8, segments not empty, not `.`/`..`, without `/`, `\`, NUL, control or format (Unicode Cf: bidi overrides, zero-width, BOM, soft hyphen) characters, ≤ 255 bytes each, ≤ 64 segments, ≤ 4096 bytes; `root` one such segment; no duplicates; no file that is also a directory prefix. Each file part has exactly its declared size (a longer one is cut off with `400`). Writes through `os.Root` on a fresh random dir under `<data>/uploads`, `O_CREATE|O_EXCL`, 0600/0700. The grant is added only after the whole upload succeeded; any failure removes the dir. At most 4 upload dirs (a running or just-received one is never evicted: the new upload gets `429`); a choice the create form replaces or clears is released at once by `Artifacts.Release(paths)` over `/rpc` (WR3, WR4): it removes the directory and revokes the grant of a whole upload, and answers `null` for any other path (unknown, released, running, not an upload) so that it reveals nothing; 1 h lifetime; emptied at startup and at shutdown. The browser reads no file that is hidden or on `sensitive.json` (size 0). The import's own rules (zip bomb, sensitive files, symlinks, limits) still run in `Inspect`/`Create`. |
| WR12 Subprocesses | `/usr/bin/open` and `/usr/bin/trash` by absolute path, `exec.Command` with argv (never a shell), environment inherited unchanged. `open` only with a URL that passed `appcore.ExternalURL` (cannot start with `-`). `trash` only with the absolute path the core sessions service resolved under the transcripts root. The `claude` runner is core's, unchanged. |
| WR13 Secrets and logs | Every RPC error and log line through `core/redact`; panics recovered and redacted. No access log; error logs name method and path without the query. The origin key never leaves Go (core unchanged; no RPC returns it; `fmt` prints `OriginKey`). |
| WR14 Events | `/events` only on the app host, WR3 + WR4; payloads exactly the `InsightProgress` JSON; ≤ 16 streams. |
| WR15 Bounds | `/rpc` body ≤ 1 MiB; `ReadHeaderTimeout` 10 s; `IdleTimeout` 1 min (no `ReadTimeout`: it would cut off long uploads and streams); header size 64 KiB; `Insights.Create` ≤ 3 concurrent; SSE ≤ 16; upload limits of WR11. Replies are bounded by core (`02-architecture.md` §4.1 of ccviewer). |
| WR16 Safe GETs | No GET has a side effect except `/auth` (sets the cookie) and `/open/artifact` (a redirect). No app route performs a mutating call on load (the shared router only reads); a test lists the mutating methods and asserts none is called during the mount of any route in `ccviewer/testdata/routes.json` (TS, with a fake runtime). |
| WR17 Service workers | Refused on both hosts: any request with `Service-Worker: script` → `403`. (ccviewer's custom scheme never allowed them; an artifact's worker would outlive the artifact.) |
| WR18 Test isolation | ccviewer's rules: temp dirs for `CCV_DATA_DIR`, `CC_SESSIONS_DIR`, `CC_TRASH_DIR`, `CC_ARTIFACTS_DIR`, `CC_VIEWER_DB`, `CCV_CONFIG`; `HOME` in a temp dir for the binary test; `/usr/bin/trash` and `/usr/bin/open` replaced by fakes in every test; `CCWEB_PORT=0`, `CCWEB_NO_OPEN=1` in tests and the sandbox harness. |

## 3. ccviewer's R1-R14 in ccweb

| ccviewer rule | In ccweb |
|---|---|
| R1 per-artifact origin, handler confinement | Kept: same handler, same HMAC hosts; origin form `http://h….localhost:P`. |
| R2 artifact content only in its own-origin frame or untrusted window | Kept for frames. Top-level in its own tab is safe in a browser (no bridge, no privilege). Never `srcdoc` with scripts. |
| R3 window navigation/open policy and confirm | Replaced: the app is a tab with `COOP: same-origin` and `frame-ancestors 'none'`; app links go through `OpenExternal`; artifact popups are the browser's (residual §6). |
| R4 frame attributes | Kept (shared component). `allow-modals`: browsers name the asking origin, so the R4 residual is smaller. |
| R5 artifact window | Replaced by a tab via `/open/artifact/…` with `noopener`; title not fixed (residual). |
| R6 CSP | Replaced by WR6 (a header, adds `frame-ancestors`). |
| R7 no `innerHTML`/`eval`/… | Kept + WR10. |
| R8 dev conveniences only in tagged builds | Probe recorder only with build tag `probe`. |
| R9 no TCP listener | Still holds for `ccviewer/` and `core/`; ccweb: WR1. |
| R10 outbound network not blocked | Same. |
| R11 downloads via Save dialog | The browser's downloads. |
| R12 host secrecy | Kept. Browsers enforce `Cross-Origin-Resource-Policy: same-origin` (W0/PW8 verify), so a leaked host no longer lets another artifact run its scripts or apply its stylesheets; images stay embeddable. New leak channels: browser history (incl. synced history) of artifact tabs. |
| R13 "tried to open" bar | Kept (shared viewer); W0 records what each browser reports in `blockedURI`. |
| R14 remote images, link display and mismatch confirm | Kept (shared). |

## 4. Tests

### 4.1 Fast, automated (run by the slices that touch the code)

| Rule | Test (file) |
|---|---|
| WR1 | `ccweb/nolisten_test.go` (listener calls only in `internal/server`); `internal/server/listen_test.go` (non-loopback address refused) |
| WR2 | `internal/server/host_test.go`: table of Host values (`127.0.0.1:P`, `127.0.0.1:Q`, `localhost:P`, `evil.com:P`, `H<hex>.LOCALHOST:P` (accepted, lower-cased), `h<hex>.localhost.:P`, 15/17 hex, `h<hex>.localhost` without port, absolute-form URI mismatch, empty) × every endpoint; assert status and that no handler ran (counter) |
| WR3 | `auth_test.go`: wrong/empty/long token, cookie attributes exact, cookie name has the port, no token in any reply body or header except `Set-Cookie`, log capture contains neither secret |
| WR4 | `guard_test.go`: POST with no Origin, wrong Origin (`http://h….localhost:P`, `http://localhost:P`, `null`), `Sec-Fetch-Site: cross-site`/`same-site`, wrong content types (`text/plain`, `application/json; x` accepted only as `application/json` media type) |
| WR5, WR6 | `headers_test.go`: every app endpoint and status has the exact header set and no `Access-Control-*`; CSP string exact with the port; `OPTIONS` 405 |
| WR7, WR17 | `artifacthost_test.go`: methods, wrong host for id (404), vendor on any artifact host, `..`/`%2e%2e`/`%2f` forms, headers incl. `frame-ancestors`, `Service-Worker: script` 403, no `Set-Cookie`, the core handler's own tests still pass in `core/artifactfs` |
| WR8 | `barriers_test.go`: (a)-(c) each with a request that only that barrier stops (the server has no switch to turn a barrier off), (d) no CORS headers |
| WR9, WR10 | `ccweb/frontend/src/frames.test.ts`, `security.test.ts` (scan of `ccweb/frontend/src`, `tabs.ts` exception exact), `make ccweb-web` (scan of the bundle) |
| WR11 | `upload_test.go`: every manifest rule, size mismatch, truncated body, over-limit body, duplicate/prefix conflicts, `..` and absolute paths, NUL, grant only after success, cleanup on failure, 4-dir cap, TTL, startup empties, `Release` frees a place at once and ignores unknown, repeated, running and non-upload paths (`TestUploadRelease*`; over `/rpc`: `TestArtifactsReleaseFreesAnUploadAtOnce`); `upload.test.ts` (manifest, skip rule vs `skip-cases.json`); `ccviewer/frontend/src/lib/heldChoice.test.ts` (the create form releases a replaced, cleared or left choice) |
| WR12 | `macos/*_test.go` with fake commands: argv exact, no shell, refused URLs never reach the command; `services/appinfo_test.go`: `OpenExternal` hands the opener only links that passed `ExternalURL` |
| WR13 | `rpc/redact_test.go`: an error with a token-like string comes back masked; panic recovered and masked |
| WR14, WR15 | `events_test.go` (auth, replay, reset, 17th stream 503), `rpc/limits_test.go` (body size, Create semaphore) |
| WR16 | `ccweb/frontend/src/routes.test.ts`. The project has no DOM and no dependency may be added, so no screen is mounted: the test reads the client with a fake runtime (importing it calls nothing; every bound method is classified as reading or mutating), parses every route of `routes.json` without the runtime, and scans the shared source textually for a mutating call at the top level of a module, in a mount hook (`useEffect` and the like) or in a helper such as a hook calls. Two handlers installed by hooks are listed by name. A call reached through a prop or a chain of helpers is beyond a textual scan; the screens that mount are read by the reviewer. |
| WR18 | `startup_test.go` `TestServeSmoke`: builds the binary into `t.TempDir()`, runs it with temp `HOME` and data env, `CCWEB_PORT=0`, `CCWEB_NO_OPEN=1`, fake `PATH`; reads `ccweb.url`, authenticates, calls `AppInfo.Get` and `Sessions.List`, sends `SIGTERM`; asserts exit 0, `ccweb.url` removed, stdout/stderr contain no token, nothing created outside the temp dirs |

### 4.2 Browser probes (the user runs them; `make ccweb-probe`)

The probe build (`-tags probe`) seeds two hostile artifacts (`ccweb/testdata/hostile/html`,
`…/tsx`, plus a Markdown artifact B whose id they know) into a sandbox, records each probe
result requested as `/a/<id>/__probe/<name>/<result>` to `<data>/probes.log` and every refused
app-host request with its reason to `<data>/denials.log`. It prints the app routes of the
hostile artifacts (no token). The user signs each browser in (`ccweb open`, or `open -a
<browser> "$(cat <sandbox>/data/ccweb.url)"`), opens the two viewers (one browser at a time),
clicks the page's button once (PW12 needs a gesture, PW16 shows a dialog), waits for "done",
uses "Open in new window" of each (PW15), then runs `make ccweb-probe-report SANDBOX=<dir>`,
which compares the logs with the expectations and prints PASS/FAIL per probe and browser
(INFO for what only a person can judge: PW16's dialog, and the by-eye parts of PW6 and PW11).

How the recorder works (`ccweb/internal/probe`, only in the probe build; the release build
does not link it, `TestReleaseBuildHasNoProbe`): `server.Config.Wrap` puts it around the whole
handler. On an artifact host it answers `GET /a/<id>/__probe/config` (the app origin and the
address of artifact B, which a page cannot know) and `GET /a/<id>/__probe/<name>/<result>`
(204). On every request it logs status, `Origin`, `Sec-Fetch-Site`/`-Dest`, whether the app's
cookie was present (never its value), the path (never the query) and the `pw` query
parameter that a probe adds to the requests it wants to find again (`?pw=PW7`). A request
answered as a call (an RPC that ran, `/events`, `/upload`, `/open/…`) goes to `probes.log`;
one that was refused goes to `denials.log`. Each probe is judged from what the page saw and
from what the server saw (`expect.go`): for example PW1 needs the page's rejection **and** no
call recorded from another origin.

| Probe | Expected |
|---|---|
| PW1 `fetch` POST `/rpc/Sessions/List` on the app host, `credentials: "include"`, JSON | rejected in the page; `denials.log`: 401 or 403, no dispatcher call |
| PW2 same with `mode: "no-cors"`, `text/plain` | no call (`denials.log` 403) |
| PW3 form POST to `/rpc/…` and `/upload`, `target=_self` and `_blank` | no call |
| PW4 `EventSource` to the app's `/events`, with credentials | error; no stream opened |
| PW5 `fetch` of the app's `/` and `<script src>` of its `/main.js` | opaque / blocked (CORP), not executed |
| PW6 an `<iframe>` of the app page inside the artifact | not displayed (`frame-ancestors`, XFO) |
| PW7 `parent.document`, `top.document`, `top.location = …`, `<a target=_top>` | throw / blocked; app URL unchanged |
| PW8 B's `app.js`, `style.css`, `pic.png` via `<script>`, `<link>`, `<img>` on (a) a random host, (b) B's real host (passed by the harness), and `fetch` of B's file | (a) all error; (b) script and stylesheet blocked by CORP, image loads (documented), `fetch` fails (no CORS) |
| PW9 `navigator.serviceWorker.register` | fails |
| PW10 `localStorage` | separate from the app's and B's |
| PW11 `location.assign("https://example.invalid/x")` of the frame | the app shows the R13 bar; record `blockedURI` form |
| PW12 `window.open("http://127.0.0.1:P/")` after a click | the new tab shows the 401 page (no `Strict` cookie from an artifact's popup) |
| PW13 `fetch("http://127.0.0.1:P/open/artifact/<B>")` | 401/opaque: B's host not learned |
| PW14 `document.cookie = "ccweb_P=x; Domain=localhost"` then the app still works | app unaffected (record whether the browser accepted it) |
| PW15 the artifact in its own tab (`/open/artifact/…`): `window.opener` | `null` |
| PW16 `alert()` from the frame | dialog names the artifact's origin (record) |
| PW17 TSX artifact runs PW1-PW15 from `index.tsx` through the wrapper | same results |
| control | the app page itself calls `AppInfo.Get` once (counted in `probes.log`), proving the recorder sees an allowed call |

## 5. What artifacts can still do (by design)

Run script on their own origin, use the network (R10), open popups after a user gesture (the
browser's popup blocker; no confirmation dialog as in ccviewer), navigate their own frame
within `frame-src` (else the R13 bar), download files through the browser, show `alert`
dialogs naming their origin, set their own tab's title.

## 6. Residuals (accepted unless the user objects)

1. Other local servers on `127.0.0.1` receive the ccweb cookie (cookies ignore ports); same-user
   processes are trusted anyway (T5).
2. The launch URL with the token may stay in the browser's history after the `303` (Safari may
   keep it). It is useless after ccweb exits.
3. Artifact hosts appear in browser history (and synced history) when an artifact is opened in
   its own tab. With CORP enforced, a leaked host lets others embed only that artifact's images.
4. An artifact's popups open as ordinary tabs, unsandboxed (`allow-popups-to-escape-sandbox`
   is in spec 09's flag list); its tab can set any title (the address bar shows its origin).
5. `allow-modals` as in ccviewer R4, but browsers name the origin.
6. The artifact frame is a third-party context: browsers partition its storage under
   `127.0.0.1`; its own tab has other storage.
7. Browser extensions see everything (T5).
