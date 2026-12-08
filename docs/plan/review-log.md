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
