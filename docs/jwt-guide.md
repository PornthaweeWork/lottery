# JWT Guide

The API uses **JSON Web Tokens** signed with **HMAC-SHA256 (HS256)**.

## 1. Configure the secret

The server refuses to start without `JWT_SECRET`, and the secret must be at
least 32 bytes (256 bits). Generate a strong one:

```bash
openssl rand -base64 48
```

Put it in `.env` (local run) or pass it to Docker Compose:

```bash
JWT_SECRET="$(openssl rand -base64 48)" docker compose up --build -d
```

Other settings: `JWT_ISSUER` (default `user-management-api`) and `JWT_TTL`
(default `1h`).

> Rotating `JWT_SECRET` immediately invalidates every issued token.

## 2. Obtain a token

Register once, then log in:

```bash
curl -s -X POST localhost:8080/api/v1/auth/register -H 'Content-Type: application/json' \
  -d '{"name":"Alice","email":"alice@example.com","password":"secret123"}'
```

```bash
curl -s -X POST localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.com","password":"secret123"}'
```

Response:

```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "token_type": "Bearer",
  "expires_at": "2026-12-10T07:20:34Z",
  "user": { "id": "6b1a44b14203648c31854523", "name": "Alice", "email": "alice@example.com", "created_at": "2026-12-10T06:20:33.941Z" }
}
```

Save the token in a shell variable (requires `jq`):

```bash
TOKEN=$(curl -s -X POST localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.com","password":"secret123"}' | jq -r .access_token)
```

## 3. Use the token

### REST

Send it in the `Authorization` header:

```bash
curl -s localhost:8080/api/v1/users -H "Authorization: Bearer $TOKEN"
```

### gRPC

Send it in the `authorization` metadata (example with
[grpcurl](https://github.com/fullstorydev/grpcurl); the server has no
reflection, so point grpcurl at the proto file):

```bash
grpcurl -plaintext -import-path api/proto -proto user/v1/user.proto \
  -H "authorization: Bearer $TOKEN" -d '{"id":"<user id>"}' \
  localhost:9090 user.v1.UserService/GetUser
```

## 4. Token contents

Header:

```json
{ "alg": "HS256", "typ": "JWT" }
```

Payload:

```json
{
  "email": "alice@example.com",
  "sub": "6b1a44b14203648c31854523",
  "iss": "user-management-api",
  "iat": 1797056434,
  "nbf": 1797056434,
  "exp": 1797060034
}
```

| Claim | Meaning |
|-------|---------|
| `sub` | User ID |
| `email` | User email at login time |
| `iss` | Issuer, must equal `JWT_ISSUER` |
| `iat` / `nbf` | Issued at / not valid before |
| `exp` | Expiry (`iat + JWT_TTL`) |

## 5. What the middleware checks

`RequireAuthentication` (REST) and `UnaryAuthInterceptor` (gRPC) reject the
request with **401 / Unauthenticated** when:

* the header/metadata is missing or not in the form `Bearer <token>`;
* the signature does not match `JWT_SECRET`;
* the algorithm is anything other than HS256 (including `none`);
* the issuer is different from `JWT_ISSUER`;
* the token is expired, not yet valid, or has no `exp` / `sub`.

On success, the claims are stored in the request context and can be read by
handlers with `middleware.ClaimsFromContext(ctx)`.

## 6. Expired token

Log in again to receive a new token. Refresh tokens are intentionally out of
scope for this exercise.
