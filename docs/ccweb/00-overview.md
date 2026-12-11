# ccweb: implementation plan (index)

`ccweb` is CC Viewer as a local web app: the same screens and features (sessions list and
detail, insights, projects and tags, artifacts, TSX artifacts), served by a Go program on
`127.0.0.1` of this Mac and used in a browser. It reads `~/.claude/projects` like ccviewer.
Not hosted, single user, macOS only (it uses `/usr/bin/open` and `/usr/bin/trash`).

| File | Content |
|---|---|
| `00-overview.md` | this index: decisions, deviations from the agreed design, open questions, risks |
| `01-architecture.md` | layout, shared `core` module, process and startup, HTTP surface, RPC, the 47-method mapping, SSE, uploads, native replacements, frontend build |
| `02-security.md` | threat model, rules WR1-WR18, what happens to ccviewer's R1-R14, tests per rule, browser probes, residuals |
| `03-slices.md` | slices W0-W9 and the reviews: goal, files, steps, acceptance, commit subject |
| `04-tests.md` | **Tests**: rules, Makefile targets, exact command per slice and why, the user's browser checklist |
| `manual-checklist.md` | the user's browser checklist (C1-C18) and the probe runs, with a result column (W9) |

ccviewer's own plan (`docs/plan/`) stays valid for ccviewer. Read it for everything this plan
reuses unchanged: `02-architecture.md` §3-§6 (storage, bound services, size bounds, frontend,
TSX), `04-security.md` (R1-R14), `03-gap-decisions.md`, `docs/spec/`.

Precedence when documents disagree: user instructions > `00-overview.md` (decisions and the
user's answers to the open questions) > `02-security.md` > `01-architecture.md` >
`03-slices.md` > ccviewer's plan > `docs/spec/`.

## 1. Decisions confirmed by the user

1. Full ccviewer feature scope, as a web app; same UI text.
2. Local server bound to loopback on this Mac, opened in a browser; reads
   `~/.claude/projects` (or `CC_SESSIONS_DIR`).
3. New sibling directory `devtools/ccweb/`. ccviewer's rule "no TCP listener, no HTTP server"
   stays intact for `ccviewer/` (and, after W1, for `core/`).
4. ccviewer's pure-logic packages move into a shared Go module used by both apps, without
   changing ccviewer's behaviour; ccviewer's tests keep passing; its docs and `AGENTS.md` are
   updated.
5. Slices W0-W9 (see `03-slices.md`).
6. Design: `POST /rpc/{Service}/{Method}` with JSON; SSE for events (`InsightProgress`);
   per-launch random token exchanged for an `HttpOnly; SameSite=Strict` cookie; Host and
   Origin validation (DNS rebinding, CSRF); no CORS. Native replacements: session Trash by
   a server-side move to the macOS Trash honouring `CC_TRASH_DIR`; file picker and drop →
   browser upload to a temp dir, then `Inspect`; `OpenExternal` → server runs `open`
   (http/https/mailto only); Back/Forward → browser history; artifact window → new tab on the
   artifact's origin with `noopener`; downloads → the browser's own.
7. Constraints: Go standard library `net/http` only; no new third-party dependency without
   approval; `CGO_ENABLED=0`; tests on temp dirs only (`CCV_DATA_DIR`, `CC_SESSIONS_DIR`,
   `CC_TRASH_DIR`), never the real `~/.claude`; transcripts read-only except Trash; tokens are
   never printed or logged; frontend rules of ccviewer (no `innerHTML`/`eval`/`window.open`/
   `target=_blank`; one exception requested, see D6).
8. Testing: every slice names exact commands; while editing only vet/typecheck and the
   tests of the changed packages/files; no e2e unless named; the full suite once at the end;
   no heavy browser automation: browser checks are a checklist the **user** runs.

No new dependency is needed: Go stdlib (`net/http`, `encoding/json/v2` as MyGo already uses
it, `crypto/rand`, `crypto/subtle`, `os/exec`, `mime/multipart`, `os.Root`) and the npm
packages already in `package.json`. `05-dependencies.md` of ccviewer stays the approved list;
`ccweb/go.mod` requires only `devtools/core`.

## 2. Where this plan deviates from or sharpens the agreed design (needs the user's OK)

Each item says what the plan does by default, so a slice can proceed; the user may overrule.

| # | Agreed | Problem | This plan's default |
|---|---|---|---|
| D1 | random port | Browsers key storage by origin **including the port**: a new port at each launch loses every `localStorage` key of the app (`cc.rail.open`, `cc.art.sort`, …) and every artifact's own storage, and invalidates bookmarks of app routes. | Random **on first run**, saved in `<data>/ccweb.port`, reused afterwards. If that port is taken, ccweb exits with a clear message (it never silently moves: that would wipe storage). `CCWEB_PORT` overrides (`0` = ephemeral, not saved; used by tests and the sandbox). |
| D2 | SSE for events | HTTP/1.1 browsers allow **6 connections per host:port**. One `EventSource` per tab plus `Insights.Create` calls (each held up to 5 min) can take all six: then every tab of the app hangs. ccviewer encourages several windows (Cmd+click), which become tabs. | One SSE connection per browser profile: the tab holding a Web Lock (`navigator.locks`) owns the `EventSource` and relays events to the other tabs over `BroadcastChannel`. Event ids + replay (`Last-Event-ID` / `?after=`) so a hand-over loses nothing. ccweb caps concurrent `Insights.Create` calls at 3 (`01-architecture.md` §7). |
| D3 | `SameSite=Strict` cookie, token per launch | Cookies are **not isolated by port**: any other local server on `127.0.0.1` receives the cookie (its JavaScript cannot read it: `HttpOnly`). Same-user local processes are inside the trust boundary anyway (they can read `~/.claude` and the DB), so this is accepted, but two ccweb runs on two ports would overwrite each other's cookie. Also: the launch URL contains the token, and "never print tokens" forbids printing it. | Cookie name `ccweb_<port>`; its value is a second random secret, not the launch token. The launch URL is never printed: ccweb opens it with `/usr/bin/open` and also writes it to `<data>/ccweb.url` (0600, deleted on exit); `ccweb open` re-opens it. |
| D4 | in-page confirm, then server `open` for `OpenExternal` | ccviewer's `OpenExternal` asks nothing for the app's own pages (R3's dialog is for requests from artifacts); the app already confirms mismatching links (R14). A second confirm on every link is a UX regression without a security gain (only the authenticated app page can call `/rpc`). Also: `open` uses the **default** browser, which may not be the one ccweb runs in. | No extra confirm (parity with ccviewer). Server `open` kept (no popup blocker, no `window.open` for external URLs). If the user wants the confirm, W4 adds it in the shim. |
| D5 | `bindings.ts` with the same shape as `mygo.ts` | A hand-written copy of 47 signatures drifts from the generated client. | Keep the generated `ccviewer/frontend/src/mygo.ts` as the one client. ccweb's bundle maps the module `mygo-runtime` to a small web runtime (`bind`, `event`, `onFileDrop`) and so **reuses ccviewer's frontend source unchanged** (two build-time overrides only: `mygo-runtime` and `src/lib/frames.ts`). A parity test fails when `mygo.ts` gains a method ccweb does not serve. |
| D6 | no `window.open` / `target=_blank` | Opening a tab (Cmd+click "new window", "Open in new window" of an artifact) needs one of them. | One exception: `window.open(path, "_blank", "noopener,noreferrer")` only in `ccweb/frontend/src/tabs.ts`, only for same-origin paths that pass `checkRoute` or start with `/open/artifact/`. Scanned by ccweb's security test. |
| D7 | extract "deps, grants, origins, policy, projects, tags" of `internal/app` | `origins.go` and most of `policy.go` are MyGo-specific (`mygo://localhost`, `artifact://`); the Sessions and Insights facades and the startup steps 1-5 (locks, config, DB, origin key, artifact dir, vendor check) are pure and ccweb needs them too. | `core/appcore` gets `deps.go`, `grants.go`, the pure half of `policy.go` (`ExternalURL`, `CheckRoute`), the `Projects`, `Tags`, `Sessions`, `Insights` facades (their MyGo bits stay in ccviewer) and `Prepare` (startup steps 1-5) with the lock files. `origins.go`, `AllowNavigation` and the `Artifacts`/`AppInfo` facades stay in ccviewer. |
| D8 | `devtools/core` + `go.work` | `mygo build` runs `go build` inside `ccviewer/`; a workspace file changes module resolution for every `go` command under `devtools/`, and `GOWORK=off` builds would break. | No `go.work`. `ccviewer/go.mod` and `ccweb/go.mod` say `require devtools/core v0.0.0-…` and `replace devtools/core => ../core`. Builds are identical with or without `GOWORK`. |
| D9 | W5 projects+tags as its own slice | With the facades in `core/appcore` and a reflection dispatcher, W5 is a registration and a manual check. | Kept as agreed (small). The coordinator may merge W5 into W4. |

## 3. Open questions for the user

**Answered by the user (2026-12-11):** 1 yes, D1-D9 accepted, plus the single `window.open`
exception in `tabs.ts`; 2 own data dir; 3 Chrome and Firefox only if Safari fails; 4 not
asked, keep `Strict` (the default). Core is extracted into a shared module (W1).

1. D1-D9: accept the defaults above?
2. Data: should ccweb use its **own** data dir (default: `~/Library/Application Support/ccweb`;
   its own DB, tags, projects, insights, artifacts) or ccviewer's (set `CCV_DATA_DIR`; then
   the two apps cannot run at the same time, the data-dir lock refuses the second)?
3. If W0 shows that Safari does not isolate or resolve `h<hex>.localhost`: support only
   Chrome and Firefox (recommended), or build the fallback "one loopback port per artifact"
   (stable port allocation table in the DB, one listener per artifact viewed; much more
   code)?
4. A link to an app route followed from another site (cross-site navigation) arrives without
   the `Strict` cookie and shows the "Open ccweb from the terminal" page. Acceptable, or use
   `Lax` (still safe for `/rpc`, which is POST + Origin-checked)? Default: `Strict` as agreed.

## 4. Pipeline

One Sonnet (high) agent per slice, branch `main`, no worktree, one commit per slice with the
trailer of `03-slices.md`. Order:

W0 (spike, user runs the browsers) → **user answers §3** → W1 → W2 → W3 → **Review A**
(Opus/high) → W4 → W5 → W6 → W7 → **Security review** (Opus/high) → W8 (its fixes + security
tests) → W9 → **Final review** (Opus/high) → fixes → the full suite once (`make test-all`) →
the user's browser checklist (`04-tests.md` §5).

## 5. Risks

| # | Risk | Likelihood / impact | Mitigation |
|---|---|---|---|
| WK1 | Safari does not resolve `*.localhost`, or treats `h1.localhost` and `h2.localhost` as one site, or does not apply `frame-src` to nested navigations. | medium / high | W0 probes in Safari, Chrome, Firefox before any other slice; question 3. |
| WK2 | Port change wipes app and artifact storage. | certain if random each launch / medium | D1 (persisted port). |
| WK3 | HTTP/1.1 connection limit hangs the app with many tabs. | high without mitigation / high | D2 (one SSE per profile, Create cap). |
| WK4 | W1 changes ccviewer's behaviour (moved packages, bindings bound from another module). | medium / high | `mygo.ts` byte-identical after `make generate`; every test name still exists; `make build`; `make e2e-spike` once (artifactfs and policy are isolation files). |
| WK5 | The shared frontend couples the apps: a ccviewer UI change breaks ccweb. | medium / medium | Parity test over `mygo.ts`; override build fails loudly when an override target disappears; root `AGENTS.md` rule: a change under `ccviewer/frontend/` also runs `make ccweb-web` and `bun test ccweb/frontend`. |
| WK6 | Popup blocking: a tab opened after an `await` is blocked. | low (today's call sites are synchronous) / low | `tabs.ts` opens synchronously; `Artifacts.OpenWindow` goes through `/open/artifact/…` so no await precedes it; test that the shim never awaits before `openTab`. |
| WK7 | Browser storage partitioning: an artifact framed by the app has other storage than the same artifact in its own tab (ccviewer: one storage). | certain / low | Documented difference. |
| WK8 | Upload of large folders is slow (browsers enumerate `node_modules`). | medium / low | Client-side skip of hidden names and `node_modules` with the import's own rule (shared cases); 200 MiB / 2000 files limits as the import. |
| WK9 | `/usr/bin/trash` missing (older macOS) or blocked by privacy settings. | low / medium | Checked at each trash (not at startup): a clear error naming `CC_TRASH_DIR`; manual checklist item (user only). |
| WK10 | `encoding/json` differences (`nil` slice → `null` vs `[]`) break screens. | high if v1 is used / medium | ccweb uses `encoding/json/v2` with MyGo's exact options (`01-architecture.md` §5.3). |
| WK11 | Keyboard shortcuts collide with the browser (Cmd+K in Firefox, Cmd+[ is native Back). | certain / low | Browser checklist; native Back/Forward replace the menu items. |
| WK12 | Host secrecy of artifacts (R12) leaks through browser history, synced history and extensions. | certain / low | Browsers enforce CORP (W0 verifies), which closes the script/stylesheet half of R12's residual; images stay embeddable; documented in `02-security.md` §6. |
| WK13 | `open` sends external links to the default browser, not the current one. | certain / low | D4; documented. |
