# TSX artifact tool

Turns one `index.tsx` file, or a folder with an `index.tsx`, into a self-contained html
artifact: the sources, a page that compiles and renders them in the browser, and a `vendor/`
folder with every library they may use. No build server, no CDN. Upload the folder (or the
zip) at `/artifacts/new`.

The app also takes a `.tsx` or `.jsx` file directly. The difference: what this tool builds
carries its own libraries and still runs on another machine; a direct upload uses the copy
inside the app.

## Run

The vendor bundle must be built once (and again after a library changes): `make vendor`.

```
tools/tsx-artifact/make-artifact <index.tsx | folder> [options]
```

| Option | Meaning |
|---|---|
| `-o`, `--out <folder>` | output folder (default `<name>-artifact` in the current folder) |
| `--zip` | also write `<output folder>.zip` |
| `--title "<text>"` | page title |
| `--no-tailwind` | no Tailwind in the browser: bring your own CSS |
| `--check` | only check the imports; writes nothing (not with `--out` or `--zip`) |
| `-h`, `--help` | help |

A value is the next word or follows `=`. A value that starts with `-` needs `=`.

Exit status: `0` done, also when a build printed `WARNING`s (the artifact is written, so you
can look at it and fix it); `1` `--check` found a problem; `2` bad usage, or input or output
refused.

Use the `make-artifact` script, not `bun make-artifact.ts`: the script keeps Bun from reading
a `bunfig.toml` or `.env` of the folder you are in. Your sources are only read as text, never
imported or run.

## Writing the component

### Imports

Available:

- `react`, `react/jsx-runtime`
- `react-dom`, `react-dom/client`
- `lucide-react` (package root only; no `lucide-react/dynamic`)
- `recharts` (package root only)
- your own files by relative path: `.tsx`, `.ts`, `.jsx`, `.js`, no extension, or a folder
  with an `index` file

Not available: any other package (such as `dayjs` or `framer-motion`), Node built-in modules,
and CSS imports. Load other resources with `fetch`, a `<link>` element or an `<img>` element.
An import of a lucide icon that does not exist shows an error overlay. Only an import written
as a literal string is loaded.

### Which component is shown

1. the default export;
2. else a named export `App`;
3. else the first export whose name starts with a capital letter and is a function.

A React element is accepted too. With none of these the page says "No component" and lists the
exports it found.

### Title

Optional, near the top of the file (first 50 lines):

```tsx
// @title Quarterly report
```

The title is the first of: `--title`; the `@title` comment; the name of the default export
(`RampUpDashboard` is "Ramp Up Dashboard"; `App`, `Main`, `Index`, `Component`, `Default`,
`Root` and `Page` do not count); the folder or file name; "TSX artifact".

### Tailwind

Tailwind 4 is compiled in the browser from every class-like token of your sources, and again
shortly after new class names appear in the document. Arbitrary values (`w-[13px]`) and
opacity modifiers (`/70`) work. The default border color is gray 200. With `--no-tailwind`
the artifact must carry its own CSS.

### Not included

No type checking (types are only stripped) and no source maps: stack traces point at the
compiled code.

## What is packaged

- **A file** (`.tsx`, `.jsx` or `.ts`): that file and what it imports with a relative path,
  recursively. An import that leaves the file's folder is reported and not read.
- **A folder** with `index.tsx`: the whole folder except what follows.

Left out, never opened, whatever the mode (an artifact's script can read its own files and
send them away):

- names starting with `.` (also `.well-known`, which the app would keep), `node_modules`
  folders in any case, and `__MACOSX`;
- files whose name says they hold keys, credentials or other secrets, such as `*.pem`, `*.key`,
  `*.env`, `id_rsa*`, `credentials*.json` or `*.sqlite`. The whole list is
  [`ccviewer/internal/artifacts/sensitive.json`](../../ccviewer/internal/artifacts/sensitive.json),
  the same file the app's import uses. Case does not count; a folder of such a name is not
  left out.

The report and `--check` name each of them (`skipped (hidden or sensitive): <path>`; a folder
left out whole ends in `/`; `.DS_Store` and `__MACOSX` are not mentioned). If an import leads to
one, or the file you give is one, the tool fails with exit status 2 and writes nothing, also
with `--check`. A file the component only `fetch`es is not an import: look at the `skipped`
lines.

> **Look at the folder before packaging it.** The list goes by names only: a secret in a file
> of another name is copied into the output folder and the zip.

Limits: 5 MB a file, 50 MB in all, 1984 files, 16 folder levels, not counting what is left
out. Symlinks and special files are refused, also one with a name of the secrets list; a link
named like a hidden file or `node_modules` is left out and not followed. A root `index.html` or
`vendor` is refused: the tool writes those.

## What the tool will overwrite

Only what it wrote itself:

- An output folder is replaced if it is empty, or is an earlier output with nothing added or
  changed (`vendor/tsx-artifact.json` lists its files). A file you put there makes the tool
  refuse: delete the folder yourself, or use another `--out`.
- The exception is `.DS_Store`, which Finder makes: a regular file of exactly that name, in the
  output folder or one the tool made in it, is copied into the new output (it is not in the
  zip). If the new output no longer has its folder, the tool refuses and names the file: delete
  it and run again. A link or a folder named `.DS_Store` is refused like anything else.
- A zip is replaced only if it is an unchanged zip of this tool (its comment says so).

The output cannot be inside the source, contain it, or be a symlink. Files are first written
next to the output and then moved into place. If a run is killed in the middle, a
`.tsx-artifact-staging-*` folder may stay next to the output; it can hold the previous output.

## The page in the browser

The page fetches the entry, compiles it and what it imports, and renders into `#root`. Errors
show as a full-screen overlay (`#art-err`) titled "Syntax error", "Missing package", "No
component", "Runtime error", "Unhandled promise rejection", "Render error", "Tailwind failed"
or "Failed to start". `data-ready` on `<html>` is `1` two frames after the first render, or
`error`. While extensions of an import are tried, 404s in the network log are expected. The
code is run with `new Function`, so a content security policy would need `'unsafe-eval'`.

## Adding a library to the vendor bundle

Pin its version; add it to `VENDOR_MODULES` (`analyze.ts`) with an entry in
`ccviewer/tsxvendor/entries/`; add it to the list above; add a test case. A new dependency
needs approval first (`docs/plan/05-dependencies.md`).

## Tests

```
make vendor && bun test tools/tsx-artifact/
cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -run TSX ./e2e/   # opens windows
```

The titles of TSX sources are checked against `ccviewer/testdata/tsx-titles.json`, which the
app's Go code passes too.
