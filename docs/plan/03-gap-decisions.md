# Gap decisions (parts of the spec missing from the capture)

Every item here is a **gap decision by agent 1**, not spec text. Implementers follow it
as if it were spec. Where captured spec text exists it wins, except where
`01-decisions.vi.md` adapts it for the desktop.

Missing parts: 02-sessions lines 1-46, 02b-session-detail lines 1-54, 03-insights lines
1-22, 04-projects-tags lines 1-30, 11-open-questions (all), end of 01-platform after line 70.

## G1. Transcript format (observed structure of Claude Code JSONL, no content copied)

Layout under the root (default `~/.claude/projects`):

```
<root>/<project-dir>/<session-id>.jsonl                      a session
<root>/<project-dir>/<session-id>/subagents/agent-<agentId>.jsonl   its sub-agents
<root>/<project-dir>/<session-id>/tool-results/…              ignored
```

Also accept `<root>/<session-id>.jsonl`. A session id must match `^[A-Za-z0-9_-]{1,100}$`
(spec 01 line 29); other `.jsonl` files are skipped. Files inside a `subagents` or
`tool-results` dir are never sessions. Session identity for durable data = id;
`file` (relative path) addresses the transcript.

Each line is one JSON object with a `type`. Lines that fail to parse are counted
(`badLines`) and skipped. Lines can be many MB: read with `bufio.Reader` without a line
cap up to 64 MiB per line (longer lines are skipped and counted).

Types that matter (everything else is ignored but counted in Events if it has a
`subtype`/`type` worth showing):

| `type` | Use |
|---|---|
| `user` | `message.role=user`; `message.content` is a string or blocks (`text`, `image`, `tool_result{tool_use_id, content, is_error}`). A user line whose blocks are all `tool_result` is a **tool-result entry**, not a user message. `isMeta=true` lines are not user messages (shown as notifications). `isCompactSummary=true` is the compaction summary. `toolUseResult` (object) may carry `agentId` (sub-agent link) and `stdout`/`stderr` (Bash). |
| `assistant` | `message.{id, model, content[], stop_reason, usage}`. Claude Code writes **one line per content block** with the same `message.id` and the same `usage`; merge lines by `message.id` into one assistant message (blocks in order). Blocks: `text`, `thinking`, `tool_use{id, name, input}`. Fields `effort`/`perTurnEffort` give the thinking level. `model == "<synthetic>"` is not a real model (no cost). `isApiErrorMessage=true` counts as a failed request. |
| `system` | `subtype`: `compact_boundary` (compaction entry), `turn_duration`, `stop_hook_summary`, `away_summary`, `local_command`, `informational`, `api_error`… → notification entries. `level` = info/notice/warning/suggestion. |
| `custom-title` | `customTitle` (last wins) = transcript title (user's /rename in Claude Code). |
| `ai-title` | `aiTitle` (last wins) = fallback title. |
| `cost-state` | `totalCostUSD` (last wins) = recorded cost (see G3). |
| `permission-mode`, `mode`, `agent-name` | counted as events. |

Common fields: `uuid` (entry id, used as message id in URLs), `parentUuid`, `timestamp`
(RFC3339), `cwd` (last non-empty wins for the session's cwd; first for "started in"),
`gitBranch`, `sessionId`, `isSidechain`.

Normalized **entries** (spec README line 13): `message` (user / assistant / system-prompt /
tool-result), `model_change` (assistant model differs from the previous assistant model),
`compaction`, `notification`.

Title of a session: `customTitle` → `aiTitle` → first user message text (first line,
≤120 chars) → "". Display name (spec 02 line 63): user-set name → title → "(empty)".

Sub-agents: each `subagents/agent-<agentId>.jsonl` is parsed with the same parser
(sidechain). It is attached to the parent `tool_use` whose tool-result entry has
`toolUseResult.agentId == agentId`; unattached ones are listed under "Unlinked sub-agents".

Refinements found in S3 on real transcripts (they win over the table above):

- Lines repeated after a compaction keep their `uuid`: a `uuid` already read is skipped.
- `toolUseResult` may also be a string or a list.
- A message typed while the assistant works exists only as an `attachment` line of type
  `queued_command`. With origin `human` it is a user message; other origins are
  notifications. A `prompt_snapshot` attachment (`systemPrompt[]`) is the source of the
  system-prompt message, one per change. Other attachment types are ignored.
- Not user messages although `isMeta` is not set (they become notifications): task
  notifications, `turnOrigin=host_synthetic` and side-session events, "[Request
  interrupted…" lines, local command output, and content that is only system reminders.
  Leading system reminders are removed from a user message; a slash command reads
  `/name args`.
- A line over 64 MiB, or one that is not a JSON object, counts as bad; a field of an
  unexpected type is left empty and the rest of its line is used.
- Symbolic links are not followed, for session and sub-agent files alike.

## G2. Pricing table (USD per million tokens)

Data file `ccviewer/internal/transcript/prices.json` (embedded), one entry **per exact model
id** (families in the table below are expanded into one entry per id). A transcript model
matches an entry only if it equals the id, optionally followed by a dated-snapshot suffix
`-YYYYMMDD` and/or a bracketed variant such as `[1m]` (regexp
`^<id>(-\d{8})?(\[[^\]]*\])?$`). Anything else, e.g. a future `claude-opus-5-7`, is
**unknown** (cost 0, `unknownPrice: true`), never priced as a neighbour. *(Revised after S3;
longest-prefix matching is dropped.)* Values from Anthropic's published pricing (skill
reference cached 2026-11-03):

| model id(s) | input | output | cache read |
|---|---|---|---|
| claude-fable-5-2 / claude-mythos-5-2 | 8 | 40 | 0.20 |
| claude-fable-5-1 / claude-mythos-5-1 | 10 | 50 | 0.25 |
| claude-fable-5 / claude-mythos-5 | 10 | 50 | 1.00 |
| claude-opus-5-5 | 4 | 20 | 0.20 |
| claude-opus-5, claude-opus-4-8/4-7/4-6 | 5 | 25 | 0.50 |
| claude-sonnet-5-5 | 2 | 10 | 0.10 |
| claude-sonnet-5 | 2 | 10 | 0.20 |
| claude-sonnet-4-6 | 3 | 15 | 0.30 |
| claude-haiku-5-5 | 0.10 | 0.50 | 0.01 |
| claude-haiku-4-5 | 1 | 5 | 0.10 |

Cache-read values not stated in the reference (Opus 5 / 4.x, Sonnet 5, Sonnet 4.6, Haiku
5.5, Haiku 4.5) use the standard 0.1× of input. The table is data: update it when prices change.

Cache writes: `cache_creation.ephemeral_5m_input_tokens` × 1.25 × input,
`ephemeral_1h_input_tokens` × 2 × input; if the breakdown is missing, all of
`cache_creation_input_tokens` at 1.25×. Haiku 5.5 long-prompt tier ($0.50/$2.50 above 100K
input tokens) applies when input+cache tokens of that message exceed 100,000. Unknown model:
cost 0 and the session gets `unknownPrice: true` (UI shows "≥" before the amount).

The Haiku 5.5 long tier also raises cache reads to 0.05 and prices cache writes from its
input price. The summary cache holds costs; its cache version (G4) includes a hash of
`prices.json`, so a price change needs no `transcript.ParserVersion` bump. S3 compared this
table with the costs Claude Code recorded and found it agrees for Fable 5.2 / 5.1, Opus 5.5,
Sonnet 5.5, Sonnet 5 and Haiku 5.5; the other rows are not verified. Web search requests are
not priced.

## G3. Cost rules (spec "section 3.3" of 02, missing)

- `costMain` = Σ over merged assistant messages of the main transcript (one usage per `message.id`).
- `costSub` = same over all sub-agent transcripts of the session.
- `costRecorded` = last `cost-state.totalCostUSD` in the main file, or 0.
- **List cost** = `max(costMain + costSub, costRecorded)`. *(Revised after S3.)* S3 found
  that `cost-state.totalCostUSD` normally already includes sub-agents (main+sub matched it in
  134 of 152 real sessions with sub-agents, main alone in 1). The README's "sub-agent cost is
  not added to the list" described code where the recorded figure carried them implicitly;
  taking `max(main, recorded)` literally under-reports every session without a recorded
  figure and makes list and overview disagree. One total everywhere is the intent of
  02b line 59.
- **Overview "total cost"** = the list figure (02b line 59). When `costSub > 0` a secondary
  line under it reads **"of which sub-agents $X"** (a part of the total, never an addition).
- **Turn totals** include the cost of sub-agents attached to tool calls in that turn (README
  line 19); the session total is not the sum of turn totals when `costRecorded` wins.
- A turn whose total ≥ $1.00 is **hot** (README line 19): 🔥 badge and accent border.
- Token totals for the Models & tokens section: input, output, cache read, cache write.
- **Tool results pair with their call by `tool_use_id`**, never by position: a user message
  queued mid-turn can put a tool-result entry after the turn's last assistant message. A
  turn's tool calls take their status/result from the matched result wherever it sits; a
  tool-result entry is never rendered on its own, and one whose id matches no call is counted
  in Events as "orphan tool result". *(Added after S3.)*

## G4. Session list data (02 sections 1-6, missing)

`Sessions.List()` returns `{ sessions: Row[], now: ms }`, newest `lastActive` first.

Row: `file, id, name, title, cwd, project, projectDerived (bool), projectKnown, tags[],
model (most used model), msgs (user+assistant messages), cost, unknownPrice, started (ms|0),
lastActive (ms|0), fileMod (ms), size, subagents (count), tldr, summaryStale (bool),
hasSummary, suggestionPending (bool)`.

`lastActive` = last entry timestamp, else file mtime. `started` = first timestamp.
Scanning: walk the root (no symlink following), stat each candidate, reuse
`summary_cache` when the **cache key** matches, otherwise parse with a worker
pool (`GOMAXPROCS`). Remove cache rows of files that disappeared. The list is re-scanned on
every `List` call (cheap with the cache) and the UI calls it on load and on window focus.
Root missing or unreadable → empty list, root never created (spec 01 line 5).

Cache key *(revised after S3)* = main file `(size, mtime_ns)` + **sub-agent fingerprint** +
**cache version**:
- sub-agent fingerprint = SHA-256 (first 16 hex) over the sorted `(name, size, mtime_ns)` of
  every `*.jsonl` directly in `<session-dir>/subagents/` ("" when the dir is absent), so a
  changed or added sub-agent file refreshes cost and counts;
- cache version = `"<ParserVersion>/<first 12 hex of SHA-256 of the embedded prices.json>"`,
  so a price change invalidates the cache without a manual `ParserVersion` bump.
`summary_cache` gets columns `sub_fp TEXT` and `cache_version TEXT` (replacing
`parser_version`) through migration 002, which may drop and recreate the cache table
(cache data, 01 §4.2).

Rename: `Sessions.Rename(id, name)`: trim; must be one line; ≤200 chars (spec 02 line 57)
else "name too long" / "name must be one line"; empty clears. Malformed id → "bad id".

## G5. Session detail screen (02b sections 1-8, missing)

Route `/s/<sess>` (`02-architecture.md` §5: file without `.jsonl`, URI-encoded). Layout: top bar, main column (summary block, conversation),
right section rail (spec 01 line 39, 02b section 9).

1. **Top bar**: breadcrumb `Sessions › <display name>`; actions: Rename (pencil, inline in
   the header title), Summarize/Update summary (sparkle), Move to Trash (confirm dialog
   "Move this session to the Trash?", buttons Cancel / Move to Trash; on success toast
   "Moved to Trash" and go to `/`).
2. **Header**: display name (H1), sub-line `cwd · branch · started … · last active …`.
3. **Chips row**: 3.1 tag chips with × remove and the "+ tag" input (max 40 chars, comma
   separates, suggestions from `Tags.List`, Enter adds, Backspace on empty input removes
   last); 3.2 project chip opening a **project menu**: search box, "Automatic (from cwd: X)"
   (X = `Detail.derivedProject`, or "none" when empty; checked when `projectManual` is
   false),
   registered + derived projects, "New project…" (in-app prompt), current one checked.
4. **Summary block** (02b section 4, referenced by 03 line 43): shows the `summary`
   insight Markdown (TL;DR line first, bold), "outdated" badge when stale, model + date,
   buttons Regenerate / Delete; collapsible, state in `cc.summary.collapsed`. Without a
   summary: "No summary yet" + Generate button. When a suggestion is pending, a
   **suggestion card** below it: editable title, project, tags (prefilled), reason text,
   buttons Apply / Dismiss → `Insights.ApplySuggestion` / `DismissSuggestion`. The
   `projectKnown=false` case shows "new project" next to the project field.
5. **Conversation**: turns in order. A user message card (Markdown, time). Then the turn's
   assistant messages: Markdown text, thinking collapsed ("Thinking"), tool calls as rows
   `name · hint · ok|error|no result` expandable (Bash shows a terminal block with command,
   stdout, stderr; others show "arguments" JSON collapsed then "result"/"error result",
   long content clipped by the backend with "Show full" on whatever is flagged → arguments
   and results `Sessions.ToolCall`, text and thinking `Sessions.Block`; bounds in
   `02-architecture.md` §4.1),
   sub-agent block (agent type/description, cost, expandable → `Sessions.Subagent`, paged
   like the conversation, rendered with the same components, nested one level). Turn footer: duration, tokens
   (in/out/cached), cost, hot badge. Between entries separated by ≥5 min: an idle separator
   "idle 12m". Compaction entries: a divider "Context compacted" with the summary collapsed.
   Notifications: only **inline-worthy** entries render in the conversation: compaction
   (divider), API errors, and notifications with level `warning` or `error`. Everything else
   (`stop_hook_summary`, `turn_duration`, `informational`, `local_command`, `bridge_status`,
   `away_summary`, `isMeta` user lines, other `system` subtypes) is hidden by default and
   counted in the Events section; a "Show all events" toggle in the conversation header
   (memory only) renders them as one compact grey line each. The backend marks each entry
   `inline: bool`. *(Added after S3.)* Model changes: "Model → X" line.
   Long sessions: entries are fetched in pages of at most 200 (`Sessions.Entries`; a page can
   end early, so the next starts at `from + entries.length` until `total`) and rendered with
   an IntersectionObserver "load more"; the header metrics come from `Sessions.Detail`.
6. Each message has a link icon to `/s/<sess>/m/<uuid>`.
   *(Recorded after S11, deviation from 02b line 65.)* In the panel's "In this session"
   list a plain click scrolls the conversation to that message (loading pages as needed)
   and highlights it; Cmd+click opens the single-message page in a new window. The
   message page stays reachable through the link icon. Reason: keeping the reader in the
   conversation is the more useful default on desktop, where there is no browser tab.
   *(Added after S10, done in S11b.)* Deleting an insight asks first: "Delete the
   <kind>? Generating it again calls the model." (Cancel default).
7. Errors: load error → `Error: <message>` (spec 01 §7.3). Missing file → "Session not found".
8. Keys: 1-9 open rail section N, Esc closes the panel (spec 01 §7.4).

**Section rail sections** (02b section 9; numbering follows subsections 9.2-9.7):
1 Insights (✨), 2 Overview (📊), 3 Tools (🛠), 4 Models & tokens (🧮), 5 In this session (💬),
6 Events (🔔). 9.1 is the rail mechanics already captured in line 55.

## G6. Insights (03 lines 1-22, missing)

- Kinds: `summary` and `learnings` (03 line 29). Effective instruction table = defaults
  overridden by `config.yaml` prompts.
- **Transcript content contract** (01 §4.3): plain text built from the main transcript only:
  `## User (time)` + text; `## Assistant` + text; each tool call as
  `[tool <name>: <hint>]` and its result clipped to 2,000 chars as `[result] …`; no thinking,
  no images (`[image]` marker), no sub-agents, no system prompts. *(Revised after S6.)* The
  cap is in UTF-8 **bytes**, as a conservative proxy for tokens (≈3 bytes per token or
  fewer for English and Vietnamese alike): if the text exceeds **450,000 bytes** keep the
  first 75,000 and the last 375,000 bytes (cut at rune boundaries, then at the nearest line
  break) with `[… N characters omitted …]` between. That stays near or under ~150k tokens,
  inside every model of G2 (smallest context 200k). If the CLI still reports a context
  overflow, the error shown is "This session is too long for the model. Try a model with a
  larger context (insight_model)." (redacted CLI text in the log).
- **Default prompts** (written to `internal/insights/prompts.go`; shown here in short form):
  - summary: "Summarize this Claude Code session for its author. The first line must be
    `TL;DR: ` followed by one sentence. Then sections `## What was done`, `## Outcome`,
    `## Open ends` with short bullets. English. No preamble."
  - learnings: "List the reusable learnings from this session: mistakes and their fixes,
    facts about the codebase or tools, decisions and why. First line `TL;DR: ` + one
    sentence, then `## Learnings` bullets. If none, say so."
  - suggest (appended to the summary prompt only): "Finally, on the last line, write
    `SUGGEST: ` followed by one line of JSON `{"title": …, "project": …, "tags": [...],
    "reason": …}` proposing a short session title, the best project from the list below
    (or a new short name), and up to 6 lowercase tags. Known projects: <≤40 project names>.
    Known tags: <≤60 tags by usage>."
- **First part of suggestion handling** (03 line 23 says "The second part is cleaning"):
  parsing = take the last non-empty line of the model output; if it starts with
  `SUGGEST:` parse the rest as JSON object; on success remove that line from the stored
  content; on parse failure keep the content unchanged and store no suggestion.
  Cleaning then follows 03 line 23 verbatim (title ≤100 chars there; applying accepts
  ≤200, 03 line 39; both kept as written).
- `Create` order of checks: spec 03 line 31. "already generating" lock keyed by
  (session id, kind), held for the call. Timeout 5 minutes. Output = Claude CLI JSON
  `result` field; `model` stored = configured model alias, plus the resolved model id if the
  CLI JSON reports one.
- Applying a title sets the session's **user-set name** (G4 rename rules).
- Every prompt sent starts with the line `<!-- ccviewer-insight -->`. The scanner (G4)
  skips any session whose first user message starts with that line, in case a Claude Code
  version ignores `--no-session-persistence` (risk K2). On first use the runner checks
  `claude --help` for the flags of decision C1 and fails with
  "unsupported Claude Code version: missing <flag>" if one is absent.
- *(Revised after S6.)* Flags: decision C1 (`--safe-mode` and `--system-prompt` replace
  `--setting-sources`/`--settings`). Insight system prompt: "You turn Claude Code session
  transcripts into the exact text format the user message asks for. Output only that text:
  no questions, no preamble, English." The user-message prompt (instructions + transcript)
  stays on stdin.
- *(Added after S6.)* Progress: generation state lives in the backend (the per (session,
  kind) lock already knows it). `Insights.Running(file)` lists running kinds;
  `InsightProgress` events report state changes. Screens call `Running` on mount and
  subscribe to the event, so a generation started before navigating away shows "Running…"
  on return and its result appears when done (decision C6). Cancel = `Insights.Cancel(file,
  kind)` (the page's AbortSignal no longer has to be the only handle).
- *(Added after S6.)* `Insights.Status()` → `{claudeAvailable, problem}` where `problem` is
  the lookup/flag-check error text (redacted) or "". Cached; re-checked on demand when a
  Generate fails with "not found". *(Revised in S7.)* Pages call `Insights.Status` themselves,
  without holding up the screen; `AppInfo.Get()` does not carry it. When false
  the UI disables Generate/Summarize buttons with the problem as tooltip. *(Revised after
  S7, done in S7c.)* Negative results are cached 30 s only, `Status(recheck=true)` forces a
  lookup (window focus, "Check again"), so installing Claude Code needs no restart.
  `Running`/`Cancel` are keyed by session id (no file access); trashing a session cancels
  its generations, and a generation whose file disappeared saves nothing.

## G7. Projects (04 lines 1-30, missing)

- A **registered project**: `{id, name}`; name rules: trimmed, one line, 1-80 chars, no
  control chars; unique case-insensitively. Errors: "project name is empty", "project name
  too long", "project already exists".
- **Derived project** from `cwd`: strip a trailing `/.claude/worktrees/<x>[/…]` or
  `/.worktrees/<x>[/…]` part, then take the last path segment. Empty cwd → no project.
- **Aliases**: case-insensitive names mapping to a registered project. A project's own name
  is implicitly an alias. Renaming adds the old name as an alias.
- **Effective project** (README line 13): manual assignment if set; else the registered
  project whose alias equals the derived name; else the derived name itself (unregistered,
  shown in italic, spec 02 line 63).
- `SetSessionProject(id, name)`: "" → automatic; otherwise find by alias or create, then
  assign. Invalid name → error.
- `Rename(name, newName)`: if `name` is unregistered (derived only) register it first
  (spec 02 line 55). `newName` equal to another project → error "project already exists —
  use Merge". Keeps id and manual assignments (04 line 45).
- `Merge(from, into)`: move manual assignments and aliases (including `from`'s name) to
  `into`, delete `from`. UI: when the rename prompt's new name matches an existing project,
  ask "Merge "X" into "Y"?" (confirm) and call Merge.
- `Delete(name)`: sessions revert to automatic, aliases deleted, insights and tags unchanged
  (01 §4.2). UI: a trash icon next to the pencil on registered project rows, confirm
  "Delete project "X"? Its sessions go back to automatic."
- `Sessions.Detail` carries `project` (effective), `projectManual` (bool: a manual
  assignment exists), `derivedProject` (name derived from cwd, "" if none) and
  `projectKnown`. *(Added after S6; S6b.)* List rows keep `project` and `projectDerived`.
- `Projects.List()` → `[{name, count, registered, id?}]` sorted by count desc then name
  (02 line 51); counts use effective projects.
- `projectKnown` (03 line 29): true if a registered project or a derived name matches
  case-insensitively.

## G8. Open questions file (11, missing entirely)

Resolved by agent 1 here so nothing waits on it:

- Orphaned records after Trash: kept; not shown; no cleanup UI in v1.
- Insight request cancellation: decision C6.
- Non-atomic suggestion apply: made atomic (C8).
- Artifact handler errors returning 400 for DB errors (09 line 45): we return the error text
  and the UI treats any `Get` failure other than `not_found`/`trashed` as "Error: …".
- DNS rebinding / Host header: moot (no HTTP).
- Browsers other than Chrome (10 line 59): the app runs WKWebView; e2e tests run there.
- Wiring the TSX tool into the app (10 line 59): **not wired**; it stays a separate CLI.
- Empty session root: empty list, no message (02 line 65).
- Data in memory when home is unknown (01 line 5): replaced by fatal startup error (B table).

## G9. Artifacts metadata and Trash (09; added in S12)

The capture gives the rules of spec 09 lines 9-47 but not every message or corner. Fills:

- **Messages** not captured: "title is required", "title must be one line", "title is too long
  (limit 200 characters)", "description is too long (limit 2000 characters)", "at most 30
  tags", `tag "<tag>" longer than 40 chars` (the tag cut at 80 chars; a `redact.Safe`).
  Wrong state (09 line 45, 409): "artifact is in Trash" (Update, Trash) and "artifact is not
  in Trash" (Restore, Delete). A Markdown artifact whose file or folder is missing: "artifact
  not found".
- **States:** metadata of a trashed artifact cannot be edited, and only a trashed artifact can
  be deleted permanently. `Get` and `Source` work in both states.
- `Get` of an id that cannot name an artifact answers `state: "not_found"` without touching
  disk or database (the viewer shows 400 and 404 alike, 09 line 85); every other method
  returns "bad id".
- **Ids:** a requested slug that is `new` or `trash` is numbered (`new-2`) like any other
  taken base. The server slug has no leading hyphen (an id cannot start with one). "Original
  name without its extension" removes only the extensions of 09 line 39, so a folder `v1.2`
  keeps its name. Anything in `items/` with the name, also a file or a link, takes the id.
  *(Added after Review 2; goes beyond 09 line 19.)* So does an artifact deleted for good,
  forever: a requested slug or title that had such an id is numbered (`todo-app-2`), since the
  same id would be the same origin and its stored web data (`04-security.md` R12).
- **Markdown title and preview:** fenced code blocks are skipped for the artifact title too.
  The title keeps its Markdown marks (09 line 39 only collapses spaces); the preview strips
  them. Preview title and headings are cut at 200 chars.
- **TSX title** (10 §5; the shared cases are `ccviewer/testdata/tsx-titles.json`, whose
  `title` is what the content alone gives): `@title` in a comment that starts its line; else
  the name of `export default function|class Name`, `export default Name` or
  `export { Name as default }` (not of a wrapper such as `memo(Name)`). A run of capitals
  stays one word ("Q3APIReport" is "Q3 API Report"). The server's last fallbacks are those of
  09 line 39 (original name, "Untitled"), not the CLI's "TSX artifact".
- **Lists:** artifacts newest first (the page sorts anyway), Trash the last moved first, tags
  by count then name. `List` has `itemsDir` and `tsxModules` but no `filesBase` (each artifact
  has its own origin, `AppInfo.ArtifactURLs`); `tsxModules` comes from the vendor manifest
  (S14).

## G10. Artifact import from paths (09 lines 23-39 and 79; added in S13)

Spec 09 describes a multipart upload; here Go reads one chosen path. Messages about the
multipart parts are dropped. Fills and choices:

- **One path:** a directory is a folder upload, a `.zip` file a zip, another file a single
  file; the extension is judged on the name on disk. No path: "Choose a file, folder or zip to
  continue"; several: "Drop one file, one folder or one .zip at a time"; not absolute: "bad
  path". A symlink that *is* the chosen path is followed.
- **Unreadable:** "<name> could not be read", or "The folder could not be read" (09 line 79);
  the cause goes to the log.
- **Folder paths** are relative to the chosen folder: its own name is never part of them. The
  shared-directory step applies to zips only *(revised, G11 item 5)*.
- **Symlinks and special files inside a folder** are never followed: following one would copy
  any file of the machine into an artifact whose script can send it away (R10). They are left
  out and counted in a note *(revised, G11 item 5; zips still refuse them)*.
- **Folder limits:** junk counts towards 2000 files and 200 MiB (09 line 31). The walk also
  ends at 10,000 directories ("too many files (limit 2000)") or 64 levels ("unsafe path in
  upload: …").
- **Zip:** its list of files may take at most 8 MiB to read, else "too many files (limit
  2000)", so that a crafted list cannot exhaust memory before the entries are counted.
  Encrypted entries and names that are not UTF-8 are refused ("could not be read as a zip" /
  "unsafe path in upload: …"). The CRC-32 is checked also when the zip says 0.
- **Same file to the file system:** paths that differ only in Unicode form (NFC/NFD) or case
  are one file on macOS: "duplicate path in upload: <path>", by `Inspect` and `Create`
  *(revised, G11 item 5; writing still refuses a name the file system finds taken)*.
- **Entry file:** it is stored under its lowercase name (`Index.HTML` becomes `index.html`),
  the recorded `entry`, so that it is found on a case-sensitive file system too. Four entries:
  "Found A, B, C and D, using A."
- **Names:** stored byte for byte, composed or decomposed. Server ids are ASCII (09 line 17);
  accented letters keep their base letter *(revised, G11 item 4)*.
- **Inspect** writes nothing. It reads content only for the blank-file check and the TSX
  sources, so a damaged zip entry may only be refused by `Create`. `files` holds the first 60
  paths, the entry always among them; `fileCount` and `size` cover all. `sources` are every
  `.tsx`, `.ts`, `.jsx`, `.js` file when together at most 5 MiB, else none with
  `sourcesOmitted` (a part would make the analysis report present files as missing).
- **Text that is not UTF-8** is stored as it is; `Source` and `sources` replace the bad bytes
  with U+FFFD, as bindings carry UTF-8 only.
- **`Create`** takes `{paths, slug?, title?, description?, tags?}`; the id comes from the slug,
  else the final title, else the original name. `PickFiles(mode)` takes "file" or "folder".
- **TSX title** (G9): names with combining marks are read whole.

## G11. Import safety and Unicode (decided after S13)

1. **Hidden and sensitive files are not imported** (departure from 09 line 35 "Other dotfiles
   are kept"; matches the TSX tool's folder mode, 10 §3.2). Folder and zip imports skip,
   without reading them: any path with a segment that starts with `.` (except `.well-known`),
   any `node_modules` directory, and files named `*.pem`, `*.key`, `*.p12`, `*.pfx`,
   `id_rsa*`, `id_dsa*`, `id_ecdsa*`, `id_ed25519*` and, added after Review 2 (approved by the
   user), `*.p8`, `*.jks`, `*.keystore`, `*.ppk`, `*.kdbx`, `*.env`, `credentials*.json`,
   `client_secret*.json`, `service-account*.json`, `secrets.yaml`, `*.tfstate`, `*.tfvars`,
   `*.sqlite` and, added at the final review (approved by the user, 2026-12-08),
   `*.tfstate.backup`, `*.sqlite3`, `*.sqlite-wal`, `*.sqlite-journal`, `secrets.yml`,
   `serviceAccountKey.json`. The list is of names only, so it does not find every secret. It is
   `internal/artifacts/sensitive.json`, which the TSX tool reads too (G17). Reason: an
   artifact's script can read its own files and send them out (R10), so a project folder's
   `.env` or `.git` must not land there. Skipped files count towards neither limit. `notes` gets
   "Skipped N hidden or
   sensitive files: <up to 5 paths>, …" (Inspect and Create), shown by the create form
   before upload. A single chosen file that is itself hidden or sensitive is refused: "<name>
   looks like a hidden or sensitive file and was not imported".
   *(Filled in S13b.)* Names are matched without regard to case. A directory left out is not
   walked; it counts as one in N and is named with a trailing "/" (a zip's entries under it
   count the same way). The 5 paths shown are the first in byte order; ", …" follows only when
   there are more. Junk stays silent and, in folders, still counts towards the limits. A zip is
   judged by its entries, whatever its own name; its entry-count (2x), size and path checks and
   the symlink refusal still cover what is left out. When everything is left out the error is
   "This folder/zip is empty".
2. Create-form data (S17): `Inspect` returns `title`, `previewHTML`, `mdPreview`, `tsxHead`.
3. **Path grants** (S17): `Inspect`/`Create` take only paths the app handed out in this
   process (picker result or window drop event).
4. **Unicode** (S13b, S16): Go uses `golang.org/x/text/unicode/norm` (already a MyGo
   requirement in `go.sum`, a direct import approved by the user). Artifact tags and session
   tags are NFC before every other rule, and combining marks are kept, so "báo" stays "báo"
   and its NFD form is the same tag. The **server slug** transliterates like the form (NFD,
   marks removed, đ→d) before keeping ASCII letters and digits (departure from 09 line 17 "not
   transliterated"; the "ugly id" the spec warns about is avoided). Search in both lists is
   NFC, lowercase and accent-insensitive on both sides (S16).
   *(Filled in S13b.)* An artifact tag keeps a mark only after the letter, digit or mark it
   belongs to. Session tags an earlier build recorded decomposed are rewritten at every start
   (nothing to do after the first), merging with the composed tag. Artifact tags are not
   rewritten: the earlier rule dropped combining marks, which cannot be recovered, and no
   screen could create them. Project names are not normalized.
5. **Folder import fixes** (S13b): symlinks and special files inside a chosen folder are
   skipped and reported ("Skipped N links or special files"), not refused (G10 revised;
   zips keep refusing symlink entries per 09 line 33). The shared-top-level removal applies
   to zips only, not to folders (the browser reason for it does not exist here); a folder
   whose entry sits only in one subfolder gets the secondary line "Found <sub>/index.html.
   Choose the <sub> folder instead." `Inspect` runs the NFC + case-insensitive duplicate
   check that `Create` runs.
   *(Filled in S13b.)* The secondary line is the part of the error message after a line feed
   (S17 shows it as such). It appears when exactly one directory, at any depth, holds an entry
   file; the entry is named as it is on disk.


## G12. TSX runtime, analysis and vendor bundle (10 §6, §9-§11; added in S14)

- **One traversal:** the browser runtime, the analysis and (S20) the tool all call `walk()` of
  `tools/tsx-artifact/analyze.ts`: sucrase with the browser's options (imports become
  `require`), imports found with sucrase's tokenizer, one resolution order. Only a literal
  string is an import. `.ts` files compile without JSX; `.jsx`/`.js` without TypeScript.
- **Problem kinds:** an import of a non-script resource (CSS, image, JSON, …) that no
  extension resolves is `unsupported-import`. `import.meta` is `syntax`. A URL or an absolute
  path is a package that is not vendored. Hint and message texts are ours (not captured).
- **Not found by the analysis:** what sucrase accepts and the engine refuses, such as a
  top-level `await` or a name declared twice; the page shows "Syntax error" for it.
- **Overlay titles:** `syntax` "Syntax error"; `unsupported-import` "Missing package";
  `unresolved` and `outside` "Failed to start". The first problem or error is the one shown.
  `data-ready` is "error" if the overlay came before the page was ready, and an error after
  that leaves "1".
- **React:** `vendor/react.js` is the four React packages in one file; the import map points all
  four names at it, and the libraries import them by name.
- **Tailwind:** candidates are every token of every source file the entry reaches, then the
  class names that appear in the document.
- **Bundle:** `manifest.json` lists `modules`, `versions` and `files` (name, size, SHA-256,
  sorted by name; `wrapper.html` is one of them). `hash` = first 12 hex of SHA-256 over
  "name\nsha256\n" of each file. `wrapper.html` has the placeholders `__ART_TITLE__`,
  `__ART_ENTRY__`, `__ART_TAILWIND__` (`on`/`off`) and refers to files as `./vendor/…`.
  Whoever fills it (S15, S20) replaces placeholders and prefix in one pass, HTML-escapes the
  values and percent-encodes the entry segment by segment.

## G13. Artifact scheme and artifact window (added in S15)

- **Vendor files:** the handler serves the `.js` files of the manifest and `manifest.json`;
  `wrapper.html`, though listed, is 404 (it is a template, never a page of its own).
- **Artifact window:** `Artifacts.OpenWindow(id)` opens artifacts in use and in Trash (both are
  served); "bad id" and "artifact not found" otherwise. Its title is "<stored title> — Artifact"
  as it was when the window opened (a later rename does not change it); the page's `<title>` is
  ignored (R5).
- **Origin key:** a stored value that is not 32 bytes stops the start with "origin key: the
  stored value is damaged". It is not replaced silently, since that would move every artifact to
  a new origin; deleting the `app_settings` row makes a new one.

## G14. Artifacts list, edit drawer and Trash (09 lines 57-69; added in S16)

- **Wording not captured:** the empty state reads "An artifact is a folder with an index.html or
  index.md."; the drawer's read-only rows are labelled Folder, File and Created; the layout
  toggle is Grid / List. "N artifact(s)" is read as a plural: "1 artifact", "2 artifacts".
- **Card menu:** "Open in new tab" reads "Open in new window" (decision B, as S18's toolbar).
  The toast "Artifact file server is not running" is dropped with the file server (decision B).
- **Tag row:** at most 10 chips, in the order of the counts; the selected ones are kept first
  when the 10 do not suffice.
- **Drop on the empty list:** the page keeps the dropped paths and goes to `/artifacts/new`;
  the create form (S17) takes them (`takeDrop`).
- **Search in the address:** WebKit refuses more than 100 history writes in 10 s, so the
  router writes a `replace` at most every 150 ms; the screen follows every change at once.
- **Escape never discards** *(Final review; approved by the user, 2026-12-08; departure from 09
  line 65, where overlays close on Escape)*: in the edit drawer and in the viewer's edit popover
  (G16), Escape does exactly what a click on the backdrop does. With unsaved changes it shows
  "Unsaved changes. Save or Cancel." and the form stays; without, it closes. Cancel still
  discards. While the tag suggestions are open, Escape closes them first, as before.
- **A tag typed but not confirmed is saved** *(Final review; approved by the user, 2026-12-08;
  09 line 65 names only Enter and the comma)*: "Save changes", the popover's "Save" and "Create
  artifact" take what the tag input holds along with the tags, normalized and limited as Enter
  would (`withDraft` in `src/lib/artifactEdit.ts`). It also counts as an unsaved change, so
  Escape and the backdrop do not discard it. When it cannot be a tag, nothing is saved and a
  toast says why: "At most 30 tags", or, for a text without a letter or digit, `tag "<text>" has
  no letters or digits` (our wording: there was none; Enter and the comma still drop such a text
  silently). Over 40 characters cannot happen: the input holds no more. A tag already chosen is
  not added again. The save button keeps the focus in the input, so that the closing list of
  suggestions does not move it before the click is made. Session tags (`+ tag`) have no save
  step and are unchanged.


## G15. Create form (09 lines 71-83; added in S17)

- **Title (`Inspect`):** the file name that stands in for a missing title is the name of what
  was chosen (file, folder or zip) without its extension. Markdown has none (09 line 73 names
  none): the form asks. "A folder or zip that contains only index.tsx" is read literally: when
  it holds that one component and nothing else, the title is empty even if the file names
  itself.
- **Previews:** the HTML preview is a page of 1280 by 800 scaled to the pane, as on a card; it
  cannot be clicked or scrolled, so that a drop on it reaches the app's page and nothing in it
  can be followed.
- **Path grants (G11 item 3):** a grant is the cleaned path together with where it led, every
  symlink followed, when it was handed out. `Inspect` and `Create` answer "bad path" when it
  leads elsewhere by then (a link turned, a file or a parent folder become a link). New content
  at the same place is accepted, as editors save by renaming. A path that is gone is let
  through, so that the answer is "<name> could not be read". Grants last as long as the process
  and are not per window. The check is made before the import opens the path, not as it opens
  it: whoever can swap a link in between can write the user's files.
- **Wording not captured:** the hints of the idle drop zone; "Reading…" while a choice is
  looked at; the error state's buttons to choose again are "Choose file" and "Choose folder";
  "N file(s)" is a plural ("1 file", "2 files"), as in G14.
- **Errors of `Create`** (09 line 83, without HTTP statuses): the size and count limits get
  "Try a smaller or simpler upload."; a refusal the app words itself gets no second line; any
  other error gets "The server could not store the upload. See the server log.". "Could not
  reach the viewer" is dropped with the server (decision B). The selection is kept after every
  error.
- **Import warnings:** an import of a file that is not a script, such as `./data.json`, reads
  "Not found in this folder or zip:" (the analyzer does not read such files). Syntax errors
  have no warning.
- **Cancel** while uploading cancels the call; leaving the page another way lets it finish.
- **Bundle and R7** (user's choice, 2026-12-08): the form checks imports with
  `tools/tsx-artifact/analyze.ts`, so sucrase is part of the app's bundle, and one of its files
  holds `eval(` in a string: the method its react-hot-loader transform writes into classes. The
  analyzer never turns that transform on. `ccviewer/frontend/build.ts` empties exactly that
  string while it bundles `node_modules/sucrase/dist/esm/transformers/RootTransformer.js`; the
  file on disk stays. The build fails unless that file is bundled once and holds that string
  once (`build.test.ts`), so an update of sucrase, or the form dropping the analyzer, has to be
  looked at. The R7 scan of the bundle was left as strict as before. Rejected: an exception in
  the scan; a second analyzer in Go; no warnings.
- **Bundle scan** *(Final review)*: the grep of the Makefile is now
  `ccviewer/frontend/scan.ts`, with the string-to-code patterns of `security.test.ts` (R7). The
  grep looked for `new Function(`, which the minifier writes as `Function(`, and for no timer.
  No exemption was added.

## G16. Viewer (09 lines 85-93; added in S18)

- **`Artifacts.OpenWindow(id, relPath?)`:** the path is a decoded, "/"-separated path below the
  artifact, never a URL. Go cleans it, opens it through `os.Root` as the scheme does, and answers
  "bad path" for anything that is not a regular file of that artifact: a missing file too, so a
  dead link shows a toast, not an empty window. A trailing "/" stands for `index.html`. The query
  and fragment of a Markdown link are dropped.
- **"View source"** (TSX) opens the entry file in the artifact window, where it shows as text
  (09 line 53). "Open in new tab" reads "Open in new window" (G14).
- **The "tried to open" bar (R13), as observed in WKWebView:** `blockedURI` of the violation is
  the **origin only** (`https://host`), without path or query, for a link, a script and a long
  address alike. So the bar shows, and "Open site in browser" opens, the site's root, not the page the
  link named. The full address reaches the app only in the artifact window ("Open in new
  window"), whose confirmation shows it (R13, second part). A `mailto:` link is reported as
  "mailto" and shows no bar. "Source is the viewer frame" holds by construction: the app's page
  has that one frame while the bar can show, and a policy violation of the page's `frame-src` can
  only be that frame's. The bar goes with Open site in browser, Dismiss and Reload.
  *(Final review.)* "Open site in browser" waits 1 s after the bar appears or its address changes
  (R13).
  *(Final review; approved by the user, 2026-12-08.)* The button was "Open in browser"; the new
  name says that it opens the site, not the link, and the bar has the hint `For the exact link,
  use "Open in new window" and click it there.`
- **Width of the frame:** kept in memory for as long as the app's page is, across artifacts.
- **Back:** the address of the list as it was last shown in this window, else `/artifacts`.
- **Details:** rows Created, Type ("HTML · index.html"), Size ("0.8 KB · 1 file") and Path (of
  the entry file, as "Copy path" copies it). They open on hover or focus and a click keeps them
  open until another click, Esc or a click elsewhere.
- **Edit popover:** the three fields, Cancel and Save.
- **Contents:** at the end of the page the last heading is the current one, as the headings
  below it cannot reach the top. A narrow window is 900 px or less, as elsewhere.
- **Wording not captured:** "This document is too long to show whole: only its start is shown."
  (`Source.truncated`); "Show contents" / "Hide contents"; "Details"; "Back to Artifacts" on the
  back arrow.

## G17. TSX packaging tool (10; added in S20)

- **Only its own files are replaced** (stricter than 10 §4.1, which recognizes a previous
  output "through its marker files" and does not say which). An output folder carries
  `vendor/tsx-artifact.json`: each file written with its SHA-256. It is replaced only if it
  holds nothing but those files, unchanged (deleted ones do not matter); an added file or
  folder, or a changed file is a refusal. The old folder is checked
  again after it is moved aside, and removed file by file, never recursively.
  **`.DS_Store`** *(Final review; approved by the user, 2026-12-08)*: a regular file of exactly
  that name, in the output folder or in a folder of the list, does not block the replacement (a
  link, a folder, or one inside a folder the tool did not make does). The files found by the
  second check are copied, byte for byte, into the staged folder before it is renamed into
  place; the originals are removed with the old folder, only after that. So a failure or a kill
  at any point leaves them in the old output (back in place, or in `.tsx-artifact-staging-*/old`).
  One that appears in the old folder after the check stays there, with a warning. **If the new
  output has no folder for one, nothing is replaced** (the message names the file; the user
  deletes it): it is neither dropped nor put elsewhere, and no folder is made for it. Not in the
  list and not in the zip. Only its content is carried, not its dates or extended attributes. A
  folder with `.DS_Store` files but no list is still not an output of this tool. The zip's
  comment holds the SHA-256 of what precedes its end record; an existing `<out>.zip` that is
  not such a zip, unchanged, is a refusal too (10 §4.1 names only non-regular targets and
  source files). The list is in `vendor/`, so an upload of the folder takes it along; it is
  not in the zip.
- **Atomic:** folder and zip are written into a staging folder next to the output and renamed
  into place. Replacing an existing folder takes two renames (no swap call in Bun): killed
  between them, the old output is in `.tsx-artifact-staging-*/old`. Folder and zip are each
  complete or unchanged, not both as one.
- **Vendor folder:** every file of the bundle's manifest, `wrapper.html` included, and
  `manifest.json`, each checked against it. `index.html` is `wrapper.html` filled in one pass.
- **Exit status:** also an I/O failure is 2; 1 stays what `--check` says.
- **Arguments:** the word after an option is its value unless it starts with `-` (then
  `--out=-x`); a repeated option takes the last value; `--zip=x` is a usage error.
- **Input:** "5 MB" and "50 MB" are MiB. The extension of a file input must be lowercase, as
  the page compiles by it. A file over 16 levels is refused, not left out. Dot names,
  `node_modules` (in any case, see below) and `__MACOSX` are left out by name, without being
  opened or followed, so a symlink with such a name is ignored. In single-file mode a symlink
  or special file on the way to an import is refused.
- **Paths:** as the server, duplicates also differ only in Unicode form (G10); a root
  `index.html` or `vendor`, file or folder, in any case, is refused.
- **Output texts** not captured: "Artifact folder:", "Title:", "Vendor: N files, SIZE
  (vendor/)", "Total: N files, SIZE", "Zip: PATH (SIZE)", "bare imports: none". The final hint
  is the captured sentence, also after `--zip`. Warnings go to standard error.
- **Sensitive files** *(Final review; approved by the user, 2026-12-08; departure from 10 §3.2,
  which copies the whole folder but dot names, `node_modules` and `__MACOSX`)*: the tool leaves
  out the files the app's import leaves out (G11 item 1), in folder mode, so in the zip too.
  **One list:** `ccviewer/internal/artifacts/sensitive.json`, which Go embeds (parsed at first
  use) and `paths.ts` imports; its patterns are lowercase with no special character but `*`
  (tested on both sides). As in the app, the names are of files only, case does not count, and
  `node_modules` folders are left out in any case. Such a file is not opened and counts towards
  no limit; a **link or special file** with such a name is still refused (10 §3), unlike a dot
  name. The tool still does not copy `.well-known`, which the app keeps.
  **Named:** the report and `--check` print "skipped (hidden or sensitive): <path>" for every one
  (also dot names and `node_modules`; not `.DS_Store` and `__MACOSX`, which the app drops
  silently too).
  **Refused:** an import that leads to a file left out (by any of these rules), in either mode,
  and a single input file that is one, as the app refuses it: exit status 2, also with
  `--check`, nothing written. A later candidate of the import is not taken in its place.
  Single-file mode reads only what is imported, so it leaves nothing else out.
  An output written before this change may hold such files: the next build replaces the folder,
  and the zip only with `--zip`.

