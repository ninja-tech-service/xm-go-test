# XM Companies Microservice

A production-ready Go microservice for managing companies. It exposes a REST API
(Create / Patch / Delete / Get-one), gates mutations behind JWT authentication, and
emits an event on every mutation using the **transactional outbox** pattern with Kafka.

The entire workflow — build, run, test, lint — is driven through Docker; no local Go
toolchain is required.

## Contents

- [Quick start](#quick-start)
- [API](#api)
- [Architecture](#architecture)
- [Configuration](#configuration)
- [Testing & linting](#testing--linting)
- [Design decisions & trade-offs](#design-decisions--trade-offs)
- [Production notes](#production-notes)

## Quick start

Requirements: Docker (with Compose v2).

```bash
make up        # build the app and start postgres, kafka, migrations, and the API
make logs      # follow application logs
make down      # stop everything and remove volumes
```

The API is then available at `http://localhost:8080`.

> **Host port conflicts.** If `5432` or `8080` are already in use on your machine,
> override them: `APP_PORT=18080 POSTGRES_PORT=15432 make up`.

Smoke test:

```bash
# 1. Obtain a token (default seed credentials: admin / admin)
TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -d '{"username":"admin","password":"admin"}' | jq -r .token)

# 2. Create a company (auth required)
curl -s -X POST http://localhost:8080/api/v1/companies \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"name":"Acme","description":"demo","amount_of_employees":10,"registered":true,"type":"Corporations"}'

# 3. Read it back (public)
curl -s http://localhost:8080/api/v1/companies/<id>
```

## API

Interactive docs: **Swagger UI at `/swagger/`** (raw spec at `/openapi.yaml`). With the
stack up: <http://localhost:8080/swagger/>. The UI supports "Authorize" — paste a token
from `/auth/login` to try the protected endpoints.

Base path: `/api/v1`. Request and response bodies are JSON.

| Method | Path                  | Auth | Success | Errors                          |
|--------|-----------------------|------|---------|---------------------------------|
| POST   | `/auth/login`         | no   | 200     | 400, 401                        |
| POST   | `/companies`          | yes  | 201     | 400, 401, 409                   |
| GET    | `/companies/{id}`     | no   | 200     | 400, 404                        |
| PATCH  | `/companies/{id}`     | yes  | 200     | 400, 401, 404, 409              |
| DELETE | `/companies/{id}`     | yes  | 204     | 400, 401, 404                   |

Health: `GET /healthz` (liveness), `GET /readyz` (readiness — pings the database).
Docs: `GET /swagger/` (Swagger UI), `GET /openapi.yaml` (OpenAPI 3.0 spec).

### Company model

| Field                 | Type    | Rules                                                            |
|-----------------------|---------|-----------------------------------------------------------------|
| `id`                  | UUID    | server-generated                                                |
| `name`                | string  | required, ≤ 15 chars, **unique**                                |
| `description`         | string  | optional, ≤ 3000 chars                                          |
| `amount_of_employees` | int     | required                                                        |
| `registered`          | bool    | required                                                        |
| `type`                | string  | required: `Corporations`, `NonProfit`, `Cooperative`, `Sole Proprietorship` |

### PATCH semantics

PATCH is a true partial update. Only the fields present in the request body are
changed; omitted fields are untouched. Because the fields are decoded as pointers,
an explicit `"registered": false` or `"amount_of_employees": 0` is applied, whereas
an omitted field is left as-is. An empty body (`{}`) is rejected with `400`.

### Errors

Errors return `{"error": "...", "message": "..."}` with the appropriate status code
(`400` validation/bad body, `401` unauthenticated, `404` not found, `409` duplicate
name, `500` internal). Internal details are never leaked to clients.

### Authentication

`POST /auth/login` with seed credentials returns a JWT:

```json
{ "token": "<jwt>", "token_type": "Bearer", "expires_in": 3600 }
```

Send it on mutating requests as `Authorization: Bearer <token>`. `GET` is public.

## Architecture

Clean, layered separation with dependencies pointing inward; each layer talks to the
next through an interface, which keeps the core testable in isolation.

```
transport/http  ──▶  service  ──▶  repository/postgres  ──▶  PostgreSQL
   (chi, DTOs,        (business      (pgx, transactional
    JWT, validation)   rules,         outbox writes)
                       outbox events)
                                          │
                          event (relay) ──┘──▶  Kafka  (companies.events)
```

- **`internal/domain`** — `Company`, `Type` enum, invariants (`Validate`), domain errors, `OutboxEvent`.
- **`internal/service`** — orchestrates operations, enforces invariants, builds outbox events.
- **`internal/repository/postgres`** — pgx CRUD; each mutation writes the company change **and** the outbox row in a single transaction.
- **`internal/event`** — Kafka publisher + the outbox relay that drains unpublished rows to the broker.
- **`internal/transport/http`** — chi router, request/response DTOs, validation, JWT middleware, error mapping.
- **`internal/auth`** — JWT issue/verify, seed-credential check.
- **`internal/config`**, **`internal/logger`** — config (YAML + env) and structured logging.

### Events: transactional outbox

A naive "write to DB, then publish to Kafka" has a dual-write problem: a crash between
the two leaves the system inconsistent (event lost, or published without the DB change).

Instead, every mutation writes the company change **and** an `outbox` row in the same
DB transaction — so they commit or roll back together. A background **relay** polls
unpublished rows (`FOR UPDATE SKIP LOCKED`), publishes them to Kafka, and marks them
sent. If the broker is down the rows simply remain for the next pass. This gives
**at-least-once** delivery with no lost or phantom events.

Event envelope on `companies.events` (keyed by company id):

```json
{
  "event_id": "…",
  "event_type": "company.created | company.updated | company.deleted",
  "company_id": "…",
  "occurred_at": "2026-01-01T00:00:00Z",
  "payload": { … }
}
```

## Configuration

Configuration loads from `config.yaml` if present, then environment variables override
it (12-factor friendly). See `.env.example` for the full list.

| Env var                     | Default                  | Description                          |
|-----------------------------|--------------------------|--------------------------------------|
| `SERVER_PORT`               | `8080`                   | HTTP listen port                     |
| `SERVER_SHUTDOWN_TIMEOUT`   | `15s`                    | Graceful shutdown drain time         |
| `LOG_LEVEL` / `LOG_FORMAT`  | `info` / `json`          | Logging                              |
| `DATABASE_URL`              | `postgres://…/companies` | Postgres DSN                         |
| `DATABASE_MAX_CONNS`        | `10`                     | Connection pool size                 |
| `JWT_SECRET`                | `dev-secret-change-me`   | JWT signing secret — **change in prod** |
| `JWT_TTL`                   | `1h`                     | Token lifetime                       |
| `AUTH_USERNAME` / `AUTH_PASSWORD` | `admin` / `admin`  | Seed login — **change in prod**      |
| `KAFKA_ENABLED`             | `true`                   | Toggle the outbox relay              |
| `KAFKA_BROKERS`             | `localhost:9092`         | Comma-separated brokers              |
| `KAFKA_TOPIC`               | `companies.events`       | Event topic                          |
| `KAFKA_RELAY_POLL_INTERVAL` | `2s`                     | Relay poll cadence                   |
| `KAFKA_RELAY_BATCH_SIZE`    | `100`                    | Max events per relay batch           |

## Testing & linting

```bash
make test              # unit tests (no external dependencies)
make test-integration  # integration + end-to-end tests against real Postgres & Kafka
make lint              # golangci-lint
```

- **Unit tests** — domain validation, service logic (mocked repo), HTTP handlers
  (`httptest`), JWT, and the relay (mocked store/publisher).
- **Integration tests** (`//go:build integration`) — the pgx repository against a real
  Postgres, including the unique-name conflict and the outbox rollback-on-publish-error.
- **End-to-end** (`test/e2e`) — drives the full HTTP API in-process against real
  Postgres and Kafka, asserting the lifecycle and that events are published.

Integration tests run in an isolated Compose project (`docker-compose.test.yml`) with no
host port mappings, so they never collide with a local Postgres/Kafka.

## Design decisions & trade-offs

- **PostgreSQL + pgx** — relational integrity (the unique-name constraint is enforced by
  the database, making it race-safe rather than a check-then-insert).
- **Transactional outbox over direct publish** — chosen for guaranteed event delivery;
  the cost is a small relay component and at-least-once (rather than exactly-once)
  semantics, so consumers should be idempotent.
- **`segmentio/kafka-go`** — pure Go, so the Docker build stays CGO-free and small.
- **Validation in two places by intent** — the HTTP layer validates request shape;
  the domain enforces invariants regardless of transport.
- **GET is public** — the brief only requires auth for create/update/delete. Easily
  changed by moving the route under the auth group.

### Out of scope (deliberately)

List/pagination, RBAC/roles, refresh tokens, and rate limiting were left out to keep the
service focused on the brief. The structure makes each straightforward to add.

## Production notes

- **Change the secrets.** Override `JWT_SECRET` and `AUTH_PASSWORD` (and ideally replace
  the seed-user login with a real identity provider).
- The container runs as a **non-root** user with a healthcheck; the binary is a static,
  stripped build in a minimal Alpine image.
- The server performs **graceful shutdown** on SIGTERM/SIGINT, draining in-flight
  requests and stopping the relay cleanly.
- Migrations are versioned (`golang-migrate`) and applied by a dedicated Compose step
  before the app starts.

## Project layout

```
cmd/server          entry point, wiring, graceful shutdown
internal/
  domain            core types, invariants, errors, events
  service           business logic + outbox event construction
  repository/postgres pgx CRUD, transactional outbox, relay queries
  event             kafka publisher + outbox relay
  transport/http    chi router, handlers, DTOs, JWT middleware
  auth              JWT + seed-credential authentication
  apidocs           embedded OpenAPI spec (served at /openapi.yaml + /swagger)
  config, logger    configuration and structured logging
migrations          SQL schema migrations
test/e2e            end-to-end API + events test
```
