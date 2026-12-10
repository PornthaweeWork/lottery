# Implementation Plan

This document describes **what** will be built, **how** the code is organised and
**in which order** the work is committed. It is meant to help a new contributor
understand the project quickly and continue the work.

---

## 1. Scope

| Part | Deliverable |
|------|-------------|
| User Management API | Go code: REST API + gRPC, MongoDB, JWT (HS256), logging middleware, background worker, unit tests, Docker |
| Lottery Search System | Design document only (`docs/lottery-search-design.md`) — no code |

---

## 2. Architecture (Hexagonal / Ports & Adapters)

```
                ┌─────────────────────────────────────────────┐
  HTTP (REST) ─▶│  adapter/http   ─┐                          │
                │                  ├─▶ application (use cases)─┼─▶ port.UserRepository ─▶ adapter/mongodb ─▶ MongoDB
  gRPC        ─▶│  adapter/grpc   ─┘        │                  │
                │                           ├─▶ port.PasswordHasher ─▶ adapter/security (bcrypt)
                │                           └─▶ port.TokenManager   ─▶ adapter/security (JWT HS256)
                └─────────────────────────────────────────────┘
                          ▲ domain (User, errors, validation) — no dependencies
```

Rules:

* `domain` imports nothing from the project.
* `port` contains only interfaces (+ the domain types they use).
* `application` depends on `domain` + `port` only — never on Mongo, HTTP or JWT libraries.
* `adapter/*` implement ports or drive the application. Frameworks live **only** here.
* `cmd/api` is the composition root: it wires everything and owns the process lifecycle.

### Directory layout

```
cmd/api/main.go                       composition root, graceful shutdown
internal/config/                      env-based configuration
internal/domain/                      User entity, input structs, validation, domain errors
internal/port/                        UserRepository, PasswordHasher, TokenManager interfaces
internal/application/                 UserService (register, login, CRUD)
internal/adapter/mongodb/             UserRepository implementation (official driver v2)
internal/adapter/security/            BcryptPasswordHasher, JWTTokenManager
internal/adapter/http/                handlers, router, JSON helpers
internal/adapter/http/middleware/     RequestLogger, RequireAuthentication
internal/adapter/grpc/                gRPC server + auth interceptor
internal/worker/                      UserCountReporter (runs every 10s)
api/proto/user/v1/                    user.proto + generated code
docs/                                 plan, JWT guide, API examples, lottery design
```

---

## 3. Feature checklist

### Required
- [x] User model: `ID`, `Name`, `Email` (unique), `Password` (bcrypt hash), `CreatedAt`
- [x] `POST /api/v1/auth/register` – register
- [x] `POST /api/v1/auth/login` – returns JWT
- [x] JWT signed with HS256, validated by middleware, protects `/api/v1/users/*`
- [x] `POST /api/v1/users` create, `GET /api/v1/users/{id}`, `GET /api/v1/users`,
      `PATCH /api/v1/users/{id}` (name/email), `DELETE /api/v1/users/{id}`
- [x] Official MongoDB Go driver, unique index on `email`
- [x] Logging middleware: method, path, status, duration
- [x] Goroutine logging total user count every 10 seconds
- [x] Unit tests with `testing` package, MongoDB mocked through the `UserRepository` port

### Bonus
- [x] Docker + docker-compose (API + MongoDB)
- [x] Go interfaces abstracting MongoDB (ports)
- [x] Input validation (required fields, email format, password length)
- [x] Graceful shutdown with `signal.NotifyContext` + `context.Context`
- [x] gRPC `CreateUser` / `GetUser` with JWT in metadata (`authorization: Bearer <token>`)
- [x] Hexagonal architecture

---

## 4. Naming conventions

* Interfaces describe a capability: `UserRepository`, `PasswordHasher`, `TokenManager`.
* Methods are verbs + nouns and stay generic: `Create`, `FindByID`, `FindByEmail`, `List`,
  `Update`, `Delete`, `Count`, `Hash`, `Compare`, `GenerateToken`, `ParseToken`.
* Service use-cases read like sentences: `RegisterUser`, `AuthenticateUser`, `CreateUser`,
  `GetUserByID`, `ListUsers`, `UpdateUser`, `DeleteUser`.
* Constructors are always `NewXxx`.
* Errors are sentinel values in `domain` (`ErrUserNotFound`, `ErrEmailAlreadyExists`, ...)
  and mapped to HTTP / gRPC status codes in one place per adapter.

---

## 5. Commit plan (in order)

| # | Commit message | Content |
|---|----------------|---------|
| 1 | `chore: initialize Go module, project layout and implementation plan` | go.mod, .gitignore, Makefile, this plan |
| 2 | `feat(domain): add User entity, input validation and domain errors` | domain package + tests |
| 3 | `feat(port): define repository, password hasher and token manager interfaces` | port package |
| 4 | `feat(security): add bcrypt password hasher and HS256 JWT token manager` | security adapter + tests |
| 5 | `feat(mongodb): implement UserRepository with the official MongoDB driver` | mongodb adapter, unique email index |
| 6 | `feat(application): add UserService use cases for auth and user CRUD` | service + tests with mock repository |
| 7 | `feat(http): add REST handlers, router, JWT auth and request logging middleware` | HTTP adapter + tests |
| 8 | `feat(worker): log total user count every 10 seconds in background goroutine` | worker + test |
| 8a | `fix: align timestamp precision with MongoDB and log readable durations` | small fixes found during the end-to-end smoke test |
| 9 | `feat(cmd): wire dependencies with env config and graceful shutdown` | config + main |
| 10 | `feat(grpc): add CreateUser/GetUser gRPC service secured by JWT metadata` | proto, generated code, server, interceptor, tests |
| 11 | `build(docker): add Dockerfile and docker-compose for API and MongoDB` | container setup |
| 12 | `docs: add README with setup, JWT guide, API examples and design decisions` | README + docs |
| 13 | `docs(lottery): add lottery search system design proposal` | design document |
