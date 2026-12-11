# ccweb slices

One Sonnet (high) agent per slice, same checkout, branch `main`, no worktree, no remote, no
push. Each slice ends with exactly one commit whose subject is given below and whose message
ends with:

```
Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
```

Every agent first reads `/AGENTS.md`, `docs/ccweb/00-overview.md` (incl. the user's answers to
§3), `01-architecture.md`, `02-security.md`, `04-tests.md`, and the ccviewer plan sections its
slice names. Test commands: `04-tests.md` §3 (same slice names). Commands run from the repo
root unless shown with `cd`.

Order: W0 → (user answers) → W1 → W2 → W3 → **Review A** → W4 → W5 → W6 → W7 → **Security
review** → W8 → W9 → **Final review** → full suite once → the user's checklist. No slice
starts while a review finding is unfixed.

Hard limits for every slice: no new dependency (`go.mod` of `ccweb` requires only
`devtools/core`; no `bun add`); `ccviewer/` and `core/` never listen; `core/artifactfs/**` is
not touched outside W1 (if a slice needs to, it stops and asks: that change needs ccviewer's
`make e2e-spike` and the ccweb probes); agents never run `make ccweb-sandbox` or
`make ccweb-probe` (they open the user's browser), never touch the real `~/.claude`, Trash or
data dirs.

---

### W0 — Browser spike: `*.localhost` artifact origins
- Goal: prove, in Safari, Chrome and Firefox, the browser behaviours the design rests on,
  before anything depends on them. Done so far: `h<hex>.localhost:PORT` resolves to 127.0.0.1
  with curl and the system resolver; nothing tested in a browser.
- Files: `ccweb/go.mod` (`module ccweb`, `go 1.27.4`, no requires), `ccweb/cmd/spike/`
  (`main.go`, `pages/` embedded, `spike_test.go`), `docs/ccweb/05-spike-results.md`.
- Do: a stdlib-only server, `go run ./cmd/spike [-port N] [-v6]`, listening on
  `127.0.0.1:N` (and `[::1]:N` with `-v6`). App page on `127.0.0.1:N` with the WR6 headers
  (port filled in) and a cookie `spike_<N>` (`HttpOnly; SameSite=Strict`) set on first load;
  two fake artifact hosts `h00000000000000aa.localhost:N`, `h00000000000000bb.localhost:N`
  serving probe pages with the WR7 headers, a `script.js`/`style.css`/`pic.png` each (CORP
  `same-origin` except the image). The app page frames A with ccviewer's R4 sandbox flags.
  Probes report by requesting `/report/<probe>/<result>` **on their own host**; the server
  appends `{browser (from User-Agent), host, probe, result, cookieSeen, origin,
  secFetchSite}` to `<tmp>/results.jsonl` (path printed at start) and the app page shows the
  table (same-origin poll of `/results`). Every request's `Cookie` presence, `Origin` and
  `Sec-Fetch-Site` are logged for the reports. `-selfcheck`: sends requests with Go's client
  (custom `Host`) to verify routing and headers, and records what Go's resolver returns for
  `h00000000000000aa.localhost` (informative only).
- Probes (result recorded per browser):
  - S1 artifact page loads in the frame and as a top-level tab (IPv4 only; then with `-v6`);
    time to first byte noted (a slow `::1` fallback shows here).
  - S2 from A's frame: `parent.document`, `top.document` throw; `top.location = …` blocked.
  - S3 the app's cookie: absent on every request to A/B (server log); A's `fetch` POST to
    `http://127.0.0.1:N/rpc-test` with `credentials:"include"` arrives **without** the cookie
    and with `Origin: http://h…aa.localhost:N`; a form POST from A likewise; a popup from A
    to `127.0.0.1:N/` arrives without the cookie.
  - S4 CSP: A's frame `location.assign("https://example.invalid/x")` → the app page gets a
    `securitypolicyviolation` with `effectiveDirective` `frame-src`; record `blockedURI` (full
    URL or origin).
  - S5 CORP: A loads B's `script.js` (sets a global), `style.css`, `pic.png` → script and
    style blocked, image loads.
  - S6 storage: `localStorage` of A-in-frame, A-in-tab, B, app: which are separate.
  - S7 headers: Origin and `Sec-Fetch-Site` on the app page's own POST `fetch`, on its
    `EventSource` GET, on a typed URL navigation.
  - S8 `isSecureContext` on app and A; `navigator.clipboard.writeText` from a click on the app.
  - S9 `window.open(samePath, "_blank", "noopener,noreferrer")` from a click (opens, returns
    `null`); the same after `await fetch(…)` inside the click handler (opened or blocked).
  - S10 `<input type=file webkitdirectory>`: `webkitRelativePath` set; drop of a folder:
    `webkitGetAsEntry` walk works; the input's `cancel` event fires on Cancel.
  - S11 `navigator.serviceWorker.register` on A: is `Service-Worker: script` sent (server log)?
  - S12 `document.cookie = "x=1; Domain=localhost"` on A: is it then sent to B?
  - S13 `alert` from A's frame: does the dialog name A's origin?
  - S14 seven tabs of the app each opening an `EventSource`: does the seventh tab's `fetch`
    stall (connection limit)?
- Run: the agent runs the commands of `04-tests.md` §3 W0 and `-selfcheck`, then stops and
  hands the user the run instructions (in `05-spike-results.md`, section "How to run"). The
  **user** opens the printed URL in each browser and clicks through the page's buttons
  (S9, S10, S13 need clicks). Then the agent (same or next) reads `results.jsonl` and fills
  `05-spike-results.md`: a table probe × browser, and the decisions: Safari supported or not
  (question 3), `-v6` needed or not, `blockedURI` form, S9 after-await behaviour.
- Accept: S1-S5 pass in Chrome and Firefox (else the design is revised before W1); Safari's
  results recorded and the user's decision noted; `go vet` clean; no dependency.
- Commit: `W0: spike *.localhost artifact origins in Safari, Chrome and Firefox`

### W1 — Extract the shared `core` module (ccviewer unchanged)
- Goal: `01-architecture.md` §2, with ccviewer's behaviour, generated client and tests
  unchanged.
- Files: `core/**` (moved by `git mv`), `ccviewer/go.mod`, `ccviewer/go.sum`, every
  `ccviewer` Go file importing a moved package, `ccviewer/main.go`, `ccviewer/startup.go`,
  `ccviewer/startup_test.go`, `ccviewer/internal/app/{policy.go,policy_test.go,sessions.go,insights.go,artifactwindow.go,artifactwindow_test.go,artifacts.go}`
  (what remains), `ccviewer/nolisten_test.go` (also walks `../core`), `ccviewer/tsxvendor/build.ts`
  (output dir), `tools/tsx-artifact/{make-artifact.ts,titles.ts,titles.test.ts,README.md}`,
  `.gitignore`, `Makefile` (`vet` over `core ccviewer ccweb`, `test-go`, new `test-core`,
  comments, `run-sandbox` fixture path), `core/testdata/{sessions/,tsx-titles.json,check-route.json}`,
  `core/appcore/nomygo_test.go`, `AGENTS.md`, `README.md`, `docs/plan/02-architecture.md` §1
  (layout note), `docs/plan/07-tests.md` (paths, isolation file list: `core/artifactfs/**`).
- Do, in order:
  1. Record the test names before: see `04-tests.md` §3 W1 step 1.
  2. Create `core/go.mod`; `git mv` the packages; rewrite imports; `appcore` as specified
     (exported `PathGrants` with `Add`, `Check`, `Revoke`; `Prepare` + `Env`; `ErrLocked`).
  3. ccviewer: `require` + `replace`; `main.go` binds `appcore.New…` for Sessions, Projects,
     Tags, Insights; `startup.go` calls `appcore.Prepare` with `SystemTrash =
     sessions.MoverFunc(mygo.Shell.TrashItem)` and `Progress = app.ReportInsightProgress`.
     `Prepare` makes the choice `app.SessionTrash` makes today (a `DirMover` when
     `cfg.TrashDir` is set, else `SystemTrash`); `app.SessionTrash` is removed with its test
     cases moved to `appcore/prepare_test.go`.
  4. Fixtures and vendor path moves; update every reference (`grep -rn
     "ccviewer/internal\|testdata/sessions\|tsx-titles\|internal/tsxvendor" --exclude-dir=node_modules .`
     must find nothing stale outside `docs/plan/` history text).
  5. `AGENTS.md`: the no-listener rule covers `ccviewer/` and `core/`; `core/artifactfs/**`
     is an isolation file; the plan pointer lists `docs/ccweb/`; a change under
     `ccviewer/frontend/` must keep ccweb building (from W3 on: `make ccweb-web`,
     `bun test ccweb/frontend`).
- Accept: `make generate` leaves `ccviewer/frontend/src/mygo.ts` byte-identical (else keep
  that facade in ccviewer, `01-architecture.md` §2.2, and say so in the body); every test name
  of step 1 exists after (in ccviewer or core); `core` does not depend on MyGo
  (`nomygo_test.go`); `GOPROXY=off go mod tidy` in `core` changes nothing; `make build`
  succeeds under its guard; `make e2e-spike` green (isolation rule: `artifactfs`, `policy.go`
  moved); commit body lists the moved packages and the result of each check.
- Commit: `W1: move ccviewer's shared packages into the core module`

### W2 — Server: listener, host routing, auth, guards, RPC, SSE hub
- Goal: a running `ccweb` that serves the WR1-WR6, WR13-WR15 surface with `AppInfo` only.
- Files: `ccweb/go.mod` (+ `require devtools/core`, `replace`), `ccweb/main.go`,
  `startup.go`, `embed.go`, `rpc-split.json` (with a `"pending"` list of the 38 methods later
  slices serve: Sessions, Projects, Tags, Insights, server-side Artifacts),
  `nolisten_test.go`, `startup_test.go`, `ccweb/internal/rpc/{dispatch.go,json.go,limits.go,*_test.go}`,
  `ccweb/internal/server/{server.go,listen.go,host.go,auth.go,guard.go,headers.go,static.go,events.go,pages.go,*_test.go}`,
  `ccweb/internal/services/{appinfo.go,origins.go,parity_test.go,*_test.go}`,
  `ccweb/internal/macos/{open.go,trash.go,*_test.go}`, `ccweb/frontend/dist/README.md`
  (placeholder), `.gitignore` (`/ccweb/build/`, `/ccweb/frontend/dist/*`,
  `!/ccweb/frontend/dist/README.md`), `Makefile` (`ccweb-build`, `test-ccweb`, `ccweb-sandbox`).
- Do: `01-architecture.md` §3 (startup; the frontend `fs.FS`, the port source, `open`, the
  clock and the environment come in through a `host` struct, as ccviewer's `startup.go`, so
  tests run it without a browser or real dirs), §4 (all app-host endpoints; `/upload`,
  `/open/artifact` and the artifact host answer `404` until W6), §5 (dispatcher, JSON v2
  options, errors, limits, `Insights.Create` semaphore keyed by method name), §7 server side
  (hub, ids, ring, replay, reset, keep-alive, 16-stream cap; `PublishInsight` exists, wired in
  W4). `services.AppInfo` serves `Get`, `ArtifactURL`, `ArtifactURLs`, `OpenExternal`.
  `macos.Opener`/`macos.Trash` take the command path as a field (fakes in tests).
  `TestParity` treats `"pending"` as not yet served (later slices shrink it; W6 empties it).
  The 401 page and the startup messages are the texts of `01-architecture.md` §3-§4.
- Accept: all WR1-WR6, WR13-WR15, WR18 tests of `02-security.md` §4.1 that concern W2
  exist and pass; `TestServeSmoke` passes; `make ccweb-build` builds (with the placeholder
  dist the binary refuses to start, as specified); no token in any output.
- Commit: `W2: ccweb server with loopback listener, host and origin guards, token cookie, RPC and SSE`

### W3 — Frontend adapter over ccviewer's frontend
- Goal: `01-architecture.md` §10: ccweb's bundle of ccviewer's unchanged frontend source.
- Files: `ccweb/frontend/{index.html,build.ts,build.test.ts}`,
  `ccweb/frontend/src/{runtime.ts,rpc.ts,events.ts,client.ts,tabs.ts,route.ts,frames.ts}` and
  their `*.test.ts`, `ccweb/frontend/src/security.test.ts`, `ccviewer/frontend/build.ts`
  (optional `plugins` parameter only), `tsconfig.json` (include `ccweb/frontend`), `Makefile`
  (`ccweb-web`, `test-ccweb-ts`; `ccweb-build` depends on `ccweb-web`).
- Do: the runtime (`bind` with `.with({signal})` → `fetch` with the signal; `event` via
  `events.ts`; `onFileDrop` registered but delivering nothing until W6, plus the global
  `dragover`/`drop` `preventDefault`); `client.ts` with `AppInfo.CopyText`,
  `AppInfo.OpenWindow`, `Artifacts.OpenWindow` (opens `/open/artifact/…`), `Artifacts.PickFiles`
  (rejects `Not available yet` until W6); `tabs.ts` (D6, synchronous); `route.ts`
  `checkRoute` against `core/testdata/check-route.json`; `events.ts` (§7: Web Lock leader,
  `BroadcastChannel`, `?after=`, reset; pure parts tested with fakes); a `401` from any RPC
  shows the 401 text (`01-architecture.md` §4) through the error message; `frames.ts`
  override; the build plugin with hit counts; `security.test.ts` (WR10).
  "Fix DropZone and menu" of the agreed slice list needs no change to ccviewer files:
  DropZone gets its paths from the shim's `onFileDrop` (W6), and ccweb has no menu (browser
  Back/Forward; `HistoryStep` is never sent).
- Accept: `make ccweb-web` builds, both overrides applied, scan clean, no MyGo runtime in the
  bundle; ccviewer's `make web` output is byte-identical to before the `plugins` parameter;
  `runtime.test.ts` covers: argument arrays equal the mapper's, abort cancels the fetch,
  `CallError` shape, client table equals `rpc-split.json` "client", no `await` before
  `openTab`; `make typecheck` clean (incl. the `typeof import("mygo-runtime").bind` check).
- Commit: `W3: ccweb frontend adapter: web runtime for the shared ccviewer frontend`

### Review A — after W3 (Opus, high, read-only)
Covers: W1 behaviour preservation (moved code identical apart from imports and exports;
`mygo.ts` identical; tests not lost; `core` free of MyGo; isolation docs updated); W2 against
WR1-WR6, WR13-WR15, WR18 and MyGo's call semantics (`ipc.go`); W3 shim against
`mygo-runtime`'s contract (`bind`, `with`, `event`, `onFileDrop`, `CallError`), overrides,
WR9-WR10; Makefile and test discipline. Findings fixed one commit each:
`fix(ccweb-review-a): <finding>`; rejected ones recorded in `docs/ccweb/review-log.md`.

### W4 — Sessions and insights
- Goal: the session list, detail, single message, rename, trash and insights work in the
  browser.
- Files: `ccweb/startup.go` (register `appcore.Sessions`, `appcore.Insights`; `Progress =
  hub.PublishInsight`; `SystemTrash = macos.Trash{Path: "/usr/bin/trash"}`), `rpc-split.json`
  (remove their 20 methods from `"pending"`), `ccweb/internal/macos/trash.go` (+ test),
  `ccweb/integration_test.go` (or `internal/server/integration_test.go`).
- Do: integration test over the real wiring with `testenv.Isolate`, the shared fixtures
  copied to the temp sessions dir and a fake `claude` built from
  `core/insights/testdata/fakeclaude`: `List`, `Detail`, `Entries` paging, `Message`,
  `Rename`, `Trash` with `CC_TRASH_DIR` (file moved, transcripts otherwise unchanged:
  bytes and mtimes), `Trash` with the fake trash command (argv = the absolute path),
  `Insights.Create` → SSE `running` then `done`, abort → `canceled`, the 4th concurrent
  `Create` refused, JSON shapes (`[]` not `null` for empty lists). If the user chose D4's
  confirm, add it to `client.ts` here.
- Accept: the tests above; the user's checklist items C1-C6 (`04-tests.md` §5) pass in the
  sandbox (the user runs them; the agent hands over the instructions).
- Commit: `W4: ccweb sessions and insights over RPC and SSE`

### W5 — Projects and tags
- Goal: projects (set, rename, merge, delete) and tags (set, rename, list) in the browser.
- Files: `ccweb/startup.go` (register `appcore.Projects`, `appcore.Tags`), `rpc-split.json`
  (remove 8 methods from `"pending"`), integration test cases.
- Do: integration cases for every method, incl. error texts verbatim (spec 04), the effect on
  `Sessions.List` rows, Unicode tag normalization through JSON.
- Accept: tests; checklist C7-C8. (May be merged into W4 by the coordinator, D9.)
- Commit: `W5: ccweb projects and tags`

### W6 — Artifacts: origins, upload, viewer, trash
- Goal: list, create (picker and drop), view (frame and own tab), edit, trash/restore/delete.
- Files: `ccweb/internal/services/artifacts.go` (+ test), `ccweb/internal/server/{artifacts.go,upload.go,openartifact.go}`
  (+ tests), `ccweb/startup.go` (register; upload dir clean-up timer), `rpc-split.json`
  (`"pending"` emptied and removed), `ccweb/frontend/src/{upload.ts,client.ts,runtime.ts}`
  (+ tests), `core/testdata/skip-cases.json`, `core/artifacts/skipcases_test.go` (reads the
  table; no change to non-test core code unless the table finds a mismatch, then stop and ask).
- Do: `01-architecture.md` §4 (artifact host adapter, `/open/artifact`), §6 rows 35-46 incl.
  the `ErrSeveralItems`/`ErrNothingChosen` rule, §8 (upload server and client, clean-up),
  WR7, WR11, WR17. `/open/artifact/{id}?file=` uses `appcore.ArtifactFile` (moved from
  ccviewer's `artifactwindow.go` in W1); never import ccviewer.
- Accept: WR7, WR8, WR11, WR17 tests; `TestParity` with no pending methods; upload
  round-trip test (folder with nested dirs, a skipped `node_modules`, a hidden file, a zip)
  then `Inspect` and `Create` give the same `name`, `kind`, `entry`, notes and `originName`
  as importing the same tree by path with core directly; checklist C9-C15.
- Commit: `W6: ccweb artifacts with per-artifact origins, uploads and artifact tabs`

### W7 — TSX artifacts
- Goal: TSX artifacts (wrapper, vendor bundle, runtime) work on the http artifact origins;
  the TSX CLI's output imports through upload.
- Files: tests in `ccweb/internal/server/` (wrapper and `/_vendor/<hash>/…` on artifact
  hosts: content types, `frame-ancestors` present, module scripts load from the same host),
  fixes in ccweb only, `docs/ccweb/01-architecture.md` if something differs.
- Do: serve a TSX fixture artifact through the full server; check the wrapper references
  only its own host's `/_vendor/<hash>/`; the create form's import warnings (shared analyzer)
  appear for an upload of a `.tsx` with an unsupported import.
- Accept: tests; checklist C16-C17 in the three browsers (user).
- Commit: `W7: ccweb TSX artifacts`

### Security review — after W7 (Opus, high, read-only)
Covers: WR1-WR18 in code and tests; `02-security.md` §3 (every ccviewer rule kept or
replaced as stated); upload and path handling; subprocess calls; secrets in logs/outputs;
SSE and limits; frontend scans and the `tabs.ts` exception; JSON parity; anything W0's
results changed. Findings fixed in W8, one commit each: `fix(ccweb-security): <finding>`.

### W8 — Security test suite and browser probes
- Goal: every WR rule has its fast test (`02-security.md` §4.1, fill gaps) and the browser
  probes PW1-PW17 + control exist and can be run by the user.
- Files: `ccweb/internal/probe/` (tag `probe`: recorder for `/a/<id>/__probe/…`,
  `denials.log`, seeding from `CCWEB_PROBE_SEED`), `ccweb/cmd/probereport/` (tag `probe`),
  `ccweb/testdata/hostile/{html,tsx,shared,notes}/` (synthetic), missing `*_test.go`,
  `Makefile` (`ccweb-probe-build`, `ccweb-probe`, `ccweb-probe-report`).
- Do: the probe build is the only one with the recorder (`nolisten`-style test: the default
  build's `go list -deps` has no `ccweb/internal/probe`); hostile pages adapt ccviewer's
  `testdata/hostile` ideas to WR1-WR17 (no MyGo probes).
- Accept: fast suite green; `make ccweb-probe-build` builds; the user runs `make ccweb-probe`
  in Safari (if supported), Chrome, Firefox and `make ccweb-probe-report` is all PASS (a FAIL
  is a finding: fixed in its own commit, then the affected probes re-run by the user).
- Commit: `W8: ccweb security tests and browser probes`

### W9 — Docs, Makefile, rules
- Goal: ccweb is documented, buildable and runnable by the user; agents have rules.
- Files: `README.md` (ccweb section: build, run, `ccweb open`, data dir, port, env, security
  notes and residuals in plain words), `AGENTS.md` (ccweb rules: listener only in
  `ccweb/internal/server`; agents never run `ccweb-sandbox`/`ccweb-probe`/the real binary;
  the parity rule; test discipline pointing to `docs/ccweb/04-tests.md`), `ccweb/AGENTS.md`
  (short, points to the root one), `Makefile` (`ccweb` release target: `ccweb-build` + check
  that `go version -m ccweb/build/ccweb` shows no `probe` tag; `test-all` adds `test-ccweb
  test-ccweb-ts`), `docs/ccweb/manual-checklist.md` (from `04-tests.md` §5),
  `ccweb/testdata/manual/` (sandbox helpers).
- Accept: `make ccweb` builds; README commands work as written in a sandbox (the agent checks
  them with `CCWEB_NO_OPEN=1` only through `TestServeSmoke`-style runs, not by opening a
  browser).
- Commit: `W9: ccweb docs, Makefile targets and agent rules`

### Final review — after W9 (Opus, high, read-only)
Covers: the whole ccweb tree and the W1 changes to ccviewer; docs accuracy; Review A and
security findings closed. Fixes one commit each: `fix(ccweb-final): <finding>`. After the last
fix, in this order: (1) `make test-all` once; (2) `make ccweb`; (3) the user's checklist
(`docs/ccweb/manual-checklist.md`) in each supported browser; (4) the user may then run
`ccweb/build/ccweb` on the real `~/.claude` (agents never do).
