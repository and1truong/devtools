# devtools

## CC Viewer

Desktop viewer for Claude Code sessions and artifacts, built with
[MyGo](https://github.com/egoist/mygo) v0.11.1. Version 0.1.0, macOS first. No web server and
no TCP listener. Plan: `docs/plan/00-overview.md`. The packages that do not depend on the desktop
framework (transcripts, sessions, projects, insights, artifacts, the artifact handler, the
store) live in the Go module `core/`, which `ccviewer/` imports; `ccweb/` (plan:
`docs/ccweb/`) is to use it too.

- **Sessions:** the list and conversations of the Claude Code transcripts on this machine, with
  cost, tools, models and sub-agents; names, projects and tags; moving a session to the Trash.
  Transcripts are only read, apart from that move.
- **Insights:** summaries and learnings, made on request by the `claude` CLI of this machine.
- **Artifacts:** keep HTML, Markdown and TSX pages (a file, folder or zip) and view them, each
  on its own origin, away from the app's data.

### Requirements

- Go 1.27.4 or later
- Bun 1.4.6 or later (build and test time only; the built app does not need it)
- Xcode command line tools (`codesign`, disk images)
- Optional, for insights: the Claude Code CLI, signed in, recent enough to know `--safe-mode`
  and `--system-prompt` (developed against 2.1.334). The app works without it.

Dependencies are listed in `docs/plan/05-dependencies.md`.

### Build

```sh
make deps     # install npm packages (frozen lockfile) and download Go modules
make release  # the app to use: TSX vendor bundle, frontend, TypeScript client, package
```

The result is in `ccviewer/build/darwin-<arch>/`: `CC Viewer.app` and
`cc-viewer-0.1.0-<arch>.dmg`. The app is signed ad hoc and not notarized, so it is meant for
the Mac that built it.

`make release` builds without the web inspector and without anything of the test build, and
keeps `GOFLAGS`, `MYGO_INSPECTOR`, `MYGO_AUTOMATION` and `MYGO_LDFLAGS` of your shell out of
it. `make build` is the same package step with your environment as it is.

### Run

```sh
open "ccviewer/build/darwin-arm64/CC Viewer.app"
```

This uses your real data: the transcripts under `~/.claude/projects` and the app's own data
directory (below). To try the app on invented data instead:

```sh
make run-sandbox   # alias: make dev
```

It builds a test app (with the automation plugin) and runs it on a fresh temporary directory
with copies of the synthetic sessions. Do not use `mygo dev`: it runs on the real data.

### Data locations

| What | Default (macOS) | Variable | `config.yaml` key |
|---|---|---|---|
| Data directory | `~/Library/Application Support/CC Viewer` | `CCV_DATA_DIR` | |
| Transcripts (read) | `~/.claude/projects` | `CC_SESSIONS_DIR` | `sessions_dir` |
| Database | `<data>/ccviewer.sqlite` | `CC_VIEWER_DB` | |
| Artifacts | `<data>/artifacts` | `CC_ARTIFACTS_DIR` | |
| Trashed sessions | the macOS Trash | `CC_TRASH_DIR` | `trash_dir` |
| Config file | `<data>/config.yaml` | `CCV_CONFIG` | |
| Logs | `~/Library/Logs/CC Viewer` (`<data>/logs` with `CCV_DATA_DIR`) | | |

The database holds names, projects, tags, insights, artifact metadata and the secret from
which artifact origins are made: back it up together with the artifacts directory. A trashed
artifact stays on disk until you delete it from the app's Trash. The webview keeps the storage
of pages (`localStorage` and the like) where macOS puts it for the app, under
`~/Library/WebKit`; with `CCV_DATA_DIR` set it stays in memory and is gone when the app quits.

### Configuration

All of `config.yaml` is optional; a missing file means defaults. An unknown key, a YAML error
or a relative path stops the app at start with a message.

```yaml
sessions_dir: ~/.claude/projects
# trash_dir: ~/ccviewer-trash    # a folder to move sessions to, instead of the macOS Trash
insight_model: haiku             # or CC_INSIGHT_MODEL
# claude_path: /path/to/claude   # or CCV_CLAUDE_PATH; found automatically when unset
prompts:
  summary: ""                    # empty keeps the built-in instruction
  learnings: ""
  suggest: ""
```

An environment variable wins over the file, except that `claude_path` wins over
`CCV_CLAUDE_PATH`. `CCV_DATA_DIR` must be an absolute path; the other paths may also start
with `~/`. An app opened from the Finder does not get the variables of your shell.

Generating an insight sends the session's text to the model through your `claude` CLI and
counts against your account. Nothing is generated without a click.

### TSX artifact tool

Packs an `index.tsx` file or folder into a self-contained HTML artifact that carries its own
libraries. Its options, the imports it allows and what it copies are in
[`tools/tsx-artifact/README.md`](tools/tsx-artifact/README.md).

```sh
make vendor    # once, and again after a library changes
tools/tsx-artifact/make-artifact <index.tsx | folder>
```

The app also takes a `.tsx` or `.jsx` file directly.

### Test

While editing, run only the checks for what you changed (`docs/plan/07-tests.md`, which names
the test files and packages).

```sh
make vendor      # the TSX vendor bundle the app embeds (build and test-go run it)
make vet         # gofmt and go vet, in core, ccviewer and ccweb
make typecheck   # tsc --noEmit
make generate    # regenerate ccviewer/frontend/src/mygo.ts after a bound Go signature changes
make test-core   # Go unit tests of the shared core module
make test-go     # Go unit tests: core, then ccviewer
make test-ts     # TypeScript unit tests
make e2e-spike   # artifact isolation in the real webview; opens windows
make e2e         # every real-webview test; slow, opens windows
make test-all    # vet, typecheck, test-go, test-ts and e2e
```

The tests use temporary directories and a fake `claude`. The one exception is
`make smoke-claude`, which makes a real Haiku call on an invented session. What only a person
can check on the release build is in `docs/manual-checklist.md` (in Vietnamese).

### Known limitations

- **Artifacts have network access.** An artifact's scripts can fetch from and send to the web,
  as a web page can. They cannot reach the app, your transcripts, other files on the machine or
  read other artifacts' responses, but they can send out their own files and what they store.
  Import only what you would open in a browser. Protection between artifacts rests on each
  one's address being secret, and a server an artifact calls can learn that artifact's address
  (`docs/plan/04-security.md` R10, R12).
- **An artifact's dialogs look like the app's own.** `alert`, `confirm` and `prompt` of an
  artifact appear as a native sheet on the app's window, without saying who asks. A hostile
  artifact could ask for a password or token that way (what you type goes to the artifact, which
  has network access), or lock the window by asking in a loop. Never type a secret into such a
  sheet. Kept because the artifacts are internal; to be revisited before importing artifacts
  from outsiders (R4). Reasoned from MyGo's source, not reproduced.
- **A plain link in the viewer offers only the site's front page.** The webview reports just
  the origin of what it refused, so the "This artifact tried to open" bar and its "Open site in
  browser" get `https://host/`, without path or query. For the exact link, use "Open in new
  window" and click it there: that shows and opens the full address, as the bar's hint says. A
  `mailto:` link shows no bar in the viewer (R13).
- **The bar's "Open site in browser" waits one second** after the bar appears or its address
  changes; "Dismiss" does not. The artifact decides when the bar changes, so this keeps it
  from swapping the address as you go to click. A change you did not notice, made longer
  before your click than that, still opens: read the address just before clicking (R13).
- **A download link to the artifact's own file does nothing,** without a message. An artifact
  has to `fetch` the file and offer a `blob:` link (R11).
- **The import skip list is by name only.** Hidden files, `node_modules` and files named like
  keys or credentials are left out of a folder or zip, but a secret under another name is
  imported (`docs/plan/03-gap-decisions.md` G11). The TSX tool leaves out the same files
  (G17), so the same holds for what it writes: look at the folder before packaging it.
- **Windows and Linux are untested.** The app has only been run on macOS (Apple silicon).
- Not built: budget, prompt library, tracker and Jira.
