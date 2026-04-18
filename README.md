# SSH Key Store Service

A microservice for storing users' public SSH keys with admin-managed contours (environments/namespaces), Keycloak-based authentication, and a REST API. Shipped with an Angular frontend that includes a regular UI, a built-in "Pakistan" terminal, and a dedicated user-lookup page.

## Table of Contents

- [Architecture](#architecture)
- [Tech Stack](#tech-stack)
- [Running](#running)
  - [With Docker](#with-docker)
  - [Locally](#locally)
- [Configuration](#configuration)
- [API](#api)
- [Frontend](#frontend)
- [Deployment](#deployment)
- [Testing](#testing)
- [Roadmap](#roadmap)

## Architecture

```
┌─────────┐    ┌───────────┐    ┌──────────┐    ┌──────────┐    ┌──────────┐
│ Angular │────│   Gin     │────│ Service  │────│Repo (ORM)│────│PostgreSQL│
│ Frontend│    │  Handler  │    │ Business │    │  GORM    │    │          │
│   UI    │    │           │    │  Logic   │    │          │    │          │
└─────────┘    └───────────┘    └──────────┘    └──────────┘    └──────────┘
                     ▲
                     │
                     ▼
                ┌───────────┐
                │  Keycloak │
                │  (OIDC)   │
                └───────────┘
```

- **Backend** — Go 1.21, Gin, GORM, Viper, Zap, JWT
- **Frontend** — Angular 17+ (located in `frontend/`)
- **Auth** — Keycloak OIDC
- **Database** — PostgreSQL
- **Container** — Docker + Docker Compose

## Tech Stack

| Layer           | Technology                     |
|-----------------|--------------------------------|
| Language        | Go 1.21                        |
| HTTP            | Gin                            |
| ORM             | GORM v2                        |
| Database        | PostgreSQL 16                  |
| Configuration   | Viper (JSON + env vars)        |
| Logging         | Zap (structured JSON)          |
| Authentication  | JWT (Keycloak)                 |
| Containerization| Docker + Docker Compose        |

## Running

### With Docker

```bash
# Clone the repository
git clone <repo-url>
cd ssh-key-store

# Build and start all services
make docker-build
make docker-run

# Or use docker-compose directly
docker-compose up -d
```

Services:
- **Backend API**: http://localhost:8081
- **Frontend**: http://localhost:4200
- **Keycloak**: http://localhost:8080 (admin/admin)
- **PostgreSQL**: localhost:5432 (user: `app`, password: `localpass`)

### Locally

```bash
# Install dependencies
go mod download

# Prepare configuration (or use config.json)
cp config.json config.local.json
# Edit config.local.json — set DB_PASSWORD and the Keycloak URL

# Start PostgreSQL and Keycloak (docker-compose works fine)

# Run migrations (GORM auto-migrate runs on startup)
make run
```

## Configuration

Configuration is loaded from `config.json` and overridden by `SSH_KEY_STORE_*` environment variables.

**Example `config.json`:**
```json
{
  "server": {
    "port": 8080,
    "host": "0.0.0.0"
  },
  "database": {
    "host": "localhost",
    "port": 5432,
    "name": "sshkeystore",
    "user": "app",
    "password": "yourpassword"
  },
  "keycloak": {
    "url": "http://localhost:8080",
    "realm": "master",
    "client_id": "ssh-key-store",
    "admin_role": "ssh-admin"
  }
}
```

Environment variables prefixed with `SSH_KEY_STORE_` take precedence over the config file (e.g. `SSH_KEY_STORE_DATABASE_PASSWORD`).

## API

All endpoints are served under `/api/v1/`.

### Public endpoints (no authentication)

```
GET /contours
→ { "contours": [{ id, name }, ...] } — active contours for UI dropdowns

GET /contours/{contourId}/keys?format=json
→ { "keys": [{ id, contour_id, username, public_key, name, fingerprint, uploaded_at }, ...] }

GET /contours/{contourId}/keys?format=authorized_keys
→ plain text, one public key per line (authorized_keys format)

GET /users/{username}/keys[?contour_id=<uuid>]
→ {
    "username": "...",
    "total_keys": N,
    "contours": [
      {
        "contour_id": "...",
        "contour_name": "...",
        "keys": [{ id, contour_id, username, public_key, name, fingerprint, uploaded_at }, ...]
      }
    ]
  }
```

The `public_key` field is always returned in full (unmasked) so callers can copy/paste it directly into an `authorized_keys` file. Only public keys are stored by design — there are no private keys anywhere in this system.

### User endpoints (Bearer JWT required)

```
GET    /my/keys[?contour_id=<uuid>]     — list the caller's keys
POST   /contours/{contourId}/keys       — add a new key to a contour
DELETE /contours/{contourId}/keys/{id}  — delete own key (admins can delete any)
```

### Admin endpoints (role `ssh-admin`)

```
GET    /admin/contours          — list all contours (including inactive)
POST   /admin/contours          — create a contour
GET    /admin/contours/{id}     — contour details
PUT    /admin/contours/{id}     — update a contour
DELETE /admin/contours/{id}     — delete a contour (cascades to its keys)
```

### Health

```
GET /health/live   — liveness probe
GET /health/ready  — readiness probe (checks DB connectivity)
```

## Frontend

The Angular app lives in `frontend/` and is served by nginx on port `4200` in Docker. Pages:

| Route       | Description                                                                 |
|-------------|-----------------------------------------------------------------------------|
| `/login`    | Keycloak redirect login                                                     |
| `/keys`     | "My Keys" — list/add/delete the caller's keys, with a copyable public key   |
| `/contours` | Contours with expandable per-contour key tables (admins see all keys)       |
| `/users`    | User lookup — search by username, see keys grouped by contour, copy-paste  |
| `/terminal` | Pakistan Terminal — a busybox-style REPL over the API                      |

The Pakistan Terminal supports the following commands (run `help` inside for the full list):

- `whoami` / `contours` / `keys <contour> [--mine]`
- `add-key`, `rm-key`, `cat-key`
- `user-keys <username> [contour]` — print all keys of a user grouped by contour, with the full public key for copy-paste
- `export <contour> [--format json|authorized_keys]`
- `history`, `clear`, `echo`, `date`, `exit`

## Deployment

### Kubernetes

```yaml
# Example Deployment with 3 replicas
apiVersion: apps/v1
kind: Deployment
metadata:
  name: ssh-key-store
spec:
  replicas: 3
  selector:
    matchLabels:
      app: ssh-key-store
  template:
    metadata:
      labels:
        app: ssh-key-store
    spec:
      containers:
      - name: app
        image: ssh-key-store:latest
        ports:
        - containerPort: 8080
        env:
        - name: SSH_KEY_STORE_SERVER_PORT
          value: "8080"
        - name: SSH_KEY_STORE_DATABASE_HOST
          value: postgres-service
        # ... other variables
        readinessProbe:
          httpGet:
            path: /health/ready
            port: 8080
          initialDelaySeconds: 5
          periodSeconds: 10
        livenessProbe:
          httpGet:
            path: /health/live
            port: 8080
          initialDelaySeconds: 15
          periodSeconds: 20
```

Recommendations:
- Use `PgBouncer` when N > 3 replicas to pool DB connections.
- Mount `config.json` as a ConfigMap.
- Store secrets (DB_PASSWORD, KEYCLOAK_*) in a `Secret`.
- Enable HPA if autoscaling is required.

## Testing

```bash
# Unit tests
make test

# Coverage
make test-coverage

# Lint
make lint

# Format
make fmt
```

## Roadmap

- [x] Sprint 1: Backend core + CRUD + auth
- [x] Sprint 2: Export API + key validation + fingerprints
- [x] Sprint 3: Angular frontend (login, key management, terminal, user lookup)
- [ ] Sprint 4: Production hardening (K8s manifests, monitoring, audit logs, rate limiting)

## License

MIT
