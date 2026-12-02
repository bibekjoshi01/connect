# Connect Server

Go API for Connect accounts, CIDN login, seven-day sessions and recovery codes.
The Flutter application lives in [connect-client](https://github.com/bibekjoshi01/connect-client).

## Setup and run

Install Go 1.26.11, Python 3.10+, Make and PostgreSQL. Start PostgreSQL manually.
Use your existing database, or follow the [PostgreSQL setup](infra/postgresql.md)
to create a role and database.

Run all commands from this repository's root:

```bash
make env
```

Edit `.env` and set:

- `DATABASE_URL`: your PostgreSQL connection URL, including database name and credentials.
- `API_TLS_CERT_FILE` and `API_TLS_KEY_FILE`: absolute paths to your HTTPS certificate and private key.
- `API_LISTEN_ADDR`: where the API listens; defaults to `127.0.0.1:8443`.
- `APP_ENV`: `development` locally or `production` on your server.

Keep TLS files in `certs/` and point the two TLS settings to their absolute paths.
Only `certs/.gitkeep` is tracked; certificates and keys are ignored.
Clients must trust the certificate and its hostname/IP. Private settings stay outside Git. Remote and production PostgreSQL connections
require verified TLS (`sslmode=verify-full`).

Apply migrations once before the first run, then start the API:

```bash
make migrate
make run
```

Open `https://127.0.0.1:8443/healthz` (adjust the address to match `.env`).
Stop with Ctrl+C. Authentication is always enabled. The same commands and `.env`
keys apply locally and in production. Process environment overrides `.env`.
Migrations run explicitly; API startup does not apply them.

## Commands

```bash
make help                 # List commands
make run                  # Start the API
make migrate              # Apply migrations
make migrate ARGS=status  # Show migration status
make build                # Build .build/connect-api and .build/connect-migrate
make check                # Formatting, vet, unit tests and builds
make format               # Format Go code
make security             # Scan dependencies (requires network access)
make integration          # Run PostgreSQL and HTTPS integration tests
```

Integration tests require a separate, empty local `connect_test` database configured
in `TEST_DATABASE_URL`. See [database setup](infra/postgresql.md) and the
[manual API checklist](docs/development/manual-testing.md).
PostgreSQL is the only service needed for authentication; Redis and TURN are for
future work.

## Layout

```text
src/
  api/            API entry point
  migrate/        Migration entry point
  accounts/       Account behavior and PostgreSQL adapter
  config/         Configuration
  database/       Database connections
  httpserver/     HTTP routing and middleware
  observability/  Metrics
  migrations/     Embedded SQL migrations
scripts/          Environment loader and its tests
tests/            Integration tests
infra/            Manual service setup and future TURN reference
certs/            Local TLS files (only .gitkeep is tracked)
contracts/        Canonical API definitions shared with the client team
docs/             Design decisions and detailed guides
go.mod            Go module and dependencies
Makefile          All development commands
```

The [auth OpenAPI contract](contracts/rest/accounts-v2.openapi.yaml) defines requests
and responses. See [contract ownership](contracts/api-contracts.md) for coordination
with the client team.
