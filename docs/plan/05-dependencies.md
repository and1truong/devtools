# Third-party dependencies (for approval before implementation)

Nothing outside this list may be added. An implementer who needs something else stops and
asks. Exact versions are pinned in `ccviewer/go.mod`/`go.sum` and `bun.lock`; the slice that
first installs a dependency lists the resolved versions (`go list -m all`,
`bun pm ls --all`) in its commit message body.

## Already on the machine (not downloaded)

| Tool | Version | Use |
|---|---|---|
| Go | 1.27.4 (`/opt/homebrew/bin/go`) | build, tests |
| Bun | 1.4.6 (`~/.bun/bin/bun`) | install npm packages, bundle frontend/vendor, TS tests, run the TSX CLI |
| Claude Code CLI | 2.1.334 | insights at run time (optional; app works without it) |
| Xcode command line tools / macOS SDK | system | `mygo build` (codesign, .app/.dmg) |

## Go modules (source: proxy.golang.org, checksums via sum.golang.org)

| Module | Version | Why |
|---|---|---|
| `github.com/egoist/mygo` | **v0.11.1** (already in the module cache, used during planning) | the desktop framework: windows, webview, bindings, custom scheme, dialogs, trash, clipboard; its `cmd/mygo` CLI as a `go tool`; its `plugins/automation` package for e2e builds only (same module, no extra download) |
| MyGo's own requirements (from its go.mod) | purego v0.11.1, go-text/typesetting v0.3.5, hajimehoshi/go-mp3 v0.3.4, jfreymuth/oggvorbis v1.0.6, mewkiz/flac v1.0.14, tphakala/go-aac v0.7.1, go.digitalxero.dev/rpm v0.3.4, golang.org/x/{image v0.46.0, net v0.59.0, text v0.43.0, crypto v0.57.0, sys v0.48.0}; indirect: ProtonMail/go-crypto v1.4.1, cloudflare/circl v1.6.2, icza/bitio v1.1.0, klauspost/compress v1.18.6, mewkiz/pkg, mewpkg/term, tphakala/simd v1.11.0, ulikunitz/xz v0.5.15, jfreymuth/vorbis | pulled by MyGo; most are only linked if used (audio/rpm are not) |
| `modernc.org/sqlite` | latest v1.x at slice S2 | SQLite in pure Go (no cgo), decision A10 |
| its requirements | modernc.org/{libc, mathutil, memory}, github.com/dustin/go-humanize, github.com/google/uuid, github.com/mattn/go-isatty, github.com/ncruces/go-strftime, github.com/remyoudompheng/bigfft, golang.org/x/{sys, exp} | pulled by modernc.org/sqlite |
| `golang.org/x/text` (direct import in S13b, **pending the user's approval**) | v0.43.0, already required by MyGo and in `go.sum`; no download | `unicode/norm` for NFC tags and transliterated slugs (G11) |
| `go.yaml.in/yaml/v3` | v3.0.4 | strict parsing of `config.yaml` (decision A11); no transitive deps |

Everything else is the Go standard library (`archive/zip`, `compress/flate`, `os.Root`,
`crypto/sha256`, `encoding/json`, `os/exec`). No Unicode normalization package is needed in
Go: server slugs are ASCII-only (spec 09 line 17); the browser-side slug uses JS
`String.prototype.normalize`.

## npm packages (source: registry.npmjs.org via `bun install`, integrity hashes in bun.lock)

Build/dev time only. Nothing is fetched at run time; bundles are embedded in the binary.

| Package | Version range pinned in S1 | Why |
|---|---|---|
| `mygo-runtime` | 0.11.1 (must equal the Go module version) | client runtime the generated `src/mygo.ts` imports |
| `react`, `react-dom` | latest 19.x | app UI (A9) and the TSX vendor bundle (spec 10 §11) |
| `lucide-react` | latest | TSX vendor bundle (spec 10 §9.1) |
| `recharts` | latest 3.x | TSX vendor bundle (spec 10 §9.1); brings its own deps (e.g. `victory-vendor`/d3 modules, `@reduxjs/toolkit`, `react-redux`, `immer`, `reselect`, `es-toolkit`, `decimal.js-light`, `eventemitter3`, `clsx`, `tiny-invariant`, `use-sync-external-store`) |
| `sucrase` | latest 3.x | TS/JSX → JS in the browser and in the CLI analyzer (one compiler everywhere, spec 10 §6); deps: `commander`, `glob`, `lines-and-columns`, `mz`, `pirates`, `ts-interface-checker` (CLI parts not bundled) |
| `tailwindcss` | latest 4.x | in-browser `compile()` with the default stylesheet (spec 10 §9.4) |
| `typescript` (dev) | latest stable | `tsc --noEmit` typecheck |
| `@types/react`, `@types/react-dom`, `@types/bun` (dev) | matching | types for typecheck and `bun test` |

Not used (considered and rejected): Vite, mygo-cli npm, any UI kit, any Markdown library,
happy-dom/jsdom, Playwright/Chrome (e2e uses MyGo's automation plugin and the app's own
webview).

## Notes for the approver

- Policy: `go get`/`bun add` only for the names above; versions are the latest at the time
  of the slice within the given range; implementers record the exact resolved versions.
- The company "internal registry" of spec 10 line 55 is replaced by the public npm
  registry; TLS settings are untouched.

## Resolved in S1: transitive entries not named above

"Only approved modules" means: every `require` in `ccviewer/go.mod` is named above, and
anything else in `go list -m all` is there only because an approved module requires it.

- Go module graph only, not required by `go.mod` and not linked into the app:
  `github.com/bwesterb/go-ristretto` (via circl), `golang.org/x/term` (via x/crypto, x/net),
  `golang.org/x/{mod,sync,tools}` (via x/text), and `github.com/stretchr/testify`,
  `github.com/davecgh/go-spew`, `github.com/pmezard/go-difflib`, `gopkg.in/yaml.v3` (test
  dependencies of `go.digitalxero.dev/rpm`, which the `mygo` tool imports).
- npm: `recharts` has the peer dependency `react-is`; `sucrase` 3.35.1 uses `tinyglobby`
  (not `glob`); `typescript` 7 ships its compiler as a per-platform package
  (`@typescript/typescript-<os>-<arch>`).

## Resolved in S2

- `modernc.org/sqlite` v1.64.0 (latest v1.x), `go.yaml.in/yaml/v3` v3.0.4. SQLite requires
  `golang.org/x/sys` v0.49.0, which replaces MyGo's v0.48.0.
- Go module graph only, not required by `go.mod` and not linked into the app:
  `gopkg.in/check.v1` (test dependency of the YAML module, so it is not literally free of
  transitive entries), `github.com/google/pprof`, `github.com/hashicorp/golang-lru/v2`,
  `modernc.org/{cc/v4, ccgo/v4, fileutil, gc/v2, gc/v3, goabi0, opt, sortutil, strutil, token}`
  (all via SQLite and its C-to-Go tooling).
