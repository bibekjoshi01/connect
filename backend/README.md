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

`integration` uses its own disposable PostgreSQL Docker stack and real verified
HTTPS requests, including a built-API process test. It creates temporary test
credentials, exercises concurrent login/recovery and migration guards, then
removes only the test stack. It does not require the development `.env` or modify
its database. Keep Docker Engine/Compose v2 running. The pinned vulnerability
scanner needs network access.

For one behavior at a time, select a Go test/subtest with `TEST_RUN`, for example:

```bash
TEST_RUN='TestPostgresFoundation/account_backend/code_only_recovery_and_replay' make integration
```

Executables are written to `../.build/backend/`.

## Local database and API

From the repository root:

```bash
make env infra-up
make backend-migrate
make backend-run
```

The helper reads the ignored root `.env` privately. Direct executable startup
reads process environment only and requires `DATABASE_URL`. Default startup
serves operational endpoints at `http://127.0.0.1:8080`; auth routes are opt-in.
To enable accounts, supply these environment variables or ignored local entries:

- `AUTH_ENABLED=true` (default false).
- `API_TLS_CERT_FILE` and `API_TLS_KEY_FILE`: local server certificate/key paths.
- `API_LISTEN_ADDR`: an appropriate loopback HTTPS port, for example `127.0.0.1:8443`.

The certificate must match the hostname/IP used by the client and chain to a
trusted CA; a local test CA may be trusted explicitly. Never disable certificate
verification. No RP domain or Android signing association is needed for passwords.
Legacy `AUTH_RP_ID`, `AUTH_RP_ORIGINS` or `AUTH_ANDROID_ORIGINS` settings cause an
explicit configuration error; remove them from your own local environment.
Private keys, credentials, request captures and production settings must stay
out of Git. No hosting, certificates, domains or deployment are provisioned.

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
owns bounded connectivity. Shared contracts live outside this Go module in
`../contracts/`. Health/readiness/metrics remain operational endpoints; public
operational access and public signup deployment are not approved.
