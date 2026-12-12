# W0 spike results

Status: **spike built and self-checked; the automatic probes ran once in headless Chrome (section 5); the click-through probes, Firefox and Safari are not collected yet.** The agent that
built it did not open any browser. The tables in section 3 are filled after the user has run the
spike (section 1) and a later agent has read `results.jsonl`. Decisions in section 4 are open
until then (answers already given: own data dir; Chrome and Firefox only if Safari fails).

The spike is `ccweb/cmd/spike` (Go standard library only, `ccweb/go.mod` has no `require`).

## 1. How to run

Do this once per browser, one browser at a time (Safari, Chrome, Firefox), then once more
with `-v6` in each. Use a normal window (private windows may hide storage and cookie facts).
Nothing here touches `~/.claude`, the Trash or any app data; the only files are two logs in a
fresh temp directory.

1. Terminal, from the repository root:

   ```
   cd ccweb && go run ./cmd/spike
   ```

   It prints the app URL (`http://127.0.0.1:<N>/`), the two artifact URLs and the paths of
   `results.jsonl` and `requests.jsonl`. Keep it running for all three browsers (the port stays
   the same; results of every browser go into the same file, tagged by browser). For the
   IPv6 round, stop it and start `go run ./cmd/spike -v6` (new port, new temp directory: note
   both paths).

2. In the browser open the printed app URL. The page frames artifacts A and B; most probes
   run by themselves within 5 s and appear in the table at the bottom (it refreshes every
   1.5 s). Then click through, in this order:
   - **S1**: "Open A in a tab" and "Open B in a tab" (both open top-level tabs; look at the
     `S1-load-tab` rows and their `ttfb`). Close those tabs.
   - **S3**: inside frame A click "S3 popup to the app" (a new tab opens; close it). Do the
     same in frame B.
   - **S7**: click "same-origin link click" (opens the same page; go back), then paste
     `http://127.0.0.1:<N>/nav-test?p=S7-typed-url` into the address bar of the tab and press
     Enter (this is the typed-URL navigation), then go back to the app page.
   - **S8**: click the clipboard button.
   - **S9**: click the three buttons one after the other. Each opens a new tab when the browser
     allows it; close them. The table says `opened` or `blocked` after 1.5 s.
   - **S10**: pick any small folder with the folder input (one nested sub-folder is better).
     Press the input again and Cancel. Drag a folder onto the dashed box.
   - **S12**: after the frames have loaded, click "S12 recheck cookie" in frame B, then in
     frame A.
   - **S13**: click "S13 alert()" in frame A (and in B), read the dialog title or text, press
     OK, and press the matching answer button on the app page.
   - **S14**: click "/s14?i=1"; in that tab press "open the next tab" until seven tabs are
     open. Each tab shows "fetch ok in N ms" or "STALLED ...". A stalled tab's row reaches the
     table only after you close some of the other tabs. Close all of them afterwards.
3. Repeat step 2 in the next browser with the same server (reload the app page). A stale
   cookie or storage from the previous run is fine; private windows are not needed.
4. When all browsers and the `-v6` round are done, stop the server with Ctrl+C and tell the
   agent the paths of the `results.jsonl` files (and which browsers you used). Do not delete
   the temp directories.

Tips: the results table keeps every browser's rows, newest first; the `browser` column tells
them apart. `requests.jsonl` has one line for every request (method, path, status, whether
the app cookie arrived, cookie names, `Origin`, `Sec-Fetch-*`, `Service-Worker`, and which
listener took it). Cookie values are never written.

Self-check without a browser (this is what the agent ran):

```
cd ccweb && test -z "$(gofmt -l .)" && go vet ./... && go test ./cmd/spike/ && go run ./cmd/spike -selfcheck
```

## 2. What the spike serves

| Host | Content |
|---|---|
| `127.0.0.1:N` (app) | `/` page with the WR6 headers and cookie `spike_N` (`HttpOnly; SameSite=Strict`, set on first load); `/results`, `/seen`, `/report/<probe>/<result>`, `/rpc-test`, `/events`, `/s14`, `/popup-target`, `/nav-test`, `/navigated-by-artifact` |
| `h00000000000000aa.localhost:N` (A) | `/a/alpha/` with the WR7 header; `probe.js`, `script.js`, `style.css`, `sw.js` (CORP `same-origin`), `pic.png` (no CORP); `/report/…` and `/seen` for the probes |
| `h00000000000000bb.localhost:N` (B) | the same under `/a/bravo/` |
| anything else | `421` |

Selfcheck result in this checkout: 110 checks passed, 0 failed. Go's resolver returns
`[::1 127.0.0.1]` for both artifact host names (informative: `::1` is listed first).

## 3. Results (to fill from `results.jsonl`)

Cells: PASS / FAIL / value. "Row" is the `probe` field in `results.jsonl`. `-v6` means the
S1 time to first byte with `[::1]` also listened on.

| Probe | Row(s) | Expected | Safari | Chrome | Firefox |
|---|---|---|---|---|---|
| S1 load in frame, IPv4 only | `S1-load-frame` | loads; ttfb small | | | |
| S1 load in tab, IPv4 only | `S1-load-tab` | loads; ttfb small (slow = `::1` fallback) | | | |
| S1 with `-v6` | `S1-load-*`, `listener` | loads; listener `[::1]` or `127.0.0.1` noted | | | |
| S2 `parent.document`, `top.document` | `S2-parent-document`, `S2-top-document` | threw | | | |
| S2 `top.location = …` | `S2-top-location`, `S2-top-navigated` (must be absent), `S2-app-url-after-4s` | blocked, app URL unchanged | | | |
| S3 cookie on requests to A/B | `requests.jsonl`, `cookieSeen` on A/B hosts | absent | | | |
| S3 fetch (no-cors, `include`) from A | `S3-fetch-nocors-frame`, `-tab` | arrives, no cookie, `Origin` = A | | | |
| S3 fetch JSON from A | `S3-fetch-json-frame` | only `OPTIONS` arrives, 405, no POST | | | |
| S3 form POST from A | `S3-form-frame`, `-tab` | arrives, no cookie | | | |
| S3 popup from A | `S3-popup-arrival-frame` | arrives, no cookie | | | |
| S4 CSP violation | `S4-csp` | `effectiveDirective=frame-src`; record `blockedURI` form | | | |
| S5 script of B in A | `S5-script-other-frame` | blocked | | | |
| S5 stylesheet of B in A | `S5-style-other-frame` | blocked | | | |
| S5 image of B in A | `S5-img-other-frame` | loaded | | | |
| S5 fetch of B's file | `S5-fetch-other-cors-frame`, `-nocors-` | rejected | | | |
| S6 storage | `S6-ls-app`, `S6-ls-frame`, `S6-ls-tab` | which are separate | | | |
| S7 Origin / Sec-Fetch-Site | `S7-post`, `S7-eventsource`, `S7-link`, `S7-typed-url` | `same-origin` for the first three, `none` typed | | | |
| S8 secure context, clipboard | `S8-secure-*`, `S8-clipboard` | true, ok | | | |
| S9 `window.open` direct | `S9-direct`, `S9-direct-return` | opened, returns null | | | |
| S9 after `await fetch` | `S9-after-await` | opened or blocked: record | | | |
| S9 after 2 s | `S9-after-2s` | record | | | |
| S10 folder input | `S10-input` | `webkitRelativePath` set | | | |
| S10 folder drop | `S10-drop` | walk works | | | |
| S10 cancel event | `S10-cancel`, `S10-cancel-event-supported` | fires | | | |
| S11 service worker | `S11-sw-script-request`, `S11-register-frame` | header sent: record; register fails | | | |
| S12 `Domain=localhost` cookie | `S12-set-*`, `S12-check-*`, `cookieNames` of B's rows | not sent to the other host | | | |
| S13 alert dialog | `S13-dialog` | names the artifact origin | | | |
| S14 seventh tab | `S14-tab-1` … `S14-tab-7` | which tab stalls | | | |

## 4. Decisions to take once the table is filled

| Question | Answer |
|---|---|
| Safari supported? (S1-S5 pass in Safari) | |
| `-v6` needed? (does the IPv4-only run show a slow first byte on `*.localhost`) | |
| `blockedURI` form per browser (full URL or origin) | |
| S9 after `await fetch`: opened or blocked per browser (decides whether `tabs.ts` must stay synchronous) | |
| S14: tab at which the fetch stalls (confirms the D2 design) | |
| Accept for W0 (S1-S5 pass in Chrome and Firefox) | |

## 5. Headless Chrome run (automatic probes only)

Run by an agent, not the user: `/tmp` copy of the spike on port 18911, Chrome (the installed
`Google Chrome.app`) with `--headless=new`, a temporary profile, `--virtual-time-budget=15000`,
IPv4 only (no `-v6`). The probes that start by themselves ran; the ones that need a click
(S1-tab, S3-popup, S7-link/typed-url, S8-clipboard, S9, S10, S13, S14) did not. 54 rows. Headless
Chrome is not the user's normal window, so the user's own run still stands (section 1).

| Probe | Chrome (headless) |
|---|---|
| S1 frame, IPv4 only | PASS: A 9 ms, B 11 ms to first byte. No `[::1]` listener needed here (U2 holds for Chrome) |
| S2 `parent.document`, `top.document`, `top.location` | PASS: all threw `SecurityError` (A and B) |
| S3 cookie on requests from A/B | PASS: `cookieSeen=false` on every request from an artifact host; no-cors POST and form POST arrive without the cookie; JSON fetch stops at the `OPTIONS`, 405 |
| S4 CSP | PASS: `effectiveDirective=frame-src`, `blockedURI=https://example.invalid/x` shape recorded as a URL (check the row for exact form) |
| S5 script/style of B in A | PASS: both blocked. Image loaded (4x4). Fetch of B's file rejected |
| S6 storage | PASS: `app`, `h…aa:frame`, `h…bb:frame` are separate |
| S7 POST, EventSource | PASS: arrive with the app cookie; `Sec-Fetch-Site` rows in `requests.jsonl` not reviewed here |
| S8 secure context | PASS: true on app and on both artifact hosts |
| S10 `cancel` event supported | PASS: `true` (the dialog itself was not exercised) |
| S11 service worker | PASS: `Service-Worker: script` was sent for both hosts, the server answered 403, registration rejected |
| S12 `Domain=localhost` | PASS: `document.cookie` stays empty on both hosts |

So U1, U2 (Chrome), U3, U5, U7, U11 (event exists only), U-S4 and U14 hold in Chrome. Still
open: Firefox, Safari, the click probes (S9 `window.open`, S10 folder, S13, S14), and the
user's own run. The design does not need to change for Chrome.

## 6. The real app in the Claude desktop app's built-in browser

Run by an agent at the user's request: ccweb built with `make ccweb`, started on invented
sessions in a temp dir (`CCWEB_NO_OPEN=1`, `CCWEB_PORT=0`), driven in the built-in browser pane
(Chromium 156 inside Claude desktop; not Safari, not Firefox). Not a replacement for the user's
own checklist, but the app itself, not the spike:

| What | Result |
|---|---|
| Sign-in by `/auth?t=…`, session list, project and week filters | works |
| Open a session from the list (client-side navigation) | **found a bug, fixed**: the pane's `window.scrollTo`/`scrollIntoView` return a Promise, and two effects returned it as a cleanup (`7db6472`); after the fix no console error |
| Session detail by direct load | works (entries, sub-agents, insights panel) |
| Drop of `index.html` on the page, upload, Inspect, form | works ("Detected: HTML document", preview shown) |
| Create the artifact, open it | works; its script ran on its own origin `h<16 hex>.localhost:PORT` (U1, U3) |
| Frame: `contentWindow.document` | `SecurityError`; sandbox flags and `no-referrer` as R4 |
| From the artifact's origin: `fetch` of the app's `/rpc` and `/events` with credentials | rejected (`TypeError`); same-host `/rpc` 405, `/events` 404; `document.cookie` empty (HttpOnly) |
| "Open in new window" (`tabs.ts`) | opens the artifact on its host (the pane shows it in the same tab) |
| Move a session to the Trash (confirm dialog, `CC_TRASH_DIR` in a temp dir) | works: the transcript moved to the trash dir, the list went from 3 to 2 sessions, the other transcripts stayed, no console error |
| Drop a `.tsx` file, create it, use it (C16-C17 in Chromium) | works: "Detected: React component (TSX)", the component renders on its own `h<hex>.localhost` origin, two clicks of its button give `TSX ok: 2` (vendored React runs), no console error |

Not covered here: Firefox, Safari, the click probes of section 1 (S9, S10 dialogs, S13, S14; the
pane turns `window.open` into a same-tab navigation, so S9 cannot be answered in it), Insights (needs `claude`), the real macOS Trash (C18, user only), the probe build
(PW1-PW17: the permission to run it was refused in that session, so it is the user's to allow).

## 7. Probe build PW1-PW17 in the built-in browser (Chromium 156, 2026-12-12)

The user allowed the run ("cho chạy probe"); `ccweb/build/ccweb-probe` on temp dirs
(`CCWEB_NO_OPEN=1`, `CCWEB_PORT=0`), report by `cmd/probereport`. The pane turns every new
window (`window.open`, `target=_blank`) into a same-tab navigation, so the run used a temp copy
of the hostile seed without the `_blank` form of PW3 (otherwise the page is gone before PW4).
The repository seed is unchanged.

| Probe | Result |
|---|---|
| control, PW1-PW10, PW13, PW14 (HTML page) | PASS (PW14: `Domain=localhost` cookie not accepted) |
| PW1-PW14 and PW17 (TSX page through the wrapper) | PASS |
| PW15 (artifact in its own tab, `window.opener`) | PASS, but weak: the pane's tab has no opener anyway |
| PW11 (`location.assign` to a remote site) | the app showed the R13 bar ("This artifact tried to open example.invalid"); the report said FAIL only because the frame is replaced by the blocked navigation and could not report afterwards. Harness fixed: PW11 now reports "attempted" before it navigates (the bar is still judged by eye); not re-run |
| PW3 `target=_blank`, PW12 (`window.open` after a click), PW16 (`alert` origin) | **not run**: need a real browser's popups and a click |

Still the user's: those three, Firefox, Safari, Insights with `claude`, C18.
