# Every build and test entry point (docs/plan/07-tests.md section 2).
# Later slices add: run-sandbox (S7), e2e-spike (S7b), vendor (S14, also a
# prerequisite of build and e2e), release (S21).

export CGO_ENABLED := 0

.PHONY: deps vet typecheck generate web build test-go test-ts smoke-claude e2e test-all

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
	cp ccviewer/frontend/index.html ccviewer/frontend/dist/index.html

build: web generate
	$(call guarded,go tool mygo build)

test-go:
	cd ccviewer && go test ./...

test-ts:
	bun test ccviewer/frontend tools/tsx-artifact

# Calls a model: one Haiku call with the claude of this machine, on an invented
# session. Run only where docs/plan/07-tests.md names it; not part of test-all.
smoke-claude:
	cd ccviewer && CCV_SMOKE_CLAUDE=1 go test -tags smoke -count=1 -v -run TestClaudeSmoke ./smoke/

e2e: web
	cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -timeout 20m ./e2e/...

test-all: vet typecheck test-go test-ts e2e
