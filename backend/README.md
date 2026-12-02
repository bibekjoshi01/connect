# Backend

Independent Go modular monolith. Owns HTTP transport, accounts, PostgreSQL storage,
migrations and tests; no Flutter or native-engine dependency.

The v2 API implements username/password registration, permanent ten-digit CIDNs,
CIDN/password login, one active session, seven-day absolute expiry, username
changes, logout, password changes and code-only account recovery. 2FA and mobile
integration are deferred. The previous WebAuthn account routes are retired.

## Build and verify

Use the pinned Go 1.26.11 toolchain:

```bash
make check
make integration
make security
```

Or from the repository root:

```bash
make backend-check backend-integration backend-security
```

`integration` connects directly to a manually created, empty local PostgreSQL
`connect_test` database using `TEST_DATABASE_URL` from `.env` or process environment.
It runs real verified HTTPS and built-process tests. It refuses the application
database, preexisting schema objects and concurrent runs. After success it removes
only its own schema/history; a failed run leaves fixtures for inspection.
See [manual database setup](../infrastructure/README.md). The vulnerability scanner
needs network access. No container runtime is used.

For one behavior at a time, select a Go test/subtest with `TEST_RUN`, for example:

```bash
TEST_RUN='TestPostgresFoundation/account_backend/code_only_recovery_and_replay' make integration
```

Executables are written to `../.build/backend/`.

## Run the API

Configure the root `.env` from [.env.example](../.env.example), then run the same
command in development or production:

```bash
make backend-run
```

Both use the same loader and explicit `DATABASE_URL`, TLS paths, pool settings
and deadlines. Process environment overrides `.env`. The API does not derive or
change the database URL based on `APP_ENV` or listener.
`APP_ENV` selects the environment and `API_LISTEN_ADDR` selects the listener;
credentials and certificates must be valid for the database/host you use.
Production and remote databases require verified TLS; existing security checks
are unchanged. Authentication is always enabled, with no toggle or HTTP fallback.

Required: `DATABASE_URL`, `API_TLS_CERT_FILE`, `API_TLS_KEY_FILE`. The default
listener is `https://127.0.0.1:8443`. Certificate paths must be absolute and clients
must trust the certificate's CA and matching host/IP. Migrations only need the
database settings. The Go executable itself reads process environment; the Make
launcher loads `.env` for you. No separate `backend/.env` or mobile `.env` is used.

Install/start PostgreSQL manually, create your application database, and set
`DATABASE_URL` and the API TLS paths in `.env`. One-time project initialization is:

```bash
make env
make backend-migrate
```

`make env` copies the example with private permissions only when `.env` is absent.
It does not generate database passwords or start services. Existing files are
preserved. [Manual PostgreSQL setup](../infrastructure/README.md) covers creating
roles/databases and the optional `connect_test` database. TLS files must be supplied
before API startup. Redis/TURN are not auth dependencies; mobile/native code does
not consume these settings. No deployment is included.

The only migration is `migrations/00001_auth_accounts.sql`: a fresh-database
baseline that creates the `connect` schema, accounts, sessions, recovery codes,
auth limits and identity constraints in one transaction. Current version is 1.
Stop the API before explicitly applying migrations; startup never applies them.
`make migrate ARGS=status` reports the version. Downgrade refuses nonempty auth
or throttle tables and uses `DROP SCHEMA ... RESTRICT` to protect other objects.

Existing databases from the previous migration history are not automatically
upgraded or reset. Use a fresh database, or arrange a separate reviewed transition
if existing data must be retained. An old schema-only version 1 does not satisfy
readiness: the auth tables must also exist. Do not edit migration history or delete
a development database to bypass this boundary without reviewing its data.

## API and testing together

The source of truth is [accounts-v2.openapi.yaml](../contracts/rest/accounts-v2.openapi.yaml).
Import it into an API client with trusted HTTPS configured:

- `POST /v2/accounts` — username/password → profile, token, expiry, ten recovery codes.
- `POST /v2/sessions` — CIDN/password → new session; prior session revoked.
- `GET /v2/me` — own profile; requires bearer token.
- `PATCH /v2/me` — change username; CIDN is immutable.
- `DELETE /v2/sessions/current` — logout.
- `POST /v2/me/password` — current/new password; revokes all sessions.
- `POST /v2/me/recovery-codes` — current password; replaces all recovery codes.
- `POST /v2/recovery` — code/new password → CIDN/new codes; no CIDN or session needed.

Save codes when returned; the API cannot display them again. Recovery does not
log in automatically. There is no refresh endpoint: after exactly 168 hours a
normal login is required. Session persistence in Android is not integrated yet.
Use a secret local variable for bearer tokens, and avoid saving sensitive request
or response examples in collections, logs, screenshots or shared test reports.

Follow the [manual checklist](../docs/development/manual-testing.md) with us,
one flow at a time. The [security design and approval](../docs/development/password-auth.md)
records password/recovery formats, resource limits, trust assumptions and
migration limitations. Automated checks do not replace manual/mobile acceptance.

## Ownership

`internal/accounts` owns behavior, HTTP validation and the repository interface;
`internal/accounts/postgres` implements storage and account-first transaction
locking. `internal/config` validates process configuration; `internal/database`
owns bounded connectivity. Shared canonical contracts live outside this Go module in
`../contracts/`. The Android app/native engine live in the separate
[client repository](https://github.com/bibekjoshi01/connect-client). Health/readiness/metrics
remain operational endpoints; public operational access and public signup
deployment are not approved.
