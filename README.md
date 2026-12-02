# Connect Server

Go backend for Connect: account authentication, permanent CIDN identities,
revocable sessions, PostgreSQL storage and versioned APIs.

The Android application and portable C++ engine live in
[connect-client](https://github.com/bibekjoshi01/connect-client). This repository
builds without Flutter, Android SDK/NDK or a C++ toolchain.

```text
backend/          Go API, database migrations, scripts and tests
contracts/        Canonical versioned API definitions for both teams
infrastructure/   Manual PostgreSQL setup and future TURN reference
docs/             Server architecture, approvals and validation records
```

## Run

Requirements: Go 1.26.11, Python 3.10+, Make and manually installed PostgreSQL.
Configure the root `.env` from [.env.example](.env.example), including
`DATABASE_URL` and TLS certificate/key paths. See
[manual database setup](infrastructure/README.md).

On first setup, run `make env`, configure its values, then run
`make backend-migrate`. Start the backend with:

```bash
make backend-run
```

The API uses HTTPS at `API_LISTEN_ADDR` from the environment or `.env`
(default `127.0.0.1:8443`), with authentication always enabled.
The same command and configuration keys apply in development and production.
Stop with Ctrl+C. PostgreSQL lifecycle is managed manually.

## Verify

```bash
make backend-check
make backend-integration
make backend-security
```

Integration tests require a separate empty local `connect_test` database in
`TEST_DATABASE_URL`. They never use the application database. See the
[backend guide](backend/README.md) and [manual checklist](docs/development/manual-testing.md).

## Client contract

[contracts/rest/accounts-v2.openapi.yaml](contracts/rest/accounts-v2.openapi.yaml)
is the authoritative auth API. The client repository pins a server revision;
coordinate changes to request/response/error behavior with the mobile team.
Client source and mobile/native CI are not part of the server repository.

Private `.env`, keys, certificates, caches and local data remain ignored.
The existing server history is preserved; client source was extracted separately.
Repository separation is documented in [decision 0004](docs/decisions/0004-repository-separation.md).
