# Stage boundaries

Current backend increment: **password/CIDN v2 APIs implemented; automated checks passed;
manual acceptance and mobile integration pending**.

Stage 1 was accepted on 2026-10-28; the earlier WebAuthn Stage 2 backend was
approved on 2026-11-18. Its [design](stage-2.md) and [results](stage-2-results.md)
remain historical records. On 2026-12-02 the reviewer explicitly directed backend
API implementation/testing after specifying password/CIDN login, username changes,
seven-day persistence, automatic replacement of the old device and code-only
recovery. This authorizes the narrow recovery/revocation scope within the
[replacement design and approval record](password-auth.md). It supersedes the old
WebAuthn/native prerequisites and delayed-recovery proposal for these flows;
it does not authorize other transfer, directory, calling or media security work.

The shared contract is `contracts/rest/accounts-v2.openapi.yaml`. At the reviewer's
request, migrations are consolidated into the single fresh-database baseline
`00001_auth_accounts.sql` (version 1). Existing migration histories require a
separate transition; no existing database is automatically reset. The reviewer
also directed always-enabled auth: account routes are unconditional, the old
toggle has no effect, and the API requires HTTPS/TLS files at startup. Android session
persistence/UI integration is not implemented and requires backend review first.
The reviewer subsequently requested manual setup and deferred Docker: backend
run/migration/test commands connect directly to manually managed PostgreSQL,
and CI uses the host PostgreSQL service without container tooling.

On 2026-11-19 the reviewer authorized a minimal Flutter UI/UX preview ahead of
integration: welcome, local profile setup, calls, Call ID entry, call controls
preview and appearance settings. It has no backend, credential, audio or calling
integration; preview state resets on restart. This advances presentation only,
without completing Stage 4 or Android authentication acceptance.
On 2026-11-29 the reviewer requested completion of the mobile design without
backend integration and supplied familiar Android phone UI references, then
requested an iPhone-style revision including typography. The presentation preview
now includes sample recents/contacts, search and filters,
favorites, contact details and local management, iPhone-style tabs and circular
keypad, bundled Inter typography, call-state scenarios, and settings/help/privacy
pages. These are in-memory UI interactions only; no authentication, real calling, permissions or media work
is introduced. See the [mobile README](../../mobile-app/README.md) for the screen inventory.

Review the current backend and manual results before mobile integration or further
identity scope. The historical stage sequence below still gates later calling
and media work; the explicitly approved code-recovery subset is now included.

## Stage 1 implementation and review

Backend connectivity, migrations, readiness, metrics and isolated integration
tests are implemented. See `stage-1.md` for commands and validation results.
The following list records the completed stage's authorized scope.

1. Approve backend configuration conventions and migration runner selection.
2. Add a pinned PostgreSQL driver, bounded connection pool, connection/startup
   deadlines and graceful pool shutdown. Keep secrets out of errors and logs.
3. Add reviewed up/down migrations for infrastructure bookkeeping only; defer
   identity schema choices until the Account & Identity specification is agreed.
   Define transaction, lock and migration failure behavior explicitly.
4. Keep `/healthz` as process liveness; add dependency readiness that fails closed
   when PostgreSQL is unavailable, plus bounded startup/retry behavior.
5. Add privacy-safe structured logs and minimal operational metrics with no user
   identifiers or high-cardinality labels. Define safe errors and config validation.
6. Test clean migration, rollback/reapply, invalid configuration, database outage,
   startup/shutdown and timeouts against an isolated database. Add integration CI.
7. Justify Redis before integrating it; do not add it merely because Compose has it.

No account registration, authentication, device keys or calling in Stage 1.

## Later review sequence

2: account registration and device authentication; 3: recovery/transfer/revocation;
4: Flutter onboarding/dialer/settings; 5: signaling and call state machine;
6: native local audio/framing/Opus; 7: reviewed packet format and UDP network tests;
8: approved authenticated session establishment and E2EE integration;
9: NAT orchestration/STUN/TURN; 10: jitter/loss/reconnection/quality;
11: Android incoming-call lifecycle/FCM; 12: device/performance/security hardening;
13: approved staging/beta/Play preparation; 14: future receiver-side detector.

Refinement recommendation: plan NAT/path and congestion requirements alongside
the Stage 7 specification so Stage 8 does not assume a transport that later needs
redesign. Implementation remains staged and review-gated.
