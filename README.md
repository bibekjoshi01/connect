# Connect Server

Go API for accounts, CIDN login, seven-day sessions and recovery codes.

## Prerequisites

- Go 1.26.11
- Python 3.10+
- Make
- PostgreSQL (start it manually)

## Setup

From the repository root, create your local environment file:

```bash
make env
```

Edit `.env` using [.env.example](.env.example) as the reference.

| Variable                                | Description                                                                                                                                                                  |
| --------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `DATABASE_URL`                          | PostgreSQL URL with your role, password, host, port and database name. URL-encode reserved characters in credentials.                                                        |
| `API_LISTEN_ADDR`                       | Address the API listens on. Defaults to `127.0.0.1:8080`.                                                                                                                    |
| `APP_ENV`                               | `development` locally or `production` on your server.                                                                                                                        |
| `API_TLS_CERT_FILE`, `API_TLS_KEY_FILE` | Absolute paths to your certificate and private key. Required for direct production TCP. Not needed with Nginx in Unix-socket deployment, because Nginx handles certificates. |

### Environments

|                | Development                                          | Production                                              |
| -------------- | ---------------------------------------------------- | ------------------------------------------------------- |
| Protocol       | HTTP on loopback (`127.0.0.1`, `localhost` or `::1`) | HTTPS                                                   |
| Certificates   | Not needed                                           | TLS files directly, or Nginx over a private Unix socket |
| PostgreSQL TLS | `sslmode=disable` is allowed                         | `sslmode=verify-full` required                          |

Notes:

- Production and remote PostgreSQL connections require verified TLS (`sslmode=verify-full`).
- Keep certificate files in `certs/`; only `.gitkeep` is tracked.
- HTTPS clients must trust the certificate's CA and the matching hostname/IP.

## Run

Apply migrations before the first run and after adding migrations, then start the API:

```bash
make migrate
make run
```

Stop with Ctrl+C. Authentication stays enabled in both environments.

### Development

- Health check: `http://127.0.0.1:8080/healthz`
- [Swagger UI](http://127.0.0.1:8080/docs): explore and try the account and operational APIs.

Adjust the address and port to match `.env`. `/docs` and its specs/assets return `404` outside `APP_ENV=development`.

### Production

Production serves HTTPS. Startup logs include the full URL.

For Nginx, systemd service/socket files and `/var/www/projects/connect-server`, follow the [deployment commands](docs/deployment.md).

## Commands

| Command                    | Description                                                             |
| -------------------------- | ----------------------------------------------------------------------- |
| `make help`                | List all commands                                                       |
| `make run`                 | Start the API using `.env`                                              |
| `make migrate`             | Apply migrations                                                        |
| `make migrate ARGS=status` | Show migration status                                                   |
| `make build`               | Build executables in `.build/`                                          |
| `make release`             | Build a Linux deployment archive for Nginx/systemd                      |
| `make check`               | Formatting, vet, unit tests and builds                                  |
| `make format`              | Format Go code                                                          |
| `make integration`         | Run integration tests (requires an empty local `connect_test` database) |
| `make security`            | Dependency scan (requires network access)                               |

## Project structure

| Path         | Purpose                                                                         |
| ------------ | ------------------------------------------------------------------------------- |
| `src/`       | API and migration entry points, accounts, database, configuration and HTTP code |
| `scripts/`   | Environment loader and its tests                                                |
| `tests/`     | PostgreSQL and HTTP/HTTPS integration tests                                     |
| `contracts/` | Canonical OpenAPI definitions shared with the client team                       |
| `infra/`     | Reference configuration for future services                                     |

## Documentation

- [Development notes](docs/development.md): auth rules, migrations and testing.
- [Deployment commands](docs/deployment.md): Nginx and systemd deployment.
- [AGENTS.md](AGENTS.md): concise guidance for coding agents.

### API contracts

- [Accounts v1](contracts/rest/accounts-v1.openapi.yaml)
- [Health, readiness and metrics](contracts/rest/health-v1.openapi.yaml)
