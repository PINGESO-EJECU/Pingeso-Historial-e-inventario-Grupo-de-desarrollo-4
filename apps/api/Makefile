# Herramientas con versión fija (DAS §3): nunca @latest.
SQLC        := go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.29.0
OAPI        := go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2
MIGRACIONES := db/migrations
CONTRATOS   := ../../contracts

-include ../../.env
export

.PHONY: generate sqlc externos contrato migrate migrate-status migrate-down run mock build test test-e2e test-tz cover fmt vet

## generate: regenera todo lo generado (sqlc, clientes externos y contrato propio)
generate: sqlc externos contrato

## sqlc: regenera internal/repository desde db/queries (no editar a mano)
sqlc:
	$(SQLC) generate

## externos: regenera los clientes Go de los servicios de los que dependemos
externos:
	$(OAPI) -generate types,client -package ventas -o internal/externos/ventas/cliente.gen.go $(CONTRATOS)/externos/ventas.yaml
	$(OAPI) -generate types,client -package stock -o internal/externos/stock/cliente.gen.go $(CONTRATOS)/externos/stock.yaml
	$(OAPI) -generate types,client -package productos -o internal/externos/productos/cliente.gen.go $(CONTRATOS)/externos/productos.yaml

## contrato: escribe contracts/openapi.yaml (3.1), openapi-3.0.yaml (para oapi-codegen) y docs/api.html
contrato:
	go run ./cmd/api openapi $(CONTRATOS)/openapi.yaml
	go run ./cmd/api openapi-3.0 $(CONTRATOS)/openapi-3.0.yaml
	go run ./cmd/api openapi-html ../../docs/api.html

## migrate: aplica migraciones pendientes sobre DATABASE_URL (mismo comando que la imagen migrate)
migrate:
	MIGRACIONES_DIR=$(MIGRACIONES) go run ./cmd/migrate up

migrate-status:
	MIGRACIONES_DIR=$(MIGRACIONES) go run ./cmd/migrate status

migrate-down:
	MIGRACIONES_DIR=$(MIGRACIONES) go run ./cmd/migrate down

## run: levanta la API (requiere .env en la raíz y migraciones aplicadas)
run:
	go run -ldflags="-X main.version=dev" ./cmd/api

## mock: levanta los mocks de Ventas, Stock e Identidad (solo desarrollo)
mock:
	go run ./cmd/mock-externos

build:
	CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=dev" -o bin/historial ./cmd/api

fmt:
	test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)

vet:
	go vet ./...

## test: todas las pruebas (las e2e requieren TEST_DATABASE_URL o Docker para Testcontainers)
test:
	go test ./...

test-e2e:
	go test -count=1 ./e2e/...

## test-tz: la lógica con fechas se prueba también con TZ=UTC y TZ=Pacific/Auckland (DAS §9)
test-tz:
	TZ=America/Santiago go test -count=1 ./e2e/...
	TZ=UTC go test -count=1 ./e2e/...
	TZ=Pacific/Auckland go test -count=1 ./e2e/...

## cover: e2e con binario instrumentado y reporte coverage.out (para SonarQube)
cover:
	rm -rf .cover && mkdir -p .cover
	GOCOVERDIR=$(CURDIR)/.cover go test -count=1 ./e2e/...
	go tool covdata textfmt -i .cover -o ../../coverage.out
	go tool covdata percent -i .cover
