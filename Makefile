.PHONY: api-docs web build run-server run-client dev-web test e2e scenarios accuracy bench analyze dist clean fmt lint
export GOTOOLCHAIN := go1.27.4

web:
	cd web && npm ci && npm run build

build:
	go build -o bin/ ./cmd/server ./cmd/client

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

accuracy bench analyze dist:
	@echo "TODO: $@ is not implemented yet"

clean:
	rm -rf bin dist web/dist

fmt:
	gofmt -w cmd internal
	cd web && npm run format

lint:
	go vet ./...
	cd web && npm run lint && npm run format:check

api-docs: | .env
	@addr="$${BLINDCART_DOCS_ADDR:-$$(sed -n 's/^BLINDCART_DOCS_ADDR=//p' .env)}"; \
	test -n "$$addr" || { echo "missing BLINDCART_DOCS_ADDR (see .env.example)"; exit 1; }; \
	echo "Swagger UI on http://$$addr"; \
	docker run --rm -p "$$addr:8080" -e SWAGGER_JSON=/docs/openapi.yaml -v "$(CURDIR)/docs:/docs:ro" swaggerapi/swagger-ui
