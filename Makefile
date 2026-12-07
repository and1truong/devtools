# Every build and test entry point (docs/plan/07-tests.md section 2).
# Later slices add: run-sandbox (S7), e2e-spike (S7b), vendor (S14, also a
# prerequisite of build and e2e), release (S21).

export CGO_ENABLED := 0

.PHONY: deps vet typecheck generate web build test-go test-ts e2e test-all

deps:
	bun install --frozen-lockfile && cd ccviewer && go mod download

vet:
	cd ccviewer && test -z "$$(gofmt -l .)" && go vet ./...

typecheck:
	bunx --no-install tsc --noEmit -p tsconfig.json

generate:
	cd ccviewer && go tool mygo generate

web:
	rm -rf ccviewer/frontend/dist
	bun build ccviewer/frontend/src/main.tsx --outdir ccviewer/frontend/dist --target browser --production
	cp ccviewer/frontend/index.html ccviewer/frontend/dist/index.html

build: web generate
	cd ccviewer && go tool mygo build

test-go:
	cd ccviewer && go test ./...

test-ts:
	bun test ccviewer/frontend tools/tsx-artifact

e2e: web
	cd ccviewer && CCV_E2E=1 go test -tags e2e -count=1 -timeout 20m ./e2e/...

test-all: vet typecheck test-go test-ts e2e
