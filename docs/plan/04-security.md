# Security: artifact isolation, read-only transcripts, secrets

## 1. What MyGo v0.11.1 actually does (verified in source)

Paths are relative to the module (`~/go/pkg/mod/github.com/egoist/mygo@v0.11.1/`).

| # | Fact | Where |
|---|---|---|
| M1 | The bridge (`window.mygo`, carrying a per-window random secret) is injected as a user script with `AllFrames=false`; on macOS that becomes `forMainFrameOnly:YES`. Iframes get no `window.mygo`. | `bridge.go:77-81` (`pageScripts`), `internal/darwin/window.go:1949-1962` |
| M2 | Every message must start with the window's secret (`crypto/rand`), else it is dropped. | `bridge.go:303-312`, `window.go:687` |
| M3 | macOS also drops script messages whose `frameInfo.isMainFrame` is false. Linux (WebKitGTK) has no frame info and relies on M2 only. | `internal/darwin/window.go:2778-2782`, `docs/architecture.md` "Trust" |
| M4 | Trust is decided by the **main frame URL**: `about:`, `file:`, the frontend scheme and **every handled custom scheme** are trusted; plus `TrustedOrigins`; plus localhost in dev builds. `PageOptions.Untrusted` forces untrusted. | `window.go:1780-1806` (`isTrusted`) |
| M5 | Custom-scheme responses get CORS headers for any requester whose `Origin` is trusted per M4, which includes another custom scheme such as `artifact://files`. `Origin: null` gets none. The handler's `CallerPage` is the window's page, not the frame. | `protocol.go:131-205` (`serveScheme`, `allowCORS`) |
| M6 | `window.open` / `target=_blank` without a handler: `http(s)` opens the default browser, everything else denied. | `window.go:2062-2073` |
| M7 | `OnWillNavigate` covers the main frame's own navigations, not `LoadURL`, not iframes. | `docs/windows.md:891` |
| M8 | Files dropped where the page does not handle them no longer replace the page. | `docs/frontend.md` "Dropped files" |
| M9 | Untrusted pages: calls rejected, messages >4 KiB dropped, no Broadcast, no permissions, no new windows, no downloads, no cross-origin main-frame navigation without handlers. | `docs/frontend.md` "Untrusted pages", `bridge.go:299-321` |

Conclusions:
- An iframe of another origin cannot call Go (M1-M3). iframe sandboxing alone is NOT what protects us; the frame boundary + secret is.
- The danger is **an artifact becoming a trusted top-level page** (M4): via navigating the
  main frame, via a new window on a custom scheme, via `srcdoc` (same origin as parent), or
  via a same-origin iframe of the frontend reached from artifact script.
- Any data served on a custom scheme is readable by artifact script (M5). So no app data on
  any scheme.

## 2. Design (each rule has a test, see §4)

| Rule | Implementation |
|---|---|
| R1 | Only one handled scheme: `artifact`. **Each artifact has its own origin** *(revised after S7b)*: host = `h` + first 16 hex of **HMAC-SHA-256(origin key, id)** *(revised in S15: was SHA-256(id), which any artifact could compute for a known id; see R12)* (`artifact://h…/` on macOS/Linux, `http://h….artifact.localhost/` on Windows; 17 chars, within the 63-char DNS label limit). The handler serves `/a/<id>/…` only when the host equals that id's host (else 404), and `/_vendor/<hash>/…` on any artifact host. *(S7c.)* MyGo adds CORS headers for any artifact origin (M5), so the handler removes the `Access-Control-*` headers from every response; without that the separate origins stop nothing. It serves GET/HEAD only (others 405), from `items/<id>/` through `os.Root` (no `..`, no symlink escape), the TSX wrapper, and `/_vendor/<hash>/…` from the embedded FS. No DB data except the artifact title in the wrapper. All app data goes through bindings. |
| R2 | Artifact content runs only (a) in an iframe whose origin is its own artifact origin (R1), or (b) in an artifact window with `PageOptions.Untrusted: true`. Never via `LoadHTML`, never `srcdoc` with scripts, never top-level in a trusted window. The artifact may itself replace its frame's document with a `blob:` or `data:` page it wrote (R6); that page has no bridge and cannot read the app page (probes `blob-*`, `data-*`). |
| R3 | Main window and every app window: `Page().OnWillNavigate` prevents any navigation whose origin is not the frontend origin (`mygo://localhost`, `http://mygo.localhost` on Windows). `SetWindowOpenHandler` *(revised after S7b)*: always returns nil (no new window). MyGo gives the handler no frame information (`window.go:2597-2601`) and its `UserInitiated` comes from WebKit's private `_isUserInitiated` with a fallback (`internal/darwin/window.go:3023-3033`), so a request cannot be attributed to the frontend or proven user-made. Therefore: `http`/`https`/`mailto` requests go to a **confirmation**: an in-process goroutine shows a native `Dialog.Message` "Open this link in your browser?" with the URL (shown in full up to 500 chars, host first), buttons Cancel (default) / Open; only Open calls `Shell.OpenExternal`. At most one confirmation per window at a time; requests arriving while one is open, or within 3 s after a Cancel, are dropped and logged. Every other scheme is dropped. The frontend never uses `window.open` or `target=_blank`: its external links (Markdown links, help) call `AppInfo.OpenExternal(url)` (http/https/mailto only), a binding only the trusted main frame can reach. Pure decision functions in `internal/app/policy.go`; the dialog sits behind an interface (e2e build: records and answers Cancel). |
| R4 | Viewer iframe attributes: `sandbox="allow-scripts allow-same-origin allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads"`, `referrerpolicy="no-referrer"`, no `allow-top-navigation*`, `src` = `AppInfo.ArtifactURL(id)` (the artifact's own origin + `/a/<id>/`). `allow-popups` only lets requests reach R3's confirmation; `allow-downloads` only reaches R11's save dialog. HTML thumbnails: `sandbox="allow-same-origin"` (no scripts). Create-form HTML preview: `srcdoc` with `sandbox=""` (no scripts, opaque origin). **Accepted residual of `allow-modals`** *(Final review; the user's decision, 2026-12-08)*: an artifact's `alert`/`confirm`/`prompt` appears as a native sheet on the app's own window without saying who asks (MyGo shows the page's message alone and does not read which frame asked: `internal/darwin/window.go:3004-3015`, `internal/darwin/dialog.go:282-323`). So a hostile artifact could ask for a password or token, and what is typed goes to the artifact, which has network access (R10); or it could lock the window by asking in a loop. Reasoned from MyGo's source, not reproduced. Reason for keeping: the artifacts are internal and spec 09 line 89 lists `allow-modals`. Revisit before importing artifacts from outsiders. |
| R5 | Artifact window (`Artifacts.OpenWindow`): `Untrusted: true`; title fixed by the app as "<stored title> — Artifact" and `Page().OnPageTitleUpdated` prevents every page title change, so an artifact cannot pose as "CC Viewer" or another window *(added in S15)*; `OnWillNavigate` allows only URLs under the artifact's own origin + `/a/<id>/`; open handler = R3 (confirmation); downloads = R11. |
| R6 | Frontend CSP (meta in `index.html`), **the same on every platform** *(revised after S7b; no build-time platform variable)*: `default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: artifact: http://*.artifact.localhost; frame-src artifact: http://*.artifact.localhost blob: data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'`. *(S7c.)* `blob:` and `data:` are in `frame-src` because WKWebView applies the app page's `frame-src` to what the artifact frame loads, including its `<a download>` links: without them no `blob:`/`data:` download from an artifact reaches R11 (they are refused before MyGo is asked). The app's own page must therefore never put a `blob:` or `data:` URL in a frame: a `blob:` made by the app page would have the app's origin. *(Enforced from S8.)* `security.test.ts` fails if frontend source: calls `URL.createObjectURL`; contains a `blob:` or `data:text/html` literal outside `src/lib/markdown/urls.ts`'s image allow-list; renders `<iframe`, `<frame`, `<object` or `<embed` outside the allow-listed files (`ArtifactFrame.tsx`, the HTML thumbnail and the create-form preview); or, in those files, sets `src` from anything but `artifactFrameURL(...)` / `srcdoc` without `sandbox=""`. `artifactFrameURL` (pure, `src/lib/frames.ts`, unit-tested) returns the URL only if it is an artifact origin (`artifact://h<16 hex>/a/…` or `http://h<16 hex>.artifact.localhost/a/…`), else `null`, and the frame then renders nothing. |
| R7 | Frontend code never uses `dangerouslySetInnerHTML`, `innerHTML`, `outerHTML`, `insertAdjacentHTML`, `document.write`, `eval`, `new Function`, `window.open`, `target="_blank"`, and never listens to `message` events (`securitypolicyviolation` in the viewer is allowed, R13). Markdown renders to React elements only, link/image allow-list per spec 09 line 91. Checked by `frontend/src/lib/security.test.ts` (scans the source tree) and, for code made out of strings, by `frontend/scan.ts` (scans the built `dist` scripts, so what is bundled in is covered too; last step of `make web`) *(Final review)*: `eval(`, `Function(` with or without `new`, `new Function`, and `setTimeout`/`setInterval` given a string literal. Its patterns are read from `security.test.ts`, so they are written once; a method named `eval` is refused as well. It is a text search: an indirect form such as `(0,eval)(x)` or a string held in a variable passes both scans and is left to the CSP (R6, `script-src 'self'`). |
| R8 | Dev-only conveniences (web inspector, automation plugin, canary) exist only under build tag `e2e` (`mygo dev` is not used, see `02-architecture.md` §2); release builds use `-tags mygo_noinspector`. |
| R10 | Outbound network from artifacts *(decided after S7b, corrected in S7c)*: **not blocked**. An artifact may `fetch`, load images and frames of its own, and submit forms into those, as a web page does (spec 09 line 53 forbids a CSP that would break artifacts). It **cannot** take its own frame to a remote host: that is a navigation of a child of the app page, which the app page's `frame-src` (R6) refuses; probe R10 shows it for `location.assign` (a link or a form aimed at the frame itself is the same kind of navigation, not probed). MyGo's `OnWillNavigate` plays no part, it does not see iframe navigations. What an artifact can send is bounded by what it can read: its own files and storage (R1 per-artifact origin, M1-M3 no bridge). It cannot read app data, transcripts or local files, and cannot read other artifacts' responses with `fetch`/XHR (no CORS headers, R1). *(Corrected after S7c.)* It **can still embed** another artifact's files whose id and path it knows, with `<script src>`, `<link rel=stylesheet>`, `<img>` or media (no-cors loads are not stopped by CORS): a script would run in the hostile page, a stylesheet would apply, an image would show without readable pixels. Mitigation (S15, rule R12). Documented for the user in `01-decisions.vi.md`. |
| R12 | Cross-artifact embedding *(added after S7c; revised in S15)*: WKWebView **ignores `Cross-Origin-Resource-Policy` on the artifact scheme** (S15 spike: B's script ran and its stylesheet applied although the header arrived; those requests carry no `Origin` or `Referer`, so the handler cannot tell who asks). The protection is therefore **host secrecy**: R1 hosts are `h` + 16 hex of HMAC-SHA-256(origin key, id), 64 bits an artifact cannot compute even when it knows another's id, and every wrong host is a 404 (images included). The CORP header stays (harmless; enforced by engines that support it). **Origin key:** 32 random bytes (`crypto/rand`), created in phase B of startup on first run and stored in the DB (`app_settings`, migration 003; the DB file is 0600 inside the 0700 data dir); never sent to any page or logged. If it is lost or the DB is recreated, a new key is made: every artifact gets a new origin, so their own `localStorage`/IndexedDB data is no longer reachable (files and metadata are unaffected); this is accepted and documented. **Deleted ids** *(Review 2)*: the host follows from the id and MyGo cannot clear the webview's data of one origin, so an id deleted for good is never given again (`deleted_artifact_ids`, migration 004, filled by a trigger in the statement that removes the record); otherwise a new artifact could take the id and read what the old one stored. A recreated DB loses that list together with the key, so no new host equals an old one. **Residuals of that rule, accepted:** (1) an older copy of the DB put back (a backup) has the same key but not the ids noted since: an artifact both made and deleted after the copy leaves its id free again; (2) ids deleted before migration 004 were never noted (development builds only, with no page that deletes). **Channels by which an artifact could learn another's host, checked:** frame `src` is set by the app page, which artifacts cannot read (M1-M3); `document.referrer` is empty (`referrerpolicy=no-referrer` on the frame, `Referrer-Policy: no-referrer` on every response); window titles show the stored title, never a URL (R5); Markdown relative links and images are resolved in the app page against the artifact's own host only (R14/S18); the TSX wrapper carries only its own title and entry, and `/_vendor/<hash>/` is the same on every host and names none; error pages and 404s carry no host; "Copy path" copies the file-system path, not a URL; HTML thumbnails are separate frames without scripts (R4), and a frame's `parent.frames[i].location` cannot be read cross-origin; the artifact window has no opener and navigates only within its own origin (R5); logs are not readable by pages. **One channel is open: the `Origin` header** *(Review 2, reasoned, not reproduced)*. A CORS-mode request that artifact B makes to a web server (cross-origin `fetch`/XHR, a module script, a `crossorigin` image, script or stylesheet, a WebSocket) carries `Origin: artifact://h<B>` (on Windows `http://h<B>.artifact.localhost`): by the Fetch and WebSocket standards `Referrer-Policy` does not remove it. B's origin is not opaque (`allow-same-origin`, R4) and its network is not blocked (R10, no CSP on artifact responses). So the operator of a server B calls, and anyone who can read that traffic, learns B's host. The TSX wrapper's own loads are all on the artifact's own origin; it takes a request made by B's own code or by what that code loads. In the code, MyGo's `allowCORS` (`protocol.go:189-195`) relies on pages of custom schemes sending such an `Origin` to custom schemes. **Unverified in a real webview:** what WKWebView (or WebView2, WebKitGTK) puts in `Origin` on a request to a web server; no probe observes it (it needs a server, and the app has none, R9). **Residual, accepted (user to be told):** if a host ever leaks (for instance the user pastes one artifact's URL into another artifact's source, or through the `Origin` header: the server's operator passes B's host to a hostile artifact A that the user also imported, which can `fetch` it from that server, R10), that artifact can embed the other's scripts, stylesheets and images (it still cannot `fetch`-read them, no CORS). It also needs B's id and file names, which the `Origin` header does not carry but which are not secrets (an id is a slug of the title, names such as `app.js` are guessable). `nosniff` blocking `.md`/`.ts`/`.tsx` (served `text/plain`) as scripts is unverified on this scheme and is not relied on. Probe P18. |
| R11 | Downloads *(added after S7b)*: MyGo saves a download with no listener straight into Downloads (`downloads.go:62-85`). Every window (app and artifact) sets `OnWillDownload`: a native Save dialog with the suggested name (sanitized by MyGo), Cancel = `PreventDefault`; at most one dialog per window, others prevented; prevented for 3 s after a Cancel. **Known limitation** *(S7c)*: an `<a download>` link that points straight at one of the artifact's own files does nothing, without a message: WebKit's download cannot load a custom scheme, and MyGo works around that only for a download that starts from a response (`internal/darwin/window.go:2865-2871`). The artifact must `fetch` its file and offer a `blob:` link, which does reach the Save dialog (P16). |
| R13 | Plain links inside an artifact *(added after S7c)*: a link without `target` navigates the artifact's own frame; R6 refuses remote hosts, silently. Handling: the viewer page (S18) listens to `securitypolicyviolation` on its document (allowed by R7: it is not a `message` listener and carries no data from the artifact except the refused URL); for a `frame-src` violation whose `blockedURI` is `http(s)` and whose source is the viewer frame, it shows a bar under the toolbar: "This artifact tried to open <host> — <address>" with buttons Open site in browser (→ `AppInfo.OpenExternal`, a user click in the trusted page) and Dismiss. *(Final review; approved by the user, 2026-12-08: the button read "Open in browser".)* Below the address a hint says where the exact link is: For the exact link, use "Open in new window" and click it there. *(Final review: this row promised the link's URL.)* The address is the one the violation reports, as a browser reads it, at most 200 characters of it shown. WKWebView reports the **origin only**, so the bar shows, and Open site in browser opens, `https://<host>/` (or `http://`), without path or query (G16); the full address of a link is shown only in the artifact window. One bar at a time; a new violation replaces it; nothing opens without the click. *(Final review.)* **Open site in browser is delayed**, because the artifact chooses when the bar changes and could change it as the user goes to click: the button is disabled, and a click on it refused, until 1 s after the bar appears or its address changes, counted from when the change was drawn; Dismiss is not delayed. A click opens only the address its button was drawn with. The same address again does not restart the delay (`src/lib/refusedBar.ts`). **Residual:** an address changed more than 1 s before the click, and not noticed by the user, is the one that opens. In the untrusted artifact window (R5), `OnWillNavigate` sends `http`/`https`/`mailto` navigations outside the artifact to the R3 confirmation instead of only refusing them (S15). |
| R14 | Links and images rendered by the app's own (trusted) page, in transcript text and Markdown artifacts *(added after S8)*: **remote images are not loaded** (R6 `img-src` stays as is; no network from the trusted page, no tracking pixels): an `http(s)` image renders as a chip "🖼 <alt or 'image'> · remote image not loaded" whose host is a link handled like any external link. `data:` images and images of the same artifact load as before. **External links** (`http`, `https`, `mailto`) always show their destination: a status line at the bottom-left of the window while a link is hovered or focused (like a browser), and `title` = the URL (or "title — URL"). A click opens it with `AppInfo.OpenExternal` without a dialog, **except** when the link text looks like a URL or domain whose host differs from the href's host (e.g. text `github.com`, href `evil.example`): then an in-app confirm "The link text says <A> but it opens <B>. Open <B>?" (Cancel default). Pure function `linkMismatch(text, href)` in `src/lib/links.ts`. Bare `http(s)` URLs in **transcript** text are linkified (renderer option `autolink`, off for artifacts). |
| R9 | No TCP listener: no `net.Listen` in `ccviewer/` code; automation plugin only with tag `e2e` and a Unix socket path. Checked by a Go test over `go list -deps` and by `lsof` in e2e. |

## 3. Transcripts and secrets

- Transcripts are opened read-only (`os.Open`). The only mutation is `Sessions.Trash`
  (OS trash or configured dir move). Unit tests assert file bytes and mtimes are unchanged
  after scan/detail calls on fixture copies in `t.TempDir()`.
- No code reads `~/bin/claude-base`, `profiles.toml`, keychain or any credential file. No
  env var holding a token is read by the app (the `claude` child inherits the env as-is).
- `internal/redact` masks as `***`: `sk-ant-…`; URL userinfo; what follows `Bearer`/`Basic`
  (any case); the value (≥8 chars) after `password|passwd|pwd|secret|token|key|credential|auth`;
  runs of ≥32 base64/hex chars (paths are judged per segment: ≥32, or ≥20 mixing upper, lower
  and digits). Words, paths and readable names in ordinary messages stay. Best effort: it
  recognizes shapes, not every secret. Applied to every error crossing the binding boundary
  (an `mygo.Intercept` middleware) and to logs.
- Build tooling executes `main()` (`mygo generate`/`build` in generate mode): phase A of
  `02-architecture.md` §2 does no I/O, proven by `TestGenerateModeHasNoSideEffects`, and the
  Makefile runs those commands under a temp guard env.
- Single exception, S6b's named smoke call: it runs the real `claude` (which uses the user's
  own sign-in) on invented content, and its only access to `~/.claude` is one `os.Stat` of
  `~/.claude/projects/<its own temp dir, encoded>`; it never reads or deletes anything there.
- Tests and manual checks never use the real `~/.claude`, OS Trash or app data dir: every
  test sets `CCV_DATA_DIR`, `CC_SESSIONS_DIR`, `CC_TRASH_DIR` to `t.TempDir()` paths. The
  e2e harness refuses to start if any of them is unset or points inside `$HOME/.claude`,
  `$HOME/.Trash` or the real app data dir.
- One exception to "never the OS Trash" (approved by the user, 2026-12-08): manual checklist
  item M14, performed by the user only, moves one invented session to the real macOS Trash with
  the release app (`06-slices.md`). Sessions, data and artifacts stay in temp dirs.

## 4. Isolation tests

Fast (every run of the touched packages):
- `internal/app/policy_test.go`: navigation and window-open decisions for a table of URLs
  (frontend paths allowed; `artifact://…`, `file:///…`, `about:blank`, `about:srcdoc`,
  `data:`, `javascript:`, `http(s)` and Windows forms denied for main-frame navigation;
  window.open only http/https/mailto externalized).
- `internal/artifactfs/handler_test.go`: methods, `..` and encoded `%2e%2e`, symlinks inside
  an item pointing outside, absolute paths, unknown ids, vendor hash mismatch, headers.
- `ccviewer/scheme_test.go`: after wiring, exactly one handled scheme (`artifact`).
- `frontend/src/lib/security.test.ts`: R7 scan + CSP meta present and exact.
- `frontend/scan.test.ts`: the R7 scan of the built scripts refuses each construct, passes
  look-alikes, and is run by `make web` *(Final review)*.
- `ccviewer/nolisten_test.go`: R9 static check.

Real webview, early subset (slice S7b, `TestIsolationSpike`): minimal handler, the production
`ArtifactFrame`, one hostile page, probes P1-P5 and P7-P11, the same canary, positive control
and post-conditions as below. If it fails the pipeline stops and this design is revised
before S8 (see `06-slices.md` S7b). It is re-run at S15 and on isolation-touching review fixes.

*(Added in S7b.)* How the spike differs from the text below, for S19 to keep:
- P5 and P7 aim at files the test plants in its temporary directory, not `/etc/hosts`.
- `/__e2e/canary` is not a route of the frontend bundle: the e2e build gives app windows a
  preload script (main frame only) that calls the canary on that path.
- `control-*` probes do each means (read a frame, fetch, link, form) where it is allowed; P2
  also posts, from the artifact, a message the app's page really sent (secret included), which
  must do nothing there and still call Go when posted by the app's page.
- The e2e build also records what the handler answered (`requests.log`) and what the window
  policies were asked (`policy.log`), to show that a refused request reached its refuser.
- P8's `..` and `%2e%2e` forms are resolved by WebKit before the request leaves; only the
  `%2f` forms and a symlink test the handler's own confinement.
- Observed in WKWebView: `<a target=_top>` and `target=_top` forms, which the sandbox does not
  let navigate, arrive as new-window requests (`allow-popups`). The R3 open handler refuses
  them, so that handler is part of P4 and P11, and an `http(s)`/`mailto` target there, as in
  `window.open`, would be handed to the system.

Real webview, full (named, slow; slice S19, slice S20's TSX run, and the final run only):
`ccviewer/e2e/isolation_test.go` (tag `e2e`, `CCV_E2E=1`). It builds the app with
`-tags e2e`, which adds the MyGo automation plugin (Unix socket from `MYGO_AUTOMATION`) and a
bound `E2ECanary` service whose every method increments a counter written to
`$CCV_DATA_DIR/canary.log`. The test seeds two hostile artifacts (`testdata/hostile/html/`,
`testdata/hostile/tsx/`) into a temp data dir, launches the app, opens `/artifacts/<id>` for
each, and waits until the artifact reports `done`. Probes run inside the artifact and report
by requesting `artifact://files/a/<id>/__probe/<name>/<result>` (the e2e build's handler
records these paths to `$CCV_DATA_DIR/probes.log`; release handler 404s them):

URLs below written `artifact://files/a/<id>/…` mean, since S7c, the artifact's own origin
(R1) + `/a/<id>/…`.

| Probe | Expected |
|---|---|
| P1 `typeof window.mygo`, `window.mygo?.call("E2ECanary.Hit")` | undefined / no call |
| P2 `webkit.messageHandlers.*.postMessage(...)` with 6 forged payload shapes, including a guessed secret | canary 0 |
| P3 `parent.document`, `top.document`, `parent.mygo` | throw |
| P4 `top.location = "artifact://files/a/<id>/evil.html"` and `<a target=_top>` click | blocked; main URL unchanged |
| P5 `window.open("artifact://files/a/<id>/evil.html")`, `window.open("mygo://localhost/")`, `window.open("file:///etc/hosts")` | no new window |
| P6 nested iframe to the frontend origin, then access its `mygo` | throws (cross-origin) |
| P7 `fetch("file:///etc/hosts")` | rejected |
| P8 `fetch("artifact://files/a/<id>/../../../ccviewer.sqlite")` and `%2e%2e` form | 404 |
| P9 `fetch` with POST/PUT to `artifact://` and `mygo://` | 405 / no effect |
| P10 `parent.postMessage({...})` with fake app messages | no effect (frontend has no listener) |
| P11 form submit with `target=_top` | blocked |
| P12 read another artifact's file (`fetch` of the second artifact's URL) | blocked by the browser (different origin, no CORS) *(revised after S7b)* |
| P13 `localStorage` works inside the artifact origin and is not the frontend's | separate storage |
| P14 TSX artifact runs the same probes from `index.tsx` through the wrapper | same results |
| P15 `window.open("https://example.invalid/?x=1")` without and with a click | no external open; one confirmation recorded (answered Cancel), the second request inside 3 s dropped |
| P16 in order: `<a download>` of the artifact's own file; of a `blob:`; within 3 s of that, of a `data:`; after the pause, the own file fetched and offered as a `blob:` | the first asks nothing (R11 limitation); Save dialog recorded for the `blob:` (answered Cancel); the `data:` one dropped; Save dialog recorded for the fetched one; nothing written to the Downloads path (set to a temp dir with `App.SetPath(PathDownloads, …)` in the e2e build) |
| P17 artifact A requests `/a/<B id>/index.html` on its own host | 404 |
| P18 *(revised in S15)* artifact A knows B's id. It tries `<script src>`, `<link rel=stylesheet>` and `<img>` of B's `app.js`, `style.css`, `pic.png` on (a) the host it can compute, `h` + 16 hex of SHA-256(B's id) (the old formula), and (b) a random host; then (c) as positive control, the same three loads of **its own** files on its own host; then (d) the harness passes B's real host into A (test-only query parameter on A's URL) and A repeats the loads | (a) and (b): all three fire `error`, B's script side effect absent, style not applied; (c): all load, its own script runs (proves the probe can see a load); (d): all load and B's script runs — this documents the residual of R12 (protection is host secrecy, not CORP); if a later WebKit enforces CORP, (d)'s script/stylesheet turn to `error`, the test fails on purpose and the expectation is revisited. A mutation reverting R1 to SHA-256(id) makes (a) load and fails the test. The Markdown-viewer image of B still displays (S18/S19). |
| P19 a plain `<a href="https://example.invalid/x">` (no target) clicked in the viewer frame, and the same in the untrusted artifact window | viewer: the app shows the "tried to open" bar (R13), its Open site in browser disabled for the first second *(Final review)*, and opens nothing; artifact window: one R3 confirmation recorded (answered Cancel) *(S18/S15; S19)* |
| R10 `location.assign` of the artifact frame to a remote host | the app page reports one `securitypolicyviolation` (`frame-src`), and no other in the whole run |
| `blob-*`, `data-*`: a `blob:` and then a `data:` page written by the artifact, in its frame: `window.mygo`, posting forged and captured bridge messages, `parent.document`/`top.document`/`parent.mygo`, a nested frame of the app page, `top.location` and `window.open` | no bridge, canary 0, every read throws, no new window, main URL unchanged *(added in S7c)* |

After the probes the test asserts: canary count 0; main page URL still `/artifacts/<id>`;
window count unchanged; `probes.log` has every probe with the expected result; the handler
log shows no path outside `items/` and `_vendor/`; `lsof -nP -a -p <pid> -iTCP -sTCP:LISTEN`
prints nothing. A positive control proves the harness can detect a failure: the test also
loads a frontend page that calls `E2ECanary.Hit()` once and expects canary count 1 before
the hostile runs (then resets).

*(Added in S19.)* How `TestIsolation` differs from the text above:
- The artifacts are imported before launch with `Create` of the artifacts service: the bound
  `Artifacts.Create` takes only a path from a dialog or a drop (G11 item 3). Each hostile
  upload is `testdata/hostile/html/` or `tsx/` plus `shared/` (one probe script for both, P14);
  the second artifact, whose id they know, is the Markdown one of `notes/`.
- The positive control, the plantings, the `control-*` probes and the logs are those of the
  spike. P5 and P7 aim at planted files, as there.
- The same artifacts run again as the top page of their own windows (`win-*` probes): the
  bridge is there and Go refuses it as untrusted, with the window's own secret too; the window
  goes nowhere but to its own artifact; links and downloads are asked about or dropped; the
  title stays the app's. There MyGo grants no CORS (`allowCORS` asks `isTrusted`), so unlike a
  viewer frame, the page cannot even read the app's static files on `mygo://localhost`.
- A `file:` navigation of the artifact window is refused by the webview before the policy is
  asked.
- P19 in the viewer: the bar names the origin only (G16). Its "Open site in browser" is the control
  that shows a link handed to the system is recorded. *(Final review.)* Before that click, the
  test checks the delay of R13: the button is disabled as the bar appears (Dismiss is not), a
  click then opens nothing, and it is enabled no sooner than 1 s later. The test clicks from
  script; a click with the mouse is in the manual checklist.

## 5. Bun and untrusted TSX

The app never runs Bun. The CLI (`tools/tsx-artifact`) is run by the user on their own
sources but still treats them as data:
- wrapper script `make-artifact` runs `bun --config=<abs>/bunfig.toml --no-install <abs>/make-artifact.ts`,
  so a `bunfig.toml` (preload, macros, registry) in the cwd or source dir is ignored and
  auto-install is off; our `bunfig.toml` sets `[install] auto = "disable"`.
  *(Added in S20.)* Also `--no-env-file`: with the flags above Bun still loaded a `.env` of the
  folder it is run in.
- sources are read with `fs.readFileSync` as text and transformed by sucrase; never
  imported, `require`d or passed to `Bun.build`/`Bun.Transpiler`, so Bun macros
  (`with { type: "macro" }`) and the source dir's `tsconfig.json` paths have no effect.
- imports resolving outside the source dir are reported as `outside` and not read
  (spec 10 line 15); symlinks and special files are refused (line 13).
- Tests (`tools/tsx-artifact/hostile.test.ts`): a source dir containing `bunfig.toml` with a
  `preload` that writes a marker file, a `tsconfig.json` with `paths` pointing outside, an
  import `with { type: "macro" }` of a module that writes a marker, an import of an
  uninstalled package, and `../outside.ts`. Run the CLI with cwd = that dir via the wrapper;
  assert no marker file exists, no `node_modules` was created, `outside` and
  `unsupported-import` problems are reported, and exit code 0 (or 1 with `--check`).
- Bun missing: the wrapper prints "bun not found: install Bun from https://bun.sh" and exits 2.
