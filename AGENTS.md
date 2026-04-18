# AGENTS.md — Project Conventions

## Build & Development Commands

```bash
# Download dependencies
go mod download && go mod tidy

# Build binary
make build

# Run locally (requires PostgreSQL and Keycloak)
make run

# Run tests
make test

# Run with coverage
make test-coverage

# Lint and format
make fmt
make vet
make lint

# Run migrations (GORM auto-migrate on startup by default)
# For manual SQL migrations: use psql or run via app with `make migrate-up`

# Docker
make docker-build
make docker-run
make docker-stop

# Dev with air (hot reload)
make dev
```

## Code Structure (Go Standard Layout)

```
project/
├── cmd/
│   └── server/          # Main application entry point
├── internal/            # Private application logic
│   ├── config/          # Configuration loading (Viper)
│   ├── domain/          # Domain models and business rules
│   ├── repository/      # Database access layer (GORM)
│   ├── service/         # Business logic layer
│   ├── handler/         # HTTP handlers ( Gin routes )
│   └── middleware/      # Auth, logging, rate limiting
├── migrations/          # SQL migration files (for reference / manual use)
├── pkg/                 # Shared utilities (if any)
├── config.json          # Main configuration file
├── Dockerfile
├── docker-compose.yml
├── Makefile
├── go.mod
├── go.sum
├── README.md
└── AGENTS.md
```

## Architecture: MVC-ish with Clean Layers

```
Request → Handler (router) → Service → Repository → Database
        ←           ←           ←           ←
      Response    Business     Domain      SQL/GORM
```

- **Handler**: HTTP concerns only (parsing request, status codes, JSON response)
- **Service**: Business logic, validation, orchestration
- **Repository**: Data access (CRUD), GORM queries
- **Domain**: Pure business entities (no dependencies)

## Configuration

- Config loaded via Viper from `config.json` + environment variables
- Environment variables prefixed with `SSH_KEY_STORE_` (e.g. `SSH_KEY_STORE_SERVER_PORT`)
- Supported environment names: `development`, `staging`, `production`

## Database

- **PostgreSQL** with GORM ORM
- Auto-migration runs on startup (`db.AutoMigrate()`)
- For production, use `golang-migrate` tool with SQL files in `migrations/`
- Connection pooling configured via config

## Logging

- Structured JSON logs via **Zap** in production, console in dev
- Fields: `timestamp`, `level`, `service`, `instance_id`, `trace_id`, `user`, `contour`, `action`, `latency_ms`
- `instance_id` from `HOSTNAME` env var

## Authentication & Authorization

- **Keycloak** OIDC with JWT Bearer tokens
- Auth middleware validates token signature and extracts claims
- Role-based access control: `ssh-admin` role gives admin access
- Public endpoints marked explicitly (export)

## API Versioning

- All endpoints under `/api/v1/`
- Use semantic URL structure

## Error Handling

- Domain errors: `domain.ErrInvalidKey`, `domain.ErrNotFound`, etc.
- HTTP status codes: 200/201 success, 400 bad request, 401 unauthorized, 403 forbidden, 404 not found, 409 conflict, 500 internal error

## Testing

- Table-driven tests preferred
- Test files co-located: `key_service_test.go`
- Use testify for assertions (todo: add to go.mod)
- Mock repositories with simple stub implementations

## Dependencies

- **Gin**: HTTP framework
- **GORM**: ORM
- **Viper**: Configuration
- **Zap**: Logging
- **JWT**: Token parsing
- **Go-UUID**: UUID generation
- **Go-Crypto/SSH**: Key parsing/fingerprint

## Conventions

- Go 1.21+
- Named return values only when they improve readability
- Error wrapping: `fmt.Errorf("msg: %w", err)`
- Context always first parameter
- `ctx.Context` passed through all layers
- Use `uuid.UUID` not string for IDs in Go structs
- Database fields snake_case, JSON fields camelCase or snake_case consistently

## Kubernetes Deployment Notes

- Readiness/Liveness probes hit `/health/ready` and `/health/live`
- Config via ConfigMap mounted as `config.json`
- Secrets: inject via env vars (DB_PASSWORD, KEYCLOAK secrets)
- Replicas: stateless, can scale horizontally
- PgBouncer recommended for >3 instances

## Milestones

- [ ] Sprint 1: Backend core + CRUD + auth
- [ ] Sprint 2: Export API + rate limiting + key validation
- [ ] Sprint 3: Angular frontend
- [ ] Sprint 4: Production hardening + K8s

---

Maintained by Kilo agents.
