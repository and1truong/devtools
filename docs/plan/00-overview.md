# CC Viewer: implementation plan (index)

Desktop rebuild of the "cc session viewer" with MyGo v0.11.1. macOS first; Windows and
Linux later. No web server, no TCP listener, no deployment.

| File | Content |
|---|---|
| `01-decisions.vi.md` | Decisions list with reasons (Vietnamese, for the user's review), incl. HTTP → desktop mapping |
| `02-architecture.md` | Layout, startup, storage and schema, bound services (API mapping), frontend, TSX, portability |
| `03-gap-decisions.md` | Fills for the parts of the spec missing from the capture (each labelled "gap decision") |
| `04-security.md` | MyGo trust model as verified in source, artifact isolation rules R1-R14, isolation tests, Bun handling |
| `05-dependencies.md` | Every third-party dependency, source and reason (approve before S1) |
| `06-slices.md` | Ordered slices S1-S7, S7b, S8-S21 (goal, files, spec sections, acceptance, commit subject) and the three Opus reviews |
| `07-tests.md` | **Tests**: what runs at which step and why, exact command per slice |
| `08-risks.md` | Risks and mitigations |

Spec transcription (verbatim, separate from decisions): `docs/spec/` (index in
`docs/spec/README.md`).

Scope: platform (as desktop), sessions list, session detail, insights, projects/tags,
artifacts, TSX artifact tool. Not built: Budget, Prompt library, Tracker, Jira, and the
open-questions module (resolved in `03-gap-decisions.md` G8).

Precedence when documents disagree: user instructions > `01-decisions.vi.md` >
`04-security.md` > `03-gap-decisions.md` > `02-architecture.md` > `06-slices.md` > `docs/spec/`.

Pipeline (Sonnet high per slice, one commit each): S1-S6 → Opus (high) Review 1 → Sonnet
fixes → S6b (S5/S6 follow-ups, one real smoke call) → S7 → S7b early real-webview isolation proof (pipeline stops if red) → S7c (security and
insights follow-ups) → S8-S11 → S11b (session UI follow-ups) → S12, S13 → S14, S15 → S13b (import safety, Unicode;
golang.org/x/text approved, lands before S17) →
Opus Review 2 → Sonnet fixes → S16-S21 → Opus final review → Sonnet fixes, one commit per
finding → the full suite once → the user's manual checklist on the release build.
