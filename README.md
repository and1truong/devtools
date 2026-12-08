# devtools

## CC Viewer

Desktop viewer for Claude Code sessions and artifacts, built with
[MyGo](https://github.com/egoist/mygo) v0.11.1. macOS first. No web server and no TCP
listener. Plan: `docs/plan/00-overview.md`.

At this stage the app is a scaffold: one window that shows "CC Viewer".

### Requirements

- Go 1.27.4 or later
- Bun 1.4.6 or later (build and test time only; the built app does not need it)
- Xcode command line tools (`codesign`, disk images)

### Build

```sh
make deps    # install npm packages (frozen lockfile) and download Go modules
make build   # build the TSX vendor bundle and the frontend, then package the app
```

The result is in `ccviewer/build/darwin-<arch>/`: `CC Viewer.app` and a `.dmg`. The app is
signed ad hoc, so it runs on the Mac that built it.

### Run

```sh
open "ccviewer/build/darwin-arm64/CC Viewer.app"
```

### Test

While editing, run only the checks for what you changed (`docs/plan/07-tests.md`).

```sh
make vendor      # the TSX vendor bundle the app embeds (build and test-go run it)
make vet         # gofmt and go vet
make typecheck   # tsc --noEmit
make generate    # regenerate ccviewer/frontend/src/mygo.ts after a bound Go signature changes
make test-go     # Go unit tests
make test-ts     # TypeScript unit tests
make test-all    # everything, including the slow real-webview tests
```

`test-ts`, `e2e` and `test-all` need tests that later slices add; until then they fail
because there is nothing to run.
