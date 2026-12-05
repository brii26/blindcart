.PHONY: api-docs web build run-server run-client dev-web test e2e scenarios accuracy bench simd analyze dist clean fmt lint
export GOTOOLCHAIN := go1.27.4
PYTHON ?= python3

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

web:
	cd web && npm ci && npm run build
	rm -rf internal/client/webdist/*
	cp -R web/dist/. internal/client/webdist/

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/ ./cmd/server ./cmd/client

.env:
	cp .env.example .env

run-server: | .env
	go run ./cmd/server

run-client: | .env
	go run ./cmd/client

dev-web: | .env
	cd web && npm run dev

test:
	go test ./...

e2e scenarios:
	go test -count=1 -tags e2e ./test/e2e/...

accuracy:
	go run ./cmd/bench accuracy --profile all

bench:
	go run ./cmd/bench perf --profile all --runs 30 --warmup 5

simd:
	go run ./cmd/bench simd --profile all --runs 30 --warmup 5

analyze:
	$(PYTHON) scripts/analysis/analyze.py

dist:
	go run ./scripts/dist -version "$(VERSION)" -out dist

clean:
	rm -rf bin dist web/dist internal/client/webdist/*

fmt:
	gofmt -w cmd internal scripts
	cd web && npm run format

lint:
	go vet ./...
	cd web && npm run lint && npm run format:check

api-docs: | .env
	@addr="$${BLINDCART_DOCS_ADDR:-$$(sed -n 's/^BLINDCART_DOCS_ADDR=//p' .env)}"; \
	test -n "$$addr" || { echo "missing BLINDCART_DOCS_ADDR (see .env.example)"; exit 1; }; \
	go run ./scripts/docs -out dist/docs -serve "$$addr"
