# Tests

Rules (from the user's instructions, binding for every agent):

- While editing: run only typecheck/lint and the tests of the files you changed.
- The full suite runs **once**, in S21 (and once more after the review fixes).
- Slow/e2e tests run only where this file names them (S19, S20, S21).
- Never run tests against the real `~/.claude`, OS Trash or app data dir. Every Go test
  uses `t.TempDir()` and sets `CCV_DATA_DIR`, `CC_SESSIONS_DIR`, `CC_TRASH_DIR`
  (helper `internal/testenv.Isolate(t)` from S2). TS tests touch no real paths.
- No test calls the real `claude` CLI (fake executable only) or the network.
- If this plan names the wrong tests for a change, say so in the commit body and fix this
  file in the same commit before running something else.

## 1. Kinds of tests

| Kind | Tool | Where | Speed |
|---|---|---|---|
| Go unit | `go test` | `ccviewer/internal/**/…_test.go`, `ccviewer/*_test.go` | fast |
| TS unit | `bun test` | `ccviewer/frontend/src/lib/**/*.test.ts`, `tools/tsx-artifact/*.test.ts` | fast |
| Typecheck/lint | `tsc --noEmit`, `gofmt -l`, `go vet` | whole tree | fast |
| Static security | `security.test.ts`, `nolisten_test.go`, `scheme_test.go` | see `04-security.md` §4 | fast |
| E2E webview | `go test -tags e2e` + `CCV_E2E=1` | `ccviewer/e2e/` | slow, opens windows, macOS GUI session |

## 2. Makefile targets (created in S1, extended later)

| Target | Command |
|---|---|
| `make deps` | `bun install --frozen-lockfile && cd ccviewer && go mod download` |
| `make vet` | `cd ccviewer && test -z "$$(gofmt -l .)" && go vet ./...` |
| `make typecheck` | `bunx tsc --noEmit -p tsconfig.json` |
| `make generate` | `cd ccviewer && go tool mygo generate` |
| `make vendor` | `bun ccviewer/tsxvendor/build.ts` (from S14) |
| `make web` | `bun build ccviewer/frontend/src/main.tsx --outdir ccviewer/frontend/dist …` + copy `index.html` |
| `make build` | `vendor web generate` then `cd ccviewer && go tool mygo build` |
| `make run-sandbox` | builds with `-tags e2e`, creates temp dirs, copies `ccviewer/testdata/sessions` into one, runs the app with `CCV_DATA_DIR`, `CC_SESSIONS_DIR`, `CC_TRASH_DIR`, `MYGO_AUTOMATION=<tmp>/app.sock` (from S7) |
| `make test-go` | `cd ccviewer && go test ./...` |
| `make test-ts` | `bun test ccviewer/frontend tools/tsx-artifact` |
| `make e2e` | `make vendor web && cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -timeout 20m ./e2e/...` |
| `make test-all` | `make vet typecheck test-go test-ts e2e` |

## 3. Per slice

Each slice runs `make vet` (if Go changed) and `make typecheck` (if TS changed), plus:

| Slice | Exact test command(s) | Why |
|---|---|---|
| S1 | `make deps web build && make vet typecheck` | proves toolchain, pins and packaging work before any code |
| S2 | `cd ccviewer && go test ./internal/config/ ./internal/store/ ./internal/redact/ .` | config strictness, migrations/version guard, redaction, startup order with fake dialog |
| S3 | `cd ccviewer && go test ./internal/transcript/` | parser, dedupe, turns, cost, read-only guarantee |
| S4 | `cd ccviewer && go test ./internal/sessions/ ./internal/app/` then `make generate typecheck` | scan/cache/trash/detail; client regenerated |
| S5 | `cd ccviewer && go test ./internal/projects/ ./internal/sessions/` then `make generate typecheck` | tag/project rules; list rows use effective project |
| S6 | `cd ccviewer && go test ./internal/insights/` then `make generate typecheck` | fake-CLI runner, lock, timeout, cancel, suggestions |
| S7 | `bun test ccviewer/frontend/src/lib/router.test.ts ccviewer/frontend/src/lib/formats.test.ts ccviewer/frontend/src/lib/storage.test.ts ccviewer/frontend/src/lib/weeks.test.ts ccviewer/frontend/src/lib/security.test.ts` and `cd ccviewer && go test ./internal/app/ -run 'Policy|Origins' && go test -run NoListen .` | shell logic, CSP/innerHTML scan, navigation policy, no TCP |
| S8 | `bun test ccviewer/frontend/src/lib/markdown/` and `bun test ccviewer/frontend/src/lib/security.test.ts` | renderer features + XSS corpus |
| S9 | `bun test ccviewer/frontend/src/lib/sessionFilters.test.ts ccviewer/frontend/src/lib/weeks.test.ts` | filters, counts, URL sync, week math |
| S10 | `bun test ccviewer/frontend/src/lib/security.test.ts` (+ tests of any new `src/lib` file) | UI slice; keeps the innerHTML/CSP guard green |
| S11 | `bun test ccviewer/frontend/src/lib/security.test.ts` (+ new lib tests, e.g. `dock.test.ts` for magnification math) | as above |
| S12 | `cd ccviewer && go test ./internal/artifacts/` then `make generate typecheck` | ids, slugs, validation, titles (`tsx-titles.json`), trash/delete |
| S13 | `cd ccviewer && go test ./internal/artifacts/ -run 'Import|Path|Zip|Entry|Inspect'` | upload rules, limits, zip bomb, atomicity |
| S14 | `bun test tools/tsx-artifact/analyze.test.ts tools/tsx-artifact/titles.test.ts` and `make vendor` and `cd ccviewer && go test ./internal/tsxvendor/ .` | analyzer parity cases, vendor build, startup check |
| S15 | `cd ccviewer && go test ./internal/artifactfs/ ./internal/app/ -run 'Handler|Scheme|Origins|ArtifactWindow' && go test -run Scheme .` | handler confinement, headers, single scheme |
| S16 | `bun test ccviewer/frontend/src/lib/artifactFilters.test.ts ccviewer/frontend/src/lib/security.test.ts` | list filtering/sort/tag row |
| S17 | `bun test ccviewer/frontend/src/lib/slugForm.test.ts ccviewer/frontend/src/lib/security.test.ts` | browser slug rule, form logic |
| S18 | `bun test ccviewer/frontend/src/lib/markdown/ ccviewer/frontend/src/lib/security.test.ts` | TOC/heading ids, iframe attribute guard |
| S19 | **E2E (named):** `make vendor web && cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -run Isolation ./e2e/` | the isolation proof required by the user |
| S20 | `bun test tools/tsx-artifact/` then **E2E (named):** `cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -run TSX ./e2e/` | CLI unit tests (10 §12), hostile Bun test, TSX in the real webview |
| S21 | **Full suite once:** `make test-all`, then `make release` | the single full run before declaring done |
| review fixes | tests of touched files + `make vet typecheck`; after the last fix `make test-all` once | |

## 4. Manual checks

Only with `make run-sandbox` (temp dirs, synthetic fixtures). For a visual check an agent
may drive the sandbox app with MyGo's automation client:
`cd ccviewer && go run github.com/egoist/mygo/plugins/automation/cmd/mygo-automation …`
(socket path printed by `make run-sandbox`). Never point the app at real data.
