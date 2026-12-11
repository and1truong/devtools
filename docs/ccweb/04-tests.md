# ccweb tests

## 1. Rules (binding for every agent)

- While editing: `make vet` (Go changed) and/or `make typecheck` (TS changed), plus only the
  tests of the packages/files changed. The commands per slice are in §3; if a slice changes a
  package §3 does not name, add that package's tests and say so in the commit body (and fix
  this file in the same commit).
- The full suite runs **once**: after the Final review's last fix (`make test-all`). No slice
  and no review triggers it.
- No browser automation by agents (the machine is shared; it is heavy). Browser behaviour is
  checked by the **user**: W0's spike page, W8's probes, and the checklist of §5. Agents never
  run `make ccweb-sandbox`, `make ccweb-probe`, or the real `ccweb` binary; they run the
  server only inside Go tests (`httptest`, `TestServeSmoke`) with temp dirs,
  `CCWEB_PORT=0`, `CCWEB_NO_OPEN=1`.
- ccviewer's e2e (`make e2e-spike`) runs only where named: W1 (it moves isolation files), and
  any later change to `core/artifactfs/**` or to a ccviewer isolation file (ccviewer's
  `07-tests.md` isolation rule, whose list W1 updates to `core/artifactfs/**`).
- Isolation rule for ccweb: a change to `ccweb/internal/server/{host,auth,guard,headers,artifacts,upload,openartifact,server}.go`,
  `ccweb/internal/artifacthost/**`, `ccweb/frontend/src/{frames,tabs,runtime}.ts`,
  `ccweb/frontend/index.html`, the iframe files shared with ccviewer
  (`ccviewer/frontend/src/app/artifacts/ArtifactFrame.tsx`, `ccviewer/frontend/src/lib/frames.ts`),
  `core/artifactfs/**` or `ccweb/testdata/hostile/**` after W8 needs the user's probe run
  (`make ccweb-probe` + `make ccweb-probe-report`) before the next review; the commit body
  says "probes pending" until the user reports PASS.
- Never the real `~/.claude`, Trash or data dirs: Go tests use `testenv.Isolate(t)` (moved to
  `core/testenv` in W1) and fake `/usr/bin/trash`, `/usr/bin/open`, `claude`; TS tests touch
  no real paths and no network.
- No model call by agents. The one summary generated with the real `claude` is checklist item
  C5, done by the user on an invented session.

## 2. Makefile targets

Existing targets keep their meaning (ccviewer's `07-tests.md` §2), with the W1 path changes.

| Target | From | Command |
|---|---|---|
| `make vet` | W1 | for `core ccviewer ccweb`: `cd $m && test -z "$(gofmt -l .)" && go vet ./...`; then (final review) `cd ccweb && go vet -tags probe ./...` |
| `make typecheck` | — | unchanged; `tsconfig.json` includes `ccweb/frontend` from W3 |
| `make vendor` | — | unchanged command; output `core/tsxvendor/dist` from W1 |
| `make test-core` | W1 | `vendor` then `cd core && go test ./...` |
| `make test-go` | W1 | `vendor` then `cd core && go test ./...` and `cd ccviewer && go test ./...` |
| `make ccweb-web` | W3 | `find ccweb/frontend/dist -mindepth 1 ! -name README.md -delete` (the tracked `README.md` placeholder stays, so `go:embed` compiles on a fresh checkout) `&& bun ccweb/frontend/build.ts && cp ccweb/frontend/index.html ccweb/frontend/dist/ && bun ccviewer/frontend/scan.ts ccweb/frontend/dist` (W2: placeholder only) |
| `make ccweb-build` | W2 | `vendor ccweb-web` (W3 on) then `cd ccweb && CGO_ENABLED=0 go build -trimpath -o build/ccweb .` |
| `make test-ccweb` | W2 | `vendor` then `cd ccweb && go test ./...`; then (final review) the probe build's cheap tests: `go test -tags probe ./internal/probe/ ./cmd/probereport/` and `go test -tags probe -run Probe .` |
| `make test-ccweb-ts` | W3 | `bun test ccweb/frontend` |
| `make ccweb-sandbox` | W2 | **user only.** `ccweb-build`, `mktemp -d`, copy `core/testdata/sessions`, run `ccweb/build/ccweb` with `CCV_DATA_DIR`, `CC_SESSIONS_DIR`, `CC_TRASH_DIR`, `CC_ARTIFACTS_DIR`, `CC_VIEWER_DB`, `CCV_CONFIG` in it and `CCWEB_PORT=0`; it opens the browser; Ctrl+C ends; the dir stays |
| `make ccweb-probe-build` | W8 | `vendor ccweb-web` then `cd ccweb && go build -tags probe -trimpath -o build/ccweb-probe .` |
| `make ccweb-probe` | W8 | **user only.** As `ccweb-sandbox` with the probe binary and `CCWEB_PROBE_SEED=ccweb/testdata/hostile`; prints the sandbox dir |
| `make ccweb-probe-report SANDBOX=<dir>` | W8 | `cd ccweb && go run -tags probe ./cmd/probereport "$(SANDBOX)"` |
| `make ccweb` | W9 | `ccweb-build`, then fail if `go version -m ccweb/build/ccweb` shows the `probe` tag |
| `make test-all` | W9 | `vet typecheck test-go test-ts e2e test-ccweb test-ccweb-ts` |

## 3. Per slice

| Slice | Exact commands | Why |
|---|---|---|
| W0 | `cd ccweb && test -z "$(gofmt -l .)" && go vet ./... && go test ./cmd/spike/ && go run ./cmd/spike -selfcheck`; then the **user** runs `cd ccweb && go run ./cmd/spike` (and once with `-v6`) and opens it in Safari, Chrome, Firefox | spike compiles and routes correctly without a browser; the browser facts can only be observed in the browsers |
| W1 | 1. Before any change: `T=$(mktemp -d) && make vendor && (cd ccviewer && go test -list '.*' ./... | grep -v '^ok' | sort) > $T/before.txt`. 2. After: `make vendor && make vet typecheck`; `cd core && GOPROXY=off go mod tidy && git diff --exit-code go.mod go.sum`; `cd core && go test ./...`; `cd ccviewer && go test ./...`; `make generate && git diff --exit-code ccviewer/frontend/src/mygo.ts`; `bun test tools/tsx-artifact/ ccviewer/tsxvendor`; `make build`; `( (cd core && go test -list '.*' ./...) ; (cd ccviewer && go test -list '.*' ./...) ) | grep -v '^ok' | sort > $T/after.txt && comm -23 $T/before.txt $T/after.txt` (must print nothing). 3. **E2E (isolation rule, named):** `make e2e-spike` once | every package moved, so every moved package's tests and ccviewer's whole Go suite are "tests of changed packages"; the generated client and the test inventory prove "no behaviour change"; `make build` proves `mygo build` with `replace` under the guard; the TSX tool and vendor build use the moved paths; artifactfs/policy are isolation files |
| W2 | `make vet`; `cd ccweb && go test ./internal/rpc/ ./internal/server/ ./internal/services/ ./internal/macos/ .`; `make ccweb-build` | dispatcher, guards, auth, headers, SSE hub, AppInfo, subprocess fakes; `.` = `TestServeSmoke` (binary run on temp dirs, no token in output) and the listener scan |
| W3 | `make typecheck`; `bun test ccweb/frontend`; `bun test ccviewer/frontend/build.test.ts`; before the `buildWeb` change `make web && shasum ccviewer/frontend/dist/*`, after it the same (equal); `make ccweb-web`; `cd ccweb && go test ./internal/services/ -run Parity` | shim, events, tabs, route, frames override, WR10 scan; ccviewer's build unchanged by the new parameter; the ccweb bundle and its scan; the client list matches `rpc-split.json` |
| Review A fixes | tests of the touched files + `make vet`/`make typecheck`; `make e2e-spike` if a ccviewer isolation file or `core/artifactfs` is touched | cheap fixes, isolation never unproven |
| W4 | `make vet`; `cd ccweb && go test ./internal/server/ ./internal/services/ ./internal/macos/ ./internal/rpc/ .`; if TS changed: `make typecheck && bun test ccweb/frontend/src/runtime.test.ts ccweb/frontend/src/events.test.ts ccweb/frontend/src/client.test.ts`; then checklist C1-C6 (**user**) | integration over real wiring with fixtures and the fake `claude`; trash with fake command and `CC_TRASH_DIR`; SSE progress and the Create cap |
| W5 | `make vet`; `cd ccweb && go test ./internal/server/ ./internal/services/ .`; checklist C7-C8 (**user**) | registration, parity shrink, integration cases |
| W6 | `make vet typecheck`; `cd core && go test ./artifacts/ -run SkipCases`; `cd ccweb && go test ./internal/artifacthost/ ./internal/server/ ./internal/services/ .`; `bun test ccweb/frontend/src/upload.test.ts ccweb/frontend/src/runtime.test.ts ccweb/frontend/src/client.test.ts ccweb/frontend/src/frames.test.ts ccweb/frontend/src/security.test.ts`; `make ccweb-web`; checklist C9-C15 (**user**) | artifact host and its spelling (`internal/artifacthost`), upload limits and traversal, grants, `/open/artifact`, parity complete; skip rule same in Go and TS; bundle scan |
| W7 | `make vendor`; `make vet`; `cd ccweb && go test ./internal/server/`; `cd ccweb && go test . -run TSX`; `make ccweb-web`; checklist C16-C17 (**user**, three browsers) | wrapper and vendor on http origins (`internal/server`), the TSX upload/Inspect/Create/serve path and the CLI output import over the real wiring (`.`); TSX runtime in real browsers is a user check |
| Security review fixes | tests of the touched files + `make vet`/`make typecheck`; probes pending under the ccweb isolation rule | as Review A |
| W8 | `make vet && cd ccweb && go vet -tags probe ./...`; `cd ccweb && go test ./...` (W8 adds tests to every ccweb package; includes `TestReleaseBuildHasNoProbe`); `cd ccweb && go test -tags probe ./internal/probe/ ./cmd/probereport/ && go test -tags probe -run Probe .` (the recorder, the expectations, the report and the seeding over the real wiring; they need the tag, so `./...` above skips them); `bun test ccweb/frontend`; `make ccweb-web ccweb-probe-build`; then the **user**: `make ccweb-probe` per browser and `make ccweb-probe-report SANDBOX=<dir>` | the complete fast security suite; the probe build compiles and its logic is tested without a browser; browser isolation proven by the user |
| W9 | `make vet typecheck`; tests of any changed code file; `make ccweb` | docs and packaging; the release check |
| Final review fixes, then end | tests of the touched files; after the last fix: **`make test-all` once**, then `make ccweb`, then the user's checklist §5 in each supported browser | the single full run; the browser checklist proves what agents cannot run |

## 4. Kinds of tests

| Kind | Tool | Where |
|---|---|---|
| Go unit/integration | `go test` (`httptest` allowed in ccweb only) | `core/**`, `ccviewer/**`, `ccweb/**` |
| Binary smoke | `TestServeSmoke` (builds and runs `ccweb` on temp dirs) | `ccweb/startup_test.go` |
| TS unit | `bun test` | `ccweb/frontend/**/*.test.ts` (+ ccviewer's existing) |
| Static security | `ccweb/nolisten_test.go`, `ccweb/frontend/src/security.test.ts`, `scan.ts` on `ccweb/frontend/dist`, `core/appcore/nomygo_test.go` | `02-security.md` §4.1 |
| Browser (user) | W0 spike page, W8 probes, §5 checklist | Safari, Chrome, Firefox |

## 5. The user's browser checklist (sandbox: `make ccweb-sandbox`)

The copy with a result column and the preparation steps is `docs/ccweb/manual-checklist.md`.

Run in each supported browser (W0 decides whether Safari is). Synthetic sessions only.

| # | Check |
|---|---|
| C1 | The browser opens signed in; reload keeps working; a new private window at `http://127.0.0.1:P/` shows the 401 text; `ccweb open` signs it in. |
| C2 | Session list: filters, week navigation, search; Cmd+click a row opens a tab at that session. |
| C3 | Session detail and single message page: paging, sub-agents, full tool call, section rail, Back/Forward (toolbar and Cmd+[ / Cmd+]). |
| C4 | Rename a session; trash a session (goes to the sandbox `CC_TRASH_DIR`). |
| C5 | Generate a summary with the real `claude` on an invented session (one Haiku call); a second tab shows the running dot and the result without reload; cancel works. |
| C6 | Open 8 tabs of the app, start a summary: every tab stays responsive (D2). |
| C7 | Projects: set, rename, merge, delete; list counts update. |
| C8 | Tags: set, rename/merge, list. |
| C9 | Create an artifact from a file (picker), a folder (picker), a zip (drop), a folder with `node_modules` and `.git` (drop): notes name the skipped items. |
| C10 | View HTML and Markdown artifacts; thumbnails; Markdown relative links and images; TOC. |
| C11 | "Open in new window": a tab on `h….localhost`; a file of the artifact likewise. |
| C12 | Edit title/description/tags; trash, restore, delete for good. |
| C13 | An artifact link to a remote site in the frame shows the "tried to open" bar; "Open site in browser" opens it in the default browser after 1 s. |
| C14 | External links in a transcript open in the default browser; a mismatching link asks first (R14). |
| C15 | "Copy path" puts the item path on the clipboard. |
| C16 | TSX artifacts with recharts, lucide-react and Tailwind render; an error shows the overlay. |
| C17 | The TSX CLI's output folder (`tools/tsx-artifact/make-artifact`) imports by upload and renders. |
| C18 | Real Trash, **user only** (the M14 analogue): `ccweb/testdata/manual/start-real-trash.sh` (W9; a sandbox of invented sessions with `CC_TRASH_DIR` unset; agents run it only with `--dry-run`): trash one session; it appears in the macOS Trash with Put Back. |
