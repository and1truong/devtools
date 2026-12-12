# Rules for agents working in this repo

Plan: `docs/plan/00-overview.md`; the ccweb plan (the local web version, which shares the
`core/` module) is in `docs/ccweb/`. Spec transcription: `docs/spec/`. Read the plan files your
task names before writing code.

- Branch `main` only. Never create a git worktree. No remote, no push. One commit per slice
  or fix, message ending with the trailer given in `docs/plan/06-slices.md`.
- Dependencies: only those in `docs/plan/05-dependencies.md`. Need another one: stop and ask.
- No TCP listener, no HTTP server, ever (`net.Listen`, `http.ListenAndServe` are forbidden in
  `ccviewer/` and `core/`; `ccviewer/nolisten_test.go` scans both). App data goes through MyGo
  bindings only; the only custom scheme is `artifact`.
- Untrusted content (artifacts, transcript text) never runs in a trusted page: follow
  `docs/plan/04-security.md` R1-R14. No `innerHTML`/`dangerouslySetInnerHTML`/`eval`, `window.open` or
  `target="_blank"` in the frontend (external links go through `AppInfo.OpenExternal`).
- Transcripts are read-only; the only write is `Sessions.Trash`. Never read credential files.
  Never print or log tokens; route error text through `core/redact`.
- `main()` before `App.Run`, `init()` functions and package-level vars do no I/O: `mygo
  generate`/`mygo build` execute `main()` (generate mode). All startup I/O runs in
  `App.WhenReady` (`docs/plan/02-architecture.md` §2). Never run `mygo dev`; run the app only
  via `make run-sandbox` (alias `make dev`).
- App routes: the last path segment never contains `.` (MyGo serves `index.html` only for
  extension-less paths); session routes drop `.jsonl` (`02-architecture.md` §5).
- Tests and manual runs use temp dirs only (`CCV_DATA_DIR`, `CC_SESSIONS_DIR`,
  `CC_TRASH_DIR`), never the real `~/.claude`, Trash or app data. Fixtures are synthetic; never
  copy real transcript content into the repo. Only two exceptions, both as specified in
  `docs/plan/06-slices.md`: the named smoke call (`make smoke-claude`, S6b), and manual
  checklist item M14 (`ccviewer/testdata/manual/start-real-trash.sh`), where the **user**, never
  an agent, moves one invented session to the real macOS Trash. Agents run that script only with
  `--dry-run`.
- Testing discipline: while editing run only `make vet`/`make typecheck` and the tests of the
  files you changed (`docs/plan/07-tests.md` §3 lists the exact commands). E2E only where
  named. The full suite runs once at the end.
- `core/` is a separate Go module (`devtools/core`) shared by `ccviewer/` and `ccweb/`; it never
  imports MyGo (`core/appcore/nomygo_test.go`), and `ccviewer/go.mod` reaches it with a
  `replace` (no `go.work`). `core/artifactfs/**` is an isolation file: a change to it needs
  `make e2e-spike` (see `docs/plan/07-tests.md`). A change under `ccviewer/frontend/` must keep
  ccweb building: from W3 on, also run `make ccweb-web` and `bun test ccweb/frontend`.
- Regenerate `ccviewer/frontend/src/mygo.ts` (`make generate`) whenever a bound Go signature
  changes, and commit it.
- Go: `CGO_ENABLED=0`, gofmt, `go vet` clean, `filepath` for paths, `t.TempDir()` in tests.
  TS: strict mode, React function components, pure logic in `src/lib/` with `*.test.ts`.
- UI text is English and matches the spec strings exactly unless the plan says otherwise.
- Private repo: GitHub Actions has no quota; do not check CI.

## ccweb (`ccweb/`, plan in `docs/ccweb/`)

- The listener (`net.Listen`, `http.Server`) exists only in `ccweb/internal/server`, on
  `127.0.0.1` and nothing else (WR1), plus `ccweb/cmd/spike` (the W0 test tool, not part of the
  program); `ccweb/nolisten_test.go` enforces both. `ccviewer/` and
  `core/` still never listen. No other dependency than `devtools/core` in `ccweb/go.mod`.
- Agents never run `make ccweb-sandbox` or `make ccweb-probe`: they open the user's browser.
  `ccweb/build/ccweb` and `ccweb/build/ccweb-probe` may be run by an agent only when the user
  asked for a test in the built-in browser (for the probe: "cho chạy probe"): temp dirs for
  every data location, `CCWEB_NO_OPEN=1`, `CCWEB_PORT=0`, never the real `~/.claude`; stop the
  process you started when done. Build the probe with `make ccweb-probe-build`, seed it with
  `CCWEB_PROBE_SEED=ccweb/testdata/hostile`, and never copy it over `ccweb/build/ccweb`. Servers run
  only inside Go tests (`httptest`, `TestServeSmoke`) with temp dirs, `CCWEB_PORT=0`,
  `CCWEB_NO_OPEN=1` and fake `/usr/bin/open`, `/usr/bin/trash`, `claude`. Browser behaviour is
  checked by the **user** (`docs/ccweb/manual-checklist.md`, `make ccweb-probe`). The only
  script that touches the real Trash is `ccweb/testdata/manual/start-real-trash.sh` (checklist
  C18); the **user** runs it, agents only with `--dry-run`.
- Parity rule: every method of `ccviewer/frontend/src/mygo.ts` is either served over RPC or
  listed as client-side in `ccweb/rpc-split.json`; `TestParity` fails otherwise. A new bound
  method in ccviewer therefore needs its ccweb counterpart in the same change. A change under
  `ccviewer/frontend/` also runs `make ccweb-web` and `bun test ccweb/frontend`.
- ccweb isolation files: `ccweb/internal/server/{host,auth,guard,headers,artifacts,upload,openartifact,server}.go`,
  `ccweb/internal/artifacthost/**`, `ccweb/frontend/src/{frames,tabs,runtime}.ts`,
  `ccweb/frontend/index.html`, the iframe files shared with ccviewer
  (`ccviewer/frontend/src/app/artifacts/ArtifactFrame.tsx`, `ccviewer/frontend/src/lib/frames.ts`),
  `core/artifactfs/**`, `ccweb/testdata/hostile/**`. A change needs the user's probe run;
  the commit body says "probes pending" until the user reports PASS.
- The release build has no probe code (`TestReleaseBuildHasNoProbe`, `make ccweb`). The
  one frontend exception to the `window.open` ban is `ccweb/frontend/src/tabs.ts` (WR10).
- Status of W0: the browser spike has **not** been run; its results are not collected
  (`docs/ccweb/05-spike-results.md`). The artifact origins `h<hex>.localhost:P` are built on
  unverified assumptions (`docs/ccweb/review-log.md`, U1-U15). A browser FAIL is a design
  question for the user, not a bug to patch around.
- Tests: only vet/typecheck and the tests of the files you changed
  (`docs/ccweb/04-tests.md` section 3 lists the commands per slice). `make test-all` runs the
  full suite once, at the end. Never the real `~/.claude`, Trash or data dirs.
