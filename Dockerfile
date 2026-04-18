# Multi-stage build. Pin both stages to exact minor versions so rebuilds
# are reproducible and we don't silently pick up a new base with unknown CVEs.
FROM golang:1.21-alpine3.20 AS builder

WORKDIR /app

# Install dependencies first so they cache across source changes.
COPY go.mod go.sum ./
RUN go mod download

# Copy source
COPY . .

# Build a static binary. -trimpath drops filesystem paths from the binary,
# which is both a security and determinism win.
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o ssh-key-store ./cmd/server

# --- Final image -------------------------------------------------------------
FROM alpine:3.20

# ca-certificates: for HTTPS to Keycloak/JWKS
# tzdata: correct timestamps in logs
RUN apk --no-cache add ca-certificates tzdata

# Non-root user is created before we put anything in /root/ so we can chown.
RUN addgroup -g 1001 -S appgroup && \
    adduser -u 1001 -S appuser -G appgroup -h /app -s /sbin/nologin

WORKDIR /app

COPY --from=builder --chown=appuser:appgroup /app/ssh-key-store ./ssh-key-store
COPY --from=builder --chown=appuser:appgroup /app/config.json   ./config.json

USER appuser:appgroup

EXPOSE 8080

ENTRYPOINT ["./ssh-key-store"]
