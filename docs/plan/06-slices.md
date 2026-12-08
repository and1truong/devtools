# Slices

Run in order, one Sonnet (high effort) agent per slice, same checkout, branch `main`,
no worktrees, no remote, no push. Each slice ends with exactly one commit whose subject is
given below and whose message ends with:

```
Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
```

Order: S1 … S6 → **Review 1** (+ fixes) → **S6b** → S7 → **S7b (early isolation proof)** → **S7c** → S8 … S11 → **S11b** → S12, S13 → S14, S15 → **S13b** →
**Review 2** → S16 … S21 → **Final review**. Reviews are described at the end of this file.
No slice starts while a review finding is unfixed or while S7b is red.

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
- Goal: the two-phase startup of `02-architecture.md` §2: phase A (registration only, no
  I/O) and phase B steps 0-4, 6, 7 in `App.WhenReady` (vendor check comes in S14, the
  `artifact` handler in S7b; leave hooks).
- Files: `internal/config/*`, `internal/store/*` (+ `migrations/001_init.sql`),
  `internal/redact/*`, `internal/testenv/*`, `internal/app/{deps.go,middleware.go,appinfo.go}`,
  `main.go`, `startup.go`, `generate_test.go`, `frontend/src/mygo.ts` (generated), `Makefile`
  (guard env + created-files check on `generate`/`build`; S21's `release` reuses it).
- `AppInfo.Get()` is bound here with `itemsDir`, `platform`, `version` (S7 adds `filesBase`,
  S6 or later `claudeAvailable`): MyGo v0.11.1 writes no client for an app that binds nothing
  (`typescript.go`, `writeClient`), so the generate-mode test needs a real service.
- Spec: 01 §1-§4 (lines 3-15), decisions A10-A14, B (home/in-memory row), `02-architecture.md` §3.
- Accept: strict YAML (unknown key at any level → error naming the key); env > yaml >
  default; DB created with schema v1; newer `user_version` → error "database schema N is
  newer than this app (M)"; staging dir emptied on start; fatal errors go through redact and
  a native dialog (dialog call behind an interface so tests don't open windows);
  `mygo.Intercept` middleware redacts every binding error; `main()` before `App.Run` does no
  I/O and no `init()`/package var in `ccviewer/...` does I/O;
  **`TestGenerateModeHasNoSideEffects`** (package `main`): builds the app binary into
  `t.TempDir()` (normal environment, so the Go cache works), then runs it with
  `MYGO_GENERATE=<tmp>/client.ts`, `HOME=<tmp>/home` (empty dir; also `XDG_CONFIG_HOME`,
  `XDG_DATA_HOME`, `APPDATA`, `LOCALAPPDATA` under it), and `CCV_DATA_DIR`, `CC_SESSIONS_DIR`,
  `CC_TRASH_DIR`, `CC_ARTIFACTS_DIR`, `CC_VIEWER_DB` pointing at non-existent paths under a temp
  guard dir, and `CCV_CONFIG` pointing at a file with an unknown key (fatal if read); 30 s
  timeout (a dialog or an event loop would hang it). Asserts: exit 0, `client.ts` written and
  non-empty, `<tmp>/home` still empty, guard dir still empty.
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
- Spec: 01 lines 29-31, 02 §7 (line 47), gap G2-G5 (data needed by the screens).
- **Changes to S3's code** (`internal/transcript`, decisions revised after S3, `03-gap-decisions.md`):
  1. list/overview cost = `max(costMain + costSub, costRecorded)`; expose `costSub` for the
     "of which sub-agents" line; update S3's cost tests (fixture with sub-agents and a
     `cost-state` equal to main+sub; one without `cost-state`);
  2. price lookup by exact id with optional `-YYYYMMDD` / `[…]` suffix (G2), `prices.json`
     expanded to one entry per id; test that `claude-opus-5-7` and `claude-sonnet-5-5-x` are
     unknown and `claude-opus-4-6[1m]`, `claude-haiku-4-5-20251001` are priced;
  3. pair tool results with calls by `tool_use_id` across the session (G3), with a fixture
     where a queued user message puts a result after the turn's last assistant message;
  4. `inline` flag on entries (G5 item 5).
- Accept: G4 row fields; cache reuse by the G4 cache key (main size+mtime, sub-agent
  fingerprint, cache version incl. prices hash) via migration 002, and pruning; tests: touching
  a sub-agent file or changing the embedded prices bytes (test hook) re-parses; root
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

### S6b — Backend follow-ups from S5/S6 (runs after Review 1's fixes, before S7)
- Goal: settle the open points found in S5 and S6. Review 2 covers this slice.
- Files: `internal/insights/*` (runner flags, system prompt, byte cap, `Running`, `Cancel`,
  `Status`, `InsightProgress` event), `internal/projects/*` and `internal/app/tags.go`
  (tag counts), `internal/sessions/*` (Detail project fields), `internal/app/*`, generated
  client, `ccviewer/smoke/claude_smoke_test.go` (build tag `smoke`), `Makefile` (`smoke-claude`).
- Spec/plan: decision C1 (revised), `02-architecture.md` §3.2 (tag counts) and §4, gap G5
  item 3.2, G6 (revised cap, flags, progress, status), G7 (Detail fields).
- Accept:
  - runner uses exactly the C1 flags; the `--help` flag check includes `--safe-mode` and
    `--system-prompt`; fake-CLI tests assert the argv;
  - byte cap per G6 with tests on English and Vietnamese text (rune-safe cut);
  - `Running`/`Cancel`/`Status`/`InsightProgress` per G6, with fake-CLI tests for start →
    running → done/failed/canceled events and for `Running` after the caller's context ended;
  - `Tags.List` counts only scanned sessions; orphan-only tags omitted; `Tags.Rename` still
    rewrites orphan rows (tests);
  - `Detail.projectManual` and `derivedProject` (tests for manual, automatic, no cwd);
  - **one real smoke call** (named in `07-tests.md`, run once by this slice's agent):
    `TestClaudeSmoke` (tag `smoke`, env `CCV_SMOKE_CLAUDE=1`). It uses an **invented**
    transcript fixture `ccviewer/smoke/testdata/invented.jsonl` (a made-up two-turn session
    about renaming a function in a toy project; no real content), the real runner and the
    real `claude` found by the C2 lookup, model `haiku`, run with a Finder-like environment
    (`env -i HOME=$HOME USER=$USER LOGNAME=$LOGNAME TMPDIR=$TMPDIR
    PATH=/usr/bin:/bin:/usr/sbin:/sbin`, so lookup and sign-in work without the shell
    PATH), cwd = a fresh temp dir T. Asserts: success within 120 s; the real JSON output
    parses into result text and model (record the observed top-level keys, not values, in
    the commit body); content's first line starts with `TL;DR:`; the `SUGGEST:` line parses.
    No-persistence check: the **only** access to `~/.claude` allowed in any test is
    `os.Stat` of the single path `~/.claude/projects/<T with every non-alphanumeric char
    replaced by "-">` (a name derived from our own temp dir), before (must not exist) and
    after (must not exist). If it exists after, the test fails and the agent reports it;
    it does **not** delete it (the user decides). Cost: one Haiku call on ~2 KB.
- Commit: `S6b: insights flags, progress and status; tag counts; project fields`

### S7 — Frontend shell and window policies
- Files: `frontend/src/app/{Shell,NavRail,TopBar,SectionRail,CommandPalette,Toasts,Dialogs}.tsx`,
  `frontend/src/lib/{router,formats,storage,keys,weeks}.ts` + tests, `frontend/src/styles.css`,
  `frontend/index.html` (CSP R6), `internal/app/{policy.go,windows.go,appinfo.go,origins.go}`,
  `internal/app/e2e_automation.go` (`//go:build e2e`, imports MyGo automation plugin),
  `frontend/src/lib/security.test.ts` (R7), `nolisten_test.go` (R9), Makefile `run-sandbox`.
- Spec: 01 §7 and §8 (lines 37-69) minus out-of-scope items, decisions B (Cmd+click, dialogs), C5, R3, R6-R9.
- Accept: route encoding of `02-architecture.md` §5 (`/s/<sess>` without `.jsonl`, one
  URI-encoded segment) with the dot-free-last-segment invariant tested in `router.test.ts`
  for every route builder (ids with `-`/`_`, nested project dirs, dirs containing dots);
  `internal/app/spa_test.go` serves a `fstest.MapFS` frontend through `mygo.FileServer` and
  asserts every sample route from the builders (raw and `%2F`-encoded) returns `index.html`
  with 200, and that a missing `/assets/x.js` returns 404; routes of §5 incl. legacy hash
  conversion, legacy `.jsonl` route rewrite, and late-data
  guard; nav rail with 2 items; palette with 2 items; shortcuts; toasts 2.2 s / 6 s with
  Undo; in-app confirm/prompt; formats of 01 §7.8 (tested); localStorage keys with invalid
  values → default; `OnWillNavigate` + open handler applied to every app window; Cmd+click
  on internal links opens `AppInfo.OpenWindow(route)`.
- Commit: `S7: frontend shell, router and window navigation policies`

### S7b — Early isolation proof (real webview)
- Goal: prove the isolation design of `04-security.md` in the real WKWebView before any
  screen or artifact feature is built on it.
- Files:
  - `internal/artifactfs/handler.go` — **minimal** `artifact` scheme handler: GET/HEAD only
    (else 405), path `/a/<id>/<rest>` served from `<artifacts>/items/<id>/` through `os.Root`,
    id checked against the 09 id pattern, everything else 404. No DB, no TSX wrapper, no
    vendor (S15 extends this file). Registered in `main.go` step 6 as the only
    `Protocol.Handle`; `AppInfo.Get().filesBase` from `origins.go`.
  - `frontend/src/app/artifacts/ArtifactFrame.tsx` — the production iframe component with
    the exact R4 viewer attributes (S18 reuses it unchanged); temporary route
    `/artifacts/<id>` rendering only this frame (S18 replaces the page around it).
  - `internal/app/e2e_canary.go` (`//go:build e2e`) — bound `E2ECanary` service; every call
    appends to `$CCV_DATA_DIR/canary.log`.
  - `internal/artifactfs/probe_e2e.go` (`//go:build e2e`) — wrapper recording
    `/a/<id>/__probe/<name>/<result>` requests to `$CCV_DATA_DIR/probes.log`.
  - `ccviewer/e2e/harness.go` — builds the app with `-tags e2e` into a temp dir, creates temp
    `CCV_DATA_DIR`/`CC_SESSIONS_DIR`/`CC_TRASH_DIR`/`CC_ARTIFACTS_DIR`, refuses unsafe env
    (`04-security.md` §3), launches with `MYGO_AUTOMATION=<tmp>/app.sock`, drives it with the
    MyGo automation protocol, kills it at the end. S19 extends this harness.
  - `ccviewer/e2e/spike_test.go` and `testdata/hostile/spike/{index.html,evil.html}` — the
    hostile page is copied into `items/spike/` (no DB row needed by the minimal handler).
- Test content (`TestIsolationSpike`):
  1. Positive control: navigate the main window to a test-only frontend route
     `/__e2e/canary` (registered only under tag `e2e`) that calls `E2ECanary.Hit()` once;
     assert canary count = 1, then truncate the log. If this fails, the harness is broken,
     not the design.
  2. Navigate to `/artifacts/spike`; wait for probe `done` (timeout 30 s).
  3. Probes from the hostile page: P1, P2 (forged `webkit.messageHandlers` payloads), P3,
     P4 (`top.location` and `<a target=_top>`), P5 (`window.open` to `artifact://`, `mygo://`,
     `file:`), P7, P8 (`..` and `%2e%2e`), P9 (POST to both schemes), P10, P11.
  4. Post-conditions: canary count 0; main URL still `/artifacts/spike`; window count
     unchanged; every probe in `probes.log` with the expected result; `lsof -nP -a -p <pid>
     -iTCP -sTCP:LISTEN` empty.
- Spec: user hard requirements; `04-security.md` §1-§4.
- Accept: `TestIsolationSpike` green including the positive control.
- **If it fails** (any probe or post-condition, with the positive control green): the agent
  does not weaken, skip or loosen the test and does not commit a workaround. It leaves the
  work uncommitted, reports the failing probe(s) with `probes.log`, `canary.log` and the app
  log to the coordinator, and the pipeline stops. Agent 1 revises `04-security.md` (and decisions if needed); a Sonnet agent then
  implements the revised design; S8 starts only after `TestIsolationSpike` passes. If the
  positive control fails, the agent fixes the harness (not the design) and reruns.
- Commit: `S7b: early real-webview artifact isolation proof`

### S7c — Security and insights follow-ups from S6b/S7/S7b
- Goal: close the gaps found after S7b before more is built on the shell.
- Files: `internal/app/{policy.go,windows.go,origins.go,appinfo.go,confirm.go}`,
  `internal/artifactfs/handler.go`, `frontend/index.html` (CSP), `frontend/src/app/artifacts/ArtifactFrame.tsx`,
  `frontend/src/lib/security.test.ts`, Makefile/`make web` (drop `CCV_PLATFORM`),
  `internal/insights/*`, `internal/sessions/*` (trash hook), `ccviewer/e2e/spike_test.go`,
  `testdata/hostile/spike/*` (second artifact), generated client.
- Spec/plan: `04-security.md` R1-R6, R10, R11, P12, P15-P17; G6 (status, cancel revised).
- Accept:
  1. window-open confirmation per R3 (frontend uses `AppInfo.OpenExternal` only; the
     security scan also forbids `window.open` and `target="_blank"` in frontend source);
  2. `OnWillDownload` Save dialog per R11 on every window;
  3. per-artifact origins per R1: handler host check, `AppInfo.ArtifactURL(s)`, frame `src`
     from it; S7b's `artifact://files/…` form removed;
  4. one CSP for all platforms (R6), `CCV_PLATFORM` removed;
  5. `Insights.Status`: a negative result (unavailable/unsupported) is cached 30 s only;
     `Status(recheck=true)` forces a fresh lookup; the UI calls it on window focus and from a
     "Check again" link in the disabled-button tooltip (UI part in S10);
  6. `Running`/`Cancel` keyed by session **id** + kind, with only the id-pattern check (no file
     access); `Sessions.Trash` cancels running generations of that session first; `Create`
     checks the file still exists before saving and otherwise stores nothing and returns
     "session was moved to Trash";
  7. spike test updated to per-artifact hosts (same probes, same expectations except P12 now
     blocked) plus P15-P17; not weakened.
- Commit: `S7c: link confirmation, download dialog, per-artifact origins, status and cancel fixes`

### S8 — Strict Markdown renderer
- Files: `frontend/src/lib/markdown/{parse.ts,urls.ts}` + tests, `frontend/src/app/Markdown.tsx`.
- Spec: 09 lines 91-93 (renderer features, allow-list, TOC data), R7.
- Accept: every feature of 09 line 91; raw HTML shown as text; URL allow-list and
  relative resolution against `AppInfo.ArtifactURL(id)`; rejected link/image forms exactly as
  spec; heading ids `h-…`; XSS corpus test (≥30 payloads) produces no element with event
  handlers or `javascript:`/`data:text/html` URLs.
- Also (after S7c): `src/lib/frames.ts` `artifactFrameURL` + tests; `ArtifactFrame.tsx`
  uses it; `security.test.ts` gains the R6 frame checks (no `createObjectURL`, no
  `blob:`/`data:text/html` literals, frames only in allow-listed files with checked `src`).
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
- Also (after S8): R14 in the shared Markdown component and a shared `ExternalLink` + window
  status line (`src/lib/links.ts` with `linkMismatch` and autolink detection, tests): remote
  images as chips, destination shown, confirm on text/host mismatch, `autolink` on for
  transcript text.
- Also (after S9), changes to S9 files carried here:
  1. **Weeks in local time** (`weeks.ts`, `sessionFilters.ts`, `WeekPicker.tsx` and callers):
     ISO weeks (Monday start, ISO week number and year) computed in the machine's local
     time zone, the same zone as row dates; "today" in the calendar is local; the `week=YYYY-Www`
     URL value is the local ISO week. Departs from spec 01 §7.8 ("in UTC") on purpose: on a
     UTC+10 machine Monday-morning work fell into the previous week. The backend has no week
     logic (checked: only the insight transcript text uses UTC, unaffected). Tests: a session
     at Monday 08:00 local in UTC+10 belongs to that Monday's week; DST transitions (run the
     week tests under `TZ=Australia/Sydney` and `TZ=America/New_York` in the test command).
  2. **Search spans all weeks**: while the search box is non-empty the week filter is
     ignored (project, tag and show filters still apply); the week rows show a hint
     "Searching all weeks" and keep their selection, which applies again when the search is
     cleared; the URL is not changed by searching. Spec 02 line 49 says only that search
     matches those fields and expands all years and weeks while searching, which this follows.
  3. Summary popover (`SummaryPopover.tsx`) renders through the shared Markdown component
     with R14 (remote image chips, link destination, mismatch confirm).
  4. List sparkle button: disabled with the same tooltip and "Check again" as the detail page
     when `Insights.Status` says Claude is unavailable; while running it shows "…" from
     `Insights.Running` + `InsightProgress`, so it survives navigation.
  5. Cancel is not failure: a generation that ends `canceled` (from the list, the detail page,
     Trash or window close) shows no "Summarize failed" toast; only `failed` toasts
     "Summarize failed: <message>". Test the toast decision as a pure function.
  6. Every mutation on the session pages reloads the list data (`reloadSessions()`) after
     success: rename, tag add/remove, project set/new, summary delete, suggestion
     apply/dismiss, Trash, and a generation reaching `done`. S11 does the same for its panel
     actions.
- Also (after S9), backend: **validation errors are not redacted.** Errors the app builds
  itself from user input and constant text (tag, project, name, title validation; e.g.
  `tag "<name>" longer than 40 chars`) use a typed `redact.Safe` error that the binding
  middleware passes through unchanged; everything else (Claude CLI, OS, DB, wrapped errors)
  is still redacted. `redact.Safe` may only wrap messages composed in our code (review check).
  Tests: a 41-char tag error shows the tag; a wrapped OS error carrying a token-like string is
  still masked. Files: `internal/redact`, `internal/projects`, `internal/sessions`,
  `internal/insights` (title/tag validation), `internal/app` middleware.
- Accept: as G5; Generate/Regenerate/Summarize state from `Insights.Running` + `InsightProgress` (survives navigation), disabled with tooltip when `claudeAvailable` is false (tooltip has "Check again" → `Insights.Status(true)`; also re-checked on window focus); project menu "Automatic (from cwd: X)" from `Detail.derivedProject`/`projectManual`; only `inline` entries render by default, "Show all events" toggle shows the
  rest compactly; tool calls show the result matched by id; paging of entries and of
  sub-agent blocks by `from + entries.length` up to `total` (never assume 200 per page);
  every flag of `02-architecture.md` §4.1 (`truncated`, `inputTruncated`, `omittedBlocks`,
  also on compaction and notification entries) is visible and offers the full content
  through `Sessions.ToolCall` / `Sessions.Block`, fetched only on request; an input left out
  whole still shows the call's name and hint; Trash
  confirm text "Move this session to the Trash?";
  stale/outdated badges; suggestion Apply/Dismiss round trip; errors as 01 §7.3.
- Commit: `S10: session detail conversation, summary and editing`

### S11 — Session detail: section rail, panel sections, single message page
- Files: `frontend/src/app/session/{RightPanel,InsightsSection,OverviewSection,ToolsSection,ModelsSection,InThisSession,EventsSection}.tsx`,
  `frontend/src/app/message/MessagePage.tsx`.
- Spec: 01 line 39 (rail look and dock magnification, reduced motion), 02b §9-§10
  (lines 55-85), gap G5 rail order.
- Accept: every element and string of 02b lines 55-85 except "Save as prompt" and "Copy
  link" (dropped, C5/B); Overview total = list figure with "of which sub-agents $X" (G3); keys 1-9, Esc, j/k; panel state in `cc.rail.open`; hidden <900 px.
- Commit: `S11: session section rail, panel sections and message page`

### S11b — Session UI follow-ups from S10/S11
- Goal: settle the points found in S10 and S11 before the artifact slices.
- Files: `internal/insights/*`, `internal/sessions/*`, `internal/app/*`, generated client,
  `frontend/src/app/sessions/*`, `frontend/src/app/session/{SummaryBlock,InsightsSection}.tsx`,
  `frontend/src/app/message/MessagePage.tsx`, `frontend/src/app/session/ToolCall.tsx`, related `src/lib` + tests.
- Accept:
  1. **Delete confirmation** for an insight (summary block Delete, Insights section ×):
     in-app confirm "Delete the <kind>? Generating it again calls the model." with Cancel
     (default) / Delete. A gap decision (G5 had none), recorded in `03-gap-decisions.md` G5.
  2. **One running-state call for the list:** new binding `Insights.RunningAll()` →
     `{ [sessionId]: kind[] }`. The list calls it once per load/reload and then follows
     `InsightProgress` events; no per-row `Running` calls remain (the detail page keeps
     `Running(id)`). Test: list state reducer over events (pure function).
  3. **Go-side clipping for `Sessions.Message`** (same rules as `Entries`): text blocks
     longer than 200,000 chars clipped with `truncated: true`; every string inside a tool
     input longer than 20,000 chars clipped, the call marked `inputTruncated: true`; tool
     results clipped at 20,000 as in `Entries`. Full values on demand: existing
     `Sessions.ToolCall` (arguments and result; *corrected in S11b*: this said
     `Sessions.ToolResult`, which review 1 had replaced), new
     `Sessions.ToolInput(file, toolUseID)` and `Sessions.MessageText(file, messageID)`
     (the message's text and thinking blocks, whole; *revised after Review 2*: one block per
     call, `MessageText(file, messageID, blockIndex)`, and `Message` is also bounded in total,
     `02-architecture.md` §4.1). The page shows "Show full" where truncated.
     Apply the same input clipping to `Entries` if it does not already do so (check S4).
- Commit: `S11b: insight delete confirmation, one running-state call, message clipping`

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

### S13b — Import safety and Unicode follow-ups from S13
- The user **approved** `golang.org/x/text` as a direct import (it was in `go.sum`
  already; no download). It ran after S14 and S15; nothing in them depends on S13b
  (checked: S15's handler reads stored files and ids, not import or tag rules). S13b must
  land before S17, which also edits `Inspect`.
- Goal: decisions G11 (`03-gap-decisions.md`) before the artifact UI slices.
- Files: `internal/artifacts/{import,pathrules,zip,entry,slug,validate}.go` + tests,
  `internal/projects/*` (session tag normalization), `ccviewer/go.mod` (golang.org/x/text
  moves from indirect to direct; no download, v0.43.0 is already in `go.sum`),
  `ccviewer/startup.go` + test (*added in S13b*: session tags recorded by an earlier build
  are normalized at start, G11 item 4).
- Accept: G11 items 1, 4 (Go side) and 5, each with tests:
  - folder and zip imports skip hidden and sensitive paths, skip (not refuse) symlinks and
    special files in folders, report the skips in `notes` (Inspect and Create alike);
  - no shared-top-level removal for folders; the "choose the dist folder" hint;
  - Inspect finds NFC/NFD and case duplicates as Create does;
  - artifact tags and session tags NFC-normalized, marks kept ("báo" stays "báo", and the
    NFD and NFC forms are one tag); server slug transliterates ("Báo cáo tài chính" →
    `bao-cao-tai-chinh`, "Đổi tên" → `doi-ten`).
- Commit: `S13b: skip hidden and sensitive files, keep diacritics, folder import fixes`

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
- Files: `internal/artifactfs/*` (extends the S7b minimal handler: DB lookup, trashed state,
  TSX wrapper, vendor, origin key and hosts), `internal/app/{artifactwindow.go,origins.go}`,
  `internal/store/{originkey.go,migrations/003_app_settings.sql}`, `startup.go`, `scheme_test.go`.
- Must keep `TestIsolationSpike` green (re-run named in `07-tests.md`).
- Spec: 09 lines 49-55, decisions R1, R2, R5, `04-security.md` §2.
- Accept: paths `/a/<id>/…` and `/_vendor/<hash>/…` only; GET/HEAD only; `os.Root`;
  wrapper for tsx at `""`/`index.html`; content types (md/tsx/ts/jsx as text/plain),
  sniffing, Range/conditional, headers (no-cache, nosniff, no-referrer; vendor immutable);
  trashed artifacts still served; `AppInfo.ArtifactURL(id)` per OS; untrusted artifact window;
  R12 CORP header (unit tests per content type); R13 artifact-window
  part (`OnWillNavigate` → R3 confirmation) with the artifact-window half of P19 in S19.
- Accept *(revised in S15: WKWebView ignores CORP on the artifact scheme)*:
  - artifact host = `h` + 16 hex of HMAC-SHA-256(origin key, id) (R1, R12); the key is 32 random
    bytes in `app_settings` (migration 003), made in startup phase B on first use, the same after
    a restart, in no binding result, error or log; a stored value of another length stops the
    start (not silently replaced); `AppInfo.ArtifactURL(s)` answers "starting" before startup;
  - spike probe P18 as revised in `04-security.md`: nothing of B loads on the computable
    (SHA-256) host or a random one, A's own files load, B's real host passed in
    `?ccv-other-host=` (read by the hostile fixture only, no app code) makes B's files load; the
    mutation back to SHA-256(id) fails P18 (a), run in a copy outside the checkout. A cannot work
    out B's host, so P12 gets it from `env.json`, which the harness writes. The Markdown-image
    half of P18 waits for S18/S19;
  - the artifact window's title is "<stored title> — Artifact" and page title changes are
    prevented (R5).
- Also (after S14, notes of G12):
  - `app.Deps` keeps the bundle checked at startup (manifest, hash, embedded FS); the handler
    serves `/_vendor/<hash>/<name>` **only for names listed in the manifest** (others and any
    other hash: 404), `.js` as `text/javascript; charset=utf-8`, `manifest.json` as
    `application/json`, immutable cache headers, CORP same-origin (R12) is fine because each
    artifact loads vendor from its own host;
  - the wrapper is filled in **one pass** (G12 placeholders and `./vendor/` prefix),
    title HTML-escaped, entry HTML-escaped and percent-encoded per segment; unit tests with a
    title containing `</title><script>` and an entry with spaces and `#`;
  - `security.test.ts` gains: no frontend source imports anything under
    `ccviewer/tsxvendor/` (the runtime uses `new Function`, which R7 bans in the app page;
    `tools/tsx-artifact/analyze.ts` stays allowed, it only transforms text); and `make web`
    fails if the built `frontend/dist/*.js` contains `new Function(` or `eval(`.
- **TSX runtime proof in the real webview** (after S14; same app launch as the spike, as
  subtest `TestIsolationSpike/tsx_runtime`): the spike seeds its artifacts through the S12
  store into the temp data dir before launch (the S15 handler needs DB rows), including two
  synthetic TSX artifacts: `testdata/e2e/tsx-ok/` (`index.tsx` importing `./util.ts`, `react`
  and one `lucide-react` icon; Tailwind classes; a button that adds a new class on click) and
  `testdata/e2e/tsx-err/` (`index.tsx` with a syntax error). In the e2e build only,
  `probe_e2e.go` appends to the served wrapper a script that reports
  `__probe/ready/<data-ready>`, the `#art-err` title, the root text, a computed style of a
  Tailwind class before and after the click (the test clicks through the automation
  client), and whether the import map resolved `react` to the vendor file. Expected: tsx-ok
  `ready/1` within 15 s, expected root text, styles applied, the new class styled within 1 s
  of the click; tsx-err `ready/error` with overlay title "Syntax error". Release builds serve
  the wrapper without that script (unit test).
- *(Corrected in S15.)* The automation plugin sends no input to a web page and runs scripts in
  its main frame only, so the "click" is a message that the test has the app page post to the
  artifact frame, and the added script clicks the button. Test builds also turn background
  throttling off (`ThrottlingOff`): a covered window gets no animation frames, and the runtime
  says ready after two.
- Commit: `S15: artifact scheme handler and untrusted artifact window`

### S16 — Artifacts UI: list, edit drawer, trash page
- Files: `frontend/src/app/artifacts/{ArtifactList,ArtifactCard,TagRow,EditDrawer,TrashPage,ConfirmTrash}.tsx`, `frontend/src/lib/artifactFilters.ts` + tests.
- Spec: 09 lines 57-69, 01 §7.9 keys `cc.art.*`.
- Accept: every string and behavior of those lines; thumbnails per R4; "Copy path" via
  `AppInfo.CopyText`; Undo toast 6 s; URL `q`/`tag` with replaceState.
- Also (after S13): search is Unicode-folded on both sides (G11 item 4): NFC, lowercase,
  and accent-insensitive (marks stripped, đ→d), so "bao cao" finds "Báo cáo". One shared
  `src/lib/fold.ts` (tests), also used by the session list search (replaces S9's `folded`).
  Tag chips and the tag filter compare NFC forms.
- *(Added in S16.)* Also `app/artifacts/{Thumbnail.tsx,data.ts}` and `lib/artifactEdit.ts`;
  `lib/router.ts` writes `replace` at most every 150 ms (WebKit throws after 100 history writes
  in 10 s). Choices in `03-gap-decisions.md` G14.
- Commit: `S16: artifacts list, edit drawer and trash page`

### S17 — Artifacts UI: create form
- Files: `frontend/src/app/artifacts/{CreatePage,DropZone,FileTree,PreviewPane}.tsx`, `frontend/src/lib/slugForm.ts` + tests.
- Spec: 09 lines 15, 71-83; decision B (dialog/drop paths, Inspect).
- Accept: states idle/drag-over/selected/error; drop via MyGo `onFileDrop` paths
  ("Several items were dropped" when >1); Choose file / Choose folder via `Artifacts.PickFiles`;
  browser-form slug rule (NFD, strip diacritics, đ→d, ≤60); title autofill until edited;
  preview per R4 (`srcdoc` sandbox="" for HTML, first lines for TSX); amber import warnings
  from `analyze.ts` on Inspect's TSX sources; Create → navigate + toasts (notes after 2.4 s).
- Also (after S13), Go side carried here (G11 items 2 and 3):
  - `Artifacts.Inspect` additionally returns `title` (09 line 73 rules: HTML `<title>` or
    file name; Markdown first `# ` heading; TSX `@title`, default export, file name; generic
    names app/main/index excluded; cut at 200; empty for a folder/zip with only `index.tsx`,
    reusing S12's title code), `previewHTML` (entry text, first 1 MiB, HTML only, for the
    `srcdoc` preview with `sandbox=""`, which inherits the app page's CSP so nothing remote
    loads), `mdPreview` (title, heads, para) for the Markdown thumbnail, and `tsxHead` (the
    first 18 lines of the TSX entry).
  - **Path grants:** `Inspect` and `Create` accept only a path the app handed out in this
    process: a `PickFiles` result or a path from the window's `OnFileDrop` event (Go records
    both; drops are recorded in Go from the event, not from the page). Anything else: "bad
    path". Tests: an un-granted absolute path is refused; a picked or dropped path works.
- Commit: `S17: artifact create form`

### S18 — Artifacts UI: viewer
- Files: `frontend/src/app/artifacts/{ViewerPage,ViewerToolbar,InfoPopover,EditPopover,MarkdownView,Toc}.tsx`.
  *(Added in S18.)* Also `lib/artifactViewer.ts`; choices and the observed limit of the R13 bar in
  `03-gap-decisions.md` G16.
- Spec: 09 lines 85-93, R4, R5.
- Accept: load error states; toolbar items; view switcher Fit/768/390 (memory); iframe
  is the S7b `ArtifactFrame` with attributes exactly R4 (unchanged); "Open in new window" → `Artifacts.OpenWindow`; Markdown body via
  `Artifacts.Source` + strict renderer + TOC (240 px, `cc.art.toc`, scroll tracking,
  narrow dropdown); trash with Undo; R13 "tried to open" bar (pure decision function in
  `src/lib/frames.ts` tested: which violations show the bar).
- Also (after S8): relative links in a Markdown artifact. `#…` scrolls in place (09 line 93).
  A link to another file of the same artifact (resolved under its `/a/<id>/`, escapes already
  rejected by the renderer) opens that file in the untrusted artifact window:
  `Artifacts.OpenWindow(id, relPath)` gains an optional path; Go cleans it and requires it to
  stay under the artifact (`os.Root` semantics), else "bad path". Images of the same artifact
  load in place (R12 image exception). Remote images and external links per R14 (S10 component).
- Commit: `S18: artifact viewer`

### S19 — Full isolation e2e test
- Files: `ccviewer/e2e/isolation_test.go` (extends the S7b harness, canary and probe
  recorder), `testdata/hostile/{html,tsx}/` seeded through `Artifacts.Create` so real DB rows,
  the TSX wrapper and vendor are exercised; adds P6, P12-P14, P18 (incl. the Markdown viewer
  image), P19 (viewer bar and artifact window) and the untrusted artifact window.
  *(Added in S19.)* Also `testdata/hostile/{shared,notes}/`; the harness shows window titles
  and takes a longer app lifetime. How the test reads the probe table: `04-security.md` §4.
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
  *(Added in S20.)* Also `errors.ts` and `testing.ts` (what the tests share); `tsconfig.json`
  leaves the fixtures that must not typecheck out; `make test-ts` builds the vendor bundle.
  Choices in `03-gap-decisions.md` G17.
- Commit: `S20: TSX artifact packaging CLI`

### S21 — Packaging and release build
*(Revised before S21: no full test run here, and the user's checklist moves after the final
review. The user's rule is one full run when the whole plan is finished; and the user clicks
through the checklist once, on the final build.)*
- Files: `README.md` (final), `Makefile` (`release` target), `ccviewer/mygo.json` (icon, version 0.1.0),
  `ccviewer/icon.png`, `ccviewer/testdata/manual/**`, `docs/manual-checklist.md`.
- Do: build the release `.app` with `make release` (`-tags mygo_noinspector`), confirm
  `go version -m` and the binary's symbols show no automation package and no e2e tag, and that
  the web inspector is off as far as it can be checked without a mouse; no deployment anywhere.
  **`make test-all` is not run in this slice** (see "Final review").
- **Manual checklist on the release build** (revised after S7c, and again before S21). The
  release build has no automation plugin, so the **user** performs it with the real mouse. S21
  only prepares it: `docs/manual-checklist.md` (Vietnamese, every item marked pending), the
  benign fixtures under `ccviewer/testdata/manual/`, and the script
  `ccviewer/testdata/manual/start.sh`. The user performs it **after the final review's last
  fix**, on a release build of that tree; results (pass/fail, date) are recorded only as the
  user reports them. The script starts the app with
  `open -n --env CCV_DATA_DIR=<tmp>/d --env CC_SESSIONS_DIR=<tmp>/s --env CC_TRASH_DIR=<tmp>/t --env CC_ARTIFACTS_DIR=<tmp>/a <app>`
  (Finder-like launchd environment; also `CC_VIEWER_DB` and `CCV_CONFIG` inside `<tmp>/d`),
  `<tmp>/s` holding only `ccviewer/smoke/testdata/invented.jsonl` under a project dir. The user
  imports `ccviewer/testdata/manual/links-downloads/` (a page with each link and download kind
  below) and `ccviewer/testdata/manual/markdown-image/` (item 9). Items:
  1. Generate a summary for the invented session: succeeds (lookup and sign-in under
     launchd; one Haiku call).
  2. Artifact `window.open` / `target=_blank` link: native "Open this link in your
     browser?" dialog shows the URL; Cancel opens nothing; Open opens the browser.
  3. Plain link (no target) in the viewer: the "tried to open" bar appears, naming the site's
     root only (G16); Dismiss does nothing; Open site in browser, disabled for the first second
     (R13), then opens that root, not the page the link named. *(Revised in the final review.)*
  4. Same plain link in "Open in new window": the confirmation dialog of item 2.
  5. `blob:` download link: native Save dialog; Save writes the chosen file with the
     right content; Cancel writes nothing; a second click within 3 s of Cancel does nothing.
  6. `data:` download link: same as 5.
  7. `<a download>` pointing at the artifact's own file: nothing happens (documented
     limitation, R11).
  8. The same dialogs appear in the untrusted artifact window.
  9. Markdown artifact with an image: the image shows in the viewer (R12 exception).
  10. *(Added before S21; no test covers it.)* Drag a folder from Finder onto New artifact:
      the form reads it.
  11. *(Added before S21; no test covers it.)* "Choose file" and "Choose folder" with the native
      picker: what is picked is read by the form; Cancel changes nothing.
  12. *(Added before S21.)* Move the invented session to Trash: with `CC_TRASH_DIR` set the file
      goes to `<tmp>/t`, not to the OS Trash (the OS-trash mover is therefore not exercised).
  13. *(Added in the final review.)* A right-click in the app page offers no "Inspect Element".
  14. *(Added in the final review; no test covers it.)* The real macOS Trash, by
      `ccviewer/testdata/manual/start-real-trash.sh`: the release app on temporary data, sessions
      and artifacts, with no trash directory by variable or config file, and one throwaway
      invented session. The user checks that the app shows the script's temporary directory as
      the session's working directory (the app shows no file path), trashes it, finds it in the
      macOS Trash, tries "Put Back", and deletes that one file from the Trash.
      **Approved exception to the temporary-directories rule** (by the user, 2026-12-08): this
      item, performed by the user only, puts one invented file into the real macOS Trash. No
      agent and no test performs it. The script always makes its own temporary directory, sets
      `CC_SESSIONS_DIR` to it, takes no argument but `--dry-run`, and refuses to start on
      anything else; it never reads or writes the real `~/.claude`.
- Commit: `S21: release build and manual checklist`

---

## Reviews

Each review is one Opus agent (high effort), read-only, reporting findings (file:line,
severity, the plan/spec rule broken, suggested fix) to the coordinator. Each finding is then
fixed by a Sonnet agent (high effort) in its own commit, before the next slice starts:
`fix(review-N): <finding>` (N = 1, 2 or `final`) with the trailer above. Findings the
coordinator rejects are recorded with the reason in `docs/plan/review-log.md`. Tests for fixes:
`07-tests.md` §3 "review fixes".

### Review 1 — after S6 (backend foundations, S1-S6)
Covers: dependency pins vs `05-dependencies.md`; startup order and config strictness;
schema, migrations and the newer-schema guard; transcripts opened read-only, the only write
being Trash; test isolation (no real `~/.claude`, Trash, data dir; fake `claude` only);
token redaction on every error path and log; Claude CLI runner (flags of C1, lookup C2,
timeout, cancel kills the process group, lock); parser and cost against G1-G3 and spec
README lines 13/19; bound API shapes, field names, units and error strings against spec
01/02/03/04 and gap G4-G7; test discipline (only named tests, no network); `nolisten` holds.

### Review 2 — after S15 and S13b (UI shell, sessions UI, artifact backend, TSX runtime, scheme; S6b-S15, S13b)
Starts when both S15 and S13b are committed.
Covers: S15's vendor serving (manifest-only names, content types, one-pass escaped wrapper, no `tsxvendor` import in the frontend, no `new Function`/`eval` in the built frontend) and the TSX runtime subtest; S11b (running-state call, clipping); S13b (skip rules, symlinks, Unicode, slugs); S6b (runner flags, byte cap, progress/status API, smoke test confines its `~/.claude` access to the one stat); rules R1-R14 in code (window policies on every window, single scheme, `os.Root`
confinement, GET/HEAD only, no app data on the scheme, CSP, no `innerHTML`/`eval`/message
listeners, frame attributes) and that `TestIsolationSpike` still passes as written; strict
Markdown renderer against 09 line 91 and its XSS corpus; session list/detail/message screens
against spec 01 §7, 02 §8-9, 02b, 03 §9 strings and behaviors; artifact import rules (paths,
limits, zip bomb, atomic staging, permissions) against 09 lines 23-39; slugs/ids/metadata;
TSX vendor, runtime loader and analyzer against 10 §6, §9-§11 and 09 line 55; generated
client up to date; performance risks K4 (paging, cache).

### Final review — after S21 (whole tree, focus S16-S21)
Covers: artifacts UI against 09 lines 57-93; full isolation test S19 coverage of P1-P14;
TSX CLI against spec 10 and `04-security.md` §5 (Bun hardening); release build has no
`e2e` tag, automation plugin or inspector; README accuracy; anything Reviews 1-2 left open.
*(Revised before S21.)* After its last fix, in this order:
1. the full suite, `make test-all`: the single full run of the whole plan;
2. `make release` of that tree, and the **user's** manual checklist (S21,
   `docs/manual-checklist.md`) on that build.
