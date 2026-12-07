# Slices

Run in order, one Sonnet (high effort) agent per slice, same checkout, branch `main`,
no worktrees, no remote, no push. Each slice ends with exactly one commit whose subject is
given below and whose message ends with:

```
Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
```

Every agent first reads `/AGENTS.md`, `docs/plan/01-decisions.vi.md`,
`02-architecture.md`, `07-tests.md`, and the spec/gap sections its slice names. Test
commands per slice are in `07-tests.md` §3 (same slice numbers). "Run" = commands from
the repo root unless shown with `cd ccviewer`.

---

### S1 — Scaffold and toolchain
- Goal: buildable empty app with pinned toolchain.
- Files: `Makefile`, `package.json`, `bun.lock`, `tsconfig.json`, `.gitignore`,
  `ccviewer/{go.mod,go.sum,mygo.json,main.go}`, `ccviewer/frontend/{index.html,src/main.tsx}`,
  `ccviewer/internal/tsxvendor/dist/README.md` (placeholder), `README.md` (build/run/test).
- Do: `go mod init ccviewer`; `go get github.com/egoist/mygo@v0.11.1`;
  `go get -tool github.com/egoist/mygo/cmd/mygo@v0.11.1`; `bun add` exactly the npm list of
  `05-dependencies.md`; Makefile targets of `07-tests.md` §2; main.go opens one window at
  `/` showing "CC Viewer"; `mygo.json` per `02-architecture.md` §1.
- Spec: none (infrastructure).
- Accept: `make deps web build` produces `ccviewer/build/…/CC Viewer.app`; `make vet typecheck`
  clean; `go list -m all` shows only approved modules; commit body lists resolved versions.
- Commit: `S1: scaffold ccviewer app, pin MyGo v0.11.1 and toolchain`

### S2 — Config, data dir, store, redaction, startup sequence
- Goal: `main.go` startup steps 1-4 and 7 of `02-architecture.md` §2 (vendor check and
  scheme come in S14/S15; leave TODO hooks).
- Files: `internal/config/*`, `internal/store/*` (+ `migrations/001_init.sql`),
  `internal/redact/*`, `main.go`.
- Spec: 01 §1-§4 (lines 3-15), decisions A10-A14, B (home/in-memory row), `02-architecture.md` §3.
- Accept: strict YAML (unknown key at any level → error naming the key); env > yaml >
  default; DB created with schema v1; newer `user_version` → error "database schema N is
  newer than this app (M)"; staging dir emptied on start; fatal errors go through redact and
  a native dialog (dialog call behind an interface so tests don't open windows);
  `mygo.Intercept` middleware redacts every binding error.
- Commit: `S2: config, data directory, SQLite store and startup sequence`

### S3 — Transcript parser, entries, turns, pricing, cost
- Goal: pure library turning a JSONL file (+ sub-agent files) into a session model.
- Files: `internal/transcript/*` (`parse.go`, `entries.go`, `turns.go`, `cost.go`,
  `prices.json`, `subagents.go`), `testdata/sessions/**` (synthetic fixtures written by
  hand; include: streamed assistant blocks sharing `message.id`, tool_use/tool_result pairs
  with errors, a Bash result, thinking, an image block, compaction, system notifications,
  model change, custom-title + ai-title, cost-state, a sub-agent file linked by agentId, an
  unlinked sub-agent, a bad line, a 70 MB line generated in the test not on disk).
- Spec: README line 13 and 19, 02b §9.3-9.7 metrics, gap G1-G3.
- Accept: summary fields of G4 computed; usage counted once per message id; costs per G3
  with the price table of G2; active time = sum of gaps < 5 min; turns = assistant runs
  between user messages (tool-result entries don't split turns); hot turn ≥ $1; files are
  opened read-only and unchanged (test compares bytes + mtime).
- Commit: `S3: transcript parser with turns, sub-agents and cost`

### S4 — Sessions backend
- Goal: scanning, summary cache, list, rename, trash, detail/entries/message APIs.
- Files: `internal/sessions/*`, `internal/app/sessions.go` (bound `Sessions`), regenerate
  `frontend/src/mygo.ts`.
- Spec: 01 lines 29-31, 02 §7 (line 47), gap G4, G5 (data needed by the screens).
- Accept: G4 row fields; cache reuse by (size, mtime_ns, parser_version) and pruning; root
  missing → empty list and root not created; `file` resolution rejects escapes with
  "bad file"; Trash: OS-trash mover in production, dir mover (spec naming "a 2.jsonl",
  copy+delete across volumes, 0700 dir, lock, cache row deleted) when `trash_dir` is set;
  "not found" for missing; tests use only the dir mover in `t.TempDir()`; `Entries` pages of
  200 with tool results clipped to 20,000 chars + `truncated` flag; `Message` returns
  position N/M, neighbors, nav list excluding tool results (02b §10).
- Commit: `S4: sessions backend: scan cache, list, rename, trash, detail APIs`

### S5 — Projects and tags backend
- Files: `internal/projects/*`, `internal/app/projects.go`, `internal/app/tags.go`, regenerate client.
- Spec: 04 (all captured lines), 01 §4.2, 02 §8.4, gap G7.
- Accept: tag normalization exactly per 04 §2.1 incl. its example; tags API per 04 §2.2-2.4
  with spec messages; project inference, aliases, rename/merge/delete per G7; effective
  project in `Sessions.List` rows; `projectKnown` per 03 line 29.
- Commit: `S5: projects, aliases, cwd inference and session tags`

### S6 — Insights backend
- Files: `internal/insights/*` (`runner.go` claude CLI, `prompts.go`, `contract.go`
  transcript text, `suggest.go`, `service.go`), `internal/app/insights.go`, regenerate client.
- Spec: 03 (captured lines 23-45), 01 §3 and §4.3, decisions C1-C4, C6, C8, gap G6.
- Accept: check order of 03 §8.2; per (session, kind) lock → "already generating";
  5-minute timeout; ctx cancel kills the child (process group); claude lookup per C2 with
  "Claude Code CLI not found…" error; stderr redacted; staleness by src size/mtime;
  suggestion parse/clean/apply (atomic)/dismiss; `Get` response shape of 03 §8.1. Tests use
  a **fake claude** executable (a Go test helper binary built into `t.TempDir()` that echoes
  canned JSON, sleeps, or fails) via `claude_path`; no real CLI in tests.
- Commit: `S6: insights backend via Claude Code CLI`

### S7 — Frontend shell and window policies
- Files: `frontend/src/app/{Shell,NavRail,TopBar,SectionRail,CommandPalette,Toasts,Dialogs}.tsx`,
  `frontend/src/lib/{router,formats,storage,keys,weeks}.ts` + tests, `frontend/src/styles.css`,
  `frontend/index.html` (CSP R6), `internal/app/{policy.go,windows.go,appinfo.go,origins.go}`,
  `internal/app/e2e_automation.go` (`//go:build e2e`, imports MyGo automation plugin),
  `frontend/src/lib/security.test.ts` (R7), `nolisten_test.go` (R9), Makefile `run-sandbox`.
- Spec: 01 §7 and §8 (lines 37-69) minus out-of-scope items, decisions B (Cmd+click, dialogs), C5, R3, R6-R9.
- Accept: routes of `02-architecture.md` §5 incl. legacy hash conversion and late-data
  guard; nav rail with 2 items; palette with 2 items; shortcuts; toasts 2.2 s / 6 s with
  Undo; in-app confirm/prompt; formats of 01 §7.8 (tested); localStorage keys with invalid
  values → default; `OnWillNavigate` + open handler applied to every app window; Cmd+click
  on internal links opens `AppInfo.OpenWindow(route)`.
- Commit: `S7: frontend shell, router and window navigation policies`

### S8 — Strict Markdown renderer
- Files: `frontend/src/lib/markdown/{parse.ts,urls.ts}` + tests, `frontend/src/app/Markdown.tsx`.
- Spec: 09 lines 91-93 (renderer features, allow-list, TOC data), R7.
- Accept: every feature of 09 line 91; raw HTML shown as text; URL allow-list and
  relative resolution against `filesBase/a/<id>/`; rejected link/image forms exactly as
  spec; heading ids `h-…`; XSS corpus test (≥30 payloads) produces no element with event
  handlers or `javascript:`/`data:text/html` URLs.
- Commit: `S8: strict Markdown renderer`

### S9 — Session list screen
- Files: `frontend/src/app/sessions/{SessionList,FilterBar,WeekPicker,SessionRow,SummaryPopover}.tsx`,
  `frontend/src/lib/sessionFilters.ts` + tests.
- Spec: 02 §8-§9 (lines 49-65), 03 §9, gap G4, G7 (rename/merge/delete prompts).
- Accept: filters, counts, week list (current + 28 days + picked), ISO weeks Monday-first,
  calendar en-US title, URL sync with `replaceState`, grouping year→week→rows with
  default expansion, search (in memory), inline rename, project/tag rename prompts incl.
  merge confirm, sparkle summarize with "…", hover popover after ~450 ms, Cmd+click opens
  new window, subtitle counts. Filter logic and week math unit-tested.
- Commit: `S9: session list screen`

### S10 — Session detail: header, chips, summary, conversation
- Files: `frontend/src/app/session/{SessionPage,Header,TagChips,ProjectMenu,SummaryBlock,SuggestionCard,Conversation,Turn,ToolCall,SubagentBlock}.tsx`.
- Spec: gap G5 items 1-8, 03 §9, 02b line 79 (message rendering parts reused), 01 §7.
- Accept: as G5; paging of entries; Trash confirm text "Move this session to the Trash?";
  stale/outdated badges; suggestion Apply/Dismiss round trip; errors as 01 §7.3.
- Commit: `S10: session detail conversation, summary and editing`

### S11 — Session detail: section rail, panel sections, single message page
- Files: `frontend/src/app/session/{RightPanel,InsightsSection,OverviewSection,ToolsSection,ModelsSection,InThisSession,EventsSection}.tsx`,
  `frontend/src/app/message/MessagePage.tsx`.
- Spec: 01 line 39 (rail look and dock magnification, reduced motion), 02b §9-§10
  (lines 55-85), gap G5 rail order.
- Accept: every element and string of 02b lines 55-85 except "Save as prompt" and "Copy
  link" (dropped, C5/B); keys 1-9, Esc, j/k; panel state in `cc.rail.open`; hidden <900 px.
- Commit: `S11: session section rail, panel sections and message page`

### S12 — Artifacts core backend
- Files: `internal/artifacts/{model,slug,validate,store,mdpreview,titles,service}.go`,
  `testdata/tsx-titles.json` (shared title table, spec 10 line 59), `internal/app/artifacts.go`, regenerate client.
- Spec: 09 lines 1-21, 29, 37-47, 69, 95; 10 §5 (title rules).
- Accept: id format, reserved `new`/`trash`, server slug rules incl. the non-Latin example,
  collision suffixes incl. trashed ids and existing dirs; metadata validation and messages;
  tag rules (stricter set of 09 line 21); List/ListTrash/Get(state)/Source/Update/Trash/
  Restore/Delete with spec errors; permanent delete removes folder then row and tolerates a
  missing folder; one lock for create/delete/restore; mdPreview; title derivation for
  html/md/tsx using `tsx-titles.json` cases.
- Commit: `S12: artifacts model, metadata, trash and permanent delete`

### S13 — Artifacts import pipeline
- Files: `internal/artifacts/{import,pathrules,zip,entry}.go`, `Artifacts.Inspect/Create/PickFiles`.
- Spec: 09 lines 23-39 (limits, file/folder/zip, path rules, entry selection, notes),
  71-83 messages, decision B (paths instead of multipart).
- Accept: every rule and message of those lines that still applies (multipart-only
  messages dropped); staging + atomic rename into `items/`; 0600/0700; zip checks (Store/
  Deflate only, CRC/size mismatch, symlink entries, >2× entries, counted bytes vs header);
  common prefix removal; junk files; duplicates case-insensitive; notes array; Inspect
  returns kind, entry, files (≤60 for tree), size, notes, TSX sources (≤5 MB) for
  client-side import warnings; zip bomb fixture generated in test.
- Commit: `S13: artifact import from file, folder and zip`

### S14 — TSX vendor bundle, runtime loader, shared analyzer
- Files: `ccviewer/tsxvendor/{build.ts,entries/*.ts,runtime/*.ts,wrapper.html}`,
  `tools/tsx-artifact/{analyze.ts,titles.ts}` + tests, `internal/tsxvendor/{embed.go,manifest.go}`,
  startup check in `main.go`.
- Spec: 09 line 55, 10 §6, §9, §10, §11.
- Accept: vendor files + manifest + 12-hex hash; runtime implements 10 §10 steps 1-9
  (no-cache entry fetch, sucrase transform, require graph with extension attempts,
  CommonJS-like wrapping with `__esModule`, strict proxy for non-React libs, single React
  via import map, error boundary, `#art-err` overlay titles, Tailwind compile with 50 ms
  MutationObserver debounce and gray-200 border, `data-ready` after two frames);
  analyzer problem kinds and hints of 10 §6 exactly; startup check fails on a broken
  wrapper (unit test with a fake FS).
- Commit: `S14: TSX vendor bundle, browser runtime and import analyzer`

### S15 — Artifact scheme handler and artifact window
- Files: `internal/artifactfs/*`, `internal/app/{artifactwindow.go,origins.go}`, `scheme_test.go`.
- Spec: 09 lines 49-55, decisions R1, R2, R5, `04-security.md` §2.
- Accept: paths `/a/<id>/…` and `/_vendor/<hash>/…` only; GET/HEAD only; `os.Root`;
  wrapper for tsx at `""`/`index.html`; content types (md/tsx/ts/jsx as text/plain),
  sniffing, Range/conditional, headers (no-cache, nosniff, no-referrer; vendor immutable);
  trashed artifacts still served; `AppInfo.Get().filesBase` per OS; untrusted artifact window.
- Commit: `S15: artifact scheme handler and untrusted artifact window`

### S16 — Artifacts UI: list, edit drawer, trash page
- Files: `frontend/src/app/artifacts/{ArtifactList,ArtifactCard,TagRow,EditDrawer,TrashPage,ConfirmTrash}.tsx`, `frontend/src/lib/artifactFilters.ts` + tests.
- Spec: 09 lines 57-69, 01 §7.9 keys `cc.art.*`.
- Accept: every string and behavior of those lines; thumbnails per R4; "Copy path" via
  `AppInfo.CopyText`; Undo toast 6 s; URL `q`/`tag` with replaceState.
- Commit: `S16: artifacts list, edit drawer and trash page`

### S17 — Artifacts UI: create form
- Files: `frontend/src/app/artifacts/{CreatePage,DropZone,FileTree,PreviewPane}.tsx`, `frontend/src/lib/slugForm.ts` + tests.
- Spec: 09 lines 15, 71-83; decision B (dialog/drop paths, Inspect).
- Accept: states idle/drag-over/selected/error; drop via MyGo `onFileDrop` paths
  ("Several items were dropped" when >1); Choose file / Choose folder via `Artifacts.PickFiles`;
  browser-form slug rule (NFD, strip diacritics, đ→d, ≤60); title autofill until edited;
  preview per R4 (`srcdoc` sandbox="" for HTML, first lines for TSX); amber import warnings
  from `analyze.ts` on Inspect's TSX sources; Create → navigate + toasts (notes after 2.4 s).
- Commit: `S17: artifact create form`

### S18 — Artifacts UI: viewer
- Files: `frontend/src/app/artifacts/{ViewerPage,ViewerToolbar,InfoPopover,EditPopover,MarkdownView,Toc}.tsx`.
- Spec: 09 lines 85-93, R4, R5.
- Accept: load error states; toolbar items; view switcher Fit/768/390 (memory); iframe
  attributes exactly R4; "Open in new window" → `Artifacts.OpenWindow`; Markdown body via
  `Artifacts.Source` + strict renderer + TOC (240 px, `cc.art.toc`, scroll tracking,
  narrow dropdown); trash with Undo.
- Commit: `S18: artifact viewer`

### S19 — Isolation e2e test
- Files: `ccviewer/e2e/{harness.go,isolation_test.go}`, `internal/app/e2e_canary.go`
  (`//go:build e2e`), probe recording in the e2e handler wrapper, `testdata/hostile/{html,tsx}/`.
- Spec: user hard requirements; `04-security.md` §4.
- Accept: all probes P1-P14 and the post-conditions pass; positive control passes; harness
  refuses unsafe env (real `~/.claude`, Trash, data dir).
- Commit: `S19: end-to-end artifact isolation test`

### S20 — TSX artifact CLI
- Files: `tools/tsx-artifact/{make-artifact.ts,args.ts,input.ts,paths.ts,output.ts,zip.ts,report.ts,make-artifact,bunfig.toml}` + `*.test.ts`,
  `tools/tsx-artifact/hostile.test.ts`, `tools/tsx-artifact/fixtures/**`, `ccviewer/e2e/tsx_test.go`, `tools/tsx-artifact/README.md` (author rules of 10 §9).
- Spec: 10 (all), `04-security.md` §5.
- Accept: CLI per 10 §2-§8 (args, exit codes 0/1/2, input limits, path checks synced with
  09 §6.6, write safety with marker files, atomic output, zip writer rules, report and
  final hint text, title priority, check mode output); unit tests of 10 §12; hostile Bun
  test passes; webview fixtures (large TSX, multi-file recharts, no-Tailwind, error
  variants) reach `data-ready="1"` or the expected overlay title in an untrusted artifact
  window, for both a direct `.tsx` upload and a CLI-built html artifact.
- Commit: `S20: TSX artifact packaging CLI`

### S21 — Packaging and full verification
- Files: `README.md` (final), `Makefile` (`release` target), `ccviewer/mygo.json` (icon, version 0.1.0).
- Do: run the full suite once (`make test-all`), build the release `.app`
  (`-tags mygo_noinspector`), confirm `nm`/`go version -m` show no automation package, no
  e2e tag; no deployment anywhere.
- Commit: `S21: release build and full test run`

---

After S21: one Opus (high) review of the whole tree against the plan and spec; each finding
is fixed by a Sonnet agent in its own commit `fix(review): <finding>` with the same
trailer, running only the tests of the touched files plus `make vet typecheck`; the full
suite runs once more after the last fix.
