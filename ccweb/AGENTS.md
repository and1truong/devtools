# ccweb: rules for agents

The rules for this tree are in the root `/AGENTS.md`, section "ccweb". Read it first, then
`docs/ccweb/00-overview.md`, `02-security.md`, `04-tests.md` and the slice you were given in
`03-slices.md`.

In short:

- The only listener is in `ccweb/internal/server`. No `0.0.0.0`, no configurable host.
- Agents never run `make ccweb-sandbox`, `make ccweb-probe`, `ccweb/build/ccweb` or
  `ccweb/build/ccweb-probe`. They run the server only inside Go tests (`httptest`,
  `TestServeSmoke`) with temp dirs, `CCWEB_PORT=0`, `CCWEB_NO_OPEN=1`, and
  `ccweb/testdata/manual/start-real-trash.sh` only with `--dry-run`.
- A change to the ccweb isolation files needs the user's probe run (`docs/ccweb/04-tests.md`
  section 1); the commit body says "probes pending".
- The W0 browser spike (`docs/ccweb/05-spike-results.md`) has **not** been run in a browser:
  its results are not collected. Code that spells an artifact host
  (`ccweb/internal/artifacthost`, `ccweb/frontend/src/frames.ts`) rests on assumptions
  U1-U15 of `docs/ccweb/review-log.md`.
- Tests: only vet/typecheck and the tests of what you changed (`docs/ccweb/04-tests.md`
  section 3); the full suite (`make test-all`) once, at the end.
