# Sackgeld developer tasks. Requires Go; integration tests need PostgreSQL
# (SACKGELD_TEST_DATABASE_URL); e2e tests need Node.js.
GO      ?= go
VERSION ?= 0.1.0-beta.1
LDFLAGS := -s -w -X github.com/pblumer/sackgeld/internal/web.Version=$(VERSION)

.PHONY: all build check fmt vet staticcheck vuln test test-integration e2e locales run docker

all: check test build

build:
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o bin/ ./cmd/...

fmt:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run gofmt -w ." && exit 1)

vet:
	$(GO) vet ./...

staticcheck:
	$(GO) run honnef.co/go/tools/cmd/staticcheck@2026.2.2 ./...

vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./...

check: fmt vet staticcheck

test:
	$(GO) test -race -count=1 ./...

test-integration:
	@test -n "$$SACKGELD_TEST_DATABASE_URL" || (echo "set SACKGELD_TEST_DATABASE_URL" && exit 1)
	SACKGELD_REQUIRE_DB=1 $(GO) test -race -count=1 ./...

e2e: build
	cd tests/e2e && npm ci && npx playwright test

locales:
	python3 scripts/locales_src.py

run: build
	SACKGELD_ENV=development ./bin/sackgeld

docker:
	docker build --build-arg VERSION=$(VERSION) -t sackgeld:local .
