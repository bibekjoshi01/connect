# Connect Server

Go API for accounts, CIDN login, seven-day sessions, recovery codes and call signaling, Android incoming push and relayed voice transport.

## Setup

Install Go 1.26.11, Python 3.10+, Make and PostgreSQL. Start PostgreSQL manually.

From the repository root:

```bash
make env
```

Edit `.env` using [.env.example](.env.example) as the reference:

- `DATABASE_URL`: PostgreSQL URL with your role, password, host, port and database name. URL-encode reserved characters in credentials.
- `API_TLS_CERT_FILE` and `API_TLS_KEY_FILE`: required for direct production TCP; Nginx handles certificates in Unix-socket deployment. Use absolute paths to your certificate and private key.
- `API_LISTEN_ADDR`: defaults to `127.0.0.1:8080`.
- `APP_ENV`: `development` locally or `production` on your server.

Development uses HTTP on loopback addresses (`127.0.0.1`, `localhost` or `::1`);
no certificates are needed. Production uses HTTPS, either directly with TLS files or through Nginx over a private Unix socket.
Keep those files in `certs/`; only `.gitkeep` is tracked. HTTPS clients must trust
the certificate's CA and matching hostname/IP. Production and remote PostgreSQL
connections require verified TLS (`sslmode=verify-full`); local development may
use `sslmode=disable`.

## Run

Apply migrations before the first run and after adding migrations:

```bash
make migrate
make run
```

In development, open `http://127.0.0.1:8080/healthz` (adjust for your configured
address). Production serves HTTPS. Startup logs include the full URL.
Authentication stays enabled in both environments. Stop with Ctrl+C.

In development, open [Swagger UI](http://127.0.0.1:8080/docs) to explore and try
the account and operational APIs. Adjust the port to match `.env`. `/docs` and
its specs/assets return `404` outside `APP_ENV=development`.

For updates to the existing manual Nginx/systemd deployment in
`/var/www/projects/connect-server`, follow [deployment commands](docs/deploy.md).

## Commands

```bash
make help                 # List all commands
make run                  # Start the API using .env
make migrate              # Apply migrations
make migrate ARGS=status  # Show migration status
make build                # Build executables in .build/
make release              # Build a Linux deployment archive for Nginx/systemd
make check                # Formatting, vet, unit tests and builds
make format               # Format Go code
make integration          # Requires an empty local connect_test database
make security             # Dependency scan; requires network access
```

## Development

- `src/`: API and migration entry points, accounts, database, configuration and HTTP code.
- `scripts/`: environment loader and its tests.
- `tests/`: PostgreSQL and HTTP/HTTPS integration tests.
- `contracts/`: canonical OpenAPI definitions shared with the client team.
- `infra/`: reference configuration for future services.

Read [development notes](docs/development.md) for auth rules, migrations and testing.
[AGENTS.md](AGENTS.md) contains concise guidance for coding agents.

Current API contracts:

- [Accounts v1](contracts/rest/accounts-v1.openapi.yaml)
- [Health, readiness and metrics](contracts/rest/health-v1.openapi.yaml)

## Calling milestone

`/v1/signaling` coordinates authenticated calls over WebSocket. It
supports invite, accept, reject, cancel and hang-up, with busy/offline errors,
timeouts and session revocation. Audio uses a separate authenticated TLS WebSocket relay. Both channels support one API process.
The canonical [signaling contract](contracts/signaling/v1.md) defines messages and
limits. Incoming Android calls use migration 2 and optional `FCM_PROJECT_ID` / `FCM_CREDENTIALS_FILE` settings. Configure these during deployment; private Firebase keys stay on the server. Redis and TURN are not used.
Nginx needs the WebSocket headers described in [deployment notes](docs/deploy.md).
The native mobile media integration uses the [media v1 contract](contracts/signaling/media-v1.md).
TLS protects each leg; the server is trusted with audio. This is not end-to-end encryption.

Established calls support bounded same-session reconnection. Deployment and physical two-phone acceptance steps are in [deploy.md](docs/deploy.md).
