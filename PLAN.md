# Development Plan: SSH Key Store Service

## Architecture Overview

A microservice for storing users' public SSH keys with admin-managed contours, Keycloak-based authentication, a REST API, and an Angular frontend (including a built-in "Pakistan" terminal and a user-lookup page).

---

## Tech Stack

| Layer     | Technology                                         |
|-----------|----------------------------------------------------|
| Backend   | Go 1.21 (Gin, GORM, Viper, Zap)                    |
| Database  | PostgreSQL 16                                      |
| Auth      | Keycloak (OIDC / OAuth2)                           |
| Frontend  | Angular 17+                                        |
| Config    | JSON file + `SSH_KEY_STORE_*` env vars             |
| Logging   | Structured JSON logs (Zap)                         |
| Scaling   | Stateless backend + PostgreSQL connection pooling  |
| Container | Docker + Docker Compose                            |

---

## Project Layout

```
ssh-key-store/
├── cmd/
│   └── server/
│       └── main.go              # Entry point, router wiring
├── internal/
│   ├── config/                  # Viper-based JSON config loader
│   ├── domain/                  # Pure domain models & errors
│   ├── repository/              # GORM DAOs
│   ├── service/                 # Business logic
│   ├── handler/                 # HTTP handlers (Gin)
│   └── middleware/              # Auth, logging, (future: rate limiting)
├── migrations/                  # SQL migrations (reference / manual)
├── frontend/
│   ├── src/app/
│   │   ├── core/
│   │   │   ├── auth/            # Keycloak adapter, AuthGuard
│   │   │   ├── interceptors/    # Bearer token interceptor
│   │   │   └── services/        # ApiService
│   │   ├── features/
│   │   │   ├── auth/            # Login page
│   │   │   ├── keys/            # "My Keys" page
│   │   │   ├── contours/        # Admin: contour management
│   │   │   ├── users/           # User lookup (keys grouped by contour)
│   │   │   ├── terminal/        # Pakistan Terminal REPL
│   │   │   └── export/          # Export UI
│   │   └── shared/
│   └── Dockerfile
├── docker-compose.yml
├── config.json
├── Dockerfile
├── Makefile
├── README.md
└── AGENTS.md
```

---

## Data Model (PostgreSQL)

```sql
-- Contours (environments / namespaces)
CREATE TABLE contours (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(255) NOT NULL UNIQUE,
    description TEXT,
    created_by  VARCHAR(255) NOT NULL,       -- Keycloak user sub
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ,
    is_active   BOOLEAN DEFAULT TRUE
);

-- User SSH public keys
CREATE TABLE user_keys (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    contour_id  UUID NOT NULL REFERENCES contours(id) ON DELETE CASCADE,
    user_id     VARCHAR(255) NOT NULL,       -- Keycloak sub
    username    VARCHAR(255) NOT NULL,       -- preferred_username (denormalized)
    public_key  TEXT NOT NULL,
    name        VARCHAR(255),
    fingerprint VARCHAR(255) NOT NULL,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ
);

-- Indexes for horizontal scaling and lookup
CREATE UNIQUE INDEX idx_key_contour_fp ON user_keys(contour_id, fingerprint);
CREATE INDEX idx_user_keys_contour    ON user_keys(contour_id);
CREATE INDEX idx_user_keys_user       ON user_keys(user_id);
CREATE INDEX idx_user_keys_username   ON user_keys(username);
```

Notes:
- Only **public** keys are stored. There is no `private_key` column anywhere in the system.
- `username` is denormalized from the Keycloak token so the `/users/{username}/keys` lookup is a single indexed query.

---

## REST API

### Public endpoints (no authentication)

```
GET  /api/v1/contours
     → list of active contours (id, name) for UI dropdowns

GET  /api/v1/contours/{contourId}/keys?format=json|authorized_keys
     → all keys in a contour, either as JSON or plain authorized_keys text

GET  /api/v1/users/{username}/keys[?contour_id=<uuid>]
     → all keys owned by a username, grouped by contour, with full public_key
       ready for copy-paste. Optional contour_id narrows the result to one contour.
```

### User endpoints (Bearer JWT)

```
GET    /api/v1/my/keys[?contour_id=<uuid>]   → caller's own keys
POST   /api/v1/contours/{contourId}/keys     → add a new key
DELETE /api/v1/contours/{contourId}/keys/{id} → delete own key
```

### Admin endpoints (role `ssh-admin`)

```
GET    /api/v1/admin/contours           → list all contours
POST   /api/v1/admin/contours           → create a contour
GET    /api/v1/admin/contours/{id}      → contour details
PUT    /api/v1/admin/contours/{id}      → update a contour
DELETE /api/v1/admin/contours/{id}      → delete a contour (cascades)
```

Admins can also delete any user's key via `DELETE /contours/{contourId}/keys/{id}`.

---

## Configuration (`config.json`)

```json
{
  "server": {
    "port": 8080,
    "read_timeout_sec": 30,
    "write_timeout_sec": 30
  },
  "database": {
    "host": "localhost",
    "port": 5432,
    "name": "sshkeystore",
    "user": "app",
    "password": "${DB_PASSWORD}",
    "max_open_conns": 25,
    "max_idle_conns": 10
  },
  "keycloak": {
    "url": "https://keycloak.example.com",
    "realm": "myrealm",
    "client_id": "ssh-key-store",
    "admin_role": "ssh-admin"
  },
  "logging": {
    "level": "info",
    "format": "json",
    "output": "stdout"
  },
  "export": {
    "allow_unauthenticated": true,
    "rate_limit_rps": 10
  }
}
```

---

## Logging

Structured JSON logs include the following fields:

```json
{
  "timestamp": "2026-04-18T17:35:21Z",
  "level": "info",
  "service": "ssh-key-store",
  "instance_id": "pod-abc123",
  "trace_id": "uuid",
  "user": "john.doe",
  "contour": "production",
  "action": "key.uploaded",
  "ip": "10.0.0.1",
  "latency_ms": 12
}
```

Logged events include: HTTP requests/responses, auth events, CRUD operations, and errors with stack traces.

---

## Horizontal Scaling

- The backend is **stateless** — all state lives in PostgreSQL.
- JWTs are verified locally against Keycloak's public keys (JWKS, cached in-process). No session storage required.
- Configuration is read once at startup; in Kubernetes mount `config.json` as a ConfigMap.
- `instance_id` in logs is sourced from the `HOSTNAME` env var.
- Health probes: `GET /health/live` and `GET /health/ready` (the latter pings the DB).
- Recommendation: deploy `PgBouncer` in front of PostgreSQL when running more than ~3 replicas.

---

## Implementation Milestones

```
Phase 1 — Backend Core (Sprint 1)   ✅
  ├── Project scaffold, config loader, structured logging
  ├── DB migrations
  ├── Keycloak JWT middleware
  ├── CRUD for contours (admin)
  └── CRUD for keys (user)

Phase 2 — API & Export (Sprint 2)   ✅
  ├── Public export endpoint
  ├── SSH public key format validation
  ├── Fingerprint (SHA256) computation on save
  └── Public lookup by username (grouped by contour)

Phase 3 — Angular Frontend (Sprint 3)   ✅
  ├── Keycloak Angular adapter + route guards
  ├── Admin UI: contour management
  ├── User UI: key upload / listing / deletion
  ├── Public-key copy-paste UX (Copy buttons, full key on every screen)
  ├── Pakistan Terminal REPL (help, keys, add-key, rm-key, cat-key,
  │   user-keys, export, history, clear, …)
  └── User-lookup page (/users)

Phase 4 — Production Hardening (Sprint 4)   🔜
  ├── Rate limiting on public endpoints
  ├── Audit log table (who did what, when)
  ├── Docker multi-stage builds (done), health checks (done)
  ├── K8s manifests (Deployment, Service, HPA, ConfigMap, Secret)
  └── Observability (metrics, traces)
```

---

## `AGENTS.md` (Kilo conventions)

See the root `AGENTS.md` for project conventions:
- Code style and linters
- How to run migrations
- How to run tests
- Which environment variables are required
