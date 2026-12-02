# Connect Server

Go API for accounts, CIDN login, seven-day sessions and recovery codes.

## Setup

Install Go 1.26.11, Python 3.10+, Make and PostgreSQL. Start PostgreSQL manually.

From the repository root:

```bash
make env
```

Edit `.env` using [.env.example](.env.example) as the reference:

- `DATABASE_URL`: PostgreSQL URL with your role, password, host, port and database name. URL-encode reserved characters in credentials.
- `API_TLS_CERT_FILE` and `API_TLS_KEY_FILE`: absolute paths to your HTTPS certificate and private key.
- `API_LISTEN_ADDR`: defaults to `127.0.0.1:8443`.
- `APP_ENV`: `development` locally or `production` on your server.

Keep TLS files in `certs/`; only `.gitkeep` is tracked. Clients must trust the
certificate's CA and matching hostname/IP. Production and remote PostgreSQL
connections require verified TLS (`sslmode=verify-full`); local development may
use `sslmode=disable`.

## Run

Apply migrations before the first run and after adding migrations:

```bash
make migrate
make run
```

The API serves HTTPS at the configured address. For the default address, liveness
is `https://127.0.0.1:8443/healthz`. Stop with Ctrl+C.

## Commands

```bash
make help                 # List all commands
make run                  # Start the API using .env
make migrate              # Apply migrations
make migrate ARGS=status  # Show migration status
make build                # Build executables in .build/
make check                # Formatting, vet, unit tests and builds
make format               # Format Go code
make integration          # Requires an empty local connect_test database
make security             # Dependency scan; requires network access
```

## Development

- `src/`: API and migration entry points, accounts, database, configuration and HTTP code.
- `scripts/`: environment loader and its tests.
- `tests/`: PostgreSQL/HTTPS integration tests.
- `contracts/`: canonical OpenAPI definitions shared with the client team.
- `infra/`: reference configuration for future services; 

Read [development notes](docs/development.md) for auth rules, migrations and testing.
[AGENTS.md](AGENTS.md) contains concise guidance for coding agents.

Current API contracts:

- [Accounts v2](contracts/rest/accounts-v2.openapi.yaml)
- [Health, readiness and metrics](contracts/rest/health-v1.openapi.yaml)
