# Manual acceptance checklist

Updated 2026-12-02. Run from the repository root unless stated otherwise.
Unchecked items have not been manually verified in this review. The existing
runtime includes the Stage 2 backend and a presentation-only mobile preview. Backend account
cases are now covered by synthetic HTTPS/PostgreSQL integration tests; their
manual checkboxes remain unexecuted. Android account cases remain future work.
See the [backend README](../../backend/README.md) for v2 authentication/TLS settings.
Earlier WebAuthn acceptance items are superseded by the current password design.

## Prerequisites and automated baseline

- [ ] Go 1.26.11 and Python 3.10+ are available. PostgreSQL is installed/started
  manually, with application and separate empty `connect_test` databases configured.
- [ ] For mobile checks, Flutter 3.47.8, JDK 21 and the Android SDK/device are
  configured using [toolchains.md](toolchains.md) and [stage-1.md](stage-1.md).
  A project-local Flutter SDK is available in ignored `.tools/flutter`.
- [ ] Run the relevant baseline checks and record their exit results:

```bash
make backend-lint backend-test backend-build
make native-format-check native-test CLANG_FORMAT=.tools/format/bin/clang-format
make mobile-check mobile-apk
make backend-integration
```

Use `CLANG_FORMAT=clang-format` if the pinned formatter is installed on PATH
instead. The integration target requires a manually created empty local `connect_test`
database in `TEST_DATABASE_URL`; it must differ from the application database. Local HTTP tests need permission to
bind loopback ports. A blocked tool or skipped suite is not a passing check.

## Backend startup and dependency checks

Start PostgreSQL manually and configure `.env` using the
[database setup guide](../../infrastructure/README.md). Apply migrations and run the API:

```bash
make env
# Configure DATABASE_URL and TLS paths in .env.
make api-migrate
make api-migrate ARGS=status
# Set API_TLS_CERT_FILE and API_TLS_KEY_FILE in .env before starting the API.
make api-run
```

`make env` preserves an existing `.env`. Never paste that file, connection URLs,
or credentials into review evidence. `api-run` occupies this terminal.

In a second terminal, set `CONNECT_CA_FILE` to the absolute path of the CA
certificate trusted for this local server. If the system already trusts the CA,
you may omit `--cacert` instead. Never disable certificate verification.

```bash
export CONNECT_CA_FILE=/absolute/path/to/local-ca.pem
curl --cacert "$CONNECT_CA_FILE" --max-time 5 -i https://127.0.0.1:8443/healthz
curl --cacert "$CONNECT_CA_FILE" --max-time 5 -i https://127.0.0.1:8443/readyz
curl --cacert "$CONNECT_CA_FILE" --max-time 5 -i https://127.0.0.1:8443/metrics
curl --cacert "$CONNECT_CA_FILE" --max-time 5 -i https://127.0.0.1:8443/v2/me
```

- [ ] Liveness returns HTTP 200 and `{"status":"ok"}`.
- [ ] Readiness returns HTTP 200 and `{"status":"ready"}` after migration.
- [ ] Metrics returns fixed `connect_*` counters and database pool gauges,
  without request bodies, credentials or user identifiers.
- [ ] `/v2/me` is always registered and returns 401 without a session. Signup,
  login and recovery remain reachable without an existing session.
- [ ] A missing/invalid TLS certificate or key prevents API startup. Setting an
  old `AUTH_ENABLED=false` cannot disable account routes or permit HTTP startup.
- [ ] Applying migrations again succeeds; status remains version 1.

For the database outage test, use a disposable native PostgreSQL instance and
stop it manually with its service manager, then check:

```bash
curl --cacert "$CONNECT_CA_FILE" --max-time 5 -i https://127.0.0.1:8443/healthz
curl --cacert "$CONNECT_CA_FILE" --max-time 5 -i https://127.0.0.1:8443/readyz
```

- [ ] Liveness stays 200; readiness returns 503 with the generic unavailable
  response, without a database URL or driver error.

Restart that native PostgreSQL instance manually even if an assertion fails:

```bash
curl --cacert "$CONNECT_CA_FILE" --max-time 5 -i https://127.0.0.1:8443/readyz
```

- [ ] Readiness returns to 200 without restarting the API.
- [ ] Pressing Ctrl+C in the API terminal exits cleanly; lifecycle logs contain
  no connection URL, password or request body.

Do not manually roll back a database containing data you want to retain.
Rollback/reapply and concurrent migrations belong in `make backend-integration`'s
dedicated empty native test database. PostgreSQL lifecycle is managed manually;
project commands do not create, stop or delete its server.

## Android UI preview — no integration

With an emulator or device selected:

```bash
cd mobile-app
flutter run
```

- [ ] Welcome explains the design preview. Get started opens local profile setup;
  Back returns without creating a profile.
- [ ] Empty/invalid usernames show an error. A valid name opens Recents, and Settings
  shows its lowercase form. No account is registered or Call ID generated.
- [ ] The green call button opens New call, which rejects invalid Call IDs. A 32-character hexadecimal ID opens the
  disconnected call preview. Mute/speaker change visual state only; Back to calls
  returns home without creating call history or requesting audio permissions.
- [ ] The dial pad shows 0–9 and A–F without opening a keyboard. Taps update the
  large ID display, stop at 32 characters, and backspace removes one character;
  holding backspace clears it. Paste accepts a complete valid ID and rejects
  invalid/overlong content without replacing the current entry.
- [ ] Edit the preview profile; canceling preserves the previous name.
- [ ] Appearance switches between system, light and dark. Canceling reset keeps
  the profile; confirming reset returns to welcome and restores system appearance.
- [ ] Test narrow screens, an open keyboard and enlarged system text; all actions
  remain reachable by scrolling, without overflow or crashes.
- [ ] Background and reopen the app; the preview remains usable. A process restart
  clears the local profile and theme selection.
- [ ] The preview works with the backend stopped. This does not prove offline
  account or calling behavior; no integration is present.

## Backend acceptance — password/CIDN v2; manual review pending

Use a disposable local database and the [v2 contract](../../contracts/rest/accounts-v2.openapi.yaml).
Configure trusted HTTPS as described in the backend README; auth is always enabled.
Import the contract into an API client, keeping credentials in private local secret
variables. Never disable certificate verification or capture credentials in reports.

- [ ] Register with username/password. Save CIDN and ten recovery codes. Verify
  username normalization, fixed ten-digit CIDN and an expiry seven days away.
- [ ] Try duplicate username (409), short/common password (400) and malformed
  CIDN/password requests. Verify no partial account or session is created.
- [ ] Read `/v2/me` with the bearer token; response contains only account ID,
  username and CIDN. Missing/invalid/expired/revoked tokens receive generic 401.
- [ ] Login with CIDN/password from a second client. Old token must fail on its
  next request; the new one works. Failed login must leave the active token usable.
  Unknown CIDN and wrong password must have the same generic error body.
- [ ] Rename username. CIDN/account ID stay unchanged; collisions return 409.
  Neither username nor old username can replace CIDN in a login request.
- [ ] Logout and verify the token fails. Log in again normally.
- [ ] Change password with current password. All sessions stop working; login
  works only with the new password. Incorrect current password changes nothing.
- [ ] Replace recovery codes using the active session and current password.
  Old codes fail; save the ten new codes. Session expiry must not be extended.
- [ ] Recover using only one code and a new password, without supplying CIDN.
  Verify returned CIDN, ten replacement codes, revoked sessions, rejected old
  password and rejection of every old code. Recovery itself returns no session.
- [ ] Login using the recovered CIDN/new password. Confirm identity is preserved.
- [ ] Review automated concurrent login/recovery, stale credential, rollback,
  migration guard, exact expiry, request validation, throttle/capacity and database
  outage assertions in `backend/tests/integration/accounts_test.go`.
- [ ] Logs, metrics and errors contain no passwords, tokens, recovery codes,
  account identifiers or database credentials. Account responses use `no-store`.
- [ ] The single `00001_auth_accounts.sql` migration creates all auth tables
  on a fresh database. Apply, safely roll back while empty, and reapply. A rollback
  with accounts or unrelated schema objects must fail without removing anything.
- [ ] Existing databases with the earlier migration history remain untouched;
  an old schema-only version 1 must not report ready. Review a separate transition
  if existing data must be retained; do not edit its version history to bypass this.

Run `make backend-check backend-integration backend-security`. For individual
integration behavior, use `TEST_RUN` as described in the backend README. Exact
expiry is tested by controlled timestamps in the isolated database; don't wait a
week or alter a real account's database manually. Record manual observations
separately from automated results; these checkboxes are intentionally unchecked.

## Future Android integration — not implemented

- [ ] Kotlin owns Keystore-protected session storage and backup exclusion.
- [ ] Session survives app restart until its original seven-day deadline; it is
  cleared after logout, expiry or server-side revocation. No silent extension.
- [ ] Passwords/recovery codes are not retained after their intended UI step.
  Tokens/codes never enter preferences, logs, analytics, crash reports or backups.
- [ ] Switching devices replaces server authority; the old app returns to login
  when its next authenticated request is rejected.
- [ ] Account creation/recovery explains saving CIDN and codes, and handles a
  lost response without a username-based or administrator bypass.
- [ ] Validate HTTPS hostname/CA verification and lifecycle behavior on a physical
  phone. Backend fixtures establish no Android storage/lifecycle acceptance.

The presentation preview still uses its previous local sample IDs and has no
backend authentication or calling integration. It will be updated separately.

## Evidence and review

For each executed case record date, source revision and local changes, tool/device
versions, expected result, observed result, and pass/fail/blocked. Keep evidence
free of credentials and production configuration. Preserve old validation records
as history; do not relabel their results as a new execution.

Review this backend increment and the manual evidence before mobile integration
or any further identity/security scope.
