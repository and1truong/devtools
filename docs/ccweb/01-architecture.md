# ccweb architecture

Defaults follow `00-overview.md` §2 (D1-D9). Security rules (WR…) are in `02-security.md`.

## 1. Repository layout (after W2)

```
/AGENTS.md                 rules for both apps (W1 and W9 update it)
/Makefile                  every entry point of both apps (04-tests.md §2)
/package.json, /bun.lock   one Bun project (unchanged)
/tsconfig.json             + "ccweb/frontend" in include (W3)
/core/                     Go module `devtools/core` (W1): ccviewer's pure packages
  go.mod, go.sum
  config/ store/ redact/ transcript/ sessions/ projects/ insights/ artifacts/
  artifactfs/ tsxvendor/ (dist/ generated, gitignored except README.md) testenv/
  appcore/                 Deps, Holder, PathGrants, ExternalURL, CheckRoute, facades
                           Sessions/Projects/Tags/Insights, Prepare (startup 1-5), file locks
  testdata/                sessions/ (moved from ccviewer/testdata/sessions), tsx-titles.json,
                           check-route.json, skip-cases.json (shared Go/TS case tables)
/ccviewer/                 unchanged app; imports devtools/core/...; keeps internal/app (MyGo parts)
  tsxvendor/               TS sources of the vendor bundle (stay here; build.ts writes core/tsxvendor/dist)
/ccweb/                    Go module `ccweb` (W0 creates go.mod)
  go.mod                   require devtools/core; replace devtools/core => ../core
  main.go                  subcommands (serve, open), env, wiring only
  startup.go               phase B: Prepare, uploads dir, frontend check, port, token, serve
  embed.go                 go:embed frontend/dist
  rpc-split.json           which bound methods run in the browser, which on the server
  cmd/spike/               W0 browser spike (stdlib only), later the base of the probe build
  internal/rpc/            reflection dispatcher, JSON options, errors, method registry
  internal/server/         http.Server, host routing, auth, guards, headers, static, SSE hub,
                           upload endpoint, artifact host adapter, /open/artifact redirect
  internal/artifacthost/   the one place that spells an artifact's host and origin (W6; swap point if W0 changes the scheme)
  internal/services/       ccweb's AppInfo and Artifacts (server halves), web origins
  internal/macos/          Opener (/usr/bin/open) and Trash mover (/usr/bin/trash)
  internal/probe/          build tag `probe` only (W8): recorder (`server.Config.Wrap`), seeding of
                           the hostile artifacts, expectations; wired by probe_on.go (probe_off.go
                           is the release build's no-op)
  cmd/probereport/         build tag `probe` only: PASS/FAIL per probe and browser from the logs
  frontend/
    index.html             no inline script, no CSP meta (CSP is a header, WR6)
    build.ts               bundles ../../ccviewer/frontend/src/main.tsx with the overrides
    build.test.ts
    src/runtime.ts         the web `mygo-runtime`: bind, event, onFileDrop
    src/rpc.ts             fetch to /rpc, CallError
    src/events.ts          SSE leader election + BroadcastChannel relay (pure parts tested)
    src/client.ts          the client-side methods (rpc-split.json "client")
    src/upload.ts          manifest, skip rule, multipart body, upload call
    src/tabs.ts            the only window.open (D6)
    src/route.ts           checkRoute (same cases as Go)
    src/frames.ts          override of ccviewer's src/lib/frames.ts (artifactFrameURL)
    src/*.test.ts, security.test.ts
    dist/                  generated, gitignored except README.md
  testdata/hostile/        W8 hostile artifacts (synthetic)
  testdata/manual/         W9 sandbox helper scripts
/docs/ccweb/               this plan; W0 adds 05-spike-results.md
```

## 2. The shared module `core` (W1)

### 2.1 What moves

| From `ccviewer/` | To `core/` | Notes |
|---|---|---|
| `internal/config`, `store` (+ `migrations/`), `redact`, `transcript` (+ `prices.json`), `sessions`, `projects`, `insights` (+ `testdata/fakeclaude`), `artifacts` (+ `sensitive.json`), `artifactfs` (incl. `probe_e2e.go`), `tsxvendor` (+ `tsxvendortest`), `testenv` | `config`, `store`, … same names, **not** under `internal/` (a module's `internal/` cannot be imported by another module) | `git mv`, then rewrite imports `ccviewer/internal/X` → `devtools/core/X`. Package names unchanged. |
| `internal/app/deps.go` | `appcore/deps.go` | `Deps`, `Holder`, `ArtifactSource` unchanged. |
| `internal/app/grants.go` | `appcore/grants.go` | Exported: `type PathGrants`, `Add`, `Check`, `Revoke` (new, for ccweb's upload clean-up; unused by ccviewer). |
| `ExternalURL`, `CheckRoute` of `internal/app/policy.go` | `appcore/urls.go` | `AllowNavigation` stays in ccviewer (`policy.go` calls `appcore.ExternalURL`). Cases of `CheckRoute` also written to `core/testdata/check-route.json`. |
| `internal/app/projects.go`, `tags.go` | `appcore/projects.go`, `tags.go` | Unchanged. |
| `artifactFile` of `internal/app/artifactwindow.go` (+ its test cases) | `appcore/artifactfile.go` as `ArtifactFile(items, id, rel)` | Pure path rule "a file of this artifact, else bad path"; ccviewer's `OpenWindow` and ccweb's `/open/artifact` both use it. `artifactFileURL` and the window code stay. |
| `internal/app/sessions.go` minus `SessionTrash` | `appcore/sessions.go` | `SessionTrash(dir)`'s choice (dir mover if `trash_dir`/`CC_TRASH_DIR`, else the system's) moves into `Prepare`; the system mover is `Env.SystemTrash` (ccviewer: `mygo.Shell.TrashItem`; ccweb: `/usr/bin/trash`). |
| `internal/app/insights.go` minus `InsightProgress`/`ReportInsightProgress` | `appcore/insights.go` | The event stays in ccviewer (`mygo.NewEvent`). |
| `startup.go` `prepare`, `originKey`, `prepareArtifactDir`; `lock.go`, `lock_unix.go`, `lock_windows.go` | `appcore/prepare.go`, `appcore/lock*.go` | `Prepare(ctx, Env) (*Deps, error)` with `Env{Getenv, Home, UserData func() (string, error), Vendor fs.FS, SystemTrash sessions.Mover, Progress func(insights.InsightProgress)}`. `ErrLocked` (wrapped) when a lock is held. ccviewer's `startup()` keeps step 0, `fatal`, the dialog, `Publish`, the main window. |
| `testdata/sessions/`, `testdata/tsx-titles.json` | `core/testdata/` | Update every reference: `grep -rn "testdata/sessions\|tsx-titles" --exclude-dir=node_modules .` (Makefile `run-sandbox`, `tools/tsx-artifact/titles.test.ts`, `titles.ts`, its README, `core/artifacts/titles_test.go`, docs). `testdata/hostile`, `manual`, `routes.json`, `e2e` stay in ccviewer. |
| tests of the moved code | with it | Split `policy_test.go` (navigation cases stay), `startup_test.go` (prepare cases move to `appcore/prepare_test.go`). |

Stays in ccviewer: `main.go`, rest of `startup.go`, `generate_test.go`, `nolisten_test.go`,
`scheme_test.go`, `internal/app/{appinfo,artifacts,artifactwindow,confirm,menu,windows,prompt,hooks,middleware,origins,policy(AllowNavigation),e2e_*}.go`,
the `InsightProgress` event, `frontend/`, `tsxvendor/` (TS sources), `e2e/`,
`smoke/`, `testdata/{hostile,manual,e2e,routes.json}`.

### 2.2 Module wiring

- `core/go.mod`: `module devtools/core`, `go 1.27.4`, requires exactly the versions ccviewer
  already pins: `modernc.org/sqlite v1.64.0`, `go.yaml.in/yaml/v3 v3.0.4`,
  `golang.org/x/text v0.43.0` (+ their indirect entries). `GOPROXY=off go mod tidy` must
  succeed (module cache only: nothing new is downloaded). `core` never imports MyGo:
  a test in `core/appcore` runs `go list -deps ./...` and fails on `github.com/egoist/mygo`.
- `ccviewer/go.mod`: `require devtools/core v0.0.0-00010101000000-000000000000` and
  `replace devtools/core => ../core`. No `go.work` (D8).
- MyGo binds `appcore.Sessions`, `appcore.Projects`, `appcore.Tags`, `appcore.Insights`
  directly (`mygo.Bind(app.NewAppInfo(…), appcore.NewSessions(holder), …)`). MyGo names a
  service by its type name and reads parameter names and docs from the method's source file,
  so the generated client must stay **byte-identical**. If `make generate` changes
  `mygo.ts` in any way for one of these services, keep that facade in ccviewer (a copy in
  `core/appcore` for ccweb) and say so in the commit body.
- `tsxvendor`: `ccviewer/tsxvendor/build.ts` writes `core/tsxvendor/dist`;
  `tools/tsx-artifact/make-artifact.ts` `vendorFolder` points there; `.gitignore` moves the
  `dist` lines; `make vendor` unchanged as a command.
- `ccviewer/nolisten_test.go` also walks `../core` (core is linked into ccviewer and must
  never listen); `TestNoListenAutomationOnlyInE2E` unchanged.

### 2.3 Rules that become shared

`core/artifactfs/**` is an isolation file for **both** apps: a change runs ccviewer's
`make e2e-spike` and needs the ccweb browser probes (`04-tests.md` §1). `core` keeps every
ccviewer rule: no I/O in `init()` or package vars, read-only transcripts, redaction, temp dirs
in tests.

## 3. Process and startup

One process, `ccweb/build/ccweb`. Subcommands: `ccweb` (= `ccweb serve`) and `ccweb open`.

**Phase A** (`main()` before serving; `init()`, package vars): parse the subcommand and env;
no I/O. Same discipline as ccviewer (tests import the packages).

**Phase B** (`startup.go`, `serve`):

1. Data dir: `CCV_DATA_DIR` (absolute) or `os.UserConfigDir()/ccweb`
   (`~/Library/Application Support/ccweb`); `appcore.Prepare` with
   `SystemTrash = macos.Trash{}` (`/usr/bin/trash`) and `Progress = hub.PublishInsight`.
   `Prepare` = ccviewer steps 1-5: private dir, lock `<data>/ccviewer.lock` (same name on
   purpose: a ccweb and a ccviewer on one data dir exclude each other), `config.yaml`
   (strict, same keys), DB + migrations + origin key, `<artifacts>/{items,staging}`, vendor
   check.
   - `ErrLocked` on the data-dir lock (`LockedError.Path`; another lock is reported as it is): if `<data>/ccweb.url` exists and its port answers, run `ccweb open`
     behaviour (open it in the browser), print `ccweb is already running; opened it in your
     browser.` and exit 0. Otherwise fatal.
2. `<data>/uploads/`: remove, recreate 0700 (leftovers of a crash).
3. Frontend check: the embedded `frontend/dist` has `index.html`, `main.js`, `main.css`, else
   fatal `frontend not built: run make ccweb-web`.
4. Port (D1): `CCWEB_PORT` if set (`0..65535` except `80`, which browsers leave out of Host and origins; `0` = ephemeral, not saved); else
   `<data>/ccweb.port` if present; else listen on `127.0.0.1:0` and save the port (0600).
   A saved or given port in use: fatal `port N is in use (from <source>); stop what uses it or
   set CCWEB_PORT`. IPv6: see W0 result (`05-spike-results.md`); if browsers try `::1` first
   for `*.localhost` and the fallback is slow, also listen on `[::1]:P` (same handler).
5. Secrets: launch token and cookie secret, 32 bytes each from `crypto/rand`, kept in memory.
   Write `<data>/ccweb.url` = `http://127.0.0.1:P/auth?t=<base64url token>` (remove a stale
   file first, then `O_CREATE|O_EXCL`, 0600).
6. Serve (`02-security.md` WR1-WR8). Print `ccweb: serving http://127.0.0.1:P/ (data: <dir>).`
   — never the token. Unless `CCWEB_NO_OPEN=1`, run `/usr/bin/open <launch URL>`.
7. `SIGINT`/`SIGTERM`: `server.Shutdown` (5 s), close the SSE hub, `Insights.Close()`,
   `Store.Close()`, remove `ccweb.url`, then the locks (ccviewer's shutdown order).

Fatal = redacted message on stderr and in `<data>/logs/ccweb.log`, exit 1 (no dialog).
`log` output goes through `redact.Writer`. No access log; error logs name method and path
without the query string.

`ccweb open`: resolve the data dir as above (no lock, no DB), read `ccweb.url`, run
`/usr/bin/open` with it; it writes nothing (no data dir, no `logs/ccweb.log`, errors on stderr only); `ccweb is not running` (exit 1) if the file is missing. Never prints
the URL.

Environment: everything `core/config` reads (`CCV_DATA_DIR`, `CC_SESSIONS_DIR`,
`CC_TRASH_DIR`, `CC_ARTIFACTS_DIR`, `CC_VIEWER_DB`, `CCV_CONFIG`, `CCV_CLAUDE_PATH`,
`CC_INSIGHT_MODEL`) plus `CCWEB_PORT`, `CCWEB_NO_OPEN`. No new `config.yaml` key (the parser
is strict and shared with ccviewer).

## 4. HTTP surface

Every request is first classified by its `Host` header (WR2); nothing else runs before.

| Host | Method, path | Auth | What |
|---|---|---|---|
| app `127.0.0.1:P` | `GET /auth?t=<token>` | token | set cookie, `303` to `/`; wrong token `403` page |
| app | `GET /` and any path that is not a dist file | cookie | `index.html` (SPA fallback, as ccviewer's route rules) |
| app | `GET /main.js`, `/main.css`, other dist files | cookie | embedded static files |
| app | `POST /rpc/{Service}/{Method}` | cookie + Origin | §5 |
| app | `GET /events[?after=<id>]` | cookie + Sec-Fetch-Site | SSE (§7) |
| app | `POST /upload` | cookie + Origin | §8 |
| app | `GET /open/artifact/{id}[?file=<rel>]` | cookie + Sec-Fetch-Site | `303` to the artifact's URL (or that file of it): the "artifact window" (§9) |
| app | anything else (`OPTIONS`, `PUT`, …) | | `405` / `404` |
| artifact `h<16 hex>.localhost:P` | `GET`/`HEAD /a/<id>/…`, `/_vendor/<hash>/…` | none (host secrecy, R12) | `core/artifactfs.Handler` through the adapter (WR7) |
| anything else | | | `421`, empty body |

Unauthenticated app requests: `/rpc`, `/events`, `/upload` → `401` JSON
`{"error":"not signed in"}`; navigations → a static `401` page: "This ccweb session is not
signed in. Run `ccweb open` in a terminal." (the frontend shows the same text when an RPC
returns 401).

Artifact host adapter (`internal/server/artifacts.go`; the host form itself is
`internal/artifacthost`, the only Go file that spells it, and `frontend/src/frames.ts` its only TS
twin): lower-case the host, strip `:P`, match
`^h[0-9a-f]{16}\.localhost$`, set `r.URL.Host` to the `h…` label (the core handler compares
`r.URL.Host` with `Key.Host(id)`), add the WR7 headers, refuse `Service-Worker: script`, then
call the core handler unchanged. Artifact URL: `http://<Key.Host(id)>.localhost:P/a/<id>/`
(`internal/services/origins.go`).

## 5. RPC

### 5.1 Request and reply

`POST /rpc/{Service}/{Method}`, `Content-Type: application/json`, body = the JSON array that
the generated client's mapper returns (`bind("Sessions.Entries", (file, from, count) =>
[file, from, count])`). Body limit 1 MiB (`413`).

- Success: `200`, body = the JSON result (`null` for methods without one).
- The method returned an error: `422`, `{"error": "<redacted message>"}`.
- Unknown service or method: `404 {"error":"unknown method"}`; bad JSON or an argument that
  does not decode: `400 {"error":"invalid argument N: …"}` (MyGo's wording).
- `Cache-Control: no-store` on every reply.

### 5.2 Dispatcher (`internal/rpc`)

Mirrors MyGo's `ipc.go` (v0.11.1, lines 111-445), so a method behaves as it does in ccviewer:

- `Register(services ...any)`: the service name is the type name; every exported method of
  the pointer type is callable. A leading `context.Context` parameter gets the request's
  context (canceled when the browser aborts the fetch or the tab goes away: this is how
  `Insights.Create` and `.with({signal})` cancel). Missing trailing arguments are zero values;
  a variadic last parameter takes the remaining elements; results `(T, error)`, `error`, `T`
  or none.
- Middleware as ccviewer's `RedactErrors`: recover panics (`panic: …`, redacted, logged with
  a redacted stack), `redact.Error` on every error.
- `Insights.Create`: at most 3 at once (semaphore in the dispatcher's per-method limits);
  the 4th gets `422 {"error":"Three insights are being generated already; wait for one to finish."}`.

### 5.3 JSON

`encoding/json/v2` with **MyGo's options** (`ipc.go:25-39`): encode with
`json.JoinOptions(jsonv1.FormatDurationAsNano(true), jsontext.EscapeForJS(true))`, decode with
those plus `jsontext.AllowInvalidUTF8(true)`. v2's defaults matter: nil slices and maps encode
as `[]`/`{}`, field names match case-sensitively; the frontend was written against them.
Events (§7) use the same encoder.

### 5.4 Registry and parity

Server services: `appcore.Sessions`, `appcore.Projects`, `appcore.Tags`, `appcore.Insights`
(registered as they are), `services.AppInfo`, `services.Artifacts` (ccweb types with the
methods of the table below). `ccweb/rpc-split.json`:

```json
{ "client": ["AppInfo.CopyText", "AppInfo.OpenWindow", "Artifacts.OpenWindow", "Artifacts.PickFiles"],
  "events": { "InsightProgress": "sse", "HistoryStep": "never" } }
```

`TestParity` (Go, `internal/services`): reads `../ccviewer/frontend/src/mygo.ts`, extracts
every `bind<…>("X.Y"` and `event<…>("Name")`; asserts registry ∩ client = ∅, registry ∪
client = all 47, events equal the JSON keys, and for each server method the Go parameter
count (without `context.Context`) equals the arity of the TS mapper. `runtime.test.ts`
asserts the shim's client-side table equals `"client"`.

## 6. The 47 bound methods and 2 events

Server = `POST /rpc/{Service}/{Method}`. "core facade" = the `appcore` type ccviewer binds,
registered unchanged.

| # | Method | Runs | Implementation in ccweb | Difference from ccviewer |
|---|---|---|---|---|
| 1 | `AppInfo.Get` | server | `services.AppInfo.Get`: `itemsDir`, `platform` (`runtime.GOOS`), `version` (ccweb's constant) | version is ccweb's |
| 2 | `AppInfo.ArtifactURL(id)` | server | `http://<host>.localhost:P/a/<id>/`, `ValidID` check | origin form |
| 3 | `AppInfo.ArtifactURLs(ids)` | server | map of #2 | origin form |
| 4 | `AppInfo.CopyText(text)` | client | `navigator.clipboard.writeText` | browser clipboard (needs a user gesture in Safari; callers are click handlers) |
| 5 | `AppInfo.OpenExternal(url)` | server | `appcore.ExternalURL`, then `/usr/bin/open <url>` (argv, no shell) | opens the default browser (D4) |
| 6 | `AppInfo.OpenWindow(route)` | client | `checkRoute(route)` then `tabs.openTab(route)` | new tab instead of a window |
| 7-17 | `Sessions.Block`, `Detail`, `Entries`, `List`, `Message`, `MessageText`, `Rename`, `Subagent`, `ToolCall`, `ToolInput`, `Trash` | server | core facade | `Trash`: `CC_TRASH_DIR` dir move (core `DirMover`) or `macos.Trash` (`/usr/bin/trash <abs path>`) |
| 18-22 | `Projects.Delete`, `List`, `Merge`, `Rename`, `SetSessionProject` | server | core facade | none |
| 23-25 | `Tags.List`, `Rename`, `SetSessionTags` | server | core facade | none |
| 26-34 | `Insights.ApplySuggestion`, `Cancel`, `Create`, `Delete`, `DismissSuggestion`, `Get`, `Running`, `RunningAll`, `Status` | server | core facade | `Create`: fetch abort cancels; at most 3 at once (§5.2) |
| 35 | `Artifacts.Create(req)` | server | `grants.Check(req.Paths)`, core `Create`; on success remove the upload dir and revoke its grant | paths come from `/upload` |
| 36 | `Artifacts.Delete(id)` | server | core | none |
| 37 | `Artifacts.Get(id)` | server | core | none |
| 38 | `Artifacts.Inspect(paths)` | server | `grants.Check`, core `Inspect` | paths come from `/upload` |
| 39 | `Artifacts.List` | server | core | none |
| 40 | `Artifacts.ListTrash` | server | core | none |
| 41 | `Artifacts.OpenWindow(id, relPath?)` | client | `tabs.openTab("/open/artifact/" + id + (relPath ? "?file=" + enc(relPath) : ""))`; the server validates (`ValidID`, artifact exists, the file is one of it, ccviewer's `artifactFile` rule) and redirects | errors show in the new tab, not as a toast |
| 42 | `Artifacts.PickFiles(mode)` | client | hidden `<input type=file>` (`file`: `accept=".html,.htm,.md,.tsx,.jsx,.zip"`; `folder`: `webkitdirectory`), clicked synchronously; `cancel` event → `[]`; else upload (§8) → `[path]` | browser picker |
| 43 | `Artifacts.Restore(id)` | server | core | none |
| 44 | `Artifacts.Source(id)` | server | core | none |
| 45 | `Artifacts.Trash(id)` | server | core | none |
| 46 | `Artifacts.Update(id, patch)` | server | core | none |
| 47 | `Artifacts.Release(paths)` | server | `uploads.Release` (nothing on the desktop) | none; answers `null` for every path, known or not |
| E1 | event `InsightProgress` | SSE | hub publishes what `insights.Options.Progress` reports | via the leader tab (§7) |
| E2 | event `HistoryStep` | never | the browser's own Back/Forward (Cmd+[ / Cmd+]) | no menu items |

`onFileDrop` (not a method; used by `DropZone.tsx`): the shim listens to `drop` on the
document, collects the one dropped item (folders via `webkitGetAsEntry`), uploads it and calls
the listeners with `{paths: [path], x, y}`. More than one top-level item: no upload; the
listeners get one placeholder per item (`{paths: ["several:1", "several:2"]}`), and
`services.Artifacts.Inspect`/`Create` answer a call with more than one path by returning
`artifacts.ErrSeveralItems` **before** the grant check (no path is used), the same error
ccviewer gives for a multi-item drop (`artifacts/import.go:104-109`); zero paths →
`artifacts.ErrNothingChosen`. The shim also
calls `preventDefault` on `dragover`/`drop` of files on every page, so a drop never replaces
the app (MyGo's M8 behaviour).

## 7. Events (SSE)

Server (`internal/server/events.go`): a hub with a monotonically increasing id (starting at the start time in ms x 1024, so ids of a new run are above those of an old one and a stale `after` gets a `reset`) and a ring of
the last 256 events. `GET /events` (`text/event-stream`, `Cache-Control: no-store`,
`X-Accel-Buffering: no`) replays events after `Last-Event-ID` or `?after=` (when the id is
older than the ring, it sends `event: reset`), then streams `id: N`, `event: InsightProgress`,
`data: <json>`; a comment line every 25 s keeps it open. Closed on shutdown. At most 16
concurrent streams (the 17th gets `503`).

Browser (`frontend/src/events.ts`): each tab requests the Web Lock `ccweb-events`; the holder
opens `EventSource("/events?after=<last id>")` and posts every event to `BroadcastChannel
("ccweb-events")`; every tab (the holder too) delivers events from the channel to the
`event("InsightProgress").on` listeners. The holder posts the last id with each event; a new
holder starts from the last id it heard. On `reset` the shim delivers nothing (the frontend
already re-reads `Insights.RunningAll` when it mounts screens; W4 checks the running dots
recover after a reset). Pure parts (id bookkeeping, dispatch) in `events.ts` with tests;
`navigator.locks` and `BroadcastChannel` behind a small interface for the tests.

## 8. Uploads

`POST /upload` (`multipart/form-data`, auth + Origin, WR11):

1. Part 1, name `manifest`, JSON: `{"root": "<name>", "kind": "file|folder", "files":
   [{"path": "a/b.html", "size": 123}], "dirs": ["node_modules"]}`. `root` is the file name
   (`kind: file`, incl. `.zip`) or the folder name; `path`s are relative to the folder.
   Validated before any byte is written: ≤ 2000 files, declared total ≤ 200 MiB (the import's
   own limits, `artifacts/import.go:34`), every segment valid (WR11), no duplicates, no path
   that is both a file and a directory.
2. Then one part per file, in manifest order, name `f`. (Not the multipart `filename`: Go's
   `Part.FileName()` keeps only the base name.) Each part is written while streamed and must
   have exactly its declared size.
3. Layout: `<data>/uploads/<16 random hex>/<root>` (file) or `…/<root>/<path>` (folder),
   written through `os.Root` opened on the random dir, `O_CREATE|O_EXCL`, files 0600, dirs
   0700. `dirs` are created empty (skipped directories, so the import's notes name them).
4. Reply `200 {"path": "<absolute path of root>"}`; only then `grants.Add([path])`. Any error
   removes the random dir and replies `4xx {"error": …}`.

Client (`upload.ts`): builds the manifest from `<input>` files (`webkitRelativePath`) or from
`webkitGetAsEntry` walks. It applies the import's skip rule (hidden names except
`.well-known`, `node_modules` directories, and the file names of `core/artifacts/sensitive.json`,
which the bundle imports so that there is one list; `core/artifacts/pathrules.go`): a skipped
directory is listed in `dirs` and not walked; a skipped file (hidden or sensitive) is not read
and is sent with size 0 (so the import still notes it). Same case table `core/testdata/skip-cases.json` in a Go test and a TS
test.

Clean-up: when the create form replaces or clears its choice, or is left with no Create under
way, it calls `Artifacts.Release(paths)` (a normal `/rpc` call: WR3, WR4, WR15) and the upload dir
goes at once with its grant, so that replacing a choice never fills the four places. A path that
is not a whole upload's (unknown, already released, still being written, not an upload) is
ignored and the answer is the same. After `Artifacts.Create` succeeds, its upload dir is removed and its grant
revoked. At most 4 upload dirs at a time (when full, the oldest whole one that has waited at least 5 minutes is removed and revoked first; a running upload is never dropped, and with no such one the new upload is refused with `429`); a sweep at
each upload removes dirs older than 1 h; startup and shutdown empty `uploads/`.

## 9. Native replacements

| ccviewer (MyGo) | ccweb |
|---|---|
| `mygo.Shell.TrashItem` | `macos.Trash` runs `/usr/bin/trash <abs path>` (exists here, macOS 27); its absence is reported at the first trash with "cannot move to the Trash: /usr/bin/trash not found; set CC_TRASH_DIR". Tests use a fake command path. |
| `Shell.OpenExternal` (+ R3 confirm for artifacts) | `macos.Opener` runs `/usr/bin/open <url>` for `AppInfo.OpenExternal` only; artifacts open links with the browser's own popups (`02-security.md` §5) |
| `Dialog.Open` (`PickFiles`), drops | `<input type=file>` and `drop` → `/upload` → granted path |
| app windows, `AppInfo.OpenWindow` | tabs (`tabs.ts`) |
| artifact window (`Untrusted`, fixed title) | tab at the artifact's origin via `/open/artifact/…` (`noopener`) |
| History menu, `HistoryStep` | browser Back/Forward |
| `OnWillDownload` Save dialog (R11) | the browser's downloads |
| clipboard | `navigator.clipboard` (127.0.0.1 is a secure context) |
| single-instance lock | data-dir lock + `ccweb.url` (§3) |
| `Dialog.Message` on fatal | stderr + log |

## 10. Frontend build (W3)

- Source: `ccviewer/frontend/src/main.tsx` and everything it imports, **unchanged**.
- `ccweb/frontend/build.ts` calls ccviewer's `buildWeb` (W3 adds an optional `plugins`
  parameter to it, default none: ccviewer's build is byte-for-byte the same) with one more
  plugin that resolves:
  - `mygo-runtime` → `ccweb/frontend/src/runtime.ts`;
  - an import of `…/lib/frames.ts` (or `…/lib/frames`) **from a file under
    `ccviewer/frontend/src/`** → `ccweb/frontend/src/frames.ts`.
  The plugin counts its hits; the build fails unless both overrides were applied, and the
  bundle is then checked by ccviewer's `scan.ts` (R7) and by `build.test.ts` for the absence of
  `webkit.messageHandlers` and `window.mygo` (MyGo's runtime is not in the bundle).
- `runtime.ts` exports `bind`, `event`, `onFileDrop` with the **types of `mygo-runtime`**
  (a type test: `const b: typeof import("mygo-runtime").bind = bind;` in `runtime.test.ts`
  compiled by `make typecheck`). `bind(name, mapper)` returns a function with `.with({signal})`;
  for names in `rpc-split.json` "client" it calls `client.ts`, otherwise `rpc.ts`. Errors are
  `Error` objects with `name = "CallError"`, `method`, `message` = the server's text (what
  `errorText` reads).
- `frames.ts` re-exports `refusedLink`, `Violation`, `RefusedLink` from ccviewer's file and
  defines `artifactFrameURL(url)`: accepts only
  `^http://h[0-9a-f]{16}\.localhost:<location.port>/a/`, else `null`.
- `index.html`: ccviewer's without the CSP meta and with title "CC Viewer" (UI text
  unchanged); copied by `make ccweb-web`.
- localStorage keys are those of ccviewer, on the app origin `http://127.0.0.1:P`.

## 11. Behaviour differences from ccviewer (user-visible)

1. Tabs instead of windows; Back/Forward are the browser's.
2. External links open in the default browser (D4).
3. "Open in new window" of an artifact opens a tab on the artifact's origin; its title is
   whatever the artifact sets (the address bar shows the origin).
4. An artifact's links with `target=_blank` and `window.open` open browser tabs (popup
   blocker rules) instead of ccviewer's confirmation dialog.
5. Downloads from artifacts use the browser's download flow.
6. Upload instead of path import: `originName` and notes are the same because the root name
   is kept.
7. The artifact frame's storage is partitioned under the app's site; the artifact's own tab
   has other storage (WK7).
8. Errors of "Open in new window" appear in the new tab.
