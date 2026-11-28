.PHONY: api-docs web build run-server run-client dev-web test e2e scenarios accuracy bench analyze dist clean fmt lint
export GOTOOLCHAIN := go1.27.4

web:
	cd web && npm ci && npm run build

build:
	go build -o bin/ ./cmd/server ./cmd/client

run-server:
	go run ./cmd/server

run-client:
	go run ./cmd/client

dev-web:
	cd web && npm run dev

test:
	go test ./...

e2e scenarios accuracy bench analyze dist:
	@echo "TODO: $@ is not implemented yet"

clean:
	rm -rf bin dist web/dist

fmt:
	gofmt -w cmd internal
	cd web && npm run format

lint:
	go vet ./...
	cd web && npm run lint && npm run format:check

api-docs:
	@echo "Swagger UI on http://localhost:8000"
	docker run --rm -p 127.0.0.1:8000:8080 -e SWAGGER_JSON=/docs/openapi.yaml -v "$(CURDIR)/docs:/docs:ro" swaggerapi/swagger-ui
