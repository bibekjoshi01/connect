# Password and CIDN authentication — backend v2

## Approval and scope

On 2026-12-02 the reviewer specified username/password registration, login with
CIDN/password, permanent unique ten-digit CIDNs excluding repeated digits,
renameable unique usernames, recovery codes that recover a forgotten CIDN or
password, replacement of the previous device on login, and a seven-day absolute
session lifetime. After discussing single-use recovery codes, password hashing,
session revocation and the replacement of WebAuthn, the reviewer instructed:
“okay, shall be start implementing apis first ? you write code i validte along
with you, you write test codes we will do testing together”. This records approval
for this backend increment and its automated tests. It supersedes the previous
WebAuthn authentication and delayed recovery policies for these flows only.
Manual acceptance remains pending. No mobile integration, 2FA, media identity,
calling, deployment, administrator bypass or paid infrastructure is included.

The reviewer subsequently directed: “auth should be always enabled, make it
always app will go through auth, no extra headche needed”. This authorizes
removing the auth feature flag and the operational-only HTTP startup mode.
Every running API registers account routes and requires HTTPS; missing/invalid
TLS configuration prevents startup. Old auth-toggle values have no effect.
Protected account operations still require a live session; signup, login and
code-authorized recovery remain accessible without an existing session.

The reviewer also requested one run command and the same environment settings
for local and production. `make backend-run` now loads an explicit `DATABASE_URL`
from root `.env` or process environment, without deriving it from Compose settings.
Production database TLS validation and mandatory API HTTPS remain unchanged.

The reviewer then directed removal of backend Docker setup in favor of manual
services. Compose manifests/bootstrap and container CI are removed. Runtime
configuration needs only `DATABASE_URL` and TLS files; tests use a separate local,
empty `connect_test` database via `TEST_DATABASE_URL`. PostgreSQL data/server
lifecycle is managed manually. Existing auth/transport policy is unchanged.

## Contract

`contracts/rest/accounts-v2.openapi.yaml` is authoritative. All account routes
are always registered and require verified HTTPS. The old `/v1` account routes are
retired; operational health/readiness/metrics routes are unchanged.

- Register with username/password; return profile, first session and ten codes.
- Login with CIDN/password; return a fresh session and revoke the previous one.
- Read profile, rename username, logout, change password and replace recovery codes.
- Recover with one recovery code and a new password, without requiring CIDN.
  Return CIDN and replacement codes; revoke all sessions and require normal login.
  The same flow also recovers a forgotten CIDN. There is no separate unauthenticated
  username/CIDN directory and no automatic login after password reset.

Usernames keep the existing case-folded ASCII rule `[a-z][a-z0-9_]{2,31}`.
Renaming releases the old username; it does not change account identity.
CIDNs are strings, preserving leading zeros, allocated uniformly with Go's
cryptographic RNG, enforced unique and immutable in PostgreSQL. Reject the ten
all-identical-digit values. Bounded retries handle allocation collisions.
CIDN is a public identifier, never an authentication secret. No call routing is
implemented here; future calling will use CIDN under a separately reviewed contract.

## Credentials and recovery

Passwords have 15–128 Unicode code points, normalized to NFC; whitespace is
preserved, composition rules are not imposed, and silent truncation is forbidden.
Reject invalid UTF-8, common passwords from a bundled baseline blocklist, and
passwords equal to the account username or CIDN. This local baseline is not a
complete breached-password corpus; expand its offline coverage before public signup.
No third-party password-checking service receives user input.
Use the already pinned `golang.org/x/crypto/argon2` Argon2id implementation:
19 MiB memory, two passes, one lane, independent random 16-byte salt, 32-byte hash.
Parameters are fixed/versioned and stored with the credential version; benchmark
and review before changing them. No custom cryptographic protocol is introduced.

Each of ten recovery codes contains 128 random bits, encoded as 32 hexadecimal
characters grouped for readability. Accept upper/lowercase and the exact grouped
or ungrouped form. Store SHA-256 digests only. Codes are high-entropy bearer
credentials: anyone holding an unused code can reset that account's password.
Successful recovery atomically invalidates the complete previous code set,
changes the password, revokes all sessions and returns ten fresh codes once.
Explicit code replacement requires a live session and current password, and also
invalidates the whole old set. Code recovery has no delay or cancellation window.
There is no email, SMS, username-based, or administrator recovery fallback.

Password change requires the live session and current password, revokes all
sessions, and requires login again. Recovery codes remain valid after an ordinary
password change; use explicit code replacement if their secrecy is in doubt.

## Sessions and concurrency

Sessions are 256-bit random opaque bearer tokens. Only their SHA-256 digests
are stored. PostgreSQL supplies issue/expiry times; expiry is exactly 168 hours
after issuance, with no sliding renewal or refresh endpoint. Every authenticated
request checks expiry/revocation against PostgreSQL. A unique partial index
enforces one unrevoked session per account. Each successful login generates a
new logical device UUID and atomically revokes prior authority under an account
lock. Failed logins cannot revoke a valid session.

Password verification happens outside database locks. Credential versions are
rechecked under the account lock before login, password change or code rotation,
so a pre-reset verification result cannot issue authority afterward. Recovery,
login, logout and authenticated mutations share account-first lock ordering.
Requests authorized before revocation commits may be in flight. The old app sees
revocation on its next request; no push delivery guarantee is made. A copied
bearer token remains usable until revoked/expired; this policy establishes one
active session, not cryptographic proof of physical device possession.

Mobile persistence is future work: Kotlin must own Keystore-protected session
storage with backup exclusion. Flutter must never put tokens/passwords/codes in
preferences, logs, analytics or backups. The backend tests do not establish
Android storage or lifecycle acceptance.

## Resource and abuse bounds

Strict JSON envelopes reject unknown/duplicate/missing/null fields, invalid UTF-8,
queries and bodies over 32 KiB. Authentication errors do not distinguish unknown
CIDNs from bad passwords; unknown accounts perform the same password KDF work.
All responses use `no-store`; logs/errors omit credentials and account identifiers.

At most eight password-KDF operations run per process, without an unbounded
queue. PostgreSQL operations have two-second deadlines; HTTP operations have a
ten-second deadline. Per-peer process limits remain five registrations and twenty
other credential operations/minute, retaining at most 10,000 source entries.
Forwarded headers are ignored. Shared PostgreSQL throttle buckets additionally
limit login to ten attempts/CIDN/minute, recovery to five attempts/code/minute,
and sensitive changes to ten attempts/account/minute. Buckets are hashed,
expire after a minute, and have a global 10,000-row admission cap. Throttles
fail closed; no permanent account lockout is introduced. Cleanup deletes bounded
batches of 1,000 expired buckets and expired/revoked sessions per minute.
These bounds are development safeguards, not a public-service abuse/load review.

## Migration and compatibility

After backend implementation, on 2026-12-02 the reviewer directed: “remove all
the existing migrations , keep only single file for auth accounts”. The sole
migration is now `backend/migrations/00001_auth_accounts.sql`, a fresh-database
version-1 baseline. It creates the namespace, accounts, sessions, recovery codes,
auth-limit buckets, indexes and immutable-identity trigger atomically. Earlier
migration SQL files and legacy-schema restoration are removed.

Apply explicitly with the API stopped. Existing databases using the earlier
history require a fresh database or a separately reviewed data-preserving
transition; consolidation does not rewrite their history, drop their data or
invent passwords. Readiness also checks the auth tables, preventing an old
schema-only version 1 from being treated as current. Downgrade refuses nonempty
auth/throttle tables and removes only owned objects, finishing with `DROP SCHEMA
connect RESTRICT`; unrelated schema objects make the transaction roll back.

Registration/recovery/code-rotation responses contain secrets only once. A lost
response may lose those codes: after signup, login with CIDN/password and replace
codes if CIDN was saved. A completely lost signup response can strand the account
when neither CIDN nor codes were retained; username/password cannot recover it.
After recovery, retain an earlier saved copy of CIDN and the new password.
Do not retry recovery with an already-used code or introduce an idempotent secret
replay endpoint. If both credentials and all unused recovery codes are lost,
the account is inaccessible.

## Validation

Automated checks must cover registration, normalization, identifier constraints,
collision/uniqueness handling, generic login failures, seven-day expiry, logout,
rename, password changes, code replacement, code-only recovery, single-use and
concurrent reset/login behavior, stale credentials, transactional rollback,
throttles/resource bounds, malformed requests, HTTPS and dependency failure.
Real PostgreSQL and verified HTTPS integration tests complement unit tests.
Run `make backend-check backend-integration backend-security`; report any checks
that cannot run. Human/manual testing and mobile integration remain separate.

### Executed on 2026-12-02 before migration consolidation

- `make backend-check` passed: formatting, vet, race-enabled unit tests and both
  executable builds under pinned Go 1.26.11.
- `make backend-integration` passed against disposable PostgreSQL and verified
  HTTPS, including the real API executable's startup, signup and shutdown.
  Covered identifier constraints, exact 168-hour expiry, login replacement,
  logout/rename, password/code changes, CIDN-free recovery, replay rejection,
  concurrent logins and resets, stale credential rejection, transaction rollback,
  shared throttle/capacity/cleanup, database deadlines/outage, and guarded
  migrations. The temporary stack was removed; development data was untouched.
- `make backend-security` passed: zero reachable vulnerabilities and zero
  advisories in imported packages. The scanner reports one advisory elsewhere
  in the required module graph that this code does not appear to call; this is
  not a claim that all required modules are advisory-free.
- OpenAPI YAML parsed with eight unique operation IDs and all 54 local schema
  references resolving; this was a structural check, not a full OpenAPI validator.
  Changed documentation links, helper Python syntax and `git diff --check` passed.
- The local Postman CLI crashed during Keychain access (`SecItemCopyMatching`,
  exit 139). No workspace was initialized or published. The actual API evidence
  comes from Go HTTPS/PostgreSQL tests; the OpenAPI remains importable for manual
  testing in a client with trusted TLS configured.

Local sandbox restrictions initially blocked the pinned-toolchain verification,
loopback test listeners and Docker socket. Checks above passed with the required
local access enabled. A test compile typo and a deadline-test setup that reused
an already-revoked session were corrected before the passing integration run.
No mobile/native checks were run because their source was unchanged. Human
acceptance, device persistence and public-service abuse/load testing remain pending.

### After migration consolidation — 2026-12-02

`make backend-check` and `make backend-integration` passed again with only
`00001_auth_accounts.sql` present. PostgreSQL tests verified a fresh version-1
baseline, idempotent/concurrent application, empty rollback/reapply, rollback
protection for account data and unrelated objects, and rejection of an old
schema-only version 1 by readiness. The full auth HTTPS suite also passed.
Only the disposable test database was created/removed; existing development
databases and their migration history were not changed. No dependency or
credential behavior changed, so the earlier vulnerability scan was not repeated.

### Always-enabled auth validation — 2026-12-02

`make backend-check`, `make backend-integration` and `make backend-security`
passed after removing the toggle and HTTP fallback. Startup tests reject missing,
incomplete and unreadable TLS configuration, including with an old false toggle.
Real executable tests verify signup and protected-profile session enforcement
both without any auth flag and with `AUTH_ENABLED=false`. The API defaults to
HTTPS on loopback port 8443. Documentation links, template keys and diff checks
passed. The scanner again found no reachable/imported-package vulnerabilities
and one unrelated required-module advisory. Mobile integration remains pending;
no existing development configuration, database, certificate or trust store was
modified by this change.

### Unified environment validation — 2026-12-02

`make backend-check` passed, including five Python launcher regression tests and
the existing race-enabled Go tests/builds. The launcher uses the same command
and explicit URL in development/production without requiring Compose variables;
process environment takes precedence, and missing/malformed settings fail without
printing secrets. `make backend-integration` and isolated `make infra-config`
passed. The rewritten ignored `.env` preserves existing credentials, has mode
0600, and matches the concise example's keys. TLS paths that were absent remain
empty and must be supplied before API startup. Production database TLS policy
is unchanged; a development plaintext URL is not production configuration.

### Manual PostgreSQL validation — 2026-12-02

`make backend-check` passed, including eight Python launcher/configuration tests,
race-enabled Go tests and builds. `make backend-integration` passed against a
temporary native PostgreSQL 16.9 cluster with generated credentials; no Docker
command was used. The native cluster and its private files were removed afterward.
The suite checks local/dedicated database selection, empty-schema ownership,
exclusive test access, migration safety and the existing real HTTPS auth flows.
Successful tests clean their own schema/history; failed tests retain fixtures.

Workflow YAML, shell syntax and embedded CI Python parsed successfully. CI now
starts host PostgreSQL and generates a CI-only role/password/database; its remote
execution was not performed here. Removed Compose/bootstrap commands and current
documentation links were checked. `make env` preserves an existing private file.
The private development URL's former local port 55432 was updated to native port
5432, preserving its username/password/database and TLS settings; unused service
variables were removed. No existing database, container or volume was altered.

References: [NIST passwords](https://pages.nist.gov/800-63-4/sp800-63b/authenticators/),
[NIST recovery](https://pages.nist.gov/800-63-4/sp800-63b.html),
[OWASP password storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html),
[OWASP reset](https://cheatsheetseries.owasp.org/cheatsheets/Forgot_Password_Cheat_Sheet.html),
[OWASP sessions](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html).
