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
