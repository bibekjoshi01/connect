# Development notes

## Code and API ownership

The server is one Go application. `src/api` wires the HTTP server and account
repository; `src/migrate` runs embedded SQL from `src/migrations`.
`src/accounts` owns account behavior and its repository interface;
`src/accounts/postgres` implements storage. Keep account logic independent of
client and media code. Configuration, database connections, HTTP routing and
metrics have their own packages directly under `src/`.

The OpenAPI files in [contracts/rest](../contracts/rest) are canonical. Coordinate
request, response and error changes with the client team. Update implementation,
contracts and relevant tests together. The first account API uses `/v1`; password/CIDN authentication and foreground call signaling are implemented. 2FA,
Android native voice uses the authenticated WSS relay; incoming call delivery can use FCM. 2FA remains future work. Backend tests do not establish mobile or
manual acceptance.

## Auth behavior to preserve

- Registration uses a unique username and password and returns a profile, session and ten recovery codes.
- Usernames follow `[a-z][a-z0-9_]{2,31}` after ASCII case folding. They can change; renaming releases the old name.
- CIDNs are permanent, unique ten-digit strings. Preserve leading zeros and reject all-identical digits such as `0000000000`.
- Login uses CIDN and password. A successful login atomically replaces the previous session; failed login leaves it valid. Old sessions fail on their next request.
- Sessions expire exactly 168 hours after issuance. There is no refresh or sliding expiry. PostgreSQL checks expiry and revocation on authenticated requests.
- One recovery code plus a new password recovers both password access and the CIDN. Recovery replaces all codes, revokes all sessions and requires normal login afterward.
- Password change requires the current password and revokes all sessions. Code replacement requires the current password and replaces the entire code set. Ordinary password changes do not replace recovery codes.

Passwords use NFC normalization and Argon2id; current validation and parameters
live in [password.go](../src/accounts/password.go). An embedded offline snapshot of
SecLists' top-million corpus blocks 10,922 passwords within our 15–128-character
range, with predictable ASCII repeats added locally. Passwords are never sent to
an external checking service. Screening applies to new/changed/reset passwords;
existing passwords can still log in. Provenance, hashes and license are beside the list.
Refresh deliberately with `python3 scripts/update_password_blocklist.py --revision FULL_COMMIT_SHA`;
commit the resulting list, metadata and license together. Store only hashes of passwords,
session tokens and recovery codes. Return codes only when created/replaced; they
cannot be displayed again. Without CIDN/password or an unused recovery code, there
is no recovery fallback. Clients must save returned CIDN and codes securely.

Keep account-first transaction locking and credential-version checks. They prevent
concurrent login or reset from issuing authority based on stale credentials.
Keep strict JSON validation, generic login errors, bounded requests/KDF work,
rate limits and timeouts. Never log credentials or disable TLS verification.
Operational endpoints should remain behind private access controls.

## Login throttling and security events

Login permits ten attempts per minute for each direct source-IP/CIDN pair, shared
across replicas. Failures from a different source no longer lock the whole CIDN.
The existing per-process source limits and eight-operation KDF cap remain.
Forwarded IP headers are ignored on TCP. The systemd Unix-socket deployment
trusts only Nginx-overwritten client IP/HTTPS headers on that private transport. A shared public IP still shares limits; this
policy does not provide a global per-account limit against distributed guessing.
Deploy behind trusted edge abuse protection when needed; do not blindly trust
forwarded headers to distinguish users behind a proxy.

Structured `auth event` logs report only fixed event/outcome names. The
`connect_auth_events_total{event="login",outcome="unauthorized"}` counter and other
fixed event/outcome pairs cover login, recovery, password/code changes, logout,
session validation/revocation and cleanup failures. Revocation counts operations,
not devices. Every event is counted. Failures log once per event/outcome per minute, plus
one `auth failure burst` warning at ten failures; the next window reports the
suppressed count. Successful profile reads are counted without
logging each one. No identifiers, IPs, credentials or request data enter events.
Use `/metrics` to monitor failure/rate-limit bursts; keep operational access private.
The server exports signals; it does not provision an external alerting service.

## HTTP and HTTPS

`APP_ENV=development` serves HTTP only on a loopback listener and ignores TLS file
settings. Auth routes also require a direct loopback peer for HTTP requests;
forwarded headers cannot bypass this boundary. `APP_ENV=production` and `test`
require HTTPS: direct TCP uses certificate/key files; the permission-restricted
systemd Unix socket accepts Nginx HTTPS metadata instead. See [deployment](deploy.md). Authentication, validation,
rate limits and session checks remain active in every environment.

## API documentation

`/docs` serves Swagger UI only with `APP_ENV=development`. It uses the canonical
OpenAPI files embedded from `contracts/rest/`, and requests target the current
server so custom listen ports work. Production/test register no docs routes,
including spec and asset URLs. No extra environment flag is needed.

Swagger UI 5.36.0 is bundled under `src/httpserver/swagger/` with its license,
source revision and asset checksums in `VERSION`. It makes no CDN or online
validator requests and does not persist authorization across refreshes. Keep real
credentials out of saved examples and screenshots. To update Swagger UI, replace
the pinned upstream assets/licenses and refresh `VERSION` checksums together.

## Database migrations

`src/migrations/00001_auth_accounts.sql` is a fresh-database baseline, version 1.
Migration 2 adds session-bound push registrations. Migrations are explicit commands; API startup never migrates or resets data.
Do not rewrite applied migrations or automatically reset an application database.
Older migration histories need a separate data-preserving transition.

`make migrate ARGS=down` refuses nonempty account/auth-limit tables and unrelated
schema objects. Readiness checks both migration version and required auth tables.

## Integration tests

Install/start PostgreSQL manually. In `psql` as an administrator, create a separate
empty test database:

```sql
CREATE ROLE connect_test LOGIN;
\password connect_test
CREATE DATABASE connect_test OWNER connect_test;
```

Set `TEST_DATABASE_URL` in the ignored `.env` to this database's connection URL.
It must use a loopback host, the name `connect_test`, and differ from
`DATABASE_URL`. Tests refuse preexisting schema objects and concurrent runs.
Successful tests remove their own schema and migration history. Failures retain
fixtures for inspection; inspect them before preparing another empty test database.
Tests must never use the application database.

```bash
make check
make integration
make security
```

For a single integration scenario:

```bash
TEST_RUN='TestPostgresFoundation/account_backend/code_only_recovery_and_replay' make integration
```

Integration tests cover real PostgreSQL, local development HTTP, verified HTTPS, the built API process,
revocation, recovery, concurrency, migration guards and database failures.

## Manual smoke test

Run the API at the address configured in `.env`: HTTP in development, or HTTPS
with a trusted certificate in production/test.
Use an API client with the account OpenAPI contract and secret local variables:

1. Register and save the returned CIDN, token and recovery codes.
2. Read/rename the profile using the token; verify the CIDN stays unchanged.
3. Log in again with CIDN/password; verify the previous token fails.
4. Log out; verify that token fails too.
5. Recover using a code and new password; verify the CIDN is returned, old codes/tokens fail and normal login works with the new password.
6. Verify password change and code replacement require the current password and have the revocation behavior above.

Check `/healthz` for liveness and `/readyz` for database/schema readiness.
Keep tokens, passwords, recovery codes and private environment values out of
saved examples, screenshots and test reports. Record what was actually tested;
automated checks do not imply manual or device acceptance.

## Signaling ownership

`src/signaling` owns process-local presence, bounded call state and authenticated
WebSocket transport. `contracts/signaling/v1.md` is the canonical wire contract.
Identity comes from the account service; clients cannot submit a caller identity.
Every command and outbound event revalidates the session, with a two-second
periodic check. Database errors fail closed. The new socket replaces the old one. A pending pushed invite survives callee socket loss until its 30-second deadline, and can be adopted only by the same live session. Established calls can resume within a fixed grace window; see below.

Server tests open real local TLS WebSockets and check routing, participant
authority, state races, strict envelopes, limits, revocation and HTTP-deadline
reset. The PostgreSQL process integration suite also exercises signaling using real
sessions. No production accounts are used. This is call control only; acceptance
does not imply a media connection or background ringing.

Run `make signaling-interop` with the sibling client checkout available (or pass
`CLIENT_DIR=/path/to/connect-client`). It starts the real Go signaling service on
loopback and runs two real Dart controllers/transport clients with temporary,
private synthetic sessions. This verifies wire compatibility and two-way call
control without a production account or phone. It does not verify PostgreSQL auth,
Nginx, Android lifecycle, audio or deployed-server acceptance.

## Relayed voice

`src/signaling/media.go` attaches at most one media WebSocket per live signaling
peer after acceptance. Sessions must match the exact signaling-session digest.
Both media peers produce a `connected` snapshot; hangup, shutdown, revocation,
malformed/replayed audio or disconnect closes both media sockets. Queues retain
six frames and drop oldest; session checks run periodically rather than per frame.
The server relays but never records audio, with TLS on each leg and no E2EE claim.
See `contracts/signaling/media-v1.md` for packet/bound/trust details.

## Incoming Android calls

Migration 2 adds session-bound private push registrations; apply `connect-migrate up`
before starting this build. Rollback refuses to discard registrations. See
[push contract](../contracts/signaling/push-v1.md) and [deployment](deploy.md).
Only a live session's registration can receive an invite; a replacement session
cannot adopt a previous session's call. Push is a bounded, expiring notification hint;
answer requires an authenticated server snapshot. Four workers and a 32-job queue
bound FCM delivery. A failed push does not turn acceptance into authority.
`connect_push_sent_total` and `connect_push_failures_total` expose delivery attempts
without device tokens, call IDs or user labels. FCM success is provider acceptance,
not proof that a phone rang. One API process owns all calls; restarts end calls.

Established calls tolerate one fixed ten-second same-session reconnect window;
media closes during the interruption. A resumed socket must confirm the reserved
call before fresh media attaches. Replacement sessions, malformed packets and
revocation fail closed. Clients bound their own retries to eight seconds and never
replay invite/accept/hang-up commands. See the signaling/media contracts.

Optional Nginx integration uses an isolated fixture in `tests/integration/testdata`,
not deployable infrastructure files. With a local Nginx executable, run
`CONNECT_TEST_NGINX_BINARY=/absolute/path/to/nginx make integration` against an empty
`connect_test`. It tests HTTPS, header overwriting, protected operational paths,
real signaling, binary media and hang-up over the inherited Unix socket.
The current VPS runbook is `deploy.md`; older infra-template instructions were removed.
