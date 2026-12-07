# Every build and test entry point (docs/plan/07-tests.md section 2).
# Later slices add: vendor (S14, also a prerequisite of build and e2e), release
# (S21).

export CGO_ENABLED := 0

.PHONY: dev deps vet typecheck generate web build run-sandbox sandbox-app test-go test-ts smoke-claude e2e-spike e2e test-all

# The base URL of the artifact files, which the CSP of the pages names: the one
# of ccviewer/internal/app/origins.go for the platform built for. Set
# CCV_PLATFORM=windows to build for Windows.
FILES_BASE := $(if $(filter windows,$(CCV_PLATFORM)),http://files.artifact.localhost,artifact://files)

# `mygo generate` and `mygo build` execute main() in generate mode. main() does
# no I/O there. In case that regresses, $(call guarded,COMMAND) runs COMMAND in
# ccviewer/ with every data location inside a fresh temporary directory, never
# the real ones, and fails if anything was created in it. rmdir only removes an
# empty directory: one with files in it stays for inspection. S21's release
# target uses this too.
define guarded
	@guard="$$(mktemp -d)" || exit 1; \
	echo "$(1) (data locations in $$guard)"; \
	( cd ccviewer && \
	  CCV_DATA_DIR="$$guard/data" CC_SESSIONS_DIR="$$guard/sessions" \
	  CC_TRASH_DIR="$$guard/trash" CC_ARTIFACTS_DIR="$$guard/artifacts" \
	  CC_VIEWER_DB="$$guard/ccviewer.sqlite" CCV_CONFIG="$$guard/config.yaml" \
	  $(1) ); status=$$?; \
	if ! rmdir "$$guard"; then \
	  echo "error: the app created files in generate mode, see $$guard" >&2; exit 1; \
	fi; \
	exit $$status
endef

deps:
	bun install --frozen-lockfile && cd ccviewer && go mod download

vet:
	cd ccviewer && test -z "$$(gofmt -l .)" && go vet ./...

typecheck:
	bunx --no-install tsc --noEmit -p tsconfig.json

generate:
	$(call guarded,go tool mygo generate)

web:
	rm -rf ccviewer/frontend/dist
	bun build ccviewer/frontend/src/main.tsx --outdir ccviewer/frontend/dist --target browser --production
	sed 's|__CCV_FILES_BASE__|$(FILES_BASE)|g' ccviewer/frontend/index.html > ccviewer/frontend/dist/index.html

build: web generate
	$(call guarded,go tool mygo build)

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
	cp -R ccviewer/testdata/sessions/. "$$sandbox/sessions" || exit 1; \
	app="$$(find "$$sandbox/build" -path '*.app/Contents/MacOS/*' -type f)"; \
	test -x "$$app" || { echo "error: no app was built" >&2; exit 1; }; \
	echo "sandbox: $$sandbox"; \
	echo "automation socket: $$sandbox/app.sock"; \
	CCV_DATA_DIR="$$sandbox/data" CC_SESSIONS_DIR="$$sandbox/sessions" \
	CC_TRASH_DIR="$$sandbox/trash" CC_ARTIFACTS_DIR="$$sandbox/artifacts" \
	CC_VIEWER_DB="$$sandbox/data/ccviewer.sqlite" CCV_CONFIG="$$sandbox/data/config.yaml" \
	MYGO_AUTOMATION="$$sandbox/app.sock" "$$app"; \
	status=$$?; echo "sandbox left in $$sandbox"; exit $$status

# Part of run-sandbox and of the e2e harness. MYGO_INSPECTOR=1 keeps the tag
# mygo_noinspector, which turns the automation plugin off, out of the build.
# MYGO_AUTOMATION stays unset while main() runs in generate mode.
sandbox-app:
	@test -n "$(SANDBOX)" || { echo "error: use make run-sandbox" >&2; exit 1; }
	$(call guarded,env -u MYGO_AUTOMATION GOFLAGS=-tags=e2e MYGO_INSPECTOR=1 go tool mygo build -skip-dmg -o '$(SANDBOX)/build')

test-go:
	cd ccviewer && go test ./...

test-ts:
	bun test ccviewer/frontend tools/tsx-artifact

# Calls a model: one Haiku call with the claude of this machine, on an invented
# session. Run only where docs/plan/07-tests.md names it; not part of test-all.
smoke-claude:
	cd ccviewer && CCV_SMOKE_CLAUDE=1 go test -tags smoke -count=1 -v -run TestClaudeSmoke ./smoke/

# Opens a window: the isolation of artifacts in the real webview. Run only where
# docs/plan/07-tests.md names it.
e2e-spike: web
	cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -timeout 5m -run TestIsolationSpike ./e2e/

e2e: web
	cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -timeout 20m ./e2e/...

test-all: vet typecheck test-go test-ts e2e
