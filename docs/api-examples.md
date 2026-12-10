# API Examples

All examples assume the server runs on `localhost:8080` (REST) and
`localhost:9090` (gRPC). Responses below are real outputs (IDs and times
will differ).

## Health check

```bash
curl -s localhost:8080/healthz
```

```json
{"status":"ok"}
```

## Register — `POST /api/v1/auth/register`

```bash
curl -s -X POST localhost:8080/api/v1/auth/register -H 'Content-Type: application/json' \
  -d '{"name":"Alice","email":"alice@example.com","password":"secret123"}'
```

`201 Created`, header `Location: /api/v1/users/6b1a44b14203648c31854523`

```json
{"id":"6b1a44b14203648c31854523","name":"Alice","email":"alice@example.com","created_at":"2026-12-10T06:20:33.941Z"}
```

Validation error — `400 Bad Request`

```bash
curl -s -X POST localhost:8080/api/v1/auth/register -H 'Content-Type: application/json' \
  -d '{"name":"","email":"not-an-email","password":"123"}'
```

```json
{
  "error": "validation failed",
  "fields": [
    {"field": "name", "message": "is required"},
    {"field": "email", "message": "must be a valid email address"},
    {"field": "password", "message": "must be at least 8 characters"}
  ]
}
```

Duplicate email — `409 Conflict`

```json
{"error":"email already exists"}
```

## Login — `POST /api/v1/auth/login`

```bash
curl -s -X POST localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.com","password":"secret123"}'
```

`200 OK`

```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "token_type": "Bearer",
  "expires_at": "2026-12-10T07:20:34Z",
  "user": {"id":"6b1a44b14203648c31854523","name":"Alice","email":"alice@example.com","created_at":"2026-12-10T06:20:33.941Z"}
}
```

Wrong email or password — `401 Unauthorized`

```json
{"error":"invalid email or password"}
```

Set the token for the following requests:

```bash
TOKEN=$(curl -s -X POST localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.com","password":"secret123"}' | jq -r .access_token)
```

## Missing or invalid token — any `/api/v1/users` route

```bash
curl -s localhost:8080/api/v1/users
```

`401 Unauthorized`

```json
{"error":"missing bearer token"}
```

## Create user — `POST /api/v1/users`

```bash
curl -s -X POST localhost:8080/api/v1/users -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"Bob","email":"bob@example.com","password":"secret123"}'
```

`201 Created`

```json
{"id":"6b1a451e816f0945874aea3e","name":"Bob","email":"bob@example.com","created_at":"2026-12-10T06:22:22.620Z"}
```

## List users — `GET /api/v1/users`

Query parameters: `limit` (default 20, max 100), `offset` (default 0).

```bash
curl -s "localhost:8080/api/v1/users?limit=10&offset=0" -H "Authorization: Bearer $TOKEN"
```

`200 OK`

```json
{
  "data": [
    {"id":"6b1a451e816f0945874aea3e","name":"Bob","email":"bob@example.com","created_at":"2026-12-10T06:22:22.620Z"},
    {"id":"6b1a44b14203648c31854523","name":"Alice","email":"alice@example.com","created_at":"2026-12-10T06:20:33.941Z"}
  ],
  "limit": 10,
  "offset": 0
}
```

## Get user — `GET /api/v1/users/{id}`

```bash
curl -s localhost:8080/api/v1/users/6b1a44b14203648c31854523 -H "Authorization: Bearer $TOKEN"
```

`200 OK`

```json
{"id":"6b1a44b14203648c31854523","name":"Alice","email":"alice@example.com","created_at":"2026-12-10T06:20:33.941Z"}
```

Unknown ID — `404 Not Found`

```json
{"error":"user not found"}
```

## Update user — `PATCH /api/v1/users/{id}`

Send `name`, `email`, or both.

```bash
curl -s -X PATCH localhost:8080/api/v1/users/6b1a44b14203648c31854523 -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"name":"Alice B"}'
```

`200 OK`

```json
{"id":"6b1a44b14203648c31854523","name":"Alice B","email":"alice@example.com","created_at":"2026-12-10T06:20:33.941Z"}
```

## Delete user — `DELETE /api/v1/users/{id}`

```bash
curl -s -i -X DELETE localhost:8080/api/v1/users/6b1a44b14203648c31854523 -H "Authorization: Bearer $TOKEN"
```

`204 No Content`

---

## gRPC

Service `user.v1.UserService` on port 9090. Every call needs
`authorization: Bearer <token>` metadata.

### CreateUser

```bash
grpcurl -plaintext -import-path api/proto -proto user/v1/user.proto \
  -H "authorization: Bearer $TOKEN" \
  -d '{"name":"Bob","email":"bob@example.com","password":"secret123"}' \
  localhost:9090 user.v1.UserService/CreateUser
```

```json
{
  "user": {
    "id": "6b1a451e816f0945874aea3e",
    "name": "Bob",
    "email": "bob@example.com",
    "createdAt": "2026-12-10T06:22:22.620Z"
  }
}
```

### GetUser

```bash
grpcurl -plaintext -import-path api/proto -proto user/v1/user.proto \
  -H "authorization: Bearer $TOKEN" -d '{"id":"6b1a451e816f0945874aea3e"}' \
  localhost:9090 user.v1.UserService/GetUser
```

### Without a token

```
ERROR:
  Code: Unauthenticated
  Message: missing authorization metadata
```

| Domain error | gRPC code |
|--------------|-----------|
| validation failed | `InvalidArgument` |
| user not found | `NotFound` |
| email already exists | `AlreadyExists` |
| invalid token | `Unauthenticated` |
| anything else | `Internal` |

---

## Server logs

Every HTTP request is logged by the logging middleware, and the background
worker logs the user count every 10 seconds:

```json
{"level":"INFO","msg":"http request","method":"POST","path":"/api/v1/auth/register","status":201,"duration":"232.345216ms"}
{"level":"INFO","msg":"grpc request","method":"/user.v1.UserService/GetUser","code":"OK","duration":"1.052477ms"}
{"level":"INFO","msg":"total users","count":2}
```
