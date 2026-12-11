# ccweb manual checklist (the user's browser checks)

Only the **user** runs these. Agents never open a browser, never run `make ccweb-sandbox`,
`make ccweb-probe` or the real `ccweb` binary (`04-tests.md` section 1).

**Status: not done.** Every item is `pending`. Record `pass` or `fail` only as the person who
clicked reports it, with the date and the browser. The W0 browser spike
(`docs/ccweb/05-spike-results.md`) has not been run either: its results are **not collected**,
and with them the questions it decides (is Safari supported, is an IPv6 listener needed, what
`blockedURI` holds). Until they are in, treat Safari as unverified and run the checklist in
Chrome and Firefox first. The W8 probes (`make ccweb-probe`) are also still to run.

## When and where

Once, after the last fix of the Final review and after `make test-all` and `make ccweb`, on a
build from that very tree. In each supported browser (W0 decides whether Safari is). Synthetic
sessions only.

## Preparation

1. Stop any ccweb you left running.
2. In a terminal:

   ```sh
   cd /Users/htruong/dirs/devtools && make ccweb-sandbox
   ```

   It builds ccweb, copies the synthetic sessions into a fresh temporary directory (data,
   sessions, trash and artifacts all inside it), starts ccweb there on a free port and opens
   your default browser signed in. It prints `sandbox: <dir>`; Ctrl+C ends ccweb and the
   directory stays.
3. For another browser: `open -a Firefox "$(cat <dir>/data/ccweb.url)"` (or `Safari`,
   `"Google Chrome"`). The URL carries the launch token: do not paste it anywhere.
4. `ccweb open` (item C1) must be told the sandbox's data directory:
   `CCV_DATA_DIR=<dir>/data ccweb/build/ccweb open`.
5. Item C5 calls a model (one Haiku call with your `claude`, on an invented session). Skip it
   if you do not want that.

## Items

| # | Check | Result |
|---|---|---|
| C1 | The browser opens signed in; reload keeps working; a new private window at `http://127.0.0.1:P/` shows the 401 text; `ccweb open` opens the launch URL in the default browser (it cannot sign in a private window: open the URL from `<sandbox>/data/ccweb.url` there to check that a window with the cookie works). | pending |
| C2 | Session list: filters, week navigation, search; Cmd+click a row opens a tab at that session. | pending |
| C3 | Session detail and single message page: paging, sub-agents, full tool call, section rail, Back/Forward (toolbar and Cmd+[ / Cmd+]). | pending |
| C4 | Rename a session; trash a session (goes to the sandbox `CC_TRASH_DIR`). | pending |
| C5 | Generate a summary with the real `claude` on an invented session (one Haiku call); a second tab shows the running dot and the result without reload; cancel works. | pending |
| C6 | Open 8 tabs of the app, start a summary: every tab stays responsive (D2). | pending |
| C7 | Projects: set, rename, merge, delete; list counts update. | pending |
| C8 | Tags: set, rename/merge, list. | pending |
| C9 | Create an artifact from a file (picker), a folder (picker), a zip (drop), a folder with `node_modules` and `.git` (drop): notes name the skipped items. | pending |
| C10 | View HTML and Markdown artifacts; thumbnails; Markdown relative links and images; TOC. | pending |
| C11 | "Open in new window": a tab on `h….localhost`; a file of the artifact likewise. | pending |
| C12 | Edit title/description/tags; trash, restore, delete for good. | pending |
| C13 | An artifact link to a remote site in the frame shows the "tried to open" bar; "Open site in browser" opens it in the default browser after 1 s. | pending |
| C14 | External links in a transcript open in the default browser; a mismatching link asks first (R14). | pending |
| C15 | "Copy path" puts the item path on the clipboard. | pending |
| C16 | TSX artifacts with recharts, lucide-react and Tailwind render; an error shows the overlay. | pending |
| C17 | The TSX CLI's output folder (`tools/tsx-artifact/make-artifact`) imports by upload and renders. | pending |
| C18 | Real Trash, **user only** (the M14 analogue): run `make ccweb` once, then `ccweb/testdata/manual/start-real-trash.sh` (a sandbox of one invented session, `CC_TRASH_DIR` unset; it starts ccweb in the foreground and opens the browser; agents run it only with `--dry-run`). Trash that one session; it appears in the macOS Trash as `ccweb-throwaway-<suffix>.jsonl` with Put Back. Remove the script's temporary directory afterwards. | pending |

## Browser probes (separate, W8)

For each browser, one at a time, in a terminal at the repository root:

```sh
make ccweb-probe
```

It prints `sandbox: <dir>`. Open the two hostile artifacts it names, click the page's button
once, wait for "done", use "Open in new window" of each, then:

```sh
make ccweb-probe-report SANDBOX=<dir>
```

Every probe must say PASS (INFO lines are for you to judge). A FAIL is a finding for the next
review, not something to patch around. Details: `02-security.md` section 4.2.
