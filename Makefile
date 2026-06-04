.DEFAULT_GOAL := help

COMPOSE := docker compose
GO_IMAGE := golang:1.25-alpine
GO_RUN := docker run --rm -v "$(CURDIR)":/src -w /src -e GOFLAGS=-buildvcs=false $(GO_IMAGE)

## help: list available targets
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/## //'

## up: build and start the full stack (postgres, kafka, migrate, app)
up:
	$(COMPOSE) up -d --build

## down: stop the stack and remove volumes
down:
	$(COMPOSE) down -v

## logs: follow application logs
logs:
	$(COMPOSE) logs -f app

## ps: show stack status
ps:
	$(COMPOSE) ps

## build: build the application image
build:
	$(COMPOSE) build app

## migrate-up: apply database migrations
migrate-up:
	$(COMPOSE) run --rm migrate

## migrate-down: roll back the last migration
migrate-down:
	$(COMPOSE) run --rm migrate -path=/migrations -database="postgres://postgres:postgres@postgres:5432/companies?sslmode=disable" down 1

## tidy: sync go.mod/go.sum
tidy:
	$(GO_RUN) go mod tidy

## fmt: format the code
fmt:
	$(GO_RUN) gofmt -w -s .

## vet: run go vet
vet:
	$(GO_RUN) go vet ./...

## test: run unit tests
test:
	$(GO_RUN) go test ./...

## test-integration: run integration tests in an isolated compose network
test-integration:
	@docker compose -f docker-compose.test.yml run --rm tests; \
	code=$$?; \
	docker compose -f docker-compose.test.yml down -v >/dev/null 2>&1; \
	exit $$code

## lint: run golangci-lint
lint:
	docker run --rm -v "$(CURDIR)":/src -w /src -e GOFLAGS=-buildvcs=false golangci/golangci-lint:v1.61.0 golangci-lint run

.PHONY: help up down logs ps build migrate-up migrate-down tidy fmt vet test test-integration lint
