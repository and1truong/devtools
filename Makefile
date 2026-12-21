# Every build and test entry point (docs/plan/07-tests.md section 2; the core
# module and ccweb: docs/ccweb/04-tests.md section 2).

export CGO_ENABLED := 0

.PHONY: dev deps vet typecheck generate vendor web build release run-sandbox sandbox-app test-core test-go test-ts smoke-claude e2e-spike e2e test-all ccweb-web ccweb-build test-ccweb test-ccweb-ts ccweb ccweb-sandbox ccweb-probe-build ccweb-probe ccweb-probe-report

# `mygo generate` and `mygo build` execute main() in generate mode. main() does
# no I/O there. In case that regresses, $(call guarded,COMMAND) runs COMMAND in
# ccviewer/ with every data location inside a fresh temporary directory, never
# the real ones, and fails if anything was created in it. rmdir only removes an
# empty directory: one with files in it stays for inspection.
define guarded
	@guard="$$(mktemp -d)" || exit 1; \
	echo "$(1) (data locations in $$guard)"; \
	( cd ccviewer && \
	  CCV_DATA_DIR="$$guard/data" CC_SESSIONS_DIR="$$guard/sessions" \
	  CC_TRASH_DIR="$$guard/trash" CC_ARTIFACTS_DIR="$$guard/artifacts" \
	  CC_VIEWER_DB="$$guard/ccviewer.sqlite" CC_DEVIN_DB="$$guard/devin/sessions.db" \
	  CC_DEVIN_VIEWER_DB="$$guard/ccviewer-devin.sqlite" CCV_CONFIG="$$guard/config.yaml" \
	  $(1) ); status=$$?; \
	if ! rmdir "$$guard"; then \
	  echo "error: the app created files in generate mode, see $$guard" >&2; exit 1; \
	fi; \
	exit $$status
endef

deps:
	bun install --frozen-lockfile && (cd ccviewer && go mod download) && (cd core && go mod download)

# The three Go modules: core (the shared packages), ccviewer and ccweb.
vet:
	@for m in core ccviewer ccweb; do \
	  echo "vet $$m"; \
	  ( cd $$m && test -z "$$(gofmt -l .)" && go vet ./... ) || exit 1; \
	done
	@echo "vet ccweb (probe tag)"
	@cd ccweb && go vet -tags probe ./...

typecheck:
	bunx --no-install tsc --noEmit -p tsconfig.json

generate:
	$(call guarded,go tool mygo generate)

# The TSX vendor bundle the app embeds, from node_modules into
# core/tsxvendor/dist (not committed). The app refuses to start
# without it, so every target that builds an app to run depends on it.
vendor:
	bun ccviewer/tsxvendor/build.ts

# The last step: the app's pages make no code out of strings
# (docs/plan/04-security.md R7), also not through something bundled into them,
# such as the TSX runtime, which does (ccviewer/frontend/scan.ts). The only step
# that bundles the app's pages: `mygo build` runs it too (buildCommand in
# ccviewer/mygo.json).
web:
	rm -rf ccviewer/frontend/dist
	bun ccviewer/frontend/build.ts
	cp ccviewer/frontend/index.html ccviewer/frontend/dist/index.html
	bun ccviewer/frontend/scan.ts ccviewer/frontend/dist

build: vendor web generate
	$(call guarded,go tool mygo build)

# The app to keep (docs/plan/04-security.md R8): no web inspector and nothing of
# the e2e build, whatever the caller's environment says. MYGO_INSPECTOR=1 would
# keep the inspector, GOFLAGS could add -tags=e2e (the automation plugin) and
# MYGO_LDFLAGS could undo the production flag.
release: vendor web generate
	$(call guarded,env -u MYGO_INSPECTOR -u MYGO_AUTOMATION -u MYGO_LDFLAGS GOFLAGS=-tags=mygo_noinspector go tool mygo build)

# make dev: alias of run-sandbox, the only dev entry point (never `mygo dev`).
dev: run-sandbox

# The only way to run the app by hand: an e2e build, which has the automation
# plugin, with every data location in a fresh temporary directory and a copy of
# the synthetic sessions. Never `mygo dev`, which runs the app on the real data.
# Quit the app to end. The directory stays, for a look at the database and logs;
# the system clears its temporary files, or remove it yourself.
run-sandbox:
	@sandbox="$$(mktemp -d)" || exit 1; \
	$(MAKE) --no-print-directory sandbox-app SANDBOX="$$sandbox" || exit 1; \
	mkdir "$$sandbox/data" "$$sandbox/sessions" "$$sandbox/trash" "$$sandbox/artifacts" || exit 1; \
	cp -R core/testdata/sessions/. "$$sandbox/sessions" || exit 1; \
	app="$$(find "$$sandbox/build" -path '*.app/Contents/MacOS/*' -type f)"; \
	test -x "$$app" || { echo "error: no app was built" >&2; exit 1; }; \
	echo "sandbox: $$sandbox"; \
	echo "automation socket: $$sandbox/app.sock"; \
	CCV_DATA_DIR="$$sandbox/data" CC_SESSIONS_DIR="$$sandbox/sessions" \
	CC_TRASH_DIR="$$sandbox/trash" CC_ARTIFACTS_DIR="$$sandbox/artifacts" \
	CC_VIEWER_DB="$$sandbox/data/ccviewer.sqlite" CC_DEVIN_DB="$$sandbox/devin/sessions.db" \
	CC_DEVIN_VIEWER_DB="$$sandbox/data/ccviewer-devin.sqlite" CCV_CONFIG="$$sandbox/data/config.yaml" \
	MYGO_AUTOMATION="$$sandbox/app.sock" "$$app"; \
	status=$$?; echo "sandbox left in $$sandbox"; exit $$status

# Part of run-sandbox and of the e2e harness. MYGO_INSPECTOR=1 keeps the tag
# mygo_noinspector, which turns the automation plugin off, out of the build.
# MYGO_AUTOMATION stays unset while main() runs in generate mode.
sandbox-app: vendor
	@test -n "$(SANDBOX)" || { echo "error: use make run-sandbox" >&2; exit 1; }
	$(call guarded,env -u MYGO_AUTOMATION GOFLAGS=-tags=e2e MYGO_INSPECTOR=1 go tool mygo build -skip-dmg -o '$(SANDBOX)/build')

# vendor: one test checks the bundle that is built into the app.
test-core: vendor
	cd core && go test ./...

test-go: vendor
	cd core && go test ./...
	cd ccviewer && go test ./...

# vendor: the TSX tool's hostile test runs the real tool, which copies the bundle.
test-ts: vendor
	bun test ccviewer/frontend ccviewer/tsxvendor tools/tsx-artifact

# Calls a model: one Haiku call with the claude of this machine, on an invented
# session. Run only where docs/plan/07-tests.md names it; not part of test-all.
smoke-claude:
	cd ccviewer && CCV_SMOKE_CLAUDE=1 go test -tags smoke -count=1 -v -run TestClaudeSmoke ./smoke/

# Opens a window: the isolation of artifacts in the real webview. Run only where
# docs/plan/07-tests.md names it.
e2e-spike: vendor web
	cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -timeout 5m -run TestIsolationSpike ./e2e/

e2e: vendor web
	cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -timeout 20m ./e2e/...

test-all: vet typecheck test-go test-ts e2e test-ccweb test-ccweb-ts

# ccweb (docs/ccweb/04-tests.md section 2).

# The bundle of ccviewer's frontend for ccweb: built, then scanned for code made
# out of strings (R7). dist/README.md is the placeholder that keeps go:embed
# compiling on a fresh checkout: everything else in dist is replaced.
ccweb-web:
	@test -f ccweb/frontend/dist/README.md || { echo "error: ccweb/frontend/dist/README.md is missing" >&2; exit 1; }
	find ccweb/frontend/dist -mindepth 1 ! -name README.md -delete
	bun ccweb/frontend/build.ts
	cp ccweb/frontend/index.html ccweb/frontend/dist/index.html
	bun ccviewer/frontend/scan.ts ccweb/frontend/dist

ccweb-build: vendor ccweb-web
	cd ccweb && CGO_ENABLED=0 go build -trimpath -o build/ccweb .

# The second and third commands are the probe build's cheap tests
# (04-tests.md W8): the tag keeps them out of ./...
test-ccweb: vendor
	cd ccweb && go test ./...
	cd ccweb && go test -tags probe ./internal/probe/ ./cmd/probereport/
	cd ccweb && go test -tags probe -run Probe .

test-ccweb-ts:
	bun test ccweb/frontend

# The ccweb to use (docs/ccweb/04-tests.md section 2): the normal build, and a
# check that it is not the probe build. go version -m lists the build settings,
# among them -tags=probe if that tag was set.
ccweb: ccweb-build
	@if go version -m ccweb/build/ccweb | grep -Eq '^[[:space:]]+build[[:space:]]+-tags=.*probe'; then \
	  echo "error: ccweb/build/ccweb was built with the probe tag" >&2; exit 1; \
	fi; \
	echo "ccweb/build/ccweb: no probe tag"

# USER ONLY: it opens the browser. Agents never run it. The server runs on the
# synthetic sessions with every data location in a fresh temporary directory,
# on a free port (CCWEB_PORT=0). Ctrl+C ends it; the directory stays.
ccweb-sandbox: ccweb-build
	@sandbox="$$(mktemp -d)" || exit 1; \
	mkdir "$$sandbox/data" "$$sandbox/sessions" "$$sandbox/trash" "$$sandbox/artifacts" || exit 1; \
	cp -R core/testdata/sessions/. "$$sandbox/sessions" || exit 1; \
	echo "sandbox: $$sandbox"; \
	CCV_DATA_DIR="$$sandbox/data" CC_SESSIONS_DIR="$$sandbox/sessions" \
	CC_TRASH_DIR="$$sandbox/trash" CC_ARTIFACTS_DIR="$$sandbox/artifacts" \
	CC_VIEWER_DB="$$sandbox/data/ccviewer.sqlite" CC_DEVIN_DB="$$sandbox/devin/sessions.db" \
	CC_DEVIN_VIEWER_DB="$$sandbox/data/ccviewer-devin.sqlite" CCV_CONFIG="$$sandbox/data/config.yaml" \
	CCWEB_PORT=0 ccweb/build/ccweb; \
	status=$$?; echo "sandbox left in $$sandbox"; exit $$status

# The probe build: the only one with the recorder of the browser probes and the
# seeding of the hostile artifacts (build tag probe; docs/ccweb/02-security.md
# section 4.2). It is never the release binary.
ccweb-probe-build: vendor ccweb-web
	cd ccweb && CGO_ENABLED=0 go build -tags probe -trimpath -o build/ccweb-probe .

# USER ONLY: it opens the browser. Agents never run it. As ccweb-sandbox, with
# the probe binary and the hostile artifacts of ccweb/testdata/hostile seeded
# into the sandbox. Open the artifacts it names in each browser, one at a time
# (Safari if supported, Chrome, Firefox), wait for the "done" lines, then run
# make ccweb-probe-report SANDBOX=<the sandbox directory printed first>.
ccweb-probe: ccweb-probe-build
	@sandbox="$$(mktemp -d)" || exit 1; \
	mkdir "$$sandbox/data" "$$sandbox/sessions" "$$sandbox/trash" "$$sandbox/artifacts" || exit 1; \
	cp -R core/testdata/sessions/. "$$sandbox/sessions" || exit 1; \
	echo "sandbox: $$sandbox"; \
	echo "another browser: open -a Firefox \"\$$(cat $$sandbox/data/ccweb.url)\""; \
	CCV_DATA_DIR="$$sandbox/data" CC_SESSIONS_DIR="$$sandbox/sessions" \
	CC_TRASH_DIR="$$sandbox/trash" CC_ARTIFACTS_DIR="$$sandbox/artifacts" \
	CC_VIEWER_DB="$$sandbox/data/ccviewer.sqlite" CC_DEVIN_DB="$$sandbox/devin/sessions.db" \
	CC_DEVIN_VIEWER_DB="$$sandbox/data/ccviewer-devin.sqlite" CCV_CONFIG="$$sandbox/data/config.yaml" \
	CCWEB_PORT=0 CCWEB_PROBE_SEED="$(CURDIR)/ccweb/testdata/hostile" ccweb/build/ccweb-probe; \
	status=$$?; echo "sandbox left in $$sandbox"; exit $$status

# Prints PASS or FAIL per probe and browser from the logs of a probe run.
# SANDBOX is an absolute path.
ccweb-probe-report:
	@test -n "$(SANDBOX)" || { echo "usage: make ccweb-probe-report SANDBOX=<directory printed by make ccweb-probe>" >&2; exit 2; }
	cd ccweb && go run -tags probe ./cmd/probereport "$(SANDBOX)"
