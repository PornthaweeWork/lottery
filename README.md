# Backend Golang Coding Test

This repository contains two parts:

| Part | What is here |
|------|--------------|
| **User Management API** | A Go service (REST + gRPC) backed by MongoDB with JWT authentication |
| **Lottery Search System** | A design proposal only — see [`docs/lottery-search-design.md`](docs/lottery-search-design.md) |

Further documentation:

* [`docs/PLAN.md`](docs/PLAN.md) – implementation plan, architecture and commit plan
* [`docs/jwt-guide.md`](docs/jwt-guide.md) – how to obtain and use JWT tokens
* [`docs/api-examples.md`](docs/api-examples.md) – sample requests and responses (REST and gRPC)
* [`docs/TUTORIAL.md`](docs/TUTORIAL.md) – step-by-step lessons for rebuilding this project (Thai)

---

## Features

| Requirement | Where |
|-------------|-------|
| User model (`ID`, `Name`, `Email` unique, `Password` hashed, `CreatedAt`) | `internal/domain/user.go`, unique index in `internal/adapter/mongodb` |
| Register / login returning JWT | `POST /api/v1/auth/register`, `POST /api/v1/auth/login` |
| JWT (HS256) validated by middleware | `internal/adapter/security/token_manager.go`, `internal/adapter/http/middleware/auth.go` |
| Create / get / list / update / delete user | `/api/v1/users…` (JWT required) |
| Official MongoDB driver | `go.mongodb.org/mongo-driver/v2` |
| Logging middleware (method, path, status, duration) | `internal/adapter/http/middleware/logging.go` |
| Goroutine logging user count every 10s | `internal/worker/user_count_reporter.go` |
| Unit tests with `testing` + mocked MongoDB | `*_test.go`, mocks in `internal/port/mock` |
| **Bonus**: Docker + docker-compose | `Dockerfile`, `docker-compose.yml` |
| **Bonus**: interfaces abstracting MongoDB | `internal/port` |
| **Bonus**: input validation | `internal/domain/validation.go` |
| **Bonus**: graceful shutdown with `context.Context` | `cmd/api/main.go` |
| **Bonus**: gRPC `CreateUser` / `GetUser` secured by JWT metadata | `api/proto/user/v1`, `internal/adapter/grpc` |
| **Bonus**: hexagonal architecture | see below |

---

## Quick start

### Option A – Docker Compose (recommended)

```bash
docker compose up --build -d
```

* REST API: http://localhost:8080
* gRPC API: localhost:9090
* MongoDB: localhost:27017

Use your own secret instead of the development default:

```bash
JWT_SECRET="$(openssl rand -base64 48)" docker compose up --build -d
```

Stop everything:

```bash
docker compose down
```

### Option B – Run locally

Requirements: Go 1.26+, a running MongoDB (for example `docker compose up -d mongo`).

```bash
cp .env.example .env
```

```bash
set -a && source .env && set +a && go run ./cmd/api
```

### Try it

```bash
curl -s -X POST localhost:8080/api/v1/auth/register -H 'Content-Type: application/json' \
  -d '{"name":"Alice","email":"alice@example.com","password":"secret123"}'
```

```bash
TOKEN=$(curl -s -X POST localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.com","password":"secret123"}' | jq -r .access_token)
```

```bash
curl -s localhost:8080/api/v1/users -H "Authorization: Bearer $TOKEN"
```

More examples: [`docs/api-examples.md`](docs/api-examples.md).

---

## Configuration

All settings come from environment variables (see `.env.example`).

| Variable | Default | Description |
|----------|---------|-------------|
| `HTTP_ADDR` | `:8080` | REST listen address |
| `GRPC_ADDR` | `:9090` | gRPC listen address |
| `MONGO_URI` | `mongodb://localhost:27017` | MongoDB connection string |
| `MONGO_DATABASE` | `user_management` | Database name |
| `MONGO_CONNECT_TIMEOUT` | `10s` | Connect / ping timeout |
| `JWT_SECRET` | **required** | HMAC secret, at least 32 bytes |
| `JWT_ISSUER` | `user-management-api` | `iss` claim, verified on every request |
| `JWT_TTL` | `1h` | Token lifetime |
| `BCRYPT_COST` | `12` | bcrypt work factor |
| `USER_COUNT_INTERVAL` | `10s` | Background user count log interval |
| `SHUTDOWN_TIMEOUT` | `15s` | Max time to drain requests on shutdown |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

---

## API overview

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| GET | `/healthz` | – | Liveness check |
| POST | `/api/v1/auth/register` | – | Register a user |
| POST | `/api/v1/auth/login` | – | Login, returns JWT |
| POST | `/api/v1/users` | JWT | Create a user |
| GET | `/api/v1/users?limit=&offset=` | JWT | List users (default 20, max 100) |
| GET | `/api/v1/users/{id}` | JWT | Get a user |
| PATCH | `/api/v1/users/{id}` | JWT | Update `name` and/or `email` |
| DELETE | `/api/v1/users/{id}` | JWT | Delete a user |

gRPC (`user.v1.UserService`, metadata `authorization: Bearer <token>`): `CreateUser`, `GetUser`.

### Error format

```json
{
  "error": "validation failed",
  "fields": [{ "field": "email", "message": "must be a valid email address" }]
}
```

| Status | When |
|--------|------|
| 400 | Invalid JSON, unknown field, validation error |
| 401 | Missing/invalid token, wrong email or password |
| 404 | User not found (including malformed IDs) |
| 409 | Email already exists |
| 500 | Unexpected error (details only in server logs) |

---

## Architecture

Hexagonal (ports & adapters). Dependencies always point inward:

```
cmd/api (composition root)
   │
   ├── adapter/http ─────┐
   ├── adapter/grpc ─────┤ drive
   │                     ▼
   │               application  (UserService – use cases)
   │                     │ uses ports
   │                     ▼
   │                  port  (UserRepository, PasswordHasher, TokenManager)
   │                     ▲ implemented by
   ├── adapter/mongodb ──┤
   └── adapter/security ─┘
                domain  (User, validation, errors) – imported by everyone, imports nothing
```

```
api/proto/user/v1/            gRPC contract + generated code
cmd/api/                      main: wiring, servers, graceful shutdown
internal/config/              environment configuration
internal/domain/              entities, input validation, domain errors
internal/port/                interfaces (ports)
internal/port/mock/           hand-written mocks for tests
internal/application/         UserService use cases
internal/adapter/mongodb/     MongoDB repository
internal/adapter/security/    bcrypt + JWT
internal/adapter/http/        REST handlers, router, middleware
internal/adapter/grpc/        gRPC server and interceptors
internal/worker/              background jobs
```

---

## Testing

```bash
make test
```

Runs every unit test with the race detector. MongoDB is mocked through the
`port.UserRepository` interface (`internal/port/mock`), so no database is
needed. HTTP and gRPC tests drive the real router / gRPC server (via
`httptest` and `bufconn`) on top of the real `UserService`.

Integration test against a real MongoDB:

```bash
docker compose up -d mongo
```

```bash
make test-integration
```

Regenerate gRPC code after editing `user.proto` (needs `buf`, `protoc-gen-go`, `protoc-gen-go-grpc`):

```bash
make proto
```

---

## Assumptions and design decisions

* **Registration vs. create user** – `POST /auth/register` is public (sign-up);
  `POST /users` does the same thing but requires a JWT (an authenticated user
  or admin creating an account). Both share one use case.
* **Authorization scope** – the brief only asks for authentication, so any
  authenticated user may read, update or delete any user. Role-based access
  (e.g. "only admins or the owner may update/delete") would be the next step;
  the claims are already in the request context (`middleware.ClaimsFromContext`).
* **Email** is trimmed and lower-cased before storage, making the unique index
  effectively case-insensitive.
* **Password** – 8 to 72 bytes (bcrypt ignores bytes beyond 72), hashed with
  bcrypt cost 12. The hash is never returned by any API.
* **Login errors** – the same `401 invalid email or password` is returned for
  an unknown email and a wrong password to avoid account enumeration.
* **JWT** – HS256 only (other algorithms, including `none`, are rejected),
  `sub` = user ID, `iss` and `exp` are verified, secret must be ≥ 32 bytes.
  No refresh tokens; tokens are short-lived (1h by default).
* **Invalid ObjectIDs** return 404 rather than 400 – the ID format is an
  implementation detail of the storage adapter.
* **Update** uses `PATCH` with optional fields; at least one of `name` / `email`
  must be given. Changing the email to an existing one returns 409.
* **List** is paginated with `limit` / `offset` (default 20, max 100) sorted by
  newest first, backed by an index on `created_at`.
* **Standard library first** – routing uses Go 1.22+ `http.ServeMux` patterns,
  logging uses `log/slog`, validation is hand-written. Third-party
  dependencies are limited to the MongoDB driver, `golang-jwt`, `x/crypto`
  and gRPC.
* **Mocks** are small hand-written structs with function fields instead of a
  code generator, which keeps tests readable and dependency-free.
* **User count reporter** runs in its own goroutine, stops when the root
  context is cancelled and is awaited during shutdown.
