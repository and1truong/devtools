# Review log

What came of the reviews of `06-slices.md` ("Reviews"), including what was not fixed and why.

## Review 2 (after S15 and S13b)

| Item | Outcome |
|---|---|
| Finding 1: `Sessions.Message` and `MessageText` replies had no total bound | Fixed in 496972f |
| Finding 2: a permanently deleted artifact id could be given again, with the old origin's storage | Fixed in 9440241; residuals in `04-security.md` R12 |
| Finding 3 (Low, reasoned, not reproduced): a CORS-mode request of an artifact names its host in `Origin` | Documented only, in 1b4f93f (`04-security.md` R12, `01-decisions.vi.md`). The channel is open; not checked in a real webview |
| Finding 4: the import skip list missed common secret files | Fixed in the commit `fix(review-2): skip more secret files at import`: the names the user approved, `03-gap-decisions.md` G11 item 1 |
| Nitpick: the error of a too long session tag repeated the whole tag | Fixed in 73a1ae6 |
| Nitpick: the app did not start when `NormalizeStoredTags` failed | Fixed in 73a1ae6 |

Not fixed:

| Item | Reason |
|---|---|
| Folder import: a file can be swapped between the walk's `Lstat` and its opening | Needs a local process that writes into the chosen folder while the app imports it; one with the user's rights could as well put the content there beforehand. `os.Root` keeps a swapped-in symlink inside the folder, and the open neither waits on a pipe nor takes anything but a regular file. |
| Artifact handler: a file can become a named pipe between `Stat` and `Open`, and the request then waits | Needs a local process racing the app inside its artifact directory (0700), so one that already has the user's rights. |
| R12: an extra CSP spike was proposed, to block one artifact origin from loading another's files | Declined by the user on 2026-12-08, because artifacts are internal. No CSP change; the accepted residual stays as documented in `04-security.md` R12. |
| Project names are not NFC-normalized | Accepted decision, `03-gap-decisions.md` G11 item 4. |
| Errors made with `redact.Safe`, which skips redaction, also carry file and zip-entry names | Harmless: the names come from what the user chose to import, are cut (120 or 200 characters), and are shown to that user as text. |

## Final review (after S21)

| Item | Outcome |
|---|---|
| Finding: an artifact's `alert`/`confirm`/`prompt` appears on the app's own window without saying who asks | Accepted residual, no code change (the user, 2026-12-08), recorded in 0b781e0: `04-security.md` R4, README, `01-decisions.vi.md`. Reasoned from MyGo's source, not reproduced. Revisit before importing artifacts from outsiders |
| Finding: the refused-link bar could be swapped as the user went to click | Fixed in 6c911e8 |
| Finding: R13 promised the bar the link's URL; it has the origin only | Documents corrected in d460ceb |
| Finding: transcript strings in session replies were unbounded | Fixed in e86507f |
| Finding: the scan of the built pages was narrower than the source scan | Fixed in 3126a68 |
| Nitpick: a search of spaces alone counted as a filter | Fixed in 81c7615 (both lists) |
| Nitpick: the TL;DR of a session row was unbounded | Fixed in 81c7615 |

Changes the user approved:

| Change | Commit |
|---|---|
| More secret file names skipped at import | 42117c7 |
| The TSX tool skips the sensitive files the app skips | b237812 |
| A `.DS_Store` no longer blocks replacing a TSX output | 0b9362e |
| Escape in the edit drawer and popover warns instead of discarding | 90de01e |
| A tag typed but not confirmed is saved | 328e704 |
| The bar's button reads "Open site in browser", with a hint to the exact link | 0241440 |
| Manual checklist corrected; items for "Inspect Element" and the real macOS Trash | 99ed459 |

Open:

| Item | State |
|---|---|
| The bar's content can still change more than 1 s before a click on it, unread | Residual of `04-security.md` R13 |
| `Sessions.MessageText` duplicates `Sessions.Block` | Not changed |
| "Tool calls · N" of the message page undercounts above 500 blocks | Not changed: it counts the blocks the reply lists |
| The race in which a file becomes a named pipe before it is opened (Review 2, above) | `O_NONBLOCK` hardening not done |
| The row counts of the statistics lists are unbounded | Not changed (`02-architecture.md` §4.1) |
| The two gaps left in the R7 text scans: `(0,eval)(x)`, and a timer given a string held in a variable | Left to the CSP (R6) |

Noticed while fixing, not changed:

| Item | Note |
|---|---|
| Leaving the screen another way (Cmd+K to another screen, reload, closing the window) still discards an unsaved edit form or create form without a word | Only Escape and the backdrop were in scope |
| Enter or a comma on a text with no letter or digit drops it silently in the artifact tag field | A save blocks and says why (G14) |
| Escape, the draft tag and the save button's focus have no test in a real webview | The logic of the draft is tested in `src/lib/` |

After the last fix: `make test-all` once, `make release`, then the user's manual checklist.
