# keycloak-realm.json

**DEV ONLY.** This realm is auto-imported by `docker-compose` for local
development (see `command: start-dev --import-realm` in `docker-compose.yml`).

Do **NOT** import this file into staging/production Keycloak instances:

- The users defined here (`dev-admin`, `dev-user`) exist only to bootstrap a
  local Keycloak so you can log into the SPA.
- Their passwords are placeholders (`CHANGE_ME_BEFORE_FIRST_RUN`) — you must
  change them in the Keycloak admin console before using them, even locally.
- The `sslRequired: "none"` setting disables TLS enforcement and is
  unacceptable outside a developer laptop.

For production, create the realm via Keycloak's admin console or the
`kc.sh` CLI with environment-specific settings, and store service-account
secrets in your secret manager (Vault, AWS Secrets Manager, etc.), not in
this repo.
