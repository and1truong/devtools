# Risks

| # | Risk | Likelihood / impact | Mitigation |
|---|---|---|---|
| K1 | A MyGo change or a WKWebView quirk lets an iframe or a navigated page reach the bridge. | low / critical | Rules R1-R9; early real-webview isolation proof with a positive control right after the shell (S7b, pipeline stops if red), full test in S19; Opus Review 2 checks R1-R9; pin MyGo v0.11.1; re-run S7b and S19 on every MyGo upgrade and on each new OS. |
| K2 | Claude Code CLI flags change (`--no-session-persistence`, `--tools ""`, `--settings`), or a run writes a transcript into `~/.claude/projects` anyway. | medium / medium | Runner checks `claude --version` and `--help` once and reports "unsupported Claude Code version" with the missing flag; scanner ignores sessions whose first user message carries our marker `<!-- ccviewer-insight -->` (added at the top of every prompt). |
| K3 | The user's CLAUDE.md, hooks, skills or MCP servers shape or break insight output (e.g. global rules turning a summary into a question). | medium / medium | `--safe-mode`, `--system-prompt`, `--strict-mcp-config`, `--tools ""`, cwd = empty temp dir; TL;DR/SUGGEST parsing tolerant (missing TL;DR → empty tldr, missing SUGGEST → no suggestion); smoke call in S6b. |
| K4 | Very large transcripts (100+ MB, multi-MB lines) make the list or detail slow or use too much memory. | medium / medium | Streaming parser, summary cache, paged `Entries`, clipped tool results, 64 MiB line cap, worker pool. |
| K5 | The JSONL format is undocumented and changes. | high / medium | Parser ignores unknown types, counts bad lines, `parser_version` in the cache invalidates old summaries; fixtures cover every type used. |
| K6 | Price table goes stale. | high / low | Data file; unknown models flagged with "≥"; recorded `cost-state` used when higher. |
| K7 | WebView2 (Windows) and WebKitGTK (Linux) differ: custom-scheme iframes need WebView2 ≥127; Linux has no frame info; same-site `*.localhost` on Windows. | medium (later) / high | Origins in one Go function; e2e isolation test must pass on each OS before shipping there; upgrade to MyGo 1.0 stable first for Linux. |
| K8 | MyGo 0.11.1 is superseded by 1.0 soon; 0.x may get no fixes. | high / low | Webview APIs used are stable in 1.0 (native UI is what changed); upgrade is a planned task, not a rewrite. |
| K9 | `recharts`/`lucide-react` bundles are large (MBs) and slow first TSX render. | medium / low | Vendor files are immutable-cached by the webview; lazy per-package files, loaded only when imported. |
| K10 | In-browser sucrase output differs from what the spec's original compiler produced, so some author code breaks. | medium / low | Same analyzer in CLI, form and runtime; fixtures in S20; author rules documented. |
| K11 | Artifacts share one origin and can read each other's files and localStorage. | certain / low | Documented trade-off (spec has the same); probe P12 asserts it so a change is noticed. |
| K12 | Without HTTP there is no "shareable link"; users used to the web app lose it. | certain / low | Cmd+click opens a new window; routes still survive reload. |
| K13 | OS trash as default departs from spec's `~/.Trash` naming. | certain / low | Spec behavior kept behind `trash_dir`; OS trash adds Put Back and works cross-platform. |
| K14 | SQLite via modernc adds ~10 MB to the binary and transitive modules to approve. | certain / low | Accepted for reliability; alternative (JSON files) noted in decisions. |
| K15 | E2E tests need a logged-in macOS GUI session and take minutes. | certain / low | Only in S7b (one ~1 min run), S15 (spike re-run), S19, S20, S21 and isolation-touching review fixes; `CCV_E2E=1` gate; skipped otherwise. |
| K16 | Spec gaps were filled by agent 1 and may not match the original product. | certain / medium | Every fill is labelled in `03-gap-decisions.md`; easy to revise per item. |
