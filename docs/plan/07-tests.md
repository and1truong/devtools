# Tests

Rules (from the user's instructions, binding for every agent):

- While editing: run only typecheck/lint and the tests of the files you changed.
- The full suite runs **once**, when the whole plan is finished: after the final review's
  last fix *(revised before S21: was also in S21)*. No slice and no review triggers a full
  run.
- Slow/e2e tests run only where this file names them: S7b (spike), S15 (spike re-run),
  S19, S20, the final full run, and the **isolation rule** below.
- **Isolation rule** *(added after S8)*: any slice or fix whose diff touches an isolation
  file runs `make e2e-spike` **once**, after its fast tests pass and before it commits, and
  says so in the commit body. Isolation files: `core/artifactfs/**` *(moved from `ccviewer/internal/artifactfs/**` by ccweb W1; it is an isolation file of both apps)*, `ccviewer/internal/app/{policy,windows,origins,confirm,artifactwindow,appinfo}.go`, `ccviewer/frontend/index.html`, `ccviewer/frontend/src/app/artifacts/ArtifactFrame.tsx`, `ccviewer/frontend/src/lib/frames.ts`, any frontend file that renders an `<iframe>` (thumbnail, create-form preview, viewer), `ccviewer/e2e/**`, `ccviewer/testdata/hostile/**`.
  Rows below name it where the plan already knows the slice touches them; the rule applies
  even where a row does not. (S8 touched `ArtifactFrame.tsx` and `frames.ts` without running
  it: the coordinator runs `make e2e-spike` once on ff19c5a.)
- Never run tests against the real `~/.claude`, OS Trash or app data dir. Every Go test
  uses `t.TempDir()` and sets `CCV_DATA_DIR`, `CC_SESSIONS_DIR`, `CC_TRASH_DIR`
  (helper `core/testenv.Isolate(t)`, from S2, in `ccviewer/internal/testenv` until ccweb W1). TS tests touch no real paths. Only exception
  for the OS Trash: manual checklist item M14, which the user performs (`06-slices.md`).
- No test calls the real `claude` CLI (fake executable only) or the network, except the
  named smoke call `make smoke-claude` (S6b) and the summary the user generates in the
  manual checklist, both with invented content. The smoke test's only access to `~/.claude` is one `os.Stat` of a path named
  after its own temp dir.
- If this plan names the wrong tests for a change, say so in the commit body and fix this
  file in the same commit before running something else.

## 1. Kinds of tests

| Kind | Tool | Where | Speed |
|---|---|---|---|
| Go unit | `go test` | `core/**/…_test.go`, `ccviewer/internal/**/…_test.go`, `ccviewer/*_test.go` *(the packages other than `ccviewer/internal/app` moved to `core/` in ccweb W1; rows of earlier slices below name `ccviewer/internal/X`, read `core/X`, run with `cd core && go test ./X/`)* | fast |
| TS unit | `bun test` | `ccviewer/frontend/src/lib/**/*.test.ts`, `ccviewer/frontend/*.test.ts`, `ccviewer/tsxvendor/**/*.test.ts` (from S14), `tools/tsx-artifact/*.test.ts` | fast |
| Typecheck/lint | `tsc --noEmit`, `gofmt -l`, `go vet` | whole tree | fast |
| Static security | `security.test.ts`, `frontend/scan.test.ts`, `nolisten_test.go`, `scheme_test.go` | see `04-security.md` §4 | fast |
| E2E webview | `go test -tags e2e` + `CCV_E2E=1` | `ccviewer/e2e/` | slow, opens windows, macOS GUI session |

## 2. Makefile targets (created in S1, extended later)

| Target | Command |
|---|---|
| `make deps` | `bun install --frozen-lockfile && cd ccviewer && go mod download` |
| `make vet` | `cd ccviewer && test -z "$$(gofmt -l .)" && go vet ./...` |
| `make typecheck` | `bunx tsc --noEmit -p tsconfig.json` |
| `make generate` | creates a guard dir G with `mktemp -d`, runs `cd ccviewer && go tool mygo generate` with `CCV_DATA_DIR`, `CC_SESSIONS_DIR`, `CC_TRASH_DIR`, `CC_ARTIFACTS_DIR`, `CC_VIEWER_DB`, `CCV_CONFIG` set to paths inside G, and fails if G is not empty afterwards (from S2) |
| `make vendor` | `bun ccviewer/tsxvendor/build.ts` (from S14). The app refuses to start without its output, so `build`, `sandbox-app` (and with it `run-sandbox` and the e2e harness), `e2e-spike`, `e2e` and `test-go` depend on it |
| `make web` | `bun ccviewer/frontend/build.ts` (`Bun.build` as `bun build --target browser --production`, plus the one change of G15; from S17) + copies `index.html` (one CSP for every platform, R6; `CCV_PLATFORM` removed in S7c) + the R7 scan of the scripts in `dist` (`bun ccviewer/frontend/scan.ts ccviewer/frontend/dist`; *Final review*, was a `grep`). The only step that bundles the app's pages: `build` depends on it, and `mygo build` (so `sandbox-app`, `run-sandbox` and the e2e harness) runs it as `buildCommand` of `mygo.json` |
| `make build` | `vendor web generate` then `go tool mygo build` under the same guard env and check as `make generate` (it runs `main()` in generate mode too) |
| `make release` | *(from S21)* as `make build`, with `-tags mygo_noinspector` set and the caller's `GOFLAGS`, `MYGO_INSPECTOR`, `MYGO_AUTOMATION` and `MYGO_LDFLAGS` kept out |
| `make run-sandbox` (alias `make dev`, added in a4879b1; not `mygo dev`) | builds with `-tags e2e`, creates temp dirs, copies `core/testdata/sessions` (`ccviewer/testdata/sessions` until ccweb W1) into one, runs the app with `CCV_DATA_DIR`, `CC_SESSIONS_DIR`, `CC_TRASH_DIR`, `CC_ARTIFACTS_DIR`, `CC_VIEWER_DB`, `CCV_CONFIG`, `MYGO_AUTOMATION=<tmp>/app.sock` (from S7). The build is `mygo build` with `GOFLAGS=-tags=e2e MYGO_INSPECTOR=1` under the guard env (`mygo_noinspector` would turn automation off); the temp directory is left behind. The only way to run the app interactively; `mygo dev` is not used (it runs the real app against the real data dir) |
| `make test-go` | `vendor` then `cd core && go test ./...` and `cd ccviewer && go test ./...` (`core/tsxvendor` checks the built bundle); `make test-core` runs the first only; `make vet` covers core, ccviewer and ccweb *(ccweb W1)* |
| `make test-ts` | `vendor` then `bun test ccviewer/frontend ccviewer/tsxvendor tools/tsx-artifact` (the TSX tool's hostile test runs the real tool, which copies the built bundle; *from S20*) |
| `make smoke-claude` | `cd ccviewer && CCV_SMOKE_CLAUDE=1 go test -tags smoke -count=1 -v -run TestClaudeSmoke ./smoke/` (from S6b; calls a model, only where §3 names it, not part of `test-all`) |
| `make e2e-spike` | `make vendor web && cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -timeout 5m -run TestIsolationSpike ./e2e/` (from S7b; from S15 it includes the `tsx_runtime` subtest in the same app launch) |
| `make e2e` | `make vendor web && cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -timeout 20m ./e2e/...` |
| `make test-all` | `make vet typecheck test-go test-ts e2e` |

## 3. Per slice

Each slice runs `make vet` (if Go changed) and `make typecheck` (if TS changed), plus:

| Slice | Exact test command(s) | Why |
|---|---|---|
| S1 | `make deps web build && make vet typecheck` | proves toolchain, pins and packaging work before any code |
| S2 | `cd ccviewer && go test ./internal/config/ ./internal/store/ ./internal/redact/ ./internal/app/ .` (includes `TestGenerateModeHasNoSideEffects`, which builds and runs the binary in generate mode, about 30 s) then `make generate typecheck` | config strictness, migrations/version guard, redaction (incl. the binding middleware in `internal/app`), startup with fake dialog; proves build-time execution of `main()` touches no real data; `make generate` exercises the Makefile guard and writes the first client |
| S3 | `cd ccviewer && go test ./internal/transcript/` | parser, dedupe, turns, cost, read-only guarantee |
| S4 | `cd ccviewer && go test ./internal/transcript/ ./internal/store/ ./internal/sessions/ ./internal/app/ .` then `make generate typecheck` | S3 code changes (cost, price matching, tool-result pairing, inline flag), migration 002, scan/cache key/trash/detail; `.` because startup now builds the sessions service and its tests check the schema version; client regenerated |
| S5 | `cd ccviewer && go test ./internal/projects/ ./internal/sessions/ ./internal/app/ .` then `make generate typecheck` | tag/project rules; list rows use effective project; `./internal/app/` for the bound `Projects` and `Tags`, `.` because startup builds the service and `main()` binds them; client regenerated |
| S6 | `cd ccviewer && go test ./internal/insights/ ./internal/sessions/ ./internal/app/ .` then `make generate typecheck` | fake-CLI runner, lock, timeout, cancel, suggestions; `./internal/sessions/` because S6 exports the file check and the in-transaction rename, `./internal/app/` for the bound `Insights`, `.` because startup builds the service, `main()` binds it and quitting stops it; client regenerated |
| S6b | `cd ccviewer && go test ./internal/insights/ ./internal/projects/ ./internal/sessions/ ./internal/app/ .` then `make generate typecheck`; then **real smoke call (named, once):** `make smoke-claude` = `cd ccviewer && CCV_SMOKE_CLAUDE=1 go test -tags smoke -count=1 -v -run TestClaudeSmoke ./smoke/` (`-v` shows what the call returned) | fake-CLI tests for flags, cap, progress, status; tag counts; Detail fields; `.` because startup wires the `InsightProgress` event, declared in a package-level variable that generate mode runs. The smoke call is the only way to verify the real JSON shape, flag acceptance, Finder-like PATH and sign-in, and no-persistence; it uses invented content and one Haiku call, and is not part of `make test-all` |
| S7 | `bun test ccviewer/frontend/src/lib/router.test.ts ccviewer/frontend/src/lib/formats.test.ts ccviewer/frontend/src/lib/storage.test.ts ccviewer/frontend/src/lib/weeks.test.ts ccviewer/frontend/src/lib/keys.test.ts ccviewer/frontend/src/lib/security.test.ts` and `cd ccviewer && go test ./internal/app/ .` then `make generate typecheck` | shell logic, keys and overlays, route encoding invariant, CSP/innerHTML scan, navigation policy, reload/new-window routes served by MyGo's FileServer, no TCP; `./internal/app/` whole because `AppInfo` gains methods, `.` whole because `main()` now builds the windows (startup and generate-mode tests); client regenerated |
| S7b | `cd ccviewer && go test ./internal/artifactfs/ ./internal/app/ .` and `bun test ccviewer/frontend/src/lib/security.test.ts`, `make typecheck`, `make vet` plus `cd ccviewer && go vet -tags e2e ./...`; then **E2E (named):** `make e2e-spike` (`GOFLAGS=-v` prints every probe, request and policy decision) | fast handler confinement, single scheme (`scheme_test.go`) and no-listen first; `./internal/app/` and `.` whole because S7b changes `windows.go` and `main.go`; the frame component keeps the R7 scan green; `go vet` of the e2e build covers files no other command compiles; then the one real-webview run that proves the isolation design before anything depends on it |
| Review 1 fixes / Review 2 fixes | tests of touched files + `make vet typecheck`; plus `make e2e-spike` under the isolation rule (§ above) | keep fixes cheap, but never let an isolation-relevant change go unproven |
| S7c | `cd ccviewer && go test ./internal/app/ ./internal/artifactfs/ ./internal/insights/ ./internal/sessions/ && go test -run 'Scheme|NoListen' .` and `bun test ccviewer/frontend/src/lib/security.test.ts`, `make generate typecheck`, `make vet` plus `cd ccviewer && go vet -tags e2e ./...` and `go vet -tags smoke ./smoke/` (compiles only, calls no model); then **E2E (named):** `make e2e-spike` | open-confirm, download, origin and CSP decision functions; status expiry, id-keyed cancel; client regenerated because bound signatures change; the tagged vets cover files no other command compiles; then the spike, updated for per-artifact hosts, P12/P15-P17, the R10 probe and the `blob:`/`data:` page probes, proves the new rules in the real webview |
| S8 | `bun test ccviewer/frontend/src/lib/markdown/ ccviewer/frontend/src/lib/frames.test.ts` and `bun test ccviewer/frontend/src/lib/security.test.ts`, then **E2E (isolation rule):** `make e2e-spike` | renderer features + XSS corpus; `ArtifactFrame.tsx`/`frames.ts` changed (run by the coordinator on ff19c5a) |
| S9 | `bun test ccviewer/frontend/src/lib/sessionFilters.test.ts ccviewer/frontend/src/lib/weeks.test.ts ccviewer/frontend/src/lib/latest.test.ts ccviewer/frontend/src/lib/runs.test.ts ccviewer/frontend/src/lib/security.test.ts` | filters, counts, URL sync, week math; the two new lib files (reload ordering, running summaries); the scan of the new frontend sources (R3, R6, R7) |
| S10 | `bun test ccviewer/frontend/src/lib/security.test.ts ccviewer/frontend/src/lib/links.test.ts ccviewer/frontend/src/lib/markdown/ ccviewer/frontend/src/lib/sessionFilters.test.ts` and `TZ=Australia/Sydney bun test ccviewer/frontend/src/lib/weeks.test.ts && TZ=America/New_York bun test ccviewer/frontend/src/lib/weeks.test.ts` (+ tests of any new `src/lib` file) and `cd ccviewer && go test ./internal/redact/ ./internal/projects/ ./internal/sessions/ ./internal/insights/ ./internal/app/` | UI slice with the S9 follow-ups (local weeks across zones and DST, search across weeks, toast decision) and the redaction change |
| S11 | `bun test ccviewer/frontend/src/lib/security.test.ts` (+ new lib tests, e.g. `dock.test.ts` for magnification math) | as above |
| S11b | `cd ccviewer && go test ./internal/insights/ ./internal/sessions/ ./internal/app/` then `make generate typecheck` and `bun test ccviewer/frontend/src/lib/` (only the files the slice adds or changes, plus `security.test.ts`) | `RunningAll`, clipping and full-value bindings; list running-state reducer; confirm wiring |
| S12 | `cd ccviewer && go test ./internal/artifacts/ ./internal/app/ .` then `make generate typecheck` | ids, slugs, validation, titles (`tsx-titles.json`), trash/delete; `./internal/app/` for the bound `Artifacts`, `.` because startup builds the service and `main()` binds it; client regenerated |
| S13 | `cd ccviewer && go test ./internal/artifacts/ ./internal/app/ .` then `make generate typecheck` | upload rules, limits, zip bomb, atomicity; the whole artifacts package because S13 also changes `service.go` and `titles.go`; `./internal/app/` for the bound `Inspect`/`Create`/`PickFiles`, `.` because `main()` binds them; client regenerated *(widened in S13; was only `-run 'Import|Path|Zip|Entry|Inspect'`)* |
| S13b | `cd ccviewer && go test ./internal/artifacts/ ./internal/projects/ ./internal/app/ .` | skip rules and notes, symlink skip, folder prefix rule and hint, Inspect duplicates, NFC tags, transliterated slugs; `.` *(added in S13b)* because startup now normalizes the session tags already recorded |
| S14 | `bun test tools/tsx-artifact/analyze.test.ts tools/tsx-artifact/titles.test.ts` and `bun test ccviewer/tsxvendor` and `make vendor` and `cd ccviewer && go test ./internal/tsxvendor/ .` then `make vet typecheck` | analyzer parity cases, the runtime's loader without a document (same cases as the analyzer; *added in S14*), vendor build (which checks its own output), startup check. The page itself (mount, overlay, observer) is proven in S20 |
| S15 | `cd ccviewer && go test ./internal/artifactfs/ ./internal/tsxvendor/ ./internal/app/ -run 'Handler|Scheme|Origins|ArtifactWindow|Vendor|Wrapper' && go test -run Scheme .` and, because `main.go`, `startup.go`, the window code and a bound method change *(added in S15)*, and the origin key (migration 003) is new, `go test ./internal/store/ ./internal/app/ .` then `make generate typecheck`, `make vet`, `go vet -tags e2e ./...`; and `bun test ccviewer/frontend/src/lib/security.test.ts` and `make web` (bundle scan), then **E2E (named):** `make e2e-spike` (isolation probes + `tsx_runtime` subtest, one launch); once, in a copy outside the checkout, the same with `OriginKey.Host` back to SHA-256(id), which must fail P18 (a) | handler confinement, headers, vendor allow-list, escaped wrapper, single scheme; the origin key made once, stable across restarts and in no binding result; hosts that differ from the SHA-256 form; the spike re-run because S15 rewrites the handler S7b proved; first proof that the TSX runtime works in the real webview before S16-S19 build on it |
| S16 | `bun test ccviewer/frontend/src/lib/artifactFilters.test.ts ccviewer/frontend/src/lib/artifactEdit.test.ts ccviewer/frontend/src/lib/fold.test.ts ccviewer/frontend/src/lib/sessionFilters.test.ts ccviewer/frontend/src/lib/router.test.ts ccviewer/frontend/src/lib/security.test.ts`, then **E2E (isolation rule):** `make e2e-spike` | list filtering/sort/tag row; HTML thumbnails mount artifact frames; *(added in S16)* the edit drawer's logic, and the router, whose `replace` S16 rate-limits |
| S17 | `cd ccviewer && go test ./internal/artifacts/ ./internal/app/` then `make generate typecheck` and `bun test ccviewer/frontend/src/lib/slugForm.test.ts ccviewer/frontend/src/lib/createForm.test.ts ccviewer/frontend/src/lib/security.test.ts ccviewer/frontend/build.test.ts` (+ new lib tests), `make vet`, `make web` (bundle scan), then **E2E (isolation rule):** `make e2e-spike` | Inspect title/preview/mdPreview/tsxHead and path grants; browser slug rule, form logic *(createForm added in S17)*; the `srcdoc` preview frame; `make web` because the form brings the analyzer into the app's bundle, and the build step that handles it (G15) *(added in S17)* |
| S18 | `bun test ccviewer/frontend/src/lib/frames.test.ts ccviewer/frontend/src/lib/links.test.ts ccviewer/frontend/src/lib/markdown/ ccviewer/frontend/src/lib/artifactViewer.test.ts ccviewer/frontend/src/lib/security.test.ts` and `cd ccviewer && go test ./internal/app/`, then `make generate typecheck`, `make vet`, `make web` (bundle scan), then **E2E (isolation rule):** `make e2e-spike` | TOC/heading ids, iframe attribute guard, relative-link routing, the "tried to open" decision, the viewer's texts and TOC tracking *(artifactViewer added in S18)*; the viewer frame and `OpenWindow(id, path)`. The whole `internal/app` package *(widened in S18; was `-run 'ArtifactWindow|Origins'`)* because `artifacts.go`, the bound service, changes too. The Markdown-image half of P18 is an e2e probe of S19; S18 checks by hand that the image shows |
| S19 | **E2E (named):** `make vendor web && cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -run Isolation ./e2e/`; also `make vet`, `cd ccviewer && go vet -tags e2e ./...` and `go test -run NoListen .` (it scans the new test file) *(added in S19)* | the isolation proof required by the user. `-run Isolation` runs the spike too, so the isolation rule needs no separate `make e2e-spike` |
| S20 | `make vendor && bun test tools/tsx-artifact/`, `make typecheck`, `make vet`, `cd ccviewer && go vet -tags e2e ./... && go test -run NoListen .`, then **E2E (named):** `make vendor web && cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -run TSX ./e2e/`, and **E2E (isolation rule):** `make e2e-spike` | CLI unit tests (10 §12), hostile Bun test, TSX in the real webview; `vendor` because the hostile test and the e2e test use the built bundle; the spike because the slice adds a file to `e2e/` *(widened in S20)* |
| S21 | `make vet typecheck`, tests of any changed code file (`cd ccviewer && go test ./internal/app/ -run Origin`, which reads the Makefile), `make release`, then on its binary: `go version -m` (tags), `nm` and a search for the automation package, with an e2e build as positive control; once, the linker arguments of the same build (the production flag, which `go version -m` does not record under `-trimpath`); the checklist script's setup and one launch of the release app on temp dirs, with no model call. **No `make test-all`, no e2e** *(revised before S21)* | S21 changes packaging and documents only; the checks prove what it changed. The full run and the user's checklist come after the final review's fixes |
| Final review fixes | tests of touched files (bundle scan: `bun test ccviewer/frontend/scan.test.ts ccviewer/frontend/build.test.ts`, `make typecheck`, `make web`) + `make vet typecheck` (+ `make e2e-spike` under the same condition as Reviews 1-2). After the last fix: **full suite once:** `make test-all`, then `make release`, then the **user's** manual checklist (`docs/manual-checklist.md`) on that build (real mouse; one Haiku call, invented session) | the single full run before declaring done; the checklist proves lookup and sign-in from a launchd start, and the native link, Save and file dialogs of a release build, which the e2e build only fakes |

### Why the S7b webview test is an allowed e2e run

The rule "e2e only where the plan names it" exists because e2e is slow and shares the
machine. S7b is named here on purpose: the isolation of untrusted artifact JavaScript is a
hard requirement, it can only be proven in the real WKWebView (unit tests cannot show what
the webview injects into frames or which frames can post to Go), and S8-S18 all build on
that design. Proving it after S7 costs one run of about a minute
(`-run TestIsolationSpike`, one app launch, one page); finding a flaw at S19 would cost
rework of up to eleven slices. The spike re-runs only at S15 (handler rewrite) and on
isolation-touching review fixes, never by reflex.

## 4. Manual checks

Only with `make run-sandbox` (temp dirs, synthetic fixtures). For a visual check an agent
may drive the sandbox app with MyGo's automation client:
`cd ccviewer && go run github.com/egoist/mygo/plugins/automation/cmd/mygo-automation …`
(socket path printed by `make run-sandbox`). Never point the app at real data.
